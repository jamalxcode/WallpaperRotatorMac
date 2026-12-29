package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"log"
	"maps"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	minWidth     = 1920
	matteAspect  = 0.74      // narrowest picture shown on a matte (3:4 portrait)
	matteMinSide = 1000      // and its shortest side
	probeBytes   = 512 << 10 // enough to read the size from almost any JPEG/PNG header
	maxDownloads = 10        // full downloads per change attempt
	previewMax   = 2 << 20   // a preview bigger than this is cut off (and then can't be read)

	errorBackoff     = 15 * time.Minute
	rateLimitBackoff = 2 * time.Hour
	// Network errors (often just "not reconnected yet" after a wake) get a short rest.
	networkBackoff = time.Minute
	// Pictures larger than this aren't decoded (memory); 100 MP is far beyond any screen.
	maxPixels = 100_000_000
)

// What suits a desktop screen; the Android app sets its own.
var (
	minAspect             = 1.25     // landscape only
	maxAspect             = 2.6      // skip extreme panoramas
	minSide               = 0        // the shorter side, in pixels
	maxDownload     int64 = 60 << 20 // the largest picture file accepted
	openverseAspect       = "wide"
)

var (
	unsafeChars   = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	errUnsuitable = errors.New("unsuitable image")
	errNoSources  = errors.New("no sources enabled")
)

// Fetcher picks and downloads new wallpapers. Each source's search results are
// cached and used up one at a time, so APIs are queried rarely; a source that
// errors is paused for a while.
type Fetcher struct {
	mu      sync.Mutex
	pool    map[string][]Image
	backoff map[string]time.Time
	why     map[string]string // the error behind each source's rest, for the window
	recent  []string          // sources of the last pictures shown, newest last (for balance)

	seen   *IDSet   // recently shown, don't repeat
	banned *IDSet   // "Never show this again", forever
	looks  *HashSet // fingerprints of recently shown pictures (same image, different ID)
	// bannedLooks are the fingerprints of banned pictures; nil = none.
	bannedLooks *HashSet
	// again holds pictures the sources offered that were already shown, for when
	// they have nothing new.
	again map[string][]Image
	// check runs on the downloaded file (on-device image check); nil = skip.
	check func(path string, img Image) error
}

func NewFetcher(seen, banned *IDSet, looks *HashSet) *Fetcher {
	f := &Fetcher{pool: map[string][]Image{}, again: map[string][]Image{}, backoff: map[string]time.Time{}, seen: seen, banned: banned, looks: looks}
	shownBefore = func(id string) bool { return !f.usable(id) }
	return f
}

// shownBefore tells a source that a picture was already shown or banned, so it
// can skip it before spending a request on its details (the Met looks up each
// work separately). Set by NewFetcher.
var shownBefore = func(string) bool { return false }

// Reset forgets a source's cached results and back-off (e.g. after new keys).
func (f *Fetcher) Reset(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.pool, name)
	delete(f.again, name)
	delete(f.backoff, name)
}

func (f *Fetcher) usable(id string) bool { return !f.seen.Has(id) && !f.banned.Has(id) }

