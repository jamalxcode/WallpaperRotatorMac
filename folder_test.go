package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// useTestFolders points the app's own picture folder at a temporary one.
func useTestFolders(t *testing.T) (chosen string) {
	t.Helper()
	oldCache := cacheDir
	cacheDir = filepath.Join(t.TempDir(), "default", "images")
	t.Cleanup(func() { _ = useImageFolder(""); cacheDir = oldCache })
	drive := filepath.Join(t.TempDir(), "drive") // stands in for D:\
	if err := os.Mkdir(drive, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(drive, "Pictures")
}

// unplug makes the "drive" unusable: a file where its folder was.
func unplug(t *testing.T, chosen string) {
	t.Helper()
	drive := filepath.Dir(chosen)
	if err := os.RemoveAll(drive); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(drive, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func plugIn(t *testing.T, chosen string) {
	t.Helper()
	if err := os.Remove(filepath.Dir(chosen)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Dir(chosen), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestImageFolderComesAndGoes(t *testing.T) {
	chosen := useTestFolders(t)
	check := func(step string, wantChanged, wantAway bool, wantDir string) {
		t.Helper()
		changed, err := checkImageFolder()
		_, away := chosenImageFolder()
		if err != nil || changed != wantChanged || away != wantAway || imagesDir() != wantDir {
			t.Fatalf("%s: changed=%v away=%v dir=%s err=%v", step, changed, away, imagesDir(), err)
		}
	}
	if err := useImageFolder(chosen); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(chosen, "images")
	check("there", false, false, mine)
	unplug(t, chosen)
	check("gone", true, true, cacheDir)
	check("still gone", false, true, cacheDir)
	plugIn(t, chosen)
	check("back", true, false, mine)
	if left, _ := os.ReadDir(mine); len(left) != 0 {
		t.Errorf("the check left files behind: %v", left)
	}

	// Neither folder works: an error, before anything is downloaded.
	unplug(t, chosen)
	cacheDir = filepath.Join(filepath.Dir(chosen), "images")
	if _, err := checkImageFolder(); !isDiskError(err) {
		t.Errorf("nowhere to save: %v", err)
	}
}

func TestMissingDriveKeepsPictures(t *testing.T) {
	chosen := useTestFolders(t)
	if err := useImageFolder(chosen); err != nil {
		t.Fatal(err)
	}
	downloads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloads++
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(jpegBytes(t, 1920, 1080))
	}))
	defer srv.Close()
	src := &batchSource{name: "X"}
	for i := range 5 {
		src.batch = append(src.batch, Image{ID: fmt.Sprintf("x:%d", i), Title: "Untitled", Credit: "by Ann",
			urls: func(context.Context) ([]string, error) { return []string{srv.URL}, nil }})
	}
	seen := loadIDSet("", 100)
	f := NewFetcher(seen, loadIDSet("", 10), nil)
	fetch := func() (Image, string, error) {
		return f.Fetch(context.Background(), []Source{src}, map[string]int{"X": 1})
	}
	unplug(t, chosen)
	if _, _, err := fetch(); !isDiskError(err) {
		t.Fatalf("got %v, want a disk error", err)
	}
	if downloads != 1 || len(seen.ids) != 0 {
		t.Errorf("%d downloads, %v marked as seen; want one try and none marked", downloads, seen.ids)
	}
	if _, err := checkImageFolder(); err != nil {
		t.Fatal(err)
	}
	img, path, err := fetch()
	if err != nil || filepath.Dir(path) != cacheDir {
		t.Fatalf("after switching folders: %s, %v", path, err)
	}
	if img.Title != "Untitled, by Ann" || !seen.Has(img.ID) {
		t.Errorf("title %q, seen %v", img.Title, seen.ids)
	}
}

func TestIsDiskError(t *testing.T) {
	if !isDiskError(fmt.Errorf("x: %w", &fs.PathError{Op: "open", Path: `D:\a`, Err: errors.New("gone")})) {
		t.Error("a path error is a disk error")
	}
	for _, err := range []error{nil, errUnsuitable, &net.OpError{Op: "read", Err: os.NewSyscallError("wsarecv", errors.New("reset"))}} {
		if isDiskError(err) {
			t.Errorf("%v isn't a disk error", err)
		}
	}
}

func TestRetryDelay(t *testing.T) {
	m := time.Minute
	for _, c := range []struct {
		every time.Duration
		fails int
		want  time.Duration
	}{{m, 0, m}, {m, 1, m}, {m, 2, 2 * m}, {m, 4, 8 * m}, {m, 100, 30 * m}, {10 * m, 3, 30 * m}, {60 * m, 5, 60 * m}} {
		if got := retryDelay(c.every, c.fails); got != c.want {
			t.Errorf("every %v after %d failures: %v, want %v", c.every, c.fails, got, c.want)
		}
	}
}

func TestNoteOutcome(t *testing.T) {
	a := &App{}
	a.noteOutcome(errNoSources) // the user's choice
	if a.failures != 0 {
		t.Error("no sources isn't a failure")
	}
	for range 2 {
		a.noteOutcome(errUnsuitable)
	}
	if a.failures != 2 || a.failReason == "" {
		t.Errorf("failures %d, reason %q", a.failures, a.failReason)
	}
	a.noteOutcome(nil)
	if a.failures != 0 || a.failReason != "" {
		t.Error("a success starts the count again")
	}
}

func TestBetterTitle(t *testing.T) {
	for _, c := range []struct{ title, credit, desc, want string }{
		{"Untitled (landscape with trees)", "Someone", "", "Landscape with trees"},
		{"Untitled", "by ThomazDias32", "", "Untitled, by ThomazDias32"},
		{"Untitled", "Ann", "Fishing boats wait for the tide at dusk. More.", "Fishing boats wait for the tide at dusk"},
		{"Untitled", "Ann", "Oil on canvas, 1857, American", "Untitled, by Ann"},
		{"Untitled", "Ann", "A work made of oil on panel.", "Untitled, by Ann"},
		{"Landscape", "Asher Brown Durand", "Oil on canvas", "Landscape by Asher Brown Durand"},
		{"Landscape", "", "", "Landscape"},
		{"A6703539", "by X", "", "Untitled, by X"},
		{"Kodiak brown bears FWS 18386", "", "", "Kodiak brown bears"},
		{"Dress ornament in shape of a tiger, Stockholm - DSC09564", "", "", "Dress ornament in shape of a tiger, Stockholm"},
		{"New Years Eve fireworks Oulu 20121231 05", "", "", "New Years Eve fireworks Oulu"},
		{"Rouen Cathedral, 1894", "Monet", "", "Rouen Cathedral, 1894"},
		{"Landscape of the Four Seasons", "Sesson", "", "Landscape of the Four Seasons"},
		{"Still Life with Apples", "C", "", "Still Life with Apples"},
		{"", "", "", ""},
	} {
		if got := betterTitle(c.title, c.credit, c.desc); got != c.want {
			t.Errorf("%q by %q → %q, want %q", c.title, c.credit, got, c.want)
		}
	}
}
