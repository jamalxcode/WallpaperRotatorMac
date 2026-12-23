package core

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const releases = "https://github.com/jamalxcode/WallpaperRotatorMac/releases"

// DownloadURL is where a version's app file is.
func DownloadURL(version string) string {
	return releases + "/download/v" + version + "/WallpaperRotator-Android.apk"
}

// LatestVersion asks GitHub for the newest release, e.g. "1.17.0". It's an error
// if that release has no Android app.
func LatestVersion() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	loc, err := redirect(ctx, releases+"/latest") // no hourly limit, unlike the API
	if err != nil {
		return "", err
	}
	_, v, ok := strings.Cut(loc, "/releases/tag/v")
	if !ok || !versionShape.MatchString(v) {
		return "", fmt.Errorf("unexpected answer from GitHub: %q", trunc(loc, 80))
	}
	_, err = redirect(ctx, DownloadURL(v))
	return v, err
}

// redirect is where a link leads, without following it.
func redirect(ctx context.Context, u string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "HEAD", u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	c := *httpClient
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 3 {
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return resp.Header.Get("Location"), nil
}

var versionShape = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// Newer reports whether version a comes after b.
func Newer(a, b string) bool {
	if !versionShape.MatchString(a) || !versionShape.MatchString(b) {
		return false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}