// next pops an unused candidate for src, refilling from its API if needed.
// Only pictures not shown or banned are kept from a batch, before it's cut to
// poolMax: cutting first used to throw away the new ones and leave a batch of
// repeats, after which the source rested without a word and NASA (which always
// has pictures) took its turns.
func (f *Fetcher) next(ctx context.Context, src Source) (Image, bool, error) {
	name := src.Name()
	f.mu.Lock()
	defer f.mu.Unlock()
	for batches := 0; ; batches++ {
		for len(f.pool[name]) > 0 {
			c := f.pool[name][0]
			f.pool[name] = f.pool[name][1:]
			if f.usable(c.ID) {
				return c, true, nil
			}
		}
		if time.Now().Before(f.backoff[name]) {
			return Image{}, false, nil
		}
		if batches == freshBatches {
			// Fresh batches held nothing new (all shown recently or banned): rest
			// the source, and say so in the log and on the Sources tab.
			f.rest(name, errorBackoff, errNothingNew.Error())
			return Image{}, false, fmt.Errorf("%s (pausing it %v): %w", name, errorBackoff.Round(time.Minute), errNothingNew)
		}
		cands, err := src.Candidates(ctx)
		var wait restUntil
		if errors.As(err, &wait) {
			// The source has nothing new until then by design: wait quietly.
			f.backoff[name] = time.Time(wait)
			return Image{}, false, nil
		}
		if err == nil && len(cands) == 0 {
			// Nothing usable (all filtered out, or a source swallowing its own
			// errors): rest it like a failure instead of asking again every change.
			err = errors.New("no usable pictures in its results")
		}
		if err != nil {
			wait := errorBackoff
			switch {
			case strings.Contains(err.Error(), "daily DEMO_KEY limit"):
				// a daily allowance: asking again before it resets only wastes requests
				now := time.Now().UTC()
				wait = time.Until(time.Date(now.Year(), now.Month(), now.Day()+1, 0, 5, 0, 0, time.UTC))
			case isRateLimited(err):
				wait = rateLimitBackoff
			case isNetworkError(err):
				wait = networkBackoff
			}
			f.rest(name, wait, err.Error())
			return Image{}, false, fmt.Errorf("%s (pausing it %v): %w", name, wait.Round(time.Minute), err)
		}
		fresh := cands[:0]
		for _, c := range cands {
			if f.usable(c.ID) {
				fresh = append(fresh, c)
			} else if _, shown := f.seen.ShownAt(c.ID); shown {
				f.keepForAgain(name, c)
			}
		}
		rand.Shuffle(len(fresh), func(i, j int) { fresh[i], fresh[j] = fresh[j], fresh[i] })
		// At most a handful from one search, so one topic (a run of space-station
		// photos, a photographer's series) can't fill a long stretch.
		if len(fresh) > poolMax {
			fresh = fresh[:poolMax]
		}
		f.pool[name] = fresh
	}
}

// againMax is how many shown pictures are kept per source, to show again.
const againMax = 100

// keepForAgain notes a picture that was already shown. Called with f.mu held.
func (f *Fetcher) keepForAgain(name string, c Image) {
	list := slices.DeleteFunc(f.again[name], func(o Image) bool { return o.ID == c.ID })
	if len(list) >= againMax {
		list = list[1:]
	}
	f.again[name] = append(list, c)
}

// repeatAfter is the soonest a picture may come round again.
const repeatAfter = time.Hour

// repeats lists the pictures that can be shown again, the longest unseen first.
func (f *Fetcher) repeats(from []Source) []Image {
	f.mu.Lock()
	defer f.mu.Unlock()
	type old struct {
		c  Image
		at time.Time
	}
	var list []old
	for _, s := range from {
		for _, c := range f.again[s.Name()] {
			if at, ok := f.seen.ShownAt(c.ID); ok && time.Since(at) >= repeatAfter && !f.banned.Has(c.ID) {
				list = append(list, old{c, at})
			}
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].at.Before(list[j].at) })
	out := make([]Image, len(list))
	for i, o := range list {
		out[i] = o.c
	}
	return out
}

// rest pauses a source until wait has passed, remembering why for the window.
// Called with f.mu held.
func (f *Fetcher) rest(name string, wait time.Duration, why string) {
	f.backoff[name] = time.Now().Add(wait)
	if f.why == nil {
		f.why = map[string]string{}
	}
	f.why[name] = why
}

// freshBatches is how many batches in a row may hold only repeats before a
// source rests (sources search a random page each time, so a second try often
// finds new pictures).
const freshBatches = 2

// restUntil is returned by a source that has nothing new until a set time (a
// live view that barely changes): it rests until then without an error.
type restUntil time.Time

func (r restUntil) Error() string {
	return "nothing new until " + time.Time(r).Local().Format("15:04")
}

// errNothingNew: a source's searches turned up only pictures shown recently.
var errNothingNew = errors.New("out of new pictures (every result was shown recently)")

// weightedOrder returns sources with weight > 0, ordered by a weighted random
// draw without replacement (heavier sources tend to come first).
func weightedOrder(sources []Source, weights map[string]int, r *rand.Rand) []Source {
	type ws struct {
		s Source
		w int
	}
	var left []ws
	total := 0
	for _, s := range sources {
		if w := weights[s.Name()]; w > 0 {
			left = append(left, ws{s, w})
			total += w
		}
	}
	var out []Source
	for len(left) > 0 {
		n := r.IntN(total)
		for i, x := range left {
			if n < x.w {
				out = append(out, x.s)
				total -= x.w
				left = append(left[:i], left[i+1:]...)
				break
			}
			n -= x.w
		}
	}
	return out
}

