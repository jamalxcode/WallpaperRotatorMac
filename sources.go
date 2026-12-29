package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const userAgent = "WallpaperRotator/1.1 (desktop wallpaper app; +https://github.com/jamalxcode/WallpaperRotatorMac)"

// httpClient has no overall time limit: a full-size picture (often 20–50 MB) on a
// slow link takes minutes. Each request is bounded by its caller's context
// (a change gives up after 3 minutes), and a server that stops answering is
// caught by the connection and header timeouts.
var httpClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout:   30 * time.Second,
	ResponseHeaderTimeout: 60 * time.Second,
	IdleConnTimeout:       90 * time.Second,
	MaxIdleConns:          20,
	ForceAttemptHTTP2:     true,
}}

// Image is a candidate wallpaper. URLs are tried in order until one passes checks.
type Image struct {
	ID      string
	Title   string
	Credit  string
	PageURL string
	Source  string
	Kind    string // KindSpace, KindNature, KindPhoto or KindArt (affects safety checks)
	Desc    string // a description, when the source has one (shown in the window)
	// Width and Height of the original, 0 when the source doesn't say.
	Width, Height int
	Probe         bool   // check size with a partial download first (source gives no dimensions)
	Preview       string // small copy (~500px), checked before the full download; "" = none
	// Headers are sent with the download (some image servers ask for one).
	Headers map[string]string
	// Letterbox: any shape is fine; the picture is centred on a black, screen-shaped
	// canvas instead of filling the screen (whole-Earth views are round).
	Letterbox bool
	// Matte: a square or portrait picture (down to 3:4) is shown in the middle of
	// a softly blurred, darkened copy of itself instead of being skipped. For art
	// and APOD, whose best pictures are often not screen-shaped.
	Matte bool
	// urls returns download URLs in order of preference (may need a network call).
	urls func(ctx context.Context) ([]string, error)
}

const (
	KindSpace  = "space"
	KindNature = "nature"
	KindPhoto  = "photo"
	KindArt    = "art"
)

type Source interface {
	Name() string
	Candidates(ctx context.Context) ([]Image, error)
}

func getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return &httpStatusError{URL: u, Code: resp.StatusCode, Status: resp.Status}
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

func stripHTML(s string) string {
	s = html.UnescapeString(htmlTag.ReplaceAllString(s, "")) // "&amp;" → "&"
	return strings.Join(strings.Fields(s), " ")
}

// ---------------------------------------------------------------- NASA

type NASA struct{}

func (NASA) Name() string { return "NASA" }

var nasaTopics = []string{
	"nebula", "galaxy", "spiral galaxy", "galaxy cluster", "aurora", "hubble", "hubble nebula", "webb telescope image",
	"chandra", "spitzer", "wise infrared", "supernova", "star cluster", "black hole", "milky way", "comet",
	"earth from space", "earth as art", "landsat", "astronaut photograph earth", "earth observation", "earthrise",
	"hurricane from space", "typhoon", "city lights at night", "volcano from space", "clouds from space",
	"islands from space", "lake from space", "desert from space", "sahara from space", "river delta",
	"andes mountains", "himalayas", "glacier from space", "sea ice", "antarctica", "greenland", "wetlands",
	"lightning from space", "sunrise space station", "sunset from space", "cupola", "space station exterior",
	"saturn rings", "saturn moon", "enceladus", "titan moon", "jupiter juno", "europa", "cassini", "neptune", "uranus",
	"pluto new horizons", "ceres dawn", "vesta asteroid", "mercury messenger", "venus",
	"mars surface", "mars crater", "mars dunes", "hirise", "curiosity rover", "perseverance mars",
	"moon surface", "lunar crater", "apollo moon", "solar flare", "solar dynamics observatory", "solar eclipse",
	"rocket launch", "rocket night launch", "falcon heavy launch", "artemis launch", "atlas v launch", "delta iv launch",
	"soyuz launch", "space shuttle launch", "space shuttle landing", "launch pad sunset", "spacewalk",
	"dragon spacecraft", "cygnus spacecraft", "x-15", "supersonic aircraft", "kennedy wildlife", "blue marble",
}

// pageMemory remembers how many pages of results each search had, so later
// searches can pick any of them; the first few alone wear out within weeks.
type pageMemory struct {
	mu    sync.Mutex
	pages map[string]int
}

