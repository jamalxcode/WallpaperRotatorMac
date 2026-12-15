package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Updates come from the GitHub releases of this repository.
const (
	releasesPage = "https://github.com/jamalxcode/WallpaperRotatorMac/releases"
	latestAPI    = "https://api.github.com/repos/jamalxcode/WallpaperRotatorMac/releases/latest"
	maxUpdate    = 200 << 20
)

type release struct {
	Tag     string `json:"tag_name"`
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
	Draft   bool   `json:"draft"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// zipURL picks this OS's download: the fixed-name copy (updateAsset), or a
// versioned one (isVersionedZip). Both are defined per OS.
func (r release) zipURL() string {
	fallback := ""
	for _, a := range r.Assets {
		if a.Name == updateAsset {
			return a.URL
		}
		if fallback == "" && isVersionedZip(a.Name) {
			fallback = a.URL
		}
	}
	return fallback
}

// versionParts turns "v1.2.10" into [1 2 10]; anything unparsable counts as 0.
func versionParts(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	for i, p := range strings.SplitN(v, ".", 3) {
		n, _ := strconv.Atoi(p)
		out[i] = n
	}
	return out
}

// isNewer reports whether version latest is newer than current.
func isNewer(latest, current string) bool {
	l, c := versionParts(latest), versionParts(current)
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// fetchLatestRelease finds the latest release. The releases page comes first:
// its redirect names the newest tag and has no hourly limit. GitHub's API, which
// allows only 60 requests an hour per internet address (shared by every program
// on the network), is asked only for the release notes once there is something
// new, and as a last resort if the page can't be read.
func fetchLatestRelease(ctx context.Context) (release, error) {
	r, err := fetchLatestFromPage(ctx)
	if err != nil {
		log.Printf("update check: releases page: %v; trying the API", err)
		return fetchLatestFromAPI(ctx)
	}
	if isNewer(strings.TrimPrefix(r.Tag, "v"), appVersion()) {
		if full, err := fetchLatestFromAPI(ctx); err == nil && full.Tag == r.Tag {
			return full, nil // same release, with its notes and the exact download list
		} else if err != nil {
			log.Printf("update check: no release notes (%v)", err)
		}
	}
	return r, nil
}

// fetchLatestFromPage reads the tag from github.com/…/releases/latest, which
// redirects to …/releases/tag/vX.Y.Z and has no hourly limit.
func fetchLatestFromPage(ctx context.Context) (release, error) {
	var r release
	req, err := http.NewRequestWithContext(ctx, "GET", releasesPage+"/latest", nil)
	if err != nil {
		return r, err
	}
	req.Header.Set("User-Agent", userAgent)
	c := *httpClient
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req)
	if err != nil {
		return r, err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	const tagPath = "/releases/tag/"
	i := strings.Index(loc, tagPath)
	if resp.StatusCode/100 != 3 || i < 0 {
		return r, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return releaseAt(loc[i+len(tagPath):]), nil
}

// releaseAt describes release tag without the API: its page, this OS's zip and
// the checksum list, at GitHub's standard download addresses.
func releaseAt(tag string) release {
	r := release{Tag: tag, HTMLURL: releasesPage + "/tag/" + tag}
	for _, name := range []string{updateAsset, "SHA256SUMS.txt"} {
		r.Assets = append(r.Assets, struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		}{Name: name, URL: releasesPage + "/download/" + tag + "/" + name})
	}
	return r
}

func fetchLatestFromAPI(ctx context.Context) (release, error) {
	var r release
	req, err := http.NewRequestWithContext(ctx, "GET", latestAPI, nil)
	if err != nil {
		return r, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return r, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r)
	return r, err
}

var checkingUpdate atomic.Bool

// CheckForUpdates asks GitHub for the latest release and offers to install it.
func (a *App) CheckForUpdates() { a.checkForUpdates(false) }

// autoUpdateCheck looks for a new version about once a week, quietly: it says
// something only when there is one. Not while downloads are on hold (locked,
// energy saver, metered network).
func (a *App) autoUpdateCheck() {
	time.Sleep(3 * time.Minute)
	for {
		a.mu.Lock()
		last := a.cfg.LastUpdateCheck
		a.mu.Unlock()
		if time.Since(last) > 7*24*time.Hour && a.autoPauseReason() == "" {
			a.update(func(c *Config) { c.LastUpdateCheck = time.Now() })
			a.checkForUpdates(true)
		}
		time.Sleep(6 * time.Hour)
	}
}

// checkForUpdates asks GitHub for the latest release and offers to install it.
// quiet: only speak up when there's a new version.
func (a *App) checkForUpdates(quiet bool) {
	if !checkingUpdate.CompareAndSwap(false, true) {
		return
	}
	defer checkingUpdate.Store(false)

	current := appVersion()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := fetchLatestRelease(ctx)
	if err != nil {
		log.Printf("update check: %v", err)
		if !quiet && alert("Couldn't check for updates", err.Error()+
			"\n\nYou can download the latest version from GitHub instead.", "Open GitHub", "OK") == 1 {
			openURL(releasesPage + "/latest")
		}
		return
	}
	log.Printf("update check: running %s, latest %s", current, r.Tag)
	latest := strings.TrimPrefix(r.Tag, "v")
	if !isNewer(latest, current) {
		if !quiet {
			alert("You're up to date", fmt.Sprintf("Wallpaper Rotator %s is the latest version.", current), "OK")
		}
		return
	}

	msg := fmt.Sprintf("Version %s is available. You have %s.", latest, current)
	if notes := releaseHighlights(r.Body); notes != "" {
		msg += "\n\n" + notes
	}
	zip := r.zipURL()
	if zip == "" {
		if alert("A new version is available", msg, "View on GitHub", "Later") == 1 {
			openURL(r.HTMLURL)
		}
		return
	}
	switch alert("A new version is available", msg, "Install and Restart", "View on GitHub", "Later") {
	case 1:
		if err := installUpdate(zip, r.checksumFor(zip)); err != nil {
			log.Printf("update failed: %v", err)
			if alert("The update didn't install", err.Error()+"\n\nYou can download it from GitHub instead.",
				"Open GitHub", "Cancel") == 1 {
				openURL(releasesPage + "/latest")
			}
		}
	case 2:
		openURL(r.HTMLURL)
	}
}

// checksumFor returns the SHA-256 the release lists for the file at zipURL
// (its SHA256SUMS.txt), or "" if the release has none (releases before 1.13).
func (r release) checksumFor(zipURL string) string {
	sumsURL := ""
	for _, a := range r.Assets {
		if a.Name == "SHA256SUMS.txt" {
			sumsURL = a.URL
		}
	}
	if sumsURL == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", sumsURL, nil)
	if err != nil {
		return "-" // listed but unreadable: refuse rather than skip
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "-"
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return parseChecksum(string(body), path.Base(zipURL))
}

// parseChecksum finds name's hash in `sha256sum` output ("<hex>  <name>" lines).
// "-" means the list exists but doesn't name the file.
func parseChecksum(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0])
		}
	}
	return "-"
}

// verifyChecksum checks a downloaded file against the release's SHA-256.
func verifyChecksum(file, want string) error {
	if want == "" {
		return nil // an older release without a checksum list
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return errors.New("the download doesn't match the release's checksum (damaged or tampered with)")
	}
	return nil
}

// releaseHighlights keeps the bullet points of the release notes' "What's new" list.
func releaseHighlights(body string) string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- ") {
			if len(out) > 0 {
				break
			}
			continue
		}
		line = strings.NewReplacer("**", "", "`", "").Replace(line)
		out = append(out, "• "+strings.TrimPrefix(line, "- "))
		if len(out) == 6 {
			break
		}
	}
	return strings.Join(out, "\n")
}

func downloadTo(u, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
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
		return fmt.Errorf("%s", resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxUpdate+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxUpdate {
		err = errors.New("download is too large")
	}
	return err
}
