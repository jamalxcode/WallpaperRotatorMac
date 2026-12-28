package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var intervals = []int{1, 4, 10, 30, 60}

var sourceLabels = map[string]string{
	"NASA":         "NASA (space & Earth)",
	"Wildlife":     "Wildlife & Nature (US parks, NOAA)",
	"Wikimedia":    "Wikimedia Commons (featured)",
	"Cleveland":    "Cleveland Museum of Art",
	"Smithsonian":  "Smithsonian American Art",
	"DeviantArt":   "DeviantArt (needs your keys)",
	"Met":          "The Met (paintings)",
	"ArtInstitute": "Art Institute of Chicago",
	"APOD":         "NASA Astronomy Picture of the Day",
	"LiveEarth":    "Live Earth (satellite views)",
	"Openverse":    "Openverse (CC0 photos)",
}

const daKeychainAccount = "deviantart-client-secret"

// App owns the settings and state; the menu and Settings window both call its
// exported methods.
type App struct {
	mu      sync.Mutex
	cfg     Config
	sources []Source
	fetcher *Fetcher
	history *History
	current Shown
	// recentShown is what the menu's picture grid shows, newest first.
	recentShown []Shown
	sys         SystemState
	missed      bool   // a change was skipped while auto-paused
	offline     bool   // showing saved pictures because there's no internet
	failures    int    // changes that failed in a row
	failReason  string // why the last one did, for people

	daSecret       string
	daSecretLoaded bool

	busy  atomic.Bool
	reset chan struct{}
	menu  *Menu
}

// matteSources are the ID prefixes of sources whose square and portrait
// pictures are shown on a blurred matte since v1.15.0.
var matteSources = []string{"apod:", "met:", "aic:"}

// unblockMatted runs once: before the matte, square and portrait pictures from
// these sources were turned away and remembered as seen, so (by December 2026)
// 1,463 of APOD's ~1,550 usable days were blocked for good. They're let back in,
// except those still in the recent history; the fingerprint check stops exact repeats.
func (a *App) unblockMatted() {
	if a.cfg.MatteUnblocked {
		return
	}
	recent := map[string]bool{}
	for _, s := range a.history.All() {
		recent[s.ID] = true
	}
	n := a.fetcher.seen.RemoveIf(func(id string) bool {
		if recent[id] {
			return false
		}
		for _, p := range matteSources {
			if strings.HasPrefix(id, p) {
				return true
			}
		}
		return false
	})
	log.Printf("let %d square or portrait pictures from APOD, the Met and the Art Institute back in", n)
	a.cfg.MatteUnblocked = true // called from NewApp, before the window exists: no syncUI
	a.cfg.save()
}

func NewApp() *App {
	a := &App{
		cfg:     loadConfig(),
		history: loadHistory(historyPth),
		reset:   make(chan struct{}, 1),
		sys:     SystemState{Online: true},
	}
	setMainDisplayOnly(a.cfg.MainDisplayOnly)
	a.fetcher = NewFetcher(loadIDSet(seenPath, seenLimit), loadIDSet(bannedPath, 0), loadHashSet(looksPath, 2000))
	a.seedFingerprints()
	a.unblockMatted()
	a.fetcher.check = func(path string, img Image) error {
		r, ok := visionCheck(path)
		if !ok {
			return nil // Vision unavailable: rely on the other filters
		}
		return visionVerdict(img.Kind, r)
	}
	a.sources = []Source{
		NASA{}, APOD{}, LiveEarth{}, Wildlife{}, Wikimedia{}, Openverse{},
		ClevelandArt{}, Smithsonian{Key: a.cfg.SmithsonianKey}, MetMuseum{}, ArtInstitute{},
		DeviantArt{creds: a.deviantCreds},
	}
	if items := a.history.All(); len(items) > 0 {
		a.current = items[len(items)-1]
	}
	// Move a DeviantArt secret from the old config field into its own file.
	if s := a.cfg.LegacySecret; s != "" {
		if err := saveDeviantSecret(s); err == nil {
			a.cfg.LegacySecret = ""
			a.daSecret, a.daSecretLoaded = s, true
		} else {
			log.Print("saving DeviantArt secret: ", err)
		}
	}
	// Keep the client ID backed up next to the secret, and bring it back if
	// the settings ever lost it.
	if id := a.cfg.DeviantArtClientID; id != "" {
		if readSecretFile(daIDPath) != id {
			_ = saveDeviantID(id)
		}
	} else if id := savedDeviantID(); id != "" {
		a.cfg.DeviantArtClientID = id
		log.Print("restored the DeviantArt client ID from ", daIDPath)
	}
	a.cfg.save()
	return a
}