// pick is a random page from 1 to the last one known, or to first if this search is new.
func (m *pageMemory) pick(search string, first int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n, ok := m.pages[search]; ok {
		return 1 + rand.IntN(n)
	}
	return 1 + rand.IntN(first)
}

// note records that a search has results in all, perPage at a time. most: how
// deep to go, since the last results have little to do with the search.
func (m *pageMemory) note(search string, results, perPage, most int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pages == nil {
		m.pages = map[string]int{}
	}
	m.pages[search] = min(max((results+perPage-1)/perPage, 1), most)
}

var nasaPages, aicPages, openversePages pageMemory

// Things that make dull wallpapers (people at events, lab hardware, documents).
var nasaBoring = regexp.MustCompile(`(?i)\b(maps?|meetings?|town hall|conference|ceremony|briefing|press|interview|speaks?|speech|speaker|visits?|tour|signing|award\w*|portrait|headshot|office|mock-?up|training|class(room)?|students?|employees?|workers?|technicians?|engineers?|inspect\w*|team|group photo|logo|diagram|chart|graph|experiments?|equipment|hardware|assembly|clean ?room|installation|test(ing|s)?|lab(oratory)?|exhibit\w*|museum|reception|panel|workshop|celebrat\w*|officials?|administrator|veterans?|reunion|reunited?|dedicat\w*|transport(ed|ing|s)?|times square)\b`)

func (NASA) Candidates(ctx context.Context) ([]Image, error) {
	topic := nasaTopics[rand.IntN(len(nasaTopics))]
	page := nasaPages.pick(topic, 4)
	var out []Image
	for attempt := 0; attempt < 2; attempt++ {
		q := url.Values{"q": {topic}, "media_type": {"image"}, "page": {fmt.Sprint(page)}, "page_size": {"100"}}
		var r struct {
			Collection struct {
				Metadata struct {
					TotalHits int `json:"total_hits"`
				} `json:"metadata"`
				Items []struct {
					Data []struct {
						NasaID      string   `json:"nasa_id"`
						Title       string   `json:"title"`
						Description string   `json:"description"`
						Keywords    []string `json:"keywords"`
						Center      string   `json:"center"`
					} `json:"data"`
					Links []nasaLink `json:"links"`
				} `json:"items"`
			} `json:"collection"`
		}
		if err := getJSON(ctx, "https://images-api.nasa.gov/search?"+q.Encode(), &r); err != nil {
			return nil, err
		}
		if n := r.Collection.Metadata.TotalHits; n > 0 {
			nasaPages.note(topic, n, 100, 30)
		}
		for _, it := range r.Collection.Items {
			if len(it.Data) == 0 {
				continue
			}
			d := it.Data[0]
			kw := strings.Join(d.Keywords, " ")
			if isBlocked(d.Title, d.Description, kw) || nasaBoring.MatchString(d.Title+" "+kw) || nasaWrongShape(it.Links) {
				continue
			}
			id := d.NasaID
			title := d.Title
			// Titles that are just a photo ID ("iss068e050817", "KSC-01pp1062") get a
			// line from the description instead.
			if !strings.Contains(strings.TrimSpace(title), " ") || photoID.MatchString(title) {
				if t := titleFromDescription(stripHTML(d.Description)); t != "" {
					title = t
				}
			}
			w, h := nasaSize(it.Links)
			credit := "NASA"
			if d.Center != "" {
				credit = "NASA " + d.Center
			}
			out = append(out, Image{
				ID:      "nasa:" + id,
				Title:   title,
				Credit:  credit,
				PageURL: "https://images.nasa.gov/details/" + url.PathEscape(id),
				Source:  "NASA",
				Kind:    KindSpace,
				Desc:    d.Description,
				Width:   w,
				Height:  h,
				Probe:   true,
				Preview: nasaPreview(it.Links),
				urls:    func(ctx context.Context) ([]string, error) { return nasaAssetURLs(ctx, id) },
			})
		}
		if len(out) > 0 {
			break
		}
		page = 1 // random page was past the end; retry first page
	}
	return out, nil
}