// Fetch finds and downloads one new wallpaper. When the sources have none, it
// fetches the one shown longest ago instead.
func (f *Fetcher) Fetch(ctx context.Context, sources []Source, weights map[string]int) (Image, string, error) {
	order := weightedOrder(sources, f.balanced(weights), rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	if len(order) == 0 {
		return Image{}, "", errNoSources
	}
	downloads := 0
	tried := map[string]bool{} // a source may offer the same picture again after a busy server
	var lastErr error
	for round := 0; round < 2*len(order); round++ {
		src := order[round%len(order)]
		for tries := 0; tries < 4; tries++ {
			c, ok, err := f.next(ctx, src)
			if err != nil {
				lastErr = err
				log.Print(err)
			}
			if !ok {
				break
			}
			if downloads >= maxDownloads {
				return Image{}, "", fmt.Errorf("no suitable image after %d downloads (last: %v)", downloads, lastErr)
			}
			if tried[c.ID] {
				break
			}
			tried[c.ID] = true
			path, err := f.get(ctx, &c, false, &downloads)
			if err == nil {
				f.noteShown(src.Name())
				return c, path, nil
			}
			lastErr = err
			if isDiskError(err) {
				// Nothing wrong with the picture: it stays available for later,
				// and trying more of them would only fail the same way.
				return Image{}, "", fmt.Errorf("couldn't save a picture: %w", err)
			}
			if !isPassing(err) {
				f.seen.TurnDown(c.ID) // don't retry broken or unsuitable ones
			}
		}
	}
	for i, c := range f.repeats(order) {
		if i == 3 || ctx.Err() != nil {
			break
		}
		path, err := f.get(ctx, &c, true, &downloads)
		if err == nil {
			log.Printf("nothing new right now: showing %s again", c.ID)
			return c, path, nil
		}
		if isDiskError(err) {
			return Image{}, "", fmt.Errorf("couldn't save a picture: %w", err)
		}
	}
	if lastErr == nil {
		// Every source is resting after errors: the caller rotates saved pictures.
		lastErr = errSourcesResting
	}
	return Image{}, "", lastErr
}

// get checks and downloads one picture, and remembers it as shown. again: it was
// shown before, so looking like itself is no reason to turn it down.
func (f *Fetcher) get(ctx context.Context, c *Image, again bool, downloads *int) (string, error) {
	if !again {
		if err := f.previewCheck(ctx, *c); err != nil {
			log.Printf("skip %s: %v (preview)", c.ID, err)
			return "", err
		}
	}
	looks := []*HashSet{f.bannedLooks}
	if !again {
		looks = append(looks, f.looks)
	}
	urls, err := c.urls(ctx)
	if err != nil {
		return "", err
	}
	lastErr := fmt.Errorf("%w: no file to download", errUnsuitable)
	for _, u := range urls {
		if c.Probe && !c.Letterbox {
			if err := probe(ctx, u, c.Headers, c.Matte); errors.Is(err, errUnsuitable) {
				log.Printf("skip %s: %v (probed)", c.ID, err)
				return "", err
			}
		}
		*downloads++
		path, err := download(ctx, u, *c)
		if err == nil && c.Letterbox {
			path, err = letterbox(path)
		}
		var look uint64
		// Letterboxed Earth views are mostly black border, so frames from
		// different times look alike to the fingerprint; their IDs keep them apart.
		if err == nil && f.looks != nil && !c.Letterbox {
			look, err = duplicateCheck(path, looks...)
		}
		if err == nil && f.check != nil {
			err = f.check(path, *c)
		}
		// The matte goes on last, so the repeat and people checks saw the picture itself.
		if err == nil && c.Matte {
			path, err = matteIfNeeded(path)
		}
		if err == nil {
			f.seen.Add(c.ID)
			if f.looks != nil && look != 0 {
				f.looks.Add(look)
			}
			c.Title = betterTitle(c.Title, c.Credit, c.Desc)
			return path, nil
		}
		if path != "" {
			os.Remove(path)
		}
		if isDiskError(err) {
			return "", err
		}
		log.Printf("skip %s: %v", c.ID, err)
		lastErr = err
		if errors.Is(err, errUnsuitable) {
			break // other sizes of the same image won't help
		}
	}
	return "", lastErr
}

// isPassing reports whether err may be gone in a while, so the picture deserves
// another chance: no internet, or a server that is busy or broken just now.
func isPassing(err error) bool {
	var se *httpStatusError
	if errors.As(err, &se) {
		return se.Code >= 500 || se.Code == http.StatusTooManyRequests || se.Code == http.StatusRequestTimeout
	}
	return isNetworkError(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// isDiskError reports whether err came from reading or writing a file here (a
// missing drive, a full disk), not from the network or the picture itself.
func isDiskError(err error) bool {
	var pe *fs.PathError
	var le *os.LinkError
	return errors.As(err, &pe) || errors.As(err, &le)
}

var errSourcesResting = errors.New("no source has a new picture right now (resting after errors, or out of new ones)")

// previewCheck fingerprints the candidate's small preview, so a repeat is
// skipped for ~20 KB instead of a multi-megabyte download. Only a confirmed
// repeat is an error; if the preview can't be read, the full download decides.
func (f *Fetcher) previewCheck(ctx context.Context, c Image) error {
	if c.Preview == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.Preview, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	// In the system's temp folder, not the picture folder: that may be a slow
	// drive (an SD card), and a preview is gone a moment later anyway.
	tmp, err := os.CreateTemp("", "wallpaper-preview-*.part")
	if err != nil {
		return nil
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, io.LimitReader(resp.Body, previewMax))
	tmp.Close()
	if err != nil {
		return nil
	}
	return f.judgePreview(tmp.Name(), c)
}

// judgePreview runs the cheap checks on a downloaded preview: its shape (a
// thumbnail keeps the picture's proportions, though not its size), whether it
// repeats a recent picture, and the on-device check, which spots people filling
// the frame just as well at preview size. A nil result means "download it".
func (f *Fetcher) judgePreview(path string, c Image) error {
	if fh, err := os.Open(path); err == nil {
		cfg, _, err := image.DecodeConfig(fh)
		fh.Close()
		if err == nil && cfg.Height > 0 {
			ar := float64(cfg.Width) / float64(cfg.Height)
			low := minAspect
			if c.Matte {
				low = min(matteAspect, minAspect)
			}
			if ar < low-0.02 || ar > maxAspect+0.02 { // allow for rounding in small sizes
				return fmt.Errorf("%w: shape %dx%d", errUnsuitable, cfg.Width, cfg.Height)
			}
		}
	}
	if f.looks != nil {
		if h, err := fileHash(path); err == nil && (f.looks.Near(h) || f.bannedLooks.Near(h)) {
			return fmt.Errorf("%w: same picture as one shown recently", errUnsuitable)
		}
	}
	if f.check != nil {
		if err := f.check(path, c); errors.Is(err, errUnsuitable) {
			return err
		}
	}
	return nil
}

// isNetworkError reports whether err means "no internet" (as opposed to a bad image).
func isNetworkError(err error) bool {
	var ne net.Error
	var de *net.DNSError
	var oe *net.OpError
	return errors.As(err, &de) || errors.As(err, &oe) || (errors.As(err, &ne) && ne.Timeout())
}

// probe reads just the start of an image to check its size before a full
// download. A nil result means "looks fine or couldn't tell"; download anyway.
func probe(ctx context.Context, u string, headers map[string]string, matte bool) error {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", probeBytes-1))
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() // also stops servers that ignore Range
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		return &httpStatusError{URL: u, Code: resp.StatusCode, Status: resp.Status}
	}
	if err := pictureType(resp.Header.Get("Content-Type")); err != nil {
		return err // a WebP behind a ".jpg" link: no need to read any of it
	}
	head, _ := io.ReadAll(io.LimitReader(resp.Body, probeBytes))
	cfg, _, err := image.DecodeConfig(bytes.NewReader(head))
	if err != nil {
		return nil // header didn't fit; let the full download decide
	}
	if matte && matteShape(cfg.Width, cfg.Height) {
		return nil
	}
	return shapeErr(cfg.Width, cfg.Height)
}

// matteShape: not screen-shaped, but fine on a matte (square to 3:4 portrait,
// large enough to stay sharp).
func matteShape(w, h int) bool {
	if h <= 0 || min(w, h) < matteMinSide {
		return false
	}
	ar := float64(w) / float64(h)
	return ar >= matteAspect && ar <= maxAspect
}

func shapeErr(w, h int) error {
	if !goodShape(w, h) {
		return fmt.Errorf("%w: %dx%d", errUnsuitable, w, h)
	}
	return nil
}

func goodShape(w, h int) bool {
	if max(w, h) < minWidth || min(w, h) < minSide || h <= 0 {
		return false
	}
	ar := float64(w) / float64(h)
	return ar >= minAspect && ar <= maxAspect
}

func download(ctx context.Context, u string, c Image) (string, error) {
	id := c.ID
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", &httpStatusError{URL: u, Code: resp.StatusCode, Status: resp.Status}
	}
	if resp.ContentLength > maxDownload {
		return "", fmt.Errorf("too large (%d bytes)", resp.ContentLength)
	}
	// A web page instead of a picture (an error page, a moved link): stop before
	// downloading it.
	if err := pictureType(resp.Header.Get("Content-Type")); err != nil {
		return "", err
	}
	ext := ".jpg"
	if strings.Contains(resp.Header.Get("Content-Type"), "png") || strings.HasSuffix(strings.ToLower(u), ".png") {
		ext = ".png"
	}
	base := strings.TrimSuffix(id, filepath.Ext(id))
	name := fmt.Sprintf("%d-%s", time.Now().UnixNano(), unsafeChars.ReplaceAllString(base, "_"))
	if len(name) > 120 {
		name = name[:120]
	}
	path := filepath.Join(imagesDir(), name+ext)
	tmp := path + ".part"
	fh, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(fh, io.LimitReader(resp.Body, maxDownload+1))
	fh.Close()
	if err == nil && n > maxDownload {
		err = errors.New("too large")
	}
	if err == nil {
		err = checkImageFile(tmp, c.Letterbox, c.Matte)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return path, nil
}

// checkImageFile makes sure a download is a readable picture of a usable shape
// (anyShape: only that it's readable and large enough, for letterboxed ones).
func checkImageFile(path string, anyShape, matte bool) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	cfg, _, err := image.DecodeConfig(fh)
	if err != nil {
		return fmt.Errorf("%w: not a readable image: %v", errUnsuitable, err)
	}
	if cfg.Width*cfg.Height > maxPixels {
		return fmt.Errorf("%w: too many pixels (%dx%d)", errUnsuitable, cfg.Width, cfg.Height)
	}
	if anyShape {
		if min(cfg.Width, cfg.Height) < 1000 {
			return fmt.Errorf("%w: too small (%dx%d)", errUnsuitable, cfg.Width, cfg.Height)
		}
		return nil
	}
	if matte && matteShape(cfg.Width, cfg.Height) {
		return nil
	}
	return shapeErr(cfg.Width, cfg.Height)
}

// VisionResult is what the on-device check (Apple Vision) found in an image.
type VisionResult struct {
	HumanArea float64 // fraction of the image covered by detected people (0..1)
	Swimsuit  float64 // classifier confidence
	Skull     float64
}

// visionVerdict decides whether an image is OK for a family-friendly scenery
// wallpaper. People-dominated pictures are skipped (that's where nudity and
// portraits live); space photos may show astronauts.
func visionVerdict(kind string, r VisionResult) error {
	switch {
	case r.Swimsuit >= 0.3:
		return fmt.Errorf("%w: swimwear (%.2f)", errUnsuitable, r.Swimsuit)
	case r.Skull >= 0.5:
		return fmt.Errorf("%w: skull (%.2f)", errUnsuitable, r.Skull)
	case kind != KindSpace && r.HumanArea >= 0.12:
		return fmt.Errorf("%w: people fill %.0f%% of the picture", errUnsuitable, r.HumanArea*100)
	}
	return nil
}

// lastUp is when each picture on disk was last put back up by offlinePick.
var lastUp struct {
	sync.Mutex
	at map[string]time.Time
}

// offlinePick chooses a picture already on disk (history and saved favourites),
// other than the current one: the one not seen for longest. Views of the same
// thing (the live Earth pictures share a page) count as one.
func offlinePick(history []Shown, savedDir string, current Shown, r *rand.Rand) (Shown, bool) {
	lastUp.Lock()
	defer lastUp.Unlock()
	type option struct {
		s  Shown
		at time.Time
	}
	var opts []option
	seen := map[string]bool{current.Path: true, current.PageURL: true}
	add := func(s Shown, at time.Time) {
		if up := lastUp.at[s.Path]; up.After(at) {
			at = up
		}
		opts = append(opts, option{s, at})
		seen[s.Path] = true
	}
	for i := len(history) - 1; i >= 0; i-- { // newest first
		h := history[i]
		if seen[h.Path] || (h.PageURL != "" && seen[h.PageURL]) {
			continue
		}
		if _, err := os.Stat(h.Path); err == nil {
			add(h, h.shownAt())
			seen[h.PageURL] = true
		}
	}
	if entries, err := os.ReadDir(savedDir); err == nil {
		for _, e := range entries {
			p := filepath.Join(savedDir, e.Name())
			ext := strings.ToLower(filepath.Ext(p))
			if e.IsDir() || seen[p] || (ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".heic") {
				continue
			}
			add(Shown{ID: "saved:" + e.Name(), Title: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), Source: "Saved pictures", Path: p}, time.Time{})
		}
	}
	if len(opts) == 0 {
		return Shown{}, false
	}
	r.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
	pick := slices.MinFunc(opts, func(a, b option) int { return a.at.Compare(b.at) }).s
	if lastUp.at == nil {
		lastUp.at = map[string]time.Time{}
	}
	maps.DeleteFunc(lastUp.at, func(p string, _ time.Time) bool { return !seen[p] }) // files since deleted
	lastUp.at[pick.Path] = time.Now()
	return pick, true
}

