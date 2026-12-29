package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	appName  = "Wallpaper Rotator"
	bundleID = "com.jamalxcode.wallpaperrotator"
	// Before the rename the app was "Wallpaper Changer"; its data is migrated once.
	legacyDirName  = "WallpaperChanger"
	legacyBundleID = "com.yoda.wallpaperchanger"
)

var (
	home       = must(os.UserHomeDir())
	supportDir = appSupportDir() // per OS: paths_darwin.go, paths_windows.go
	cacheDir   = filepath.Join(supportDir, "images")
	configPath = filepath.Join(supportDir, "config.json")
	seenPath   = filepath.Join(supportDir, "seen-v2.json") // v2: with times (forgetAfter)
	bannedPath = filepath.Join(supportDir, "banned.json")
	historyPth = filepath.Join(supportDir, "history.json")
	looksPath  = filepath.Join(supportDir, "fingerprints-v3.json") // v3: with times (forgetAfter)
	// Fingerprints of banned pictures, kept for good.
	bannedLooksPath = filepath.Join(supportDir, "banned-looks.json")
	logPath         = appLogPath()
	savedDir        = filepath.Join(picturesDir(), "Wallpapers")
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Source weights: 0 = off, 1 = rarely … 5 = often.
const maxWeight = 5

var defaultWeights = map[string]int{
	"NASA": 3, "Wildlife": 3, "Wikimedia": 2, "Cleveland": 2, "Smithsonian": 2, "DeviantArt": 0,
	"Met": 2, "ArtInstitute": 2, "APOD": 2, "LiveEarth": 1, "Openverse": 2,
}

type Config struct {
	IntervalMin int            `json:"interval_minutes"`
	Paused      bool           `json:"paused"`
	Weights     map[string]int `json:"weights"`
	// KeepRunning disables the automatic pause on Low Power Mode / phone hotspots.
	KeepRunning bool `json:"keep_running_on_low_power,omitempty"`
	// MainDisplayOnly changes only the display with the menu bar and leaves
	// any other displays (e.g. a small status screen) alone.
	MainDisplayOnly bool `json:"main_display_only,omitempty"`
	// KeepAwake (Keep Screen On) stops the display and the Mac from sleeping.
	KeepAwake bool `json:"keep_awake,omitempty"`
	// Optional free key from https://api.data.gov/signup (DEMO_KEY is used otherwise).
	SmithsonianKey string `json:"smithsonian_api_key,omitempty"`
	// DeviantArt OAuth app (client credentials). The secret is in deviantart-secret.
	DeviantArtClientID string `json:"deviantart_client_id,omitempty"`
	DeviantArtAllowAI  bool   `json:"deviantart_allow_ai,omitempty"`
	// Where the app shows up. At least one of the two stays visible.
	HideMenuBarIcon bool `json:"hide_menu_bar_icon,omitempty"`
	HideDockIcon    bool `json:"hide_dock_icon,omitempty"`
	// InfoBox shows the clock, weather and markets panel in the middle of the desktop.
	InfoBox bool `json:"info_box,omitempty"`
	// HidePrayers leaves the prayer times out of the info box.
	HidePrayers bool `json:"hide_prayer_times,omitempty"`
	// ImageFolder, if set, holds the pictures instead of the app's own folder:
	// downloads in <folder>/images and saved favourites in <folder>/Saved.
	ImageFolder string `json:"image_folder,omitempty"`
	// InfoBoxShift moves the info box left (<0) or right (>0) of centre, as a share
	// of the display's width (Windows; -0.5 to 0.5).
	InfoBoxShift float64 `json:"info_box_shift,omitempty"`
	// InfoBoxShiftY moves it up (<0) or down (>0), as a share of the display's height.
	InfoBoxShiftY float64 `json:"info_box_shift_y,omitempty"`
	// InfoBoxSize and InfoBoxOpacity: 1 (or 0, not set) = as designed.
	InfoBoxSize    float64 `json:"info_box_size,omitempty"`
	InfoBoxOpacity float64 `json:"info_box_opacity,omitempty"`
	// InfoBoxDrives are the letters of the drives in the box's PC line ("CE"),
	// "" = the first three, "-" = none (Windows).
	InfoBoxDrives string `json:"info_box_drives,omitempty"`
	// TrayIconShown: the tray icon was moved into the taskbar corner once (Windows).
	TrayIconShown bool `json:"tray_icon_shown,omitempty"`
	// When updates were last looked for automatically (about once a week).
	LastUpdateCheck time.Time `json:"last_update_check,omitempty"`
	// Where the window was last (Windows), so it opens there again.
	WindowX      int32 `json:"window_x,omitempty"`
	WindowY      int32 `json:"window_y,omitempty"`
	WindowPlaced bool  `json:"window_placed,omitempty"`
	// Settings window opens automatically on the very first launch.
	WelcomeShown bool `json:"welcome_shown"`

	// Legacy fields, read for migration and then dropped.
	LegacySources map[string]bool `json:"sources,omitempty"`
	LegacySecret  string          `json:"deviantart_client_secret,omitempty"`
}

func loadConfig() Config { return loadConfigFrom(configPath) }

// The picture folders in use: cacheDir and savedDir unless image_folder says
// otherwise. Read with imagesDir / savedPicturesDir (they can change while running).
var pictureFolders struct {
	sync.RWMutex
	images, saved string
	want          string // the folder chosen in the settings ("" = the defaults)
	away          bool   // it can't be used right now, so the defaults stand in
}

// imagesDir is where downloads are kept now.
func imagesDir() string {
	pictureFolders.RLock()
	defer pictureFolders.RUnlock()
	if pictureFolders.images != "" {
		return pictureFolders.images
	}
	return cacheDir
}

// savedPicturesDir is where Save to Pictures copies to now.
func savedPicturesDir() string {
	pictureFolders.RLock()
	defer pictureFolders.RUnlock()
	if pictureFolders.saved != "" {
		return pictureFolders.saved
	}
	return savedDir
}

// useImageFolder points downloads and saved pictures at dir ("" = the defaults).
// If dir can't be used (a drive that isn't there), the defaults stand in until
// checkImageFolder finds it again.
func useImageFolder(dir string) error {
	images, saved := "", ""
	var err error
	if dir != "" {
		images, saved = filepath.Join(dir, "images"), filepath.Join(dir, "Saved")
		if err = canSaveIn(images); err != nil {
			images, saved = "", ""
		}
	}
	pictureFolders.Lock()
	pictureFolders.images, pictureFolders.saved = images, saved
	pictureFolders.want, pictureFolders.away = dir, err != nil
	pictureFolders.Unlock()
	return err
}

// chosenImageFolder is the folder picked in the settings, and whether it can't
// be used at the moment (its drive was unplugged, say).
func chosenImageFolder() (dir string, away bool) {
	pictureFolders.RLock()
	defer pictureFolders.RUnlock()
	return pictureFolders.want, pictureFolders.away
}

// checkImageFolder makes sure pictures can be saved before any are downloaded.
// When the chosen folder has gone it switches to the app's own, and back again
// once the folder returns; changed says it switched. The error means pictures
// can't be saved in either.
func checkImageFolder() (changed bool, err error) {
	dir, wasAway := chosenImageFolder()
	if dir != "" {
		err := useImageFolder(dir)
		changed = (err != nil) != wasAway
		if err == nil {
			if changed {
				log.Printf("picture folder %s is back; using it again", dir)
			}
			return changed, nil
		}
		if changed {
			log.Printf("picture folder unavailable, using the default for now: %v", err)
		}
	}
	return changed, canSaveIn(imagesDir())
}

// canSaveIn makes dir if needed and tries writing a file there: a card that was
// pulled out, a full disk and a read-only folder all look fine until then.
func canSaveIn(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "preview-check-*.part") // pruneCache clears any left behind
	if err != nil {
		return err
	}
	_, err = f.Write(make([]byte, 4096))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if rerr := os.Remove(f.Name()); err == nil {
		err = rerr
	}
	return err
}