// nasaLink is one copy of a search result. The original ("canonical") usually
// carries its size, so wrong shapes are dropped without any extra request.
type nasaLink struct {
	Href   string `json:"href"`
	Rel    string `json:"rel"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// nasaWrongShape reports whether the search says the original is too small or
// the wrong shape. Unknown sizes pass (the probe decides).
func nasaWrongShape(links []nasaLink) bool {
	w, h := nasaSize(links)
	return w > 0 && !goodShape(w, h)
}

// nasaSize is the original's size, 0 if the search doesn't say.
func nasaSize(links []nasaLink) (w, h int) {
	for _, l := range links {
		if l.Rel == "canonical" && l.Width > 0 && l.Height > 0 {
			return l.Width, l.Height
		}
	}
	return 0, 0
}

// nasaPreview picks the search result's small copy (~thumb.jpg), so the shape,
// repeats and the on-device check are tried before the asset lookup and download.
func nasaPreview(links []nasaLink) string {
	for _, l := range links {
		if l.Rel == "preview" && strings.HasPrefix(l.Href, "http") {
			return strings.Replace(l.Href, "http://", "https://", 1)
		}
	}
	return ""
}

func nasaAssetURLs(ctx context.Context, id string) ([]string, error) {
	var r struct {
		Collection struct {
			Items []struct {
				Href string `json:"href"`
			} `json:"items"`
		} `json:"collection"`
	}
	if err := getJSON(ctx, "https://images-api.nasa.gov/asset/"+url.PathEscape(id), &r); err != nil {
		return nil, err
	}
	var orig, large []string
	for _, it := range r.Collection.Items {
		h := strings.Replace(it.Href, "http://", "https://", 1)
		l := strings.ToLower(h)
		if !(strings.HasSuffix(l, ".jpg") || strings.HasSuffix(l, ".jpeg") || strings.HasSuffix(l, ".png")) {
			continue
		}
		switch {
		case strings.Contains(l, "~orig."):
			orig = append(orig, h)
		case strings.Contains(l, "~large."):
			large = append(large, h)
		}
	}
	return append(orig, large...), nil
}

// ---------------------------------------------------------------- Wikimedia Commons

type Wikimedia struct{}

func (Wikimedia) Name() string { return "Wikimedia" }

// qualitySubjects are searched for among Commons' "Quality images": photos by its
// members, checked for sharpness and light, some 14,000 of them public domain.
var qualitySubjects = []string{
	"landscape", "mountain", "lake", "river", "sea", "beach", "coast", "forest", "waterfall", "valley", "meadow", "sky",
	"sunset", "night", "winter", "snow", "autumn", "panorama", "bird", "butterfly", "flower", "castle", "bridge",
	"lighthouse", "island", "tree", "park", "rocks", "tower", "harbour",
}

// Picks a random slice of Commons "Featured pictures", or a subject from its
// "Quality images", and keeps only public-domain / CC0 photos that look like
// decent landscape wallpapers.
func (Wikimedia) Candidates(ctx context.Context) ([]Image, error) {
	if rand.IntN(2) == 0 {
		subject := qualitySubjects[rand.IntN(len(qualitySubjects))]
		imgs, err := commonsSearch(ctx, `incategory:"Quality images" haslicense:unrestricted filew:>2400 filemime:image/jpeg `+subject,
			"Wikimedia Commons", wikimediaReject)
		if len(imgs) > 0 {
			return imgs, nil
		}
		if err != nil && !errors.Is(err, errCommonsBusy) {
			return nil, err
		}
	}
	// Only ~1 in 10 featured pictures is public domain AND wallpaper-shaped,
	// so look at a few random slices before giving up.
	var all []Image
	for i := 0; i < 3 && len(all) < 3; i++ {
		imgs, err := wikimediaBatch(ctx)
		if err != nil {
			return all, err
		}
		all = append(all, imgs...)
	}
	return all, nil
}

func wikimediaBatch(ctx context.Context) ([]Image, error) {
	hex := fmt.Sprintf("%06x", rand.IntN(0xFFFFFF))
	q := url.Values{
		"generator":          {"categorymembers"},
		"gcmtitle":           {"Category:Featured_pictures_on_Wikimedia_Commons"},
		"gcmtype":            {"file"},
		"gcmlimit":           {"30"},
		"gcmsort":            {"sortkey"},
		"gcmstarthexsortkey": {hex},
	}
	return commonsQuery(ctx, q, "Wikimedia Commons", wikimediaReject)
}

// Featured pictures include plenty that are fine but make dull wallpapers: old
// maps (many from the Library of Congress), documents, coins, stamps, specimens.
var commonsDull = regexp.MustCompile(`(?i)\b(maps?|atlas|diagrams?|charts?|plans?|documents?|manuscripts?|letters?|posters?|coats? of arms|flags?|banknotes?|coins?|stamps?|specimens?|skulls?|skeletons?|fossils?|herbarium|title page|engraved portrait)\b`)

func wikimediaReject(texts ...string) bool {
	if isBlocked(texts...) || isGrimPhoto(texts...) {
		return true
	}
	for _, t := range texts {
		if commonsDull.MatchString(t) {
			return true
		}
	}
	return false
}

// commonsSearch looks for files matching search, in random order, so the same
// search brings different pictures each time.
func commonsSearch(ctx context.Context, search, source string, reject func(...string) bool) ([]Image, error) {
	if time.Now().Unix() < commonsBusyUntil.Load() {
		return nil, errCommonsBusy
	}
	imgs, err := commonsQuery(ctx, url.Values{
		"generator":    {"search"},
		"gsrsearch":    {search},
		"gsrnamespace": {"6"},
		"gsrlimit":     {"40"},
		"gsrsort":      {"random"},
	}, source, reject)
	if errors.Is(err, errCommonsBusy) {
		commonsBusyUntil.Store(time.Now().Add(3 * time.Minute).Unix()) // leave it alone for a bit
	}
	return imgs, err
}

var commonsBusyUntil atomic.Int64 // Unix time

// errCommonsBusy: Commons is turning searches away. It does so often, and for
// minutes; reading a category still works then.
var errCommonsBusy = errors.New("Wikimedia Commons: search is too busy")

// commonsQuery runs a Commons API generator query (q supplies the generator
// params) and turns the results into vetted, public-domain wallpaper candidates.
// reject is applied to the file name, title and categories.
var artCategory = regexp.MustCompile(`(?i)\b(paintings?|drawings?|sculptures?|engravings?|prints?|frescos?|artworks?|illustrations?|lithographs?|etchings?|watercolou?rs?)\b`)

func commonsQuery(ctx context.Context, q url.Values, source string, reject func(...string) bool) ([]Image, error) {
	for k, v := range map[string]string{
		"action":              "query",
		"format":              "json",
		"prop":                "imageinfo|categories",
		"cllimit":             "max",
		"clshow":              "!hidden", // hidden maintenance categories push past the 500 limit
		"iiprop":              "url|size|mime|extmetadata",
		"iiextmetadatafilter": "LicenseShortName|ObjectName|Artist|ImageDescription",
		"iiurlwidth":          "3840",
	} {
		q.Set(k, v)
	}
	var r struct {
		// Commons reports some failures, such as "cirrussearch-too-busy-error",
		// in an answer that is otherwise empty: without this they looked like a
		// search with no results.
		Error *struct {
			Code string `json:"code"`
			Info string `json:"info"`
		} `json:"error"`
		Query struct {
			Pages map[string]struct {
				Title      string `json:"title"`
				Categories *[]struct {
					Title string `json:"title"`
				} `json:"categories"`
				ImageInfo []struct {
					URL            string `json:"url"`
					ThumbURL       string `json:"thumburl"`
					DescriptionURL string `json:"descriptionurl"`
					Width          int    `json:"width"`
					Height         int    `json:"height"`
					Mime           string `json:"mime"`
					Ext            map[string]struct {
						Value string `json:"value"`
					} `json:"extmetadata"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	api := "https://commons.wikimedia.org/w/api.php?" + q.Encode()
	for try := 0; ; try++ {
		if err := getJSON(ctx, api, &r); err != nil {
			return nil, err
		}
		if r.Error == nil {
			break
		}
		if !strings.Contains(r.Error.Code, "too-busy") {
			return nil, fmt.Errorf("Wikimedia Commons: %s", r.Error.Info)
		}
		if try == 1 {
			return nil, errCommonsBusy
		}
		// A busy search usually answers a few seconds later.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
		r.Error = nil
	}
	var out []Image
	for _, p := range r.Query.Pages {
		if len(p.ImageInfo) == 0 || p.Categories == nil {
			continue // no category data => can't vet it, skip
		}
		ii := p.ImageInfo[0]
		lic := strings.ToLower(ii.Ext["LicenseShortName"].Value)
		if !(strings.Contains(lic, "public domain") || strings.HasPrefix(lic, "pd") || strings.Contains(lic, "cc0")) {
			continue
		}
		if ii.Mime != "image/jpeg" && ii.Mime != "image/png" {
			continue
		}
		if !goodShape(ii.Width, ii.Height) {
			continue
		}
		cats := make([]string, 0, len(*p.Categories))
		for _, c := range *p.Categories {
			cats = append(cats, c.Title)
		}
		title := stripHTML(ii.Ext["ObjectName"].Value)
		if title == "" || strings.Contains(title, "QS:") || len(title) > 120 {
			title = strings.TrimPrefix(p.Title, "File:")
			if i := strings.LastIndex(title, "."); i > 0 {
				title = title[:i]
			}
		}
		desc := stripHTML(ii.Ext["ImageDescription"].Value)
		title = cleanTitle(title, desc)
		catText := strings.Join(cats, " | ")
		kind := KindPhoto
		if artCategory.MatchString(catText) {
			kind = KindArt // paintings etc. also get the art-specific word list
		}
		if reject(p.Title, title, desc, catText) || (kind == KindArt && isBlockedArt(p.Title, title, catText)) {
			continue
		}
		credit := stripHTML(ii.Ext["Artist"].Value)
		if len(credit) > 60 {
			credit = trunc(credit, 61) // rune-safe
		}
		urls := []string{}
		if ii.ThumbURL != "" {
			urls = append(urls, ii.ThumbURL)
		}
		urls = append(urls, ii.URL)
		out = append(out, Image{
			Width:   ii.Width,
			Height:  ii.Height,
			Preview: commonsPreview(ii.ThumbURL),
			ID:      "commons:" + p.Title,
			Title:   title,
			Credit:  credit,
			PageURL: ii.DescriptionURL,
			Source:  source,
			Kind:    kind,
			Desc:    desc,
			urls:    func(context.Context) ([]string, error) { return urls, nil },
		})
	}
	return out, nil
}