// seedFingerprints fingerprints pictures shown before this feature existed.
// Fingerprints made by v1.6 and earlier aren't comparable, so start again.
func (a *App) seedFingerprints() {
	if _, err := os.Stat(looksPath); err == nil {
		return
	}
	os.Remove(oldLooks)
	for _, s := range a.history.All() {
		if h, err := fileHash(s.Path); err == nil {
			a.fetcher.looks.Add(h)
		}
	}
}

func (a *App) deviantCreds() (id, secret string, skipAI bool) {
	a.mu.Lock()
	need := !a.daSecretLoaded && a.cfg.DeviantArtClientID != ""
	a.mu.Unlock()
	if need {
		// Outside the lock: on a Mac this can wait on a Keychain password prompt.
		s := loadDeviantSecret()
		a.mu.Lock()
		if !a.daSecretLoaded {
			a.daSecret, a.daSecretLoaded = s, true
		}
		a.mu.Unlock()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.DeviantArtClientID, a.daSecret, !a.cfg.DeviantArtAllowAI
}

// System state arrives from the OS in quick bursts (wake, unlock, display on).
// It's handed to the app by one goroutine at a time, newest state only, so an
// older snapshot can never overwrite a newer one.
var stateDelivery struct {
	sync.Mutex
	latest           SystemState
	pending, running bool
}

func deliverSystemState(f func(SystemState), st SystemState) {
	stateDelivery.Lock()
	defer stateDelivery.Unlock()
	stateDelivery.latest, stateDelivery.pending = st, true
	if stateDelivery.running {
		return
	}
	stateDelivery.running = true
	go func() {
		for {
			stateDelivery.Lock()
			if !stateDelivery.pending {
				stateDelivery.running = false
				stateDelivery.Unlock()
				return
			}
			s := stateDelivery.latest
			stateDelivery.pending = false
			stateDelivery.Unlock()
			f(s)
		}
	}()
}

func (a *App) weights() map[string]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := make(map[string]int, len(a.cfg.Weights))
	for k, v := range a.cfg.Weights {
		w[k] = v
	}
	return w
}

// autoPauseReason says why changes are on hold right now ("" = not paused).
func (a *App) autoPauseReason() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.cfg.Paused:
		return "Paused"
	case a.sys.Locked:
		return "Paused while the screen is locked"
	case a.sys.ScreensAsleep:
		return "Paused while the display is asleep"
	case a.sys.LowPower && !a.cfg.KeepRunning:
		return lowPowerPauseText
	case a.sys.Expensive && !a.cfg.KeepRunning:
		return expensivePauseText
	}
	return ""
}

// ---- main loop

func (a *App) Run() {
	startSystemMonitor(a.onSystemState)
	go a.autoUpdateCheck()
	// At sign-in, let the system finish starting before downloading (Next skips the wait).
	if d := startupDelay(); d > 0 {
		t := time.NewTimer(d)
		select {
		case <-t.C:
		case <-a.reset:
			t.Stop()
		}
	}
	if a.autoPauseReason() == "" {
		a.change()
	} else {
		a.mu.Lock()
		a.missed = !a.cfg.Paused
		a.mu.Unlock()
		a.refreshStatus(false)
	}
	for {
		a.mu.Lock()
		d := retryDelay(time.Duration(a.cfg.IntervalMin)*time.Minute, a.failures)
		a.mu.Unlock()
		t := time.NewTimer(d)
		select {
		case <-t.C:
			if reason := a.autoPauseReason(); reason != "" {
				a.mu.Lock()
				a.missed = reason != "Paused"
				a.mu.Unlock()
				a.syncUI()
				continue
			}
			a.change()
		case <-a.reset:
			t.Stop()
		}
	}
}