// loadConfigFrom reads the settings. If config.json is missing or unreadable
// it falls back to config.json.bak (the previous save), so a bad file never
// resets the settings or the DeviantArt client ID.
func loadConfigFrom(path string) Config {
	var c Config
	for _, p := range []string{path, path + ".bak"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		c = Config{IntervalMin: 4}
		if err := json.Unmarshal(b, &c); err == nil {
			if p != path {
				log.Print("config.json was missing or unreadable; restored settings from ", p)
			}
			c.normalize()
			return c
		}
		log.Printf("can't read %s: %v", p, err)
	}
	c = Config{IntervalMin: 4}
	c.normalize()
	return c
}

// normalize fills defaults and converts the old on/off "sources" map to weights.
func (c *Config) normalize() {
	if c.IntervalMin <= 0 {
		c.IntervalMin = 4
	}
	if c.Weights == nil {
		c.Weights = map[string]int{}
	}
	for name, def := range defaultWeights {
		if _, ok := c.Weights[name]; ok {
			continue
		}
		if on, ok := c.LegacySources[name]; ok {
			switch {
			case !on:
				c.Weights[name] = 0
			case def == 0:
				c.Weights[name] = 3 // was switched on by the user
			default:
				c.Weights[name] = def
			}
		} else {
			c.Weights[name] = def
		}
	}
	for name, w := range c.Weights {
		c.Weights[name] = min(max(w, 0), maxWeight)
	}
	c.LegacySources = nil
	if c.HideMenuBarIcon && c.HideDockIcon {
		c.HideMenuBarIcon = false // never leave the app with no way to reach it
	}
}

