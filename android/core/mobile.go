// Package core is Wallpaper Rotator's shared engine for the Android app: the
// same picture sources, family filters, weather and prices as on Mac and
// Windows. Its exported functions pass JSON, which gomobile carries easily.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

// Host is what the core needs Android to do.
type Host interface {
	// Shrink writes a PNG copy of path, at most maxPx on its longer side.
	Shrink(path, out string, maxPx int) bool
	// Fit re-encodes a new picture in place, no larger than the screens need.
	Fit(path string)
	// Look checks a picture on the device: "people swimwear skull", each 0 to 1,
	// or "" if it couldn't be checked.
	Look(path string) string
}

var host Host

type engine struct {
	mu      sync.Mutex // cfg and current
	cfg     Config
	current Shown
	history *History
	fetcher *Fetcher
	sources []Source
	busy    sync.Mutex // one change at a time
	info    sync.Mutex // one refresh at a time
}

var (
	eng     *engine
	startMu sync.Mutex
	infoPth string
)

var sourceLabels = map[string]string{
	"NASA": "NASA (space & Earth)", "Wildlife": "Wildlife & Nature (US parks, NOAA)",
	"Wikimedia": "Wikimedia Commons (featured)", "Cleveland": "Cleveland Museum of Art",
	"Smithsonian": "Smithsonian American Art", "DeviantArt": "DeviantArt (needs your keys)",
	"Met": "The Met (paintings)", "ArtInstitute": "Art Institute of Chicago",
	"APOD": "NASA Astronomy Picture of the Day", "LiveEarth": "Live Earth (satellite views)",
	"Openverse": "Openverse (CC0 photos)",
}

// SetRegion tells the core the phone's time zone and formats.
func SetRegion(tz string, useF, use24h bool) {
	setZone(tz)
	fahrenheit.Store(useF)
	clock24.Store(use24h)
}

// Start opens the app's data in dir. Calling it again does nothing.
func Start(dir, tempDir string, h Host) error {
	startMu.Lock()
	defer startMu.Unlock()
	if eng != nil {
		return nil
	}
	os.Setenv("TMPDIR", tempDir) // Android has no /tmp
	supportDir = dir
	cacheDir = filepath.Join(dir, "images")
	configPath = filepath.Join(dir, "config.json")
	seenPath = filepath.Join(dir, "seen-v2.json")
	bannedPath = filepath.Join(dir, "banned.json")
	historyPth = filepath.Join(dir, "history.json")
	looksPath = filepath.Join(dir, "fingerprints-v3.json")
	bannedLooksPath = filepath.Join(dir, "banned-looks.json")
	savedDir = filepath.Join(dir, "saved")
	daSecretPath = filepath.Join(dir, "deviantart-secret")
	daIDPath = filepath.Join(dir, "deviantart-client-id")
	infoPth = filepath.Join(dir, "info.json")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return err
	}
	log.SetFlags(0) // Android's log has its own times
	host = h

	e := &engine{cfg: loadConfig(), history: loadHistory(historyPth)}
	// Also what a download left behind if Android ended the app halfway.
	keepLast(e.history, cacheDir, picturesKept)
	for _, pattern := range []string{"small-*.png", "wallpaper-preview-*.part"} {
		left, _ := filepath.Glob(filepath.Join(tempDir, pattern))
		for _, p := range left {
			_ = os.Remove(p)
		}
	}
	forgetOldLists(dir)
	e.fetcher = NewFetcher(loadSeenSet(seenPath, seenLimit, forgetAfter), loadIDSet(bannedPath, 0), loadHashSet(looksPath, looksLimit, forgetAfter))
	e.fetcher.bannedLooks = loadHashSet(bannedLooksPath, looksLimit, 0)
	e.fetcher.check = func(path string, img Image) error {
		if err := artShape(path, img.ID); err != nil {
			return err
		}
		var r VisionResult
		if n, _ := fmt.Sscan(h.Look(path), &r.HumanArea, &r.Swimsuit, &r.Skull); n != 3 {
			return fmt.Errorf("%w: couldn't be checked for people", errUnsuitable)
		}
		return visionVerdict(img.Kind, r)
	}
	e.sources = []Source{
		NASA{}, APOD{}, LiveEarth{}, Wildlife{}, Wikimedia{}, Openverse{},
		ClevelandArt{}, Smithsonian{Key: e.cfg.SmithsonianKey}, MetMuseum{}, ArtInstitute{},
		DeviantArt{creds: func() (string, string, bool) {
			return readSecretFile(daIDPath), readSecretFile(daSecretPath), true
		}},
	}
	for i, s := range e.sources {
		e.sources[i] = screenSized{s}
	}
	suitPhone()
	if items := e.history.All(); len(items) > 0 {
		e.current = items[len(items)-1]
	}
	theInfoBox.mu.Lock()
	var saved savedInfo
	readJSONFile(infoPth, &saved)
	if len(saved.Markets) == len(infoSymbols) {
		theInfoBox.data, pricesAt = saved.infoData, saved.PricesAt // the last figures, until the first refresh
	}
	theInfoBox.mu.Unlock()
	eng = e
	return nil
}