var (
	flickrSuffix = regexp.MustCompile(`(?i)\s*(\(\d{8,}\)|-\s*flickr\s*-.*|\d{8,}\s*o)\s*$`)
	codeTitle    = regexp.MustCompile(`^[A-Za-z_-]{0,8}\d[\w-]*$`) // e.g. "Anim1019", "IMG_2041"
)

// cleanTitle strips Flickr/catalogue noise and falls back to the description's
// first sentence when the title is just a code.
func cleanTitle(title, desc string) string {
	t := strings.TrimSpace(flickrSuffix.ReplaceAllString(title, ""))
	if t == "" || codeTitle.MatchString(t) || photoID.MatchString(t) {
		if d := titleFromDescription(desc); d != "" {
			return d
		}
		if t == "" {
			return title
		}
	}
	return t
}

// photoID matches titles that are a catalogue or photo number, not a name:
// "iss068e050817", "Anim1080", "IMG_2041", "DSC01234", "KSC-2012-1774".
var photoID = regexp.MustCompile(`(?i)^\s*(iss\d+e\d+|anim\d+|img[_-]?\d+|dsc[_-]?\d+|ksc-[\w-]+|jsc[\w-]+|s\d{2,}-[\w-]+)\s*$`)

var (
	// "iss068e050817 (Feb. 9, 2023) --- " at the start of NASA descriptions
	descPrefix  = regexp.MustCompile(`^\s*\S*\d\S*\s*(\([^)]{0,40}\))?\s*-{2,3}\s*`)
	sentenceEnd = regexp.MustCompile(`[.!?](\s|$)`)
	// A press-release dateline: "CAPE CANAVERAL, Fla. --", "KENNEDY SPACE CENTER, FLA. –".
	// Its "Fla." used to end the title there, giving 97 pictures called "CAPE CANAVERAL, Fla".
	dateline = regexp.MustCompile(`^\s*[A-Z][A-Z .'&-]{2,}(,\s*[A-Za-z][A-Za-z.]{1,11})?\s*(-{2,3}|–|—)\s*`)
)