func (a *App) kick() {
	select {
	case a.reset <- struct{}{}:
	default:
	}
}

func (a *App) onSystemState(st SystemState) {
	a.mu.Lock()
	prev := a.sys
	a.sys = st
	catchUp := a.missed
	a.mu.Unlock()
	if prev != st {
		log.Printf("system: locked=%v asleep=%v lowPower=%v expensive=%v online=%v",
			st.Locked, st.ScreensAsleep, st.LowPower, st.Expensive, st.Online)
	}
	a.syncUI()
	// Coming back (unlock, wake, power restored, back online): catch up once.
	if catchUp && a.autoPauseReason() == "" {
		a.mu.Lock()
		a.missed = false
		a.mu.Unlock()
		go a.change()
		a.kick()
	} else if prev.Online != st.Online && st.Online {
		a.mu.Lock()
		wasOffline := a.offline || a.failures > 0
		a.mu.Unlock()
		if wasOffline && a.autoPauseReason() == "" {
			go a.change()
			a.kick()
		}
	}
}

// change shows a new wallpaper: fetched, or a saved one when offline.
func (a *App) change() {
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	defer a.busy.Store(false)
	// A change briefly needs memory for downloads and image checks; hand it back
	// to the OS afterwards instead of keeping it reserved until the next one.
	defer debug.FreeOSMemory()
	// A bug in a picture source (an API that changed shape, say) must not take
	// the whole app down: log it and try again at the next change.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("change failed with a crash (recovered): %v\n%s", r, debug.Stack())
			a.refreshStatus(false)
		}
	}()
	rotateLogIfBig()
	defer func() { showSourceHealth(a.fetcher.Health(sourceLabels)) }() // after success or failure
	a.refreshStatusText("Finding a new picture…", "", true)

	a.mu.Lock()
	online := a.sys.Online
	a.mu.Unlock()

	var shown Shown
	var err error
	// Is there somewhere to save a picture? Asked before downloading anything.
	folderChanged, folderErr := checkImageFolder()
	if folderChanged {
		a.syncUI()
	}
	if online && folderErr != nil {
		err = fmt.Errorf("nowhere to save pictures: %w", folderErr)
	} else if online {
		img, path, ferr := a.fetch()
		if isDiskError(ferr) { // the drive went away in the middle: use the other folder
			if changed, e := checkImageFolder(); changed && e == nil {
				a.syncUI()
				img, path, ferr = a.fetch()
			}
		}
		err = ferr
		if err == nil {
			if strings.HasSuffix(path, ".jpg") {
				fitToScreens(path) // only our own downloads, never saved pictures
			}
			shown = Shown{ID: img.ID, Title: img.Title, Credit: img.Credit, PageURL: img.PageURL, Source: img.Source, Path: path,
				Description: shortDescription(img.Desc)}
		}
	} else {
		err = errors.New("offline")
	}

	offline := false
	if err != nil && (!online || isNetworkError(err) || errors.Is(err, errSourcesResting) || errors.Is(err, errNothingNew)) {
		// No internet: rotate through pictures already on disk.
		var ok bool
		shown, ok = offlinePick(a.history.All(), savedPicturesDir(), a.cur().Path, rand.New(rand.NewPCG(rand.Uint64(), 1)))
		if ok {
			err, offline = nil, true
		}
	}
	if err == nil {
		err = setWallpaper(shown.Path)
	}
	a.noteOutcome(err)
	if err != nil {
		log.Print("change failed: ", err)
		a.refreshStatus(false)
		a.syncUI()
		if a.cur().ID == "" {
			msg, sub := "Couldn't fetch a picture", "Will try again at the next change."
			if errors.Is(err, errNoSources) {
				msg, sub = "No sources selected", "Turn up at least one picture source."
			}
			a.refreshStatusText(msg, sub, false)
		}
		return
	}
	log.Printf("wallpaper: %s (%s) %s", shown.Title, shown.Source, shown.PageURL)
	a.mu.Lock()
	a.current, a.offline = shown, offline
	a.mu.Unlock()
	if !offline {
		a.history.Push(shown)
		pruneCache(historyLen+5, a.history.All())
	}
	a.refreshStatus(false)
	a.syncUI()
}