func (c Config) save() { c.saveTo(configPath) }

// saveTo writes the settings to a temporary file and renames it into place,
// so quitting or updating mid-save can't leave a half-written config.json.
// The previous version is kept as config.json.bak.
func (c Config) saveTo(path string) {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		log.Print("saving settings: ", err)
		return
	}
	_ = os.Chmod(tmp, 0o600)
	if old, err := os.ReadFile(path); err == nil && json.Valid(old) && !bytes.Equal(old, b) {
		_ = os.WriteFile(path+".bak", old, 0o600)
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Print("saving settings: ", err)
	}
}

// forgetAfter is how long the app remembers which pictures it showed or turned
// down, and keeps them in Previous and the recent pictures. "Never show this
// again" isn't history: that's kept for good.
const forgetAfter = 24 * time.Hour

// IDSet is a persisted set of image IDs; limit > 0 keeps only the newest, and
// keep > 0 forgets each one that long after it was added.
type IDSet struct {
	mu    sync.Mutex
	path  string
	limit int
	keep  time.Duration
	ids   []string // oldest first
	set   map[string]seenNote
	saver saveLater
}

// seenNote is when an ID was added, and whether the picture was turned down
// (unsuitable) rather than shown.
type seenNote struct {
	at   int64 // Unix time
	down bool
}

// savedID is how a set that forgets is saved; one that doesn't is a plain list of IDs.
type savedID struct {
	ID   string `json:"id"`
	At   int64  `json:"at"`
	Down bool   `json:"down,omitempty"`
}

func loadIDSet(path string, limit int) *IDSet {
	s := &IDSet{path: path, limit: limit, set: map[string]seenNote{}}
	readJSONFile(path, &s.ids)
	for _, id := range s.ids {
		s.set[id] = seenNote{}
	}
	return s
}