// titleFromDescription makes a short title from a description: the first
// sentence (an abbreviation like "Feb." doesn't end it, since it's in the
// skipped date), cut at a word boundary if it's long. "" if there's nothing usable.
func titleFromDescription(desc string) string {
	d := strings.TrimSpace(descPrefix.ReplaceAllString(desc, ""))
	d = strings.TrimSpace(dateline.ReplaceAllString(d, ""))
	if loc := sentenceEnd.FindStringIndex(d); loc != nil && loc[0] >= 15 {
		d = d[:loc[0]]
	}
	d = strings.Join(strings.Fields(d), " ")
	if r := []rune(d); len(r) > 110 {
		cut := string(r[:110])
		if i := strings.LastIndex(cut, " "); i > 60 {
			cut = cut[:i]
		}
		d = strings.TrimRight(cut, ",;: ") + "…"
	}
	if len([]rune(d)) < 8 {
		return ""
	}
	return d
}

var (
	untitledNote = regexp.MustCompile(`(?i)^untitled\s*\((.+)\)$`)
	bareTitle    = regexp.MustCompile(`(?i)^\W*(untitled|no title|sans titre|(an? |the )?(landscape|seascape|marine|still life|study|sketch|view|scene))\W*$`)
	noTitle      = regexp.MustCompile(`(?i)^\W*(untitled|no title|sans titre)\W*$`)
	// A camera or catalogue number at the end ("Kodiak brown bears FWS 18386",
	// "Owl cup - DSC05765"). Years have four digits, so they stay.
	numberTail = regexp.MustCompile(`(?i)[\s,–-]+((dsc|img)[_-]?\d{3,}|(fws |nps |noaa )?\d{5,}( \d{1,3})?)$`)
	// What museums put in a description when they only know the materials.
	materials = regexp.MustCompile(`(?i)^(a work made of|(oil|ink|tempera|watercolou?r|gouache|acrylic|pastel|graphite|charcoal|chalk|etching|engraving|lithograph|albumen|gelatin|pen|photograph)\b.{0,40}(,| on | and |$))`)
)