func (a *App) fetch() (Image, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return a.fetcher.Fetch(ctx, a.sources, a.weights())
}

// failuresToTell is how many changes in a row may fail before the app says so.
const failuresToTell = 3

// noteOutcome counts failed changes in a row, and tells the user once when the
// wallpaper has stopped changing (it used to show only in the log).
func (a *App) noteOutcome(err error) {
	if errors.Is(err, errNoSources) {
		return // the user's own choice; the window says so
	}
	a.mu.Lock()
	if err == nil {
		n := a.failures
		a.failures, a.failReason = 0, ""
		a.mu.Unlock()
		if n >= failuresToTell {
			log.Printf("changing pictures again after %d failures", n)
		}
		return
	}
	a.failures++
	n, reason := a.failures, failureReason(err)
	a.failReason = reason
	a.mu.Unlock()
	if n == failuresToTell {
		notify("The wallpaper has stopped changing", reason+" Trying again, less often.")
	}
}

// failureReason explains a failed change in plain words (the log has the details).
func failureReason(err error) string {
	switch {
	case isDiskError(err):
		return "Pictures can't be saved in " + filepath.Dir(imagesDir()) + ". Check the drive and its free space."
	case isNetworkError(err):
		return "The picture sites can't be reached."
	}
	return "None of the sources gave a usable picture. The log has the details."
}

// retryDelay is the wait before the next change: the usual interval, then twice
// as long after each further failure, up to half an hour.
func retryDelay(interval time.Duration, failures int) time.Duration {
	const longest = 30 * time.Minute
	d := interval
	for i := 1; i < failures && d < longest; i++ {
		d = min(2*d, longest)
	}
	return max(d, interval)
}

// ---- actions (menu and Settings window)

func (a *App) Next() {
	go a.change()
	a.kick()
}

func (a *App) Previous() {
	// Take the same "changing" flag as change(), so a timed change can't run at
	// the same moment and leave the desktop and the app disagreeing.
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	defer a.busy.Store(false)
	prev, ok := a.history.Previous()
	if !ok {
		return
	}
	if err := setWallpaper(prev.Path); err != nil {
		log.Print("previous: ", err)
		return
	}
	a.history.Back() // drop the newest only once the older one is on screen
	a.mu.Lock()
	a.current = prev
	a.mu.Unlock()
	a.refreshStatus(false)
	a.kick() // give it a full interval
}

// Ban hides the current picture forever and moves on.
func (a *App) Ban() {
	cur := a.cur()
	if cur.ID == "" || strings.HasPrefix(cur.ID, "saved:") {
		return
	}
	a.fetcher.banned.Add(cur.ID)
	if h, err := fileHash(cur.Path); err == nil {
		a.fetcher.looks.Add(h) // also skips re-uploads of the same picture
	}
	a.history.Remove(cur.ID)
	if rel, err := filepath.Rel(imagesDir(), cur.Path); err == nil && !strings.HasPrefix(rel, "..") {
		_ = os.Remove(cur.Path)
	}
	log.Printf("banned: %s (%s)", cur.Title, cur.ID)
	a.Next()
}

func (a *App) OpenPage() {
	if u := a.cur().PageURL; u != "" {
		openURL(u)
	}
}

func (a *App) SaveCurrent() {
	cur := a.cur()
	if cur.Path == "" {
		return
	}
	_ = os.MkdirAll(savedPicturesDir(), 0o755)
	name := strings.Trim(unsafeChars.ReplaceAllString(trunc(cur.Title, 80), "_"), "_")
	if name == "" {
		name = "wallpaper"
	}
	dst, saved := saveTarget(savedPicturesDir(), name, filepath.Ext(cur.Path), cur.Path)
	if !saved {
		if err := copyFile(cur.Path, dst); err != nil {
			log.Print("save: ", err)
			return
		}
	}
	revealFile(dst)
}

// saveTarget picks where to save src in dir without overwriting a different
// picture with the same title ("name.jpg", then "name_2.jpg", ...). saved is
// true when that exact picture is already there.
func saveTarget(dir, name, ext, src string) (path string, saved bool) {
	for i := 1; ; i++ {
		path = filepath.Join(dir, name+ext)
		if i > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s_%d%s", name, i, ext))
		}
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return path, false
		}
		if sameContents(src, path) {
			return path, true
		}
	}
}