// Health describes the sources that are resting after an error, for the window,
// e.g. "Smithsonian: daily DEMO_KEY limit reached (until 03:05)". Empty if none.
func (f *Fetcher) Health(labels map[string]string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var parts []string
	for name, until := range f.backoff {
		why := f.why[name]
		if time.Now().After(until) || why == "" {
			continue
		}
		if i := strings.LastIndex(why, ": "); i > 0 && len(why)-i < 80 {
			why = why[i+2:] // the last, plainest part of the error
		}
		label := labels[name]
		if label == "" {
			label = name
		}
		parts = append(parts, fmt.Sprintf("%s: %s (resting until %s)", label, trunc(why, 70), until.Local().Format("15:04")))
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

const (
	poolMax       = 20 // candidates kept from one refill
	balanceWindow = 20 // recent pictures looked at to keep sources in proportion
)

// noteShown remembers which source supplied a picture.
func (f *Fetcher) noteShown(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recent = append(f.recent, name)
	if len(f.recent) > balanceWindow {
		f.recent = f.recent[len(f.recent)-balanceWindow:]
	}
}

// balanced scales the weights by how each source did lately: one that supplied
// more than its share of the last pictures gets a lower weight for now, one
// that supplied less a higher one. Sources that always have pictures ready
// (NASA) would otherwise win whenever others are resting or out of new ones.
// Weights are scaled by 10 to keep some precision; off (0) stays off.
func (f *Fetcher) balanced(weights map[string]int) map[string]int {
	f.mu.Lock()
	counts := map[string]int{}
	for _, n := range f.recent {
		counts[n]++
	}
	seen := len(f.recent)
	f.mu.Unlock()
	total := 0
	for _, w := range weights {
		total += w
	}
	out := make(map[string]int, len(weights))
	for name, w := range weights {
		if w <= 0 || total == 0 {
			out[name] = 0
			continue
		}
		expected := float64(seen) * float64(w) / float64(total)
		factor := (expected + 1) / (float64(counts[name]) + 1)
		out[name] = max(1, int(math.Round(10*float64(w)*min(factor, 3))))
	}
	return out
}

// pictureType rejects, from the server's Content-Type alone, what the app can't
// use: web pages, and picture formats other than JPEG and PNG (WebP, AVIF, HEIC…
// sometimes arrive behind a ".jpg" link). An empty or generic type passes;
// the decoder decides then.
func pictureType(ct string) error {
	ct = strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	switch {
	case ct == "", ct == "application/octet-stream", ct == "binary/octet-stream":
		return nil
	case ct == "image/jpeg", ct == "image/jpg", ct == "image/pjpeg", ct == "image/png":
		return nil
	case strings.HasPrefix(ct, "image/"):
		return fmt.Errorf("%w: %s pictures aren't supported", errUnsuitable, ct)
	}
	return fmt.Errorf("%w: not a picture (%s)", errUnsuitable, ct)
}