var (
	// Wikidata's own markup, which some Commons pictures carry after (or as) their
	// title: "Red Panda title QS:P1476,en:'Red Panda ' label QS:Len,'Red Panda '".
	wikidataTail = regexp.MustCompile(`(?i)(^|\s+)(title|label|description)\s+QS:.*$`)
	wikidataName = regexp.MustCompile(`QS:\w+,(?:[a-z-]+:)?["'](.+?)\s*["'](\s|$)`)

	fileStamp = regexp.MustCompile(`^\d{12,14}[!_ -]*`) // "20080406165033!V-22 Osprey refueling"
	// Tags on wallpapers: "[4K UHD]", "[AI][4K]", "(4k)", "- 4K Wallpaper".
	sizeTag  = regexp.MustCompile(`(?i)\s*[\[(](?:(?:AI|SFM|U?HD|[248]K|available)[\s/,]*)+[\])]\s*`)
	sizeTail = regexp.MustCompile(`(?i)\s*[-–]?\s*\b(wallpaper\s+[248]K|[248]K(\s+U?HD)?(\s+wallpaper)?)$`)
	// What else can trail a title; each is taken off in turn until none is left.
	codeTails = []*regexp.Regexp{
		sizeTail,
		regexp.MustCompile(`\s*\(\d{1,3}\)$`),                                           // the third of several: "(3)"
		regexp.MustCompile(`\s*\(\S*\d{5,}\S*\)$`),                                      // "(art002e009288)", "(190521-F-XN348-9173)"
		regexp.MustCompile(`[\s,.-]*\b(LCCN|LOC)\s*\d{6,}\S*$`),                         // Library of Congress
		regexp.MustCompile(`\s*-\s*NARA\s*-\s*\d+.*$`),                                  // US National Archives
		regexp.MustCompile(`[\s,]*\bRP-[A-Z]-\S*\d+$`),                                  // Rijksmuseum
		regexp.MustCompile(`(?i)\s*\(titel op object\)$`),                               // "title on the object"
		regexp.MustCompile(`[\s,–-]+(DSC[NF]?|IMGP?|PXL|YELL)[_-]?\d{3,}(\s\d{1,2})?$`), // cameras, Yellowstone's archive
		regexp.MustCompile(`\s+(\d{1,2}\s+)?DxO\b.*$`),                                  // a photo program and what it did
		regexp.MustCompile(`(?i)\s*-\s*restored\b.*$|\s+(edit\s?\d*|cropped|retouched)$`),
	}
	letters = regexp.MustCompile(`\pL`)
	comfyUI = regexp.MustCompile(`(?i)^comfyui[\s_].*\b(temp|output)\b`) // an AI program's file name
)