func sameContents(a, b string) bool {
	x, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	y, err := os.ReadFile(b)
	return err == nil && bytes.Equal(x, y)
}

func (a *App) SetInterval(m int) {
	a.update(func(c *Config) { c.IntervalMin = m })
	a.kick()
}

func (a *App) SetWeight(name string, w int) {
	a.update(func(c *Config) { c.Weights[name] = min(max(w, 0), maxWeight) })
}

func (a *App) SetPaused(p bool) {
	a.update(func(c *Config) { c.Paused = p })
	if !p {
		a.mu.Lock()
		catchUp := a.missed
		a.missed = false
		a.mu.Unlock()
		if catchUp {
			go a.change()
		}
	}
	a.kick()
}

// SetPresence shows or hides the menu-bar icon and the Dock icon. At least
// one of them stays on so the app can always be reached.
func (a *App) SetPresence(menuBar, dock bool) {
	if !menuBar && !dock {
		menuBar = true
	}
	a.update(func(c *Config) { c.HideMenuBarIcon, c.HideDockIcon = !menuBar, !dock })
	settingsSetPresence(menuBar, dock)
}

// keepAwakeMu applies one change of Keep Screen On at a time, so quick clicks end in the right state.
var keepAwakeMu sync.Mutex

func (a *App) SetKeepAwake(on bool) {
	keepAwakeMu.Lock()
	defer keepAwakeMu.Unlock()
	a.applyKeepAwake(on)
}

// ToggleKeepAwake is a click on the info box's coffee cup.
func (a *App) ToggleKeepAwake() {
	keepAwakeMu.Lock()
	defer keepAwakeMu.Unlock()
	a.mu.Lock()
	on := !a.cfg.KeepAwake
	a.mu.Unlock()
	a.applyKeepAwake(on)
}

func (a *App) applyKeepAwake(on bool) {
	a.update(func(c *Config) { c.KeepAwake = on })
	setKeepAwake(on)
	theInfoBox.setAwake(on)
}

func (a *App) SetKeepRunning(on bool) { a.update(func(c *Config) { c.KeepRunning = on }) }

// SetInfoBoxLook places the info box: how far its middle is from the display's
// (as a share of the display's size), and how large it is (1 = as designed).
func (a *App) SetInfoBoxLook(x, y, size float64) {
	a.updateInfoBox(func(c *Config) { c.InfoBoxShift, c.InfoBoxShiftY, c.InfoBoxSize = x, y, size })
}

// SetInfoBoxOpacity makes the info box fainter (1 = as designed).
func (a *App) SetInfoBoxOpacity(v float64) {
	a.updateInfoBox(func(c *Config) { c.InfoBoxOpacity = v })
}

// SetInfoBoxDrives chooses the drives in the info box (see Config.InfoBoxDrives).
func (a *App) SetInfoBoxDrives(letters string) {
	a.updateInfoBox(func(c *Config) { c.InfoBoxDrives = letters })
}

func (a *App) updateInfoBox(f func(*Config)) {
	a.update(f)
	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()
	infoBoxLookChanged(c)
}

// SetImageFolder keeps new and saved pictures in dir ("" = the app's own folder).
func (a *App) SetImageFolder(dir string) {
	before, _ := chosenImageFolder()
	if err := useImageFolder(dir); err != nil {
		_ = useImageFolder(before) // carry on with the one in the settings
		alert("Can't use that folder", err.Error(), "OK")
		return
	}
	a.update(func(c *Config) { c.ImageFolder = dir })
	log.Printf("pictures now go to %s (saved: %s)", imagesDir(), savedPicturesDir())
}

// SetInfoBox shows or hides the clock, weather and markets panel on the desktop.
func (a *App) SetInfoBox(on bool) {
	a.update(func(c *Config) { c.InfoBox = on })
	theInfoBox.set(on)
}

// SetPrayers shows or hides the prayer times in the info box.
func (a *App) SetPrayers(on bool) {
	a.update(func(c *Config) { c.HidePrayers = !on })
	theInfoBox.setPrayers(on)
	settingsSetPrayers(on)
}