// picturesKept is how many pictures stay on the phone, the current one included.
// The Mac and Windows apps keep historyLen; phones have less room.
const picturesKept = 5

// keepLast forgets all but the newest n pictures and deletes every other file in
// dir, which is the app's own private folder.
func keepLast(h *History, dir string, n int) {
	h.mu.Lock()
	if len(h.items) > n {
		h.items = append([]Shown(nil), h.items[len(h.items)-n:]...)
		h.saveLocked()
	}
	keep := map[string]bool{}
	for _, s := range h.items {
		keep[s.Path] = true
	}
	h.mu.Unlock()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, f := range entries {
		if p := filepath.Join(dir, f.Name()); !f.IsDir() && !keep[p] {
			if err := os.Remove(p); err != nil {
				log.Print("cleaning up: ", err)
			}
		}
	}
}

var errNotStarted = errors.New("not started")

// picture is a Shown plus how to frame it.
type picture struct {
	Shown
	Frame string `json:"frame"` // "fill", "matte" (art: whole if cropping would lose much) or "whole" (round Earth views)
}

func frameFor(id string) string {
	switch prefix, _, _ := strings.Cut(id, ":"); prefix {
	case "goes19", "epic":
		return "whole"
	case "met", "aic", "cma", "si":
		return "matte"
	}
	return "fill"
}

func pictureJSON(s Shown) string {
	if s.Path == "" {
		return ""
	}
	p := picture{Shown: s, Frame: frameFor(s.ID)}
	p.Title, p.Credit = oneLine(p.Title), oneLine(p.Credit)
	b, _ := json.Marshal(p)
	return string(b)
}

// Current is the picture on screen as JSON, "" before the first one.
func Current() string {
	if eng == nil {
		return ""
	}
	eng.mu.Lock()
	defer eng.mu.Unlock()
	return pictureJSON(eng.current)
}

// Next finds and downloads a new picture (or, offline, goes back to one already
// on the phone; fresh is then false). It takes a few seconds to a few minutes.
func Next() (fresh bool, err error) {
	e := eng
	if e == nil {
		return false, errNotStarted
	}
	if !e.busy.TryLock() {
		return true, nil // already changing
	}
	defer e.busy.Unlock()
	defer debug.FreeOSMemory()
	// A bug in one source must not take the wallpaper down.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("change failed with a crash (recovered): %v\n%s", r, debug.Stack())
			err = errors.New("something went wrong; it will try again")
		}
	}()
	defer flushSaves() // Android may end the app at any time
	e.mu.Lock()
	weights := map[string]int{}
	for k, v := range e.cfg.Weights {
		weights[k] = v
	}
	cur := e.current
	e.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	img, path, err := e.fetcher.Fetch(ctx, e.sources, weights)
	if err != nil {
		log.Print("change: ", err)
		if isDiskError(err) || errors.Is(err, errNoSources) {
			return false, err
		}
		s, ok := offlinePick(e.history.All(), savedDir, cur, rand.New(rand.NewPCG(rand.Uint64(), 1)))
		if !ok {
			return false, err
		}
		e.mu.Lock()
		e.current = s
		e.mu.Unlock()
		return false, nil
	}
	host.Fit(path)
	s := Shown{ID: img.ID, Title: img.Title, Credit: img.Credit, PageURL: img.PageURL, Source: img.Source,
		Path: path, Description: shortDescription(img.Desc)}
	log.Printf("wallpaper: %s (%s) %s", s.Title, s.Source, s.PageURL)
	e.mu.Lock()
	e.current = s
	e.mu.Unlock()
	e.history.Push(s)
	keepLast(e.history, cacheDir, picturesKept)
	return true, nil
}

// Previous goes back one picture; false if there's none.
func Previous() bool {
	e := eng
	if e == nil || !e.busy.TryLock() {
		return false
	}
	defer e.busy.Unlock()
	s, ok := e.history.Back()
	if !ok {
		return false
	}
	e.mu.Lock()
	e.current = s
	e.mu.Unlock()
	return true
}