// stripCodes takes catalogue numbers, file names' leftovers and markup off a
// title. What's left always has a few letters; otherwise the title stays.
func stripCodes(title string) string {
	t := strings.TrimSpace(title)
	take := func(s string) bool {
		s = strings.Trim(s, " ,;–-…")
		if s == t || len(letters.FindAllString(s, 3)) < 3 {
			return false
		}
		t = s
		return true
	}
	if m := wikidataTail.FindStringIndex(t); m != nil {
		if !take(t[:m[0]]) {
			if n := wikidataName.FindStringSubmatch(t); n != nil {
				take(n[1])
			}
		}
	}
	if fileStamp.MatchString(t) {
		take(fileStamp.ReplaceAllString(t, ""))
	}
	if sizeTag.MatchString(t) {
		take(sizeTag.ReplaceAllString(t, " "))
	}
	if strings.Contains(t, "_") && !strings.Contains(t, " ") {
		take(strings.ReplaceAll(t, "_", " "))
	}
	for again := true; again; {
		again = false
		for _, re := range codeTails {
			if re.MatchString(t) && take(re.ReplaceAllString(t, "")) {
				again = true
			}
		}
		if i := strings.LastIndexByte(t, ' '); i > 0 && hexCode(t[i+1:]) && take(t[:i]) { // "263462bc"
			again = true
		}
		if s := numberTail.ReplaceAllString(t, ""); s != t && len([]rune(s)) >= 8 && take(s) {
			again = true
		}
	}
	return strings.Join(strings.Fields(t), " ")
}

// hexCode reports whether w is an 8-digit hexadecimal number, not a word.
func hexCode(w string) bool {
	return len(w) == 8 && strings.Trim(w, "0123456789abcdef") == "" && strings.ContainsAny(w, "0123456789")
}

// betterTitle replaces a title that says nothing ("Untitled", "Landscape", a
// photo number) with something from the description or the artist's name.
func betterTitle(title, credit, desc string) string {
	t := strings.TrimSpace(title)
	if m := untitledNote.FindStringSubmatch(t); m != nil { // "Untitled (landscape with trees)"
		if r := []rune(strings.TrimSpace(m[1])); len(r) > 0 {
			return strings.ToUpper(string(r[:1])) + string(r[1:])
		}
	}
	t = stripCodes(t)
	code := codeTitle.MatchString(t) || photoID.MatchString(t) || comfyUI.MatchString(t)
	if t != "" && !code && !bareTitle.MatchString(t) {
		return t
	}
	by := strings.TrimSpace(strings.TrimPrefix(credit, "by "))
	if t != "" && !code && !noTitle.MatchString(t) && by != "" {
		return t + " by " + by // "Landscape by Asher Brown Durand"
	}
	if d := strings.TrimSpace(stripHTML(desc)); !materials.MatchString(d) {
		if d = titleFromDescription(d); d != "" {
			return d
		}
	}
	if by != "" {
		return "Untitled, by " + by
	}
	if t == "" {
		return title
	}
	return t
}

// commonsPreview turns the 3840px thumbnail URL into a 500px one (a standard
// Commons size, so it's usually already made). "" if it isn't that kind of URL.
func commonsPreview(thumb string) string {
	if i := strings.Index(thumb, "?"); i >= 0 {
		thumb = thumb[:i]
	}
	if !strings.Contains(thumb, "/3840px-") {
		return ""
	}
	return strings.Replace(thumb, "/3840px-", "/500px-", 1)
}

// httpStatusError is a failed HTTP request. Its message leaves out the query
// string, which can hold an API key.
type httpStatusError struct {
	URL    string
	Code   int
	Status string
}

func (e *httpStatusError) Error() string {
	u := e.URL
	if i := strings.IndexByte(u, '?'); i >= 0 {
		u = u[:i]
	}
	return "GET " + u + ": " + e.Status
}

// isRateLimited reports whether err is an HTTP 429 (too many requests).
func isRateLimited(err error) bool {
	var se *httpStatusError
	return errors.As(err, &se) && se.Code == 429
}