func (a *App) SetSkipAI(skip bool) {
	a.update(func(c *Config) { c.DeviantArtAllowAI = !skip })
	a.fetcher.Reset("DeviantArt")
}

func (a *App) SetLogin(on bool) {
	if err := setLoginItem(on); err != nil {
		log.Print("login item: ", err)
	}
	if on && loginStatus() == LoginNeedsApproval {
		openLoginItemsSettings()
	}
	a.syncUI()
}

// Quit stops the app; reason goes to the log.
func (a *App) Quit(reason string) {
	setQuitReason(reason)
	quitApp()
}

// SetDeviantKeys checks DeviantArt credentials, saves them on this computer, and
// turns the source on. An empty secret keeps the saved one. It never removes
// saved keys; that is RemoveDeviantKeys, which asks first.
func (a *App) SetDeviantKeys(id, secret string) {
	_, saved, _ := a.deviantCreds()
	if secret == "" {
		secret = saved
	}
	if id == "" {
		a.refreshDeviant("❌ Enter the client ID too. (To remove your keys, use Remove Keys….)")
		return
	}
	if secret == "" {
		a.refreshDeviant("❌ Enter the client secret too.")
		return
	}
	a.fetcher.Reset("DeviantArt")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := daAuth.accessToken(ctx, id, secret); err != nil {
		log.Print(err)
		a.refreshDeviant("❌ " + err.Error())
		return
	}
	if err := saveDeviantSecret(secret); err != nil {
		a.refreshDeviant("❌ Couldn't save the keys: " + err.Error())
		return
	}
	if err := saveDeviantID(id); err != nil {
		log.Print("backing up the DeviantArt client ID: ", err)
	}
	a.mu.Lock()
	a.daSecret, a.daSecretLoaded = secret, true
	a.mu.Unlock()
	a.update(func(c *Config) {
		c.DeviantArtClientID = id
		if c.Weights["DeviantArt"] == 0 {
			c.Weights["DeviantArt"] = 3
		}
	})
	log.Printf("DeviantArt keys saved (client ID %s, secret in %s)", id, daSecretPath)
	a.refreshDeviant("✅ Connected. Your keys are saved on this " + thisDevice + ".")
}

// RemoveDeviantKeys deletes the saved DeviantArt keys after asking, and turns
// the source off.
func (a *App) RemoveDeviantKeys() {
	if alert("Remove your DeviantArt keys?",
		"DeviantArt pictures stop until you enter the client ID and secret again.",
		"Remove Keys", "Cancel") != 1 {
		return
	}
	deleteDeviantSecret()
	a.mu.Lock()
	a.daSecret, a.daSecretLoaded = "", true
	a.mu.Unlock()
	a.update(func(c *Config) { c.DeviantArtClientID = ""; c.Weights["DeviantArt"] = 0 })
	a.fetcher.Reset("DeviantArt")
	log.Print("DeviantArt keys removed by the user")
	a.refreshDeviant("Keys removed. DeviantArt is off.")
}

// logDeviantKeys notes at startup whether the DeviantArt keys were found, so
// missing keys can be traced in the log.
func (a *App) logDeviantKeys() {
	a.mu.Lock()
	id := a.cfg.DeviantArtClientID
	a.mu.Unlock()
	_, err := os.Stat(daSecretPath)
	switch {
	case id != "" && err == nil:
		log.Printf("DeviantArt keys found (client ID %s)", id)
	case id != "":
		log.Printf("DeviantArt client ID %s is saved but %s is missing", id, daSecretPath)
	case err == nil:
		log.Printf("DeviantArt secret file exists but no client ID is saved")
	default:
		log.Print("no DeviantArt keys saved")
	}
}

// ---- UI sync

func (a *App) update(f func(*Config)) {
	a.mu.Lock()
	f(&a.cfg)
	a.cfg.save()
	a.mu.Unlock()
	a.syncUI()
}

func (a *App) cur() Shown { a.mu.Lock(); defer a.mu.Unlock(); return a.current }