// Ban never shows the current picture again. Call Next afterwards.
func Ban() {
	e := eng
	if e == nil || !e.busy.TryLock() {
		return
	}
	defer e.busy.Unlock()
	defer flushSaves()
	e.mu.Lock()
	cur := e.current
	e.mu.Unlock()
	if cur.ID == "" {
		return
	}
	e.fetcher.banned.Add(cur.ID)
	if h, err := fileHash(cur.Path); err == nil {
		e.fetcher.bannedLooks.Add(h)
	}
	e.history.Remove(cur.ID)
	// The file stays until keepLast: the wallpaper may still be drawing it.
}

type sourceInfo struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Weight int    `json:"weight"`
}

// Sources lists the picture sources and how often each is used (0 to 5), as JSON.
func Sources() string {
	if eng == nil {
		return "[]"
	}
	eng.mu.Lock()
	defer eng.mu.Unlock()
	var out []sourceInfo
	for _, s := range eng.sources {
		out = append(out, sourceInfo{s.Name(), sourceLabels[s.Name()], eng.cfg.Weights[s.Name()]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name != "DeviantArt" && out[j].Name == "DeviantArt" })
	b, _ := json.Marshal(out)
	return string(b)
}

// SetWeight sets how often a source is used, 0 (off) to 5.
func SetWeight(name string, w int) {
	if eng == nil {
		return
	}
	eng.mu.Lock()
	defer eng.mu.Unlock()
	if _, ok := defaultWeights[name]; !ok {
		return
	}
	eng.cfg.Weights[name] = min(max(w, 0), maxWeight)
	eng.cfg.save()
}

// Health says which sources are resting and why, "" if none.
func Health() string {
	if eng == nil {
		return ""
	}
	return eng.fetcher.Health(sourceLabels)
}

// SetDeviantArtKeys saves the user's own keys on the phone; empty ones remove them.
func SetDeviantArtKeys(id, secret string) error {
	if eng == nil {
		return errNotStarted
	}
	eng.fetcher.Reset("DeviantArt")
	if id == "" || secret == "" {
		deleteDeviantSecret()
		return nil
	}
	if err := saveDeviantID(id); err != nil {
		return err
	}
	return saveDeviantSecret(secret)
}

// HasDeviantArtKeys reports whether keys are saved (they're never read back out).
func HasDeviantArtKeys() bool { return savedDeviantID() != "" }

// pricesAt is when the site last built its figures, in ms (guarded by theInfoBox.mu).
var pricesAt int64

type savedInfo struct {
	infoData
	PricesAt int64 `json:"prices_at"`
}

// pricesTime is the time of the figures, or the day once they're not today's,
// so old prices never pass for this morning's.
func pricesTime(ms int64, now time.Time) string {
	t := time.UnixMilli(ms).In(now.Location())
	if t.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return t.Format(clockLayout())
	}
	return t.Format("2 Jan")
}

// Info is the time zone's city, weather, prices and market line, as JSON.
func Info() string {
	b := theInfoBox
	b.mu.Lock()
	defer b.mu.Unlock()
	d := b.data
	d.City = localCity()
	d.Status = usMarketStatus(time.Now())
	if pricesAt > 0 {
		d.Updated = pricesTime(pricesAt, time.Now())
	}
	j, _ := json.Marshal(savedInfo{d, pricesAt})
	return string(j)
}

// RefreshInfo fetches the weather and prices; true if anything came back.
func RefreshInfo() (ok bool) {
	if eng == nil {
		return false
	}
	eng.info.Lock()
	defer eng.info.Unlock()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("refresh failed with a crash (recovered): %v\n%s", r, debug.Stack())
		}
	}()
	var wg sync.WaitGroup
	var weather, prices bool
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() { _ = recover() }()
		weather = theInfoBox.refreshWeather()
	}()
	prices = theInfoBox.refreshPrices()
	theInfoBox.mu.Lock()
	if r := theInfoBox.rates; r != nil && r.Generated > 0 {
		pricesAt = r.Generated // every file on the site is built together
	}
	theInfoBox.mu.Unlock()
	wg.Wait()
	writeFileSafely(infoPth, []byte(Info()))
	return weather || prices
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func shortDescription(s string) string {
	s = strings.Join(strings.Fields(stripHTML(s)), " ")
	if r := []rune(s); len(r) > 600 {
		s = string(r[:600])
		if i := strings.LastIndex(s, ". "); i > 200 {
			return s[:i+1]
		}
		s += "…"
	}
	return s
}
