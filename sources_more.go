package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Sources added from the older PowerShell rotator, kept to public-domain and
// CC0 pictures like the rest: The Met, the Art Institute of Chicago, NASA's
// Astronomy Picture of the Day (public-domain days only), live views of Earth
// (NOAA GOES-19, NASA EPIC) and Openverse (CC0 / public domain mark only).

// ---------------------------------------------------------------- The Met

// MetMuseum uses the Met's Open Access API (no key): public-domain paintings.
type MetMuseum struct{}

func (MetMuseum) Name() string { return "Met" }

func (MetMuseum) Candidates(ctx context.Context) ([]Image, error) {
	subject := artSubjects[rand.IntN(len(artSubjects))]
	q := url.Values{"q": {subject}, "hasImages": {"true"}, "medium": {"Paintings"}, "limit": {"100"}}
	var s struct {
		ObjectIDs []int `json:"objectIDs"`
	}
	if err := getJSON(ctx, "https://collectionapi.metmuseum.org/public/collection/v1.1/search?"+q.Encode(), &s); err != nil {
		return nil, err
	}
	rand.Shuffle(len(s.ObjectIDs), func(i, j int) { s.ObjectIDs[i], s.ObjectIDs[j] = s.ObjectIDs[j], s.ObjectIDs[i] })
	var out []Image
	// Each object is its own request, so look at a handful of new ones per refill
	// (picking before skipping the ones shown left only repeats after a while).
	looked := 0
	for _, id := range s.ObjectIDs {
		if shownBefore(fmt.Sprintf("met:%d", id)) {
			continue
		}
		if looked++; looked > 10 {
			break
		}
		var o struct {
			ObjectID          int    `json:"objectID"`
			IsPublicDomain    bool   `json:"isPublicDomain"`
			PrimaryImage      string `json:"primaryImage"`
			PrimaryImageSmall string `json:"primaryImageSmall"`
			Title             string `json:"title"`
			ArtistDisplayName string `json:"artistDisplayName"`
			ObjectDate        string `json:"objectDate"`
			ObjectURL         string `json:"objectURL"`
			Medium            string `json:"medium"`
			Culture           string `json:"culture"`
			Classification    string `json:"classification"`
			Tags              []struct {
				Term string `json:"term"`
			} `json:"tags"`
		}
		if err := getJSON(ctx, fmt.Sprintf("https://collectionapi.metmuseum.org/public/collection/v1/objects/%d", id), &o); err != nil {
			continue
		}
		if !o.IsPublicDomain || o.PrimaryImage == "" {
			continue
		}
		var tags []string
		for _, t := range o.Tags {
			tags = append(tags, t.Term)
		}
		if !artOK(o.Title, strings.Join(tags, " | ")) {
			continue
		}
		u := o.PrimaryImage
		out = append(out, Image{
			ID:      fmt.Sprintf("met:%d", o.ObjectID),
			Title:   o.Title,
			Credit:  o.ArtistDisplayName,
			PageURL: o.ObjectURL,
			Source:  "The Metropolitan Museum of Art",
			Kind:    KindArt,
			Desc:    strings.Trim(strings.Join([]string{o.Medium, o.ObjectDate, o.Culture}, ", "), ", "),
			Probe:   true, // the API gives no sizes
			Matte:   true, // many paintings are portrait or square
			Preview: o.PrimaryImageSmall,
			urls:    func(context.Context) ([]string, error) { return []string{u}, nil },
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- Art Institute of Chicago

// ArtInstitute uses the Art Institute of Chicago API (no key): public-domain paintings.
type ArtInstitute struct{}

func (ArtInstitute) Name() string { return "ArtInstitute" }

// The image server turns away requests without this header.
var aicHeaders = map[string]string{"AIC-User-Agent": userAgent}

func (ArtInstitute) Candidates(ctx context.Context) ([]Image, error) {
	subject := artSubjects[rand.IntN(len(artSubjects))]
	q := url.Values{
		"q": {subject},
		"query[bool][must][0][term][is_public_domain]": {"true"},
		"query[bool][must][1][term][artwork_type_id]":  {"1"}, // paintings
		"fields": {"id,title,image_id,artist_title,thumbnail,is_public_domain"},
		"limit":  {"100"},
		"page":   {fmt.Sprint(aicPages.pick(subject, 2))},
	}
	var r struct {
		Pagination struct {
			Total int `json:"total"`
		} `json:"pagination"`
		Data []struct {
			ID           int    `json:"id"`
			Title        string `json:"title"`
			ImageID      string `json:"image_id"`
			ArtistTitle  string `json:"artist_title"`
			PublicDomain bool   `json:"is_public_domain"`
			Thumbnail    *struct {
				Width   int    `json:"width"`
				Height  int    `json:"height"`
				AltText string `json:"alt_text"`
			} `json:"thumbnail"`
		} `json:"data"`
	}
	if err := aicJSON(ctx, "https://api.artic.edu/api/v1/artworks/search?"+q.Encode(), &r); err != nil {
		return nil, err
	}
	aicPages.note(subject, r.Pagination.Total, 100, 10) // the API goes no further than 1,000 results
	var out []Image
	for _, a := range r.Data {
		if !a.PublicDomain || a.ImageID == "" || a.Thumbnail == nil ||
			!(goodShape(a.Thumbnail.Width, a.Thumbnail.Height) || matteShape(a.Thumbnail.Width, a.Thumbnail.Height)) {
			continue
		}
		if !artOK(a.Title, a.Thumbnail.AltText) {
			continue
		}
		w := min(a.Thumbnail.Width, 3000) // the server won't enlarge
		base := "https://www.artic.edu/iiif/2/" + a.ImageID
		full := fmt.Sprintf("%s/full/%d,/0/default.jpg", base, w)
		out = append(out, Image{
			ID:      fmt.Sprintf("aic:%d", a.ID),
			Title:   a.Title,
			Credit:  a.ArtistTitle,
			PageURL: fmt.Sprintf("https://www.artic.edu/artworks/%d", a.ID),
			Source:  "Art Institute of Chicago",
			Kind:    KindArt,
			Desc:    a.Thumbnail.AltText,
			Width:   a.Thumbnail.Width,
			Height:  a.Thumbnail.Height,
			Matte:   true, // portrait and square works go on a matte
			Preview: base + "/full/500,/0/default.jpg",
			Headers: aicHeaders,
			urls:    func(context.Context) ([]string, error) { return []string{full}, nil },
		})
	}
	return out, nil
}

func aicJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("AIC-User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return &httpStatusError{URL: u, Code: resp.StatusCode, Status: resp.Status}
	}
	return decodeJSON(resp.Body, v)
}

// ---------------------------------------------------------------- NASA APOD

// APOD picks random days of NASA's Astronomy Picture of the Day since 2010.
// Many APOD pictures belong to their photographers, so only days whose credit
// doesn't say "Copyright" are used. The pages are read directly (the APOD API
// returns NASA's logo for most days).
type APOD struct{}

func (APOD) Name() string { return "APOD" }

var (
	// The original upload on NASA's asset server (links to apod.nasa.gov/apod/image/
	// now redirect to the front page). Resized copies hang off it under /jcr:content/.
	apodImage = regexp.MustCompile(`(?i)https://assets\.science\.nasa\.gov/content/dam/science/cds/apod/[^"'?\s]+?\.(?:jpe?g|png)`)
	apodTitle = regexp.MustCompile(`<title>APOD: [^<]*? - (.+?) - NASA Science</title>`)
	// The credit row, header included: its header can itself say "Credit & Copyright".
	apodCredit = regexp.MustCompile(`(?s)>(?:Image )?Credit[^<]*</th>(.*?)(?:Authors|</tr>)`)
	// Any of these in the credit row means the picture isn't public domain.
	apodNotPD = regexp.MustCompile(`(?i)copyright|licen[cs]e|©|&copy;`)
	// the day's explanation paragraph
	apodExplanation = regexp.MustCompile(`(?s)Explanation:\s*</strong>(.*?)</p>`)
	// NASA's resized copy of the picture (used as the preview).
	apodRendition = regexp.MustCompile(`https://assets\.science\.nasa\.gov/content/dam/science/cds/apod/[^"'?\s]+?/jcr:content/renditions/cq5dam\.web\.1280\.1280\.jpeg`)
)

// Only about a quarter of APOD days are usable (most are copyrighted, some are
// videos), so up to 16 days are read, 4 at a time, until 2 are found.
func (APOD) Candidates(ctx context.Context) ([]Image, error) {
	first := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
	days := int(time.Since(first).Hours()/24) - 1
	if days < 1 {
		return nil, errors.New("the computer's clock is set before 2010")
	}
	var out []Image
	var lastErr error
	for round := 0; round < 4 && len(out) < 2; round++ {
		type result struct {
			img Image
			ok  bool
			err error
		}
		results := make([]result, 4)
		var wg sync.WaitGroup
		for i := range results {
			d := first.AddDate(0, 0, rand.IntN(days))
			wg.Add(1)
			go func() {
				defer wg.Done()
				img, ok, err := apodDay(ctx, d)
				results[i] = result{img, ok, err}
			}()
		}
		wg.Wait()
		for _, r := range results {
			if r.err != nil {
				lastErr = r.err
			} else if r.ok {
				out = append(out, r.img)
			}
		}
	}
	if len(out) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

// apodDay reads one day's page; ok is false for a day that can't be used
// (a video, copyrighted, not yet on the new site).
func apodDay(ctx context.Context, d time.Time) (Image, bool, error) {
	page := "https://apod.nasa.gov/apod/ap" + d.Format("060102") + ".html"
	body, final, err := getText(ctx, page, 2<<20)
	if err != nil {
		return Image{}, false, err
	}
	// Days not yet moved to the new site redirect to the front page, which
	// shows today's picture, not this day's: skip them.
	if u, err := url.Parse(final); err != nil || strings.TrimSuffix(u.Path, "/") == "/apod" {
		return Image{}, false, nil
	}
	// Clone what's kept: a substring would keep the whole ~270 KB page in memory.
	img := strings.Clone(apodImage.FindString(body))
	if img == "" {
		return Image{}, false, nil // a video day
	}
	preview := ""
	if i := strings.Index(img, "/jcr:"); i > 0 {
		img = img[:i]
	}
	if m := apodRendition.FindString(body); m != "" {
		preview = strings.Clone(m) // a 1280 px copy: shape and repeats are checked before the full download
	}
	// Fail closed: without a readable credit and title, don't assume public domain.
	cm := apodCredit.FindStringSubmatch(body)
	tm := apodTitle.FindStringSubmatch(body)
	if cm == nil || tm == nil || apodNotPD.MatchString(cm[0]) {
		return Image{}, false, nil // belongs to the photographer (or can't tell)
	}
	credit := stripHTML(cm[1])
	title := stripHTML(tm[1])
	explanation := ""
	if m := apodExplanation.FindStringSubmatch(body); m != nil {
		explanation = stripHTML(m[1]) // a new string, so the page isn't kept
	}
	if isBlocked(title) {
		return Image{}, false, nil
	}
	credit = strings.TrimSpace(regexp.MustCompile(`(?i)^(image )?credits?\s*:?\s*`).ReplaceAllString(credit, ""))
	credit = strings.ReplaceAll(credit, " )", ")")
	credit = strings.ReplaceAll(credit, "( ", "(")
	credit = strings.ReplaceAll(credit, " ,", ",")
	if credit == "" {
		credit = "NASA"
	}
	u := img
	return Image{
		ID:      "apod:" + d.Format("060102"),
		Title:   title,
		Credit:  trunc(credit, 60),
		PageURL: page,
		Source:  "NASA Astronomy Picture of the Day",
		Kind:    KindSpace,
		Desc:    explanation,
		Probe:   true,
		Matte:   true, // most APOD pictures are square or portrait
		Preview: preview,
		urls:    func(context.Context) ([]string, error) { return []string{u}, nil },
	}, true, nil
}

// ---------------------------------------------------------------- Live Earth

// LiveEarth shows the planet as it is now: the Americas from NOAA's GOES-19
// (every 10 minutes, city lights at night) or the whole sunlit Earth from
// NASA's EPIC camera, 1.5 million km away. Both are public domain. They're
// round, so they're shown whole on black.
type LiveEarth struct{}

func (LiveEarth) Name() string { return "LiveEarth" }

// The views barely change from hour to hour (26 near-identical EPIC frames and
// 109 GOES views in two days), so each is offered at most this often.
const (
	goesEvery = 3 * time.Hour
	epicEvery = 6 * time.Hour
)

var liveEarthLast struct {
	sync.Mutex
	goes, epic time.Time
}

func (LiveEarth) Candidates(ctx context.Context) ([]Image, error) {
	liveEarthLast.Lock()
	defer liveEarthLast.Unlock()
	now := time.Now().UTC()
	goesDue, epicDue := now.Sub(liveEarthLast.goes) >= goesEvery, now.Sub(liveEarthLast.epic) >= epicEvery
	if !goesDue && !epicDue {
		next := liveEarthLast.goes.Add(goesEvery)
		if e := liveEarthLast.epic.Add(epicEvery); e.Before(next) {
			next = e
		}
		return nil, restUntil(next)
	}
	var out []Image
	if goesDue {
		liveEarthLast.goes = now
		out = append(out, Image{
			ID:        "goes19:" + now.Truncate(30*time.Minute).Format("2006-01-02T15:04"),
			Title:     "Live: the Americas from orbit",
			Desc:      "North and South America as NOAA's GOES-19 satellite sees them now, updated every 10 minutes. City lights show where it's night.",
			Credit:    "NOAA GOES-19 · " + time.Now().Format("15:04"),
			PageURL:   "https://www.star.nesdis.noaa.gov/GOES/fulldisk.php?sat=G19",
			Source:    "NOAA",
			Kind:      KindSpace,
			Letterbox: true,
			urls: func(context.Context) ([]string, error) {
				return []string{"https://cdn.star.nesdis.noaa.gov/GOES19/ABI/FD/GEOCOLOR/1808x1808.jpg"}, nil
			},
		})
	}
	if !epicDue {
		return out, nil
	}
	var epic []struct {
		Image string `json:"image"`
		Date  string `json:"date"`
	}
	if err := getJSON(ctx, "https://epic.gsfc.nasa.gov/api/natural", &epic); err == nil && len(epic) > 0 {
		e := epic[rand.IntN(len(epic))]
		if t, err := time.Parse("2006-01-02 15:04:05", e.Date); err == nil {
			liveEarthLast.epic = now
			u := fmt.Sprintf("https://epic.gsfc.nasa.gov/archive/natural/%s/png/%s.png", t.Format("2006/01/02"), e.Image)
			out = append(out, Image{
				ID:        "epic:" + e.Image,
				Title:     "Earth from 1.5 million km",
				Desc:      "The whole sunlit side of Earth, photographed by NASA's EPIC camera on the DSCOVR spacecraft, a million miles away between Earth and the Sun.",
				Credit:    "NASA EPIC · " + t.Format("2 Jan 15:04") + " UTC",
				PageURL:   "https://epic.gsfc.nasa.gov/",
				Source:    "NASA",
				Kind:      KindSpace,
				Letterbox: true,
				urls:      func(context.Context) ([]string, error) { return []string{u}, nil },
			})
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- Openverse

// Openverse searches openly licensed photos of fun subjects, keeping only CC0
// and public-domain-mark pictures, with mature content filtered out.
type Openverse struct{}

func (Openverse) Name() string { return "Openverse" }

var funTopics = []string{
	"hot air balloons", "northern lights", "red panda", "fox", "owl", "hummingbird", "puffin", "penguins",
	"sea turtle", "jellyfish", "coral reef", "dolphins", "elephant", "giraffe", "tiger", "snow leopard",
	"waterfall", "tropical beach", "lavender field", "cherry blossom", "autumn forest", "ice cave",
	"volcano", "canyon", "rainbow", "milky way", "fireworks", "lantern festival", "lighthouse", "castle",
	"mountain lake", "snowy mountains", "desert dunes", "rainforest", "sunflower field", "tulips", "poppy field",
	"starry sky", "sunrise sea", "tropical island", "fjord", "glacier", "iceberg", "geyser", "bamboo forest",
	"japanese garden", "city skyline night", "old town", "sailing ship", "steam train", "flamingo", "peacock",
	"kingfisher", "parrot", "toucan", "zebra", "lion", "cheetah", "polar bear", "whale", "koala", "butterfly",
}

func (Openverse) Candidates(ctx context.Context) ([]Image, error) {
	topic := funTopics[rand.IntN(len(funTopics))]
	q := url.Values{
		"q": {topic}, "license": {"cc0,pdm"}, "mature": {"false"},
		"size": {"large"}, "aspect_ratio": {openverseAspect}, "page_size": {"20"},
		"page": {fmt.Sprint(openversePages.pick(topic, 3))},
		// rawpixel's files are 1024 px WebP behind .jpg names: whole pages of them
		// used to end in "image/webp pictures aren't supported".
		"excluded_source": {"rawpixel"},
	}
	var r struct {
		ResultCount int `json:"result_count"`
		Results     []struct {
			ID                string `json:"id"`
			Title             string `json:"title"`
			URL               string `json:"url"`
			Thumbnail         string `json:"thumbnail"`
			Creator           string `json:"creator"`
			ForeignLandingURL string `json:"foreign_landing_url"`
			License           string `json:"license"`
			Width             int    `json:"width"`
			Height            int    `json:"height"`
			Tags              []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"results"`
	}
	if err := getJSON(ctx, "https://api.openverse.org/v1/images/?"+q.Encode(), &r); err != nil {
		return nil, err
	}
	openversePages.note(topic, r.ResultCount, 20, 12) // without a key it gives at most 240 results
	var out []Image
	for _, it := range r.Results {
		lic := strings.ToLower(it.License)
		if lic != "cc0" && lic != "pdm" {
			continue
		}
		if !goodShape(it.Width, it.Height) || it.URL == "" {
			continue
		}
		// Only pictures the app can read; and check the real size first, since the
		// listed size is sometimes the original's while the file is a smaller copy.
		if ext := strings.ToLower(path.Ext(strings.SplitN(it.URL, "?", 2)[0])); ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			continue
		}
		var tags []string
		for _, t := range it.Tags {
			tags = append(tags, t.Name)
		}
		title := strings.TrimPrefix(stripHTML(it.Title), "File:") // some titles carry HTML
		title = regexp.MustCompile(`(?i)\.(jpe?g|png|tiff?)$`).ReplaceAllString(title, "")
		title = cleanTitle(title, "")
		if isBlocked(title, strings.Join(tags, " ")) || isGrimPhoto(title, strings.Join(tags, " ")) {
			continue
		}
		u := it.URL
		out = append(out, Image{
			ID:      "openverse:" + it.ID,
			Title:   title,
			Credit:  trunc(it.Creator, 40),
			PageURL: it.ForeignLandingURL,
			Source:  "Openverse",
			Kind:    KindPhoto,
			Probe:   true,
			Width:   it.Width,
			Height:  it.Height,
			Preview: it.Thumbnail,
			urls:    func(context.Context) ([]string, error) { return []string{u}, nil },
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- helpers

// getText fetches a page; it also returns the URL it ended up at after redirects.
func getText(ctx context.Context, u string, limit int64) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", "", &httpStatusError{URL: u, Code: resp.StatusCode, Status: resp.Status}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	return string(b), resp.Request.URL.String(), err
}

func decodeJSON(r io.Reader, v any) error { return json.NewDecoder(r).Decode(v) }