// loadSeenSet reads the pictures shown or turned down in the last keep.
func loadSeenSet(path string, limit int, keep time.Duration) *IDSet {
	// Saved every few minutes, not at each change; losing a few minutes of it in
	// a crash is harmless.
	s := &IDSet{path: path, limit: limit, keep: keep, set: map[string]seenNote{}, saver: saveLater{delay: 5 * time.Minute}}
	var saved []savedID
	readJSONFile(path, &saved)
	for _, v := range saved {
		if _, twice := s.set[v.ID]; !twice {
			s.ids = append(s.ids, v.ID)
			s.set[v.ID] = seenNote{v.At, v.Down}
		}
	}
	s.forgetLocked()
	return s
}

func (s *IDSet) expired(n seenNote) bool {
	return s.keep > 0 && time.Since(time.Unix(n.at, 0)) >= s.keep
}

// forgetLocked drops what is too old to remember.
func (s *IDSet) forgetLocked() {
	if s.keep == 0 {
		return
	}
	kept := s.ids[:0]
	for _, id := range s.ids {
		if s.expired(s.set[id]) {
			delete(s.set, id)
		} else {
			kept = append(kept, id)
		}
	}
	clear(s.ids[len(kept):])
	s.ids = kept
}

func (s *IDSet) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.set[id]
	return ok && !s.expired(n)
}

// ShownAt is when a picture still remembered was shown; false if it wasn't, or
// was turned down.
func (s *IDSet) ShownAt(id string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.set[id]
	return time.Unix(n.at, 0), ok && !n.down && !s.expired(n)
}

// Add remembers a picture as shown (or banned).
func (s *IDSet) Add(id string) { s.add(id, seenNote{at: time.Now().Unix()}) }

// TurnDown remembers a picture as unsuitable.
func (s *IDSet) TurnDown(id string) { s.add(id, seenNote{at: time.Now().Unix(), down: true}) }

func (s *IDSet) add(id string, n seenNote) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.set[id]; ok {
		if s.keep == 0 {
			return
		}
		if i := slices.Index(s.ids, id); i >= 0 { // shown again: it's the newest now
			s.ids = slices.Delete(s.ids, i, i+1)
		}
	}
	s.ids = append(s.ids, id)
	s.set[id] = n
	s.forgetLocked()
	if s.limit > 0 && len(s.ids) > s.limit {
		for _, old := range s.ids[:len(s.ids)-s.limit] {
			delete(s.set, old)
		}
		s.ids = append([]string(nil), s.ids[len(s.ids)-s.limit:]...)
	}
	if s.path != "" {
		s.saver.soon(func() {
			s.mu.Lock()
			var b []byte
			if s.keep > 0 {
				list := make([]savedID, len(s.ids))
				for i, id := range s.ids {
					list[i] = savedID{id, s.set[id].at, s.set[id].down}
				}
				b, _ = json.Marshal(list)
			} else {
				b, _ = json.Marshal(s.ids)
			}
			s.mu.Unlock()
			writeFileSafely(s.path, b)
		})
	}
}