func (a *App) note() string {
	var notes []string
	if r := a.autoPauseReason(); r != "" && r != "Paused" {
		notes = append(notes, r+".")
	}
	if dir, away := chosenImageFolder(); away {
		notes = append(notes, "Your picture folder "+dir+" isn't available. Using the app's own until it's back.")
	}
	a.mu.Lock()
	if a.failures >= failuresToTell {
		notes = append(notes, fmt.Sprintf("The last %d changes failed. %s", a.failures, a.failReason))
	}
	if a.offline || !a.sys.Online {
		notes = append(notes, "No internet: showing pictures already on this "+thisDevice+".")
	}
	a.mu.Unlock()
	if loginStatus() == LoginNeedsApproval {
		notes = append(notes, loginApprovalNote)
	}
	return strings.Join(notes, " ")
}

// syncUI pushes settings into both the menu and the Settings window.
func (a *App) syncUI() {
	a.mu.Lock()
	cfg := a.cfg
	cfg.Weights = maps.Clone(a.cfg.Weights) // read after unlocking, while others may write
	weights := make([]int, len(a.sources))
	for i, s := range a.sources {
		weights[i] = a.cfg.Weights[s.Name()]
	}
	a.mu.Unlock()
	login := loginStatus()
	intervalIdx := -1
	for i, m := range intervals {
		if m == cfg.IntervalMin {
			intervalIdx = i
		}
	}
	if a.menu != nil {
		a.menu.sync(cfg, a.sources, login, a.autoPauseReason())
	}
	settingsSetState(intervalIdx, weights, cfg.Paused, login, cfg.KeepRunning, a.note())
}

func (a *App) refreshDeviant(status string) {
	a.mu.Lock()
	id, hasSecret, skip := a.cfg.DeviantArtClientID, a.daSecret != "" || (!a.daSecretLoaded && a.cfg.DeviantArtClientID != ""), !a.cfg.DeviantArtAllowAI
	a.mu.Unlock()
	settingsSetDeviantArt(id, hasSecret, skip, status)
}

func creditLine(s Shown) string {
	if s.Credit != "" && s.Credit != s.Source {
		return s.Credit + " · " + s.Source
	}
	return s.Source
}

// refreshStatus shows the current picture in the menu and window.
func (a *App) refreshStatus(busy bool) {
	cur := a.cur()
	if !busy {
		theInfoBox.setPicture(cur.Title, creditLine(cur), cur.Path) // empty when there's no picture yet
		showDescription(cur.Description)
	}
	if cur.ID == "" {
		title := "No picture yet"
		if r := a.autoPauseReason(); r != "" {
			title = r
		}
		a.refreshStatusText(title, "", busy)
		return
	}
	a.refreshStatusText(cur.Title, creditLine(cur), busy)
}

func (a *App) refreshStatusText(title, credit string, busy bool) {
	cur := a.cur()
	canBack := a.history.Len() > 1
	if a.menu != nil {
		a.menu.status(title, credit, busy, cur.ID != "", canBack)
	}
	settingsSetStatus(title, credit, cur.Path, cur.ID != "", busy, canBack)
	if !busy {
		a.refreshRecent()
	}
}

// ---- helpers

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func intervalLabel(m int) string {
	switch m {
	case 1:
		return "1 minute"
	case 60:
		return "1 hour"
	}
	return fmt.Sprintf("%d minutes", m)
}

// shortDescription tidies a source's description for the window: one paragraph,
// at most ~600 characters, cut at a sentence end where possible.
func shortDescription(s string) string {
	s = strings.Join(strings.Fields(stripHTML(s)), " ")
	if r := []rune(s); len(r) > 600 {
		s = string(r[:600])
		if i := strings.LastIndex(s, ". "); i > 200 {
			s = s[:i+1]
		} else {
			s += "…"
		}
	}
	return s
}

// OpenCurrentPicture opens the wallpaper's file in the picture viewer, full size.
func (a *App) OpenCurrentPicture() {
	if p := a.cur().Path; p != "" {
		if err := openImages([]string{p}); err != nil {
			log.Print("open picture: ", err)
		}
	}
}

// clipWords shortens text to at most n characters, ending at a word with "…".
func clipWords(text string, n int) string {
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	cut := string(r[:n])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:-") + "…"
}
