package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeSource string

func (f fakeSource) Name() string                                { return string(f) }
func (f fakeSource) Candidates(context.Context) ([]Image, error) { return nil, nil }

func TestGoodShape(t *testing.T) {
	cases := []struct {
		w, h int
		ok   bool
	}{
		{1920, 1080, true}, {3840, 2160, true}, {2560, 1080, true},
		{1919, 1080, false}, // too narrow
		{2000, 2000, false}, // square
		{3000, 4000, false}, // portrait
		{6000, 1500, false}, // extreme panorama
		{1920, 0, false},
	}
	for _, c := range cases {
		if got := goodShape(c.w, c.h); got != c.ok {
			t.Errorf("goodShape(%d,%d) = %v, want %v", c.w, c.h, got, c.ok)
		}
	}
}

func TestWeightedOrder(t *testing.T) {
	srcs := []Source{fakeSource("A"), fakeSource("B"), fakeSource("C")}
	r := rand.New(rand.NewPCG(1, 2))

	got := weightedOrder(srcs, map[string]int{"A": 1, "B": 0, "C": 5}, r)
	if len(got) != 2 {
		t.Fatalf("weight 0 should be excluded, got %d sources", len(got))
	}
	if len(weightedOrder(srcs, map[string]int{}, r)) != 0 {
		t.Error("no weights should give no sources")
	}

	// C (weight 5) should come first far more often than A (weight 1).
	first := map[string]int{}
	for i := 0; i < 6000; i++ {
		first[weightedOrder(srcs, map[string]int{"A": 1, "C": 5}, r)[0].Name()]++
	}
	if ratio := float64(first["C"]) / float64(first["A"]); ratio < 4 || ratio > 6.5 {
		t.Errorf("C/A first-pick ratio = %.2f, want about 5", ratio)
	}
}

func TestVisionVerdict(t *testing.T) {
	cases := []struct {
		kind string
		r    VisionResult
		ok   bool
	}{
		{KindNature, VisionResult{}, true},
		{KindArt, VisionResult{HumanArea: 0.95}, false},
		{KindSpace, VisionResult{HumanArea: 0.6}, true}, // astronauts are fine
		{KindNature, VisionResult{HumanArea: 0.08}, true},
		{KindSpace, VisionResult{Swimsuit: 0.58}, false},
		{KindPhoto, VisionResult{Skull: 0.7}, false},
	}
	for _, c := range cases {
		err := visionVerdict(c.kind, c.r)
		if (err == nil) != c.ok {
			t.Errorf("visionVerdict(%s, %+v) = %v, want ok=%v", c.kind, c.r, err, c.ok)
		}
		if err != nil && !errors.Is(err, errUnsuitable) {
			t.Errorf("rejections must wrap errUnsuitable, got %v", err)
		}
	}
}

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestProbe(t *testing.T) {
	wide, square := jpegBytes(t, 2400, 1350), jpegBytes(t, 1200, 1200)
	var sawRange bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRange = r.Header.Get("Range") != ""
		data := wide
		if r.URL.Path == "/square.jpg" {
			data = square
		}
		http.ServeContent(w, r, "x.jpg", fileTime, bytes.NewReader(data))
	}))
	defer srv.Close()

	if err := probe(context.Background(), srv.URL+"/wide.jpg", nil, false); err != nil {
		t.Errorf("wide image: %v", err)
	}
	if !sawRange {
		t.Error("probe should send a Range header")
	}
	if err := probe(context.Background(), srv.URL+"/square.jpg", nil, false); !errors.Is(err, errUnsuitable) {
		t.Errorf("square image: got %v, want errUnsuitable", err)
	}
}

func TestCheckImageFile(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.jpg"), filepath.Join(dir, "bad.jpg")
	os.WriteFile(good, jpegBytes(t, 1920, 1080), 0o644)
	os.WriteFile(bad, []byte("not an image"), 0o644)
	if err := checkImageFile(good, false, false); err != nil {
		t.Errorf("good image: %v", err)
	}
	if err := checkImageFile(bad, false, false); !errors.Is(err, errUnsuitable) {
		t.Errorf("garbage file: got %v, want errUnsuitable", err)
	}
}