// writeFileSafely replaces path with b so that a crash or power cut never leaves
// a half-written file: write a temporary file, flush it to disk, keep the old
// version as .bak, then rename. Errors are logged (a full disk shouldn't be silent).
func writeFileSafely(path string, b []byte) {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err == nil {
		_, err = f.Write(b)
		if err == nil {
			err = f.Sync()
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err == nil {
		if _, serr := os.Stat(path); serr == nil {
			_ = os.Remove(path + ".bak")
			_ = os.Rename(path, path+".bak")
		}
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		log.Printf("saving %s: %v", filepath.Base(path), err)
	}
}

// readJSONFile loads path into v, falling back to path.bak if the file is
// missing or damaged (a crash in the middle of writeFileSafely's renames).
func readJSONFile(path string, v any) {
	for _, p := range []string{path, path + ".bak"} {
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, v) == nil {
			if p != path {
				log.Printf("%s was missing or damaged; used the backup", filepath.Base(path))
			}
			return
		}
	}
}

// saveLater batches file writes: many changes within a few seconds (a fetch
// can skip several candidates) become one write. flushSaves writes anything
// still waiting, at quit.
type saveLater struct {
	mu      sync.Mutex
	delay   time.Duration // 0 = saveDelay
	timer   *time.Timer
	save    func()
	listed  bool       // in savers already (each saver is listed once)
	writing sync.Mutex // held while saving, so flushSaves at quit waits for a write in progress
}

const saveDelay = 3 * time.Second

var (
	saversMu sync.Mutex
	savers   []*saveLater
)

func (l *saveLater) soon(save func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timer != nil {
		return
	}
	l.save = save
	d := l.delay
	if d == 0 {
		d = saveDelay
	}
	l.timer = time.AfterFunc(d, l.flush)
	if !l.listed {
		l.listed = true
		saversMu.Lock()
		savers = append(savers, l)
		saversMu.Unlock()
	}
}

func (l *saveLater) flush() {
	l.writing.Lock()
	defer l.writing.Unlock()
	l.mu.Lock()
	save := l.save
	if l.timer != nil {
		l.timer.Stop()
	}
	l.timer, l.save = nil, nil
	l.mu.Unlock()
	if save != nil {
		save()
	}
}

func flushSaves() {
	saversMu.Lock()
	list := append([]*saveLater(nil), savers...)
	saversMu.Unlock()
	for _, l := range list {
		l.flush()
	}
}

// Shown is one wallpaper we displayed (persisted for "Previous").
type Shown struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Credit  string `json:"credit"`
	PageURL string `json:"page_url"`
	Source  string `json:"source"`
	Path    string `json:"path"`
	// Description is a few sentences about the picture, when the source has them.
	Description string `json:"description,omitempty"`
	// At is when it was shown (Unix time); 0 before v1.24.0.
	At int64 `json:"at,omitempty"`
}

// shownAt is when the picture was put up. Before v1.24.0 only the file's name
// said (it starts with the download's time).
func (s Shown) shownAt() time.Time {
	if s.At > 0 {
		return time.Unix(s.At, 0)
	}
	return downloadedAt(filepath.Base(s.Path))
}

// downloadedAt reads the time a download's name starts with; now if there's none.
func downloadedAt(name string) time.Time {
	digits, _, _ := strings.Cut(name, "-")
	if ns, err := strconv.ParseInt(digits, 10, 64); err == nil && len(digits) >= 15 {
		return time.Unix(0, ns)
	}
	return time.Now()
}

const historyLen = 30 // also how many images stay in the cache

// seenLimit and looksLimit cap what is remembered within forgetAfter; a day at
// one change a minute is 1,440 pictures, and some that are turned down.
const seenLimit, looksLimit = 20000, 5000

// forgetOldLists deletes the lists of pictures shown that earlier versions kept
// in dir: up to 20,000 of them, with no dates, so none can be told to be recent.
func forgetOldLists(dir string) {
	for _, name := range []string{"seen.json", "fingerprints.json", "fingerprints-v2.json"} {
		for _, p := range []string{name, name + ".bak"} {
			if err := os.Remove(filepath.Join(dir, p)); err == nil {
				log.Printf("deleted the old list of pictures shown (%s)", p)
			}
		}
	}
}

type History struct {
	mu    sync.Mutex
	path  string
	items []Shown // oldest first
}

func loadHistory(path string) *History {
	h := &History{path: path}
	readJSONFile(path, &h.items)
	// drop entries whose file was pruned
	kept := h.items[:0]
	for _, it := range h.items {
		if _, err := os.Stat(it.Path); err == nil {
			kept = append(kept, it)
		}
	}
	h.items = kept
	return h
}

func (h *History) Push(s Shown) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s.At == 0 {
		s.At = time.Now().Unix()
	}
	// Forgotten only when there's a new picture, so a computer that was off for
	// days without internet still has some to show.
	h.items = slices.DeleteFunc(h.items, func(o Shown) bool { return time.Since(o.shownAt()) >= forgetAfter })
	h.items = append(h.items, s)
	if len(h.items) > historyLen {
		h.items = append([]Shown(nil), h.items[len(h.items)-historyLen:]...)
	}
	h.saveLocked()
}