func TestOfflinePick(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.jpg"), filepath.Join(dir, "b.jpg")
	os.WriteFile(a, []byte("x"), 0o644)
	os.WriteFile(b, []byte("x"), 0o644)
	saved := filepath.Join(dir, "saved")
	os.Mkdir(saved, 0o755)
	os.WriteFile(filepath.Join(saved, "Fav.png"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(saved, "notes.txt"), []byte("x"), 0o644)
	hist := []Shown{{ID: "1", Path: a}, {ID: "2", Path: b}, {ID: "3", Path: filepath.Join(dir, "gone.jpg")}}

	r := rand.New(rand.NewPCG(3, 4))
	hist[0].At, hist[1].At, hist[2].At = 100, 200, 50
	cur := hist[0]
	var got []string
	for range 6 {
		s, ok := offlinePick(hist, saved, cur, r)
		if !ok {
			t.Fatal("expected a pick")
		}
		got = append(got, filepath.Base(s.Path))
		cur = s
		time.Sleep(20 * time.Millisecond) // Windows' clock moves in steps of up to 16 ms
	}
	// The favourite was never up, then the oldest: each comes round before any repeats.
	if want := "Fav.png a.jpg b.jpg Fav.png a.jpg b.jpg"; strings.Join(got, " ") != want {
		t.Errorf("order %v, want %s", got, want)
	}
	if _, ok := offlinePick(nil, filepath.Join(dir, "none"), Shown{}, r); ok {
		t.Error("nothing on disk should give no pick")
	}
	// Two views of the live Earth are one choice, and none while a third is up.
	live := []Shown{{ID: "goes:1", Path: a, PageURL: "https://noaa"}, {ID: "goes:2", Path: b, PageURL: "https://noaa"}}
	if s, ok := offlinePick(live, "", Shown{Path: "c.jpg", PageURL: "https://noaa"}, r); ok {
		t.Errorf("picked %s, another view of the current picture", s.ID)
	}
}

func TestIsNetworkError(t *testing.T) {
	if !isNetworkError(&net.DNSError{Err: "no such host", Name: "x"}) {
		t.Error("DNS error should count as network error")
	}
	if isNetworkError(errUnsuitable) {
		t.Error("unsuitable image is not a network error")
	}
}

func TestBalancedWeights(t *testing.T) {
	f := &Fetcher{}
	for i := 0; i < 10; i++ {
		f.noteShown("NASA")
	}
	w := f.balanced(map[string]int{"NASA": 3, "Met": 2, "Off": 0})
	if w["Off"] != 0 {
		t.Error("an off source must stay off")
	}
	if w["NASA"] >= w["Met"] {
		t.Errorf("NASA supplied 10 of the last 10, so it should now weigh less than the Met: %v", w)
	}
	if fresh := (&Fetcher{}).balanced(map[string]int{"NASA": 3, "Met": 2}); fresh["NASA"] != 30 || fresh["Met"] != 20 {
		t.Errorf("with no history the weights are unchanged (x10): %v", fresh)
	}
}

func TestPictureType(t *testing.T) {
	for ct, ok := range map[string]bool{
		"image/jpeg": true, "image/png": true, "": true, "application/octet-stream": true, "image/jpeg; charset=binary": true,
		"image/webp": false, "image/avif": false, "text/html; charset=utf-8": false, "application/json": false,
	} {
		if got := pictureType(ct) == nil; got != ok {
			t.Errorf("pictureType(%q) ok = %v, want %v", ct, got, ok)
		}
	}
}

// batchSource returns the same batch every time.
type batchSource struct {
	name  string
	batch []Image
	calls int
}

func (b *batchSource) Name() string { return b.name }
func (b *batchSource) Candidates(context.Context) ([]Image, error) {
	b.calls++
	return append([]Image(nil), b.batch...), nil
}

func TestNextKeepsNewPicturesBeyondTheCut(t *testing.T) {
	seen := loadIDSet("", 1000)
	src := &batchSource{name: "DA"}
	for i := 0; i < 60; i++ {
		id := fmt.Sprintf("da:%d", i)
		src.batch = append(src.batch, Image{ID: id})
		if i < 58 {
			seen.Add(id) // only the last two are new
		}
	}
	f := NewFetcher(seen, loadIDSet("", 10), nil)
	got := map[string]bool{}
	for i := 0; i < 2; i++ {
		c, ok, err := f.next(context.Background(), src)
		if !ok || err != nil {
			t.Fatalf("pick %d: ok=%v err=%v", i, ok, err)
		}
		seen.Add(c.ID)
		got[c.ID] = true
	}
	if !got["da:58"] || !got["da:59"] {
		t.Errorf("got %v, want the two new pictures", got)
	}
	// Now everything is shown: the source rests and says why.
	_, ok, err := f.next(context.Background(), src)
	if ok || !errors.Is(err, errNothingNew) {
		t.Fatalf("exhausted: ok=%v err=%v", ok, err)
	}
	if h := f.Health(nil); !strings.Contains(h, "out of new pictures") {
		t.Errorf("health = %q", h)
	}
}

func TestMatte(t *testing.T) {
	if !matteShape(3000, 4000) || !matteShape(2000, 2000) || matteShape(2000, 4000) || matteShape(800, 800) {
		t.Error("matteShape")
	}
	src := image.NewRGBA(image.Rect(0, 0, 900, 1200)) // 3:4 portrait, white
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	m := matte(src)
	b := m.Bounds()
	if b.Dy() != 1296 || b.Dx() != 2073 {
		t.Fatalf("canvas %v", b)
	}
	if c := m.RGBAAt(b.Dx()/2, b.Dy()/2); c.R != 255 {
		t.Errorf("centre %v, want the picture", c)
	}
	if c := m.RGBAAt(10, b.Dy()/2); c.R == 255 || c.R < 100 {
		t.Errorf("edge %v, want a darkened blur of the picture", c)
	}
}

type restingSource struct{ until time.Time }

func (restingSource) Name() string { return "LiveEarth" }
func (r restingSource) Candidates(context.Context) ([]Image, error) {
	return nil, restUntil(r.until)
}

func TestRestUntilIsQuiet(t *testing.T) {
	f := NewFetcher(loadIDSet("", 10), loadIDSet("", 10), nil)
	until := time.Now().Add(2 * time.Hour)
	if _, ok, err := f.next(context.Background(), restingSource{until}); ok || err != nil {
		t.Fatalf("ok=%v err=%v, want a quiet rest", ok, err)
	}
	if !f.backoff["LiveEarth"].Equal(until) || f.Health(nil) != "" {
		t.Errorf("backoff %v, health %q", f.backoff["LiveEarth"], f.Health(nil))
	}
}

func pictureServer(t *testing.T, code *int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if *code != 200 {
			w.WriteHeader(*code)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(jpegBytes(t, 1920, 1080))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBusyServerKeepsPicture(t *testing.T) {
	useTestFolders(t)
	_ = os.MkdirAll(imagesDir(), 0o755)
	code := 504
	srv := pictureServer(t, &code)
	src := &batchSource{name: "X", batch: []Image{{ID: "x:1", urls: func(context.Context) ([]string, error) { return []string{srv.URL}, nil }}}}
	f := NewFetcher(loadSeenSet("", 100, forgetAfter), loadIDSet("", 10), nil)
	if _, _, err := f.Fetch(context.Background(), []Source{src}, map[string]int{"X": 1}); !isPassing(err) {
		t.Fatalf("got %v, want the server's error", err)
	}
	if f.seen.Has("x:1") {
		t.Error("a 504 shouldn't use the picture up")
	}
	code = 404
	_, _, _ = f.Fetch(context.Background(), []Source{src}, map[string]int{"X": 1})
	if !f.seen.Has("x:1") {
		t.Error("a missing picture should be turned down")
	}
	if _, shown := f.seen.ShownAt("x:1"); shown {
		t.Error("turned down isn't shown: it mustn't come round again")
	}
}

func TestShowsTheLongestUnseenAgain(t *testing.T) {
	useTestFolders(t)
	_ = os.MkdirAll(imagesDir(), 0o755)
	code := 200
	srv := pictureServer(t, &code)
	src := &batchSource{name: "X"}
	looks := loadHashSet("", 10, forgetAfter)
	f := NewFetcher(loadSeenSet("", 100, forgetAfter), loadIDSet("", 10), looks)
	for id, ago := range map[string]time.Duration{"x:recent": 20 * time.Minute, "x:old": 9 * time.Hour, "x:older": 20 * time.Hour, "x:banned": 22 * time.Hour} {
		src.batch = append(src.batch, Image{ID: id, urls: func(context.Context) ([]string, error) { return []string{srv.URL}, nil }})
		f.seen.add(id, seenNote{at: time.Now().Add(-ago).Unix()})
	}
	f.banned.Add("x:banned")
	// The pictures all look the same: being like itself is no reason to refuse one.
	img, path, err := f.Fetch(context.Background(), []Source{src}, map[string]int{"X": 1})
	if err != nil || img.ID != "x:older" {
		t.Fatalf("first %q (%v), want x:older", img.ID, err)
	}
	h, _ := fileHash(path)
	if img, _, err = f.Fetch(context.Background(), []Source{src}, map[string]int{"X": 1}); err != nil || img.ID != "x:old" {
		t.Fatalf("then %q (%v), want x:old", img.ID, err)
	}
	if img, _, err = f.Fetch(context.Background(), []Source{src}, map[string]int{"X": 1}); err == nil {
		t.Fatalf("then %q; the rest were shown within the hour, or banned", img.ID)
	}
	// A banned look stays away even when repeating.
	f.seen.add("x:old", seenNote{at: time.Now().Add(-5 * time.Hour).Unix()})
	f.bannedLooks = loadHashSet("", 10, 0)
	f.bannedLooks.Add(h)
	if img, _, err = f.Fetch(context.Background(), []Source{src}, map[string]int{"X": 1}); err == nil {
		t.Fatalf("showed %q, which looks like a banned picture", img.ID)
	}
}

func TestPageMemory(t *testing.T) {
	var m pageMemory
	m.note("a", 250, 100, 30)
	m.note("b", 90000, 100, 30)
	m.note("none", 0, 100, 30)
	top := map[string]int{}
	for range 500 {
		for _, k := range []string{"a", "b", "none", "new"} {
			top[k] = max(top[k], m.pick(k, 4))
		}
	}
	if top["a"] != 3 || top["b"] != 30 || top["none"] != 1 || top["new"] != 4 {
		t.Errorf("deepest pages %v", top)
	}
}

func TestAgencyNames(t *testing.T) {
	ag := agencies[0]
	for text, want := range map[string]bool{"Red foxes at play": true, "Refuge office": false, "The Wolf": true, "A box of tools": false} {
		if ag.names(text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
}