// Previous returns the entry before the current one, without changing anything.
func (h *History) Previous() (Shown, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.items) < 2 {
		return Shown{}, false
	}
	return h.items[len(h.items)-2], true
}

// Back removes the current (last) entry and returns the one before it.
func (h *History) Back() (Shown, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.items) < 2 {
		return Shown{}, false
	}
	h.items = h.items[:len(h.items)-1]
	h.saveLocked()
	return h.items[len(h.items)-1], true
}

// Remove drops every entry with this ID (used by "Never show again").
func (h *History) Remove(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	kept := h.items[:0]
	for _, it := range h.items {
		if it.ID != id {
			kept = append(kept, it)
		}
	}
	h.items = kept
	h.saveLocked()
}

// MoveToEnd makes the picture with this id the newest entry.
func (h *History) MoveToEnd(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, s := range h.items {
		if s.ID == id {
			s.At = time.Now().Unix()
			h.items = append(append(h.items[:i:i], h.items[i+1:]...), s)
			h.saveLocked()
			return
		}
	}
}

func (h *History) Len() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.items) }

func (h *History) All() []Shown {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Shown(nil), h.items...)
}

func (h *History) saveLocked() {
	if h.path == "" {
		return
	}
	b, _ := json.Marshal(h.items)
	writeFileSafely(h.path, b)
}

// pruneCache keeps the newest `keep` images of the last day (names start with a timestamp).
func pruneCache(keep int, history []Shown) {
	inHistory := map[string]bool{}
	for _, s := range history {
		inHistory[s.Path] = true
	}
	dir := imagesDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	// Only the app's own downloads ("<nanoseconds>-<id>.jpg"): a picture folder the
	// user chose may hold their own files too.
	var ours []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && ownDownload.MatchString(e.Name()) {
			ours = append(ours, e)
		}
	}
	sort.Slice(ours, func(i, j int) bool { return ours[i].Name() > ours[j].Name() })
	for i, e := range ours {
		p := filepath.Join(dir, e.Name())
		if (i >= keep || time.Since(downloadedAt(e.Name())) >= forgetAfter) && !inHistory[p] { // pictures Previous can still go back to stay
			_ = os.Remove(p)
		}
	}
	// previews left behind by a crash mid-check
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "preview-") && strings.HasSuffix(e.Name(), ".part") {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

var ownDownload = regexp.MustCompile(`^\d{15,}-.*\.(jpe?g|png|part|box|fit)$`)

// The log file in use, so it can be rotated while the app runs (it used to be
// rotated only at start, and a long-running app grew it without limit).
var logFile struct {
	sync.Mutex
	f *os.File
}

// logWriter writes to the current log file.
type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) {
	logFile.Lock()
	defer logFile.Unlock()
	if logFile.f == nil {
		return len(p), nil
	}
	return logFile.f.Write(p)
}

// openLog starts (or restarts) writing to logPath.
func openLog() {
	logFile.Lock()
	defer logFile.Unlock()
	if logFile.f != nil {
		logFile.f.Close()
		logFile.f = nil
	}
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		logFile.f = f
	}
}

// rotateLogIfBig keeps the log under ~2 MB while running (one previous file kept).
func rotateLogIfBig() {
	logFile.Lock()
	f := logFile.f
	logFile.Unlock()
	if f == nil {
		return
	}
	if fi, err := f.Stat(); err == nil && fi.Size() > 2<<20 {
		logFile.Lock()
		logFile.f.Close()
		logFile.f = nil
		_ = os.Remove(logPath + ".1")
		_ = os.Rename(logPath, logPath+".1")
		logFile.Unlock()
		openLog()
	}
}

// rotateLog keeps the log under ~2 MB, with one previous file.
func rotateLog(path string, max int64) {
	if fi, err := os.Stat(path); err == nil && fi.Size() > max {
		_ = os.Rename(path, path+".1")
	}
}
