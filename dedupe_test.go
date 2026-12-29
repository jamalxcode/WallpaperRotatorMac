package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/bits"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// scene draws a simple "landscape": sky gradient, sun, and a hill whose
// position depends on variant, so different variants are different pictures.
func scene(w, h, variant int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{uint8(40 + 150*y/h), uint8(80 + 100*y/h), 200, 255}
			sx, sy := w*(1+variant%3)/4, h/4
			if (x-sx)*(x-sx)+(y-sy)*(y-sy) < (h/10)*(h/10) {
				c = color.RGBA{255, 220, 80, 255}
			}
			if y > h*2/3-(x*(variant+1)%h)/6 {
				c = color.RGBA{30, 90 + uint8(variant*30), 40, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func recompress(t *testing.T, img image.Image, quality int) image.Image {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDHashSameAndDifferent(t *testing.T) {
	big := dHash(scene(1920, 1080, 0))
	small := dHash(recompress(t, scene(960, 540, 0), 60)) // resized + recompressed copy
	other := dHash(scene(1920, 1080, 1))

	if d := bits.OnesCount64(big ^ small); d > sameImageDistance {
		t.Errorf("same picture at another size differs by %d bits (max %d)", d, sameImageDistance)
	}
	if d := bits.OnesCount64(big ^ other); d <= sameImageDistance {
		t.Errorf("different pictures only differ by %d bits", d)
	}
}

func TestHashSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fp.json")
	s := loadHashSet(path, 2, 0)
	s.Add(0b1111)
	if !s.Near(0b1110) {
		t.Error("1-bit difference should count as the same picture")
	}
	if s.Near(^uint64(0)) {
		t.Error("completely different hash should not match")
	}
	s.Add(0xFFFF_FFFF_0000_0000)
	s.Add(0x00FF_00FF_00FF_00FF) // pushes out 0b1111
	if s.Near(0b1111) {
		t.Error("limit should drop the oldest fingerprint")
	}
	flushSaves()
	if !loadHashSet(path, 2, 0).Near(0x00FF_00FF_00FF_00FF) {
		t.Error("fingerprints should persist")
	}
}

func TestPreviewURLs(t *testing.T) {
	got := commonsPreview("https://thumb.wikimedia.org/wikipedia/commons/thumb/b/b2/A_%281%29.jpg/3840px-A_%281%29.jpg?utm_source=x")
	if got != "https://thumb.wikimedia.org/wikipedia/commons/thumb/b/b2/A_%281%29.jpg/500px-A_%281%29.jpg" {
		t.Errorf("commonsPreview = %q", got)
	}
	if commonsPreview("https://upload.wikimedia.org/wikipedia/commons/b/b2/A.jpg") != "" {
		t.Error("an original-size URL has no preview")
	}
	if got := smithsonianPreview("https://ids.si.edu/ids/download?id=SAAM-1994.91.232_1.jpg"); got != "https://ids.si.edu/ids/deliveryService?id=SAAM-1994.91.232_1.jpg&max=500" {
		t.Errorf("smithsonianPreview = %q", got)
	}
}

func TestPreviewCheck(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, texture(330, 200), nil); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(buf.Bytes()) }))
	defer srv.Close()
	old := cacheDir
	cacheDir = t.TempDir()
	defer func() { cacheDir = old }()

	looks := loadHashSet("", 10, 0)
	f := &Fetcher{looks: looks}
	c := Image{Preview: srv.URL}
	if err := f.previewCheck(context.Background(), c); err != nil {
		t.Fatalf("new picture rejected: %v", err)
	}
	looks.Add(dHash(texture(1920, 1164))) // the full-size picture was shown before
	if err := f.previewCheck(context.Background(), c); !errors.Is(err, errUnsuitable) {
		t.Fatalf("repeat not caught: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(cacheDir, "*")); len(left) != 0 {
		t.Errorf("preview files left behind: %v", left)
	}
}

// texture is a smooth picture that varies across and down (like a photo), so
// every cell differs from its neighbour and the fingerprint is stable.
func texture(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			v := 128 + 60*math.Sin(9*fx+2*fy) + 50*math.Cos(7*fy-3*fx)
			img.Set(x, y, color.RGBA{uint8(v), uint8(255 - v), uint8(v / 2), 255})
		}
	}
	return img
}

func TestJudgePreview(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, w, h int) string {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, texture(w, h), nil); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	wide, tall, square := write("wide.part", 500, 300), write("tall.part", 300, 500), write("sq.part", 400, 400)
	f := &Fetcher{}
	if err := f.judgePreview(wide, Image{}); err != nil {
		t.Errorf("wide preview rejected: %v", err)
	}
	for _, p := range []string{tall, square} {
		if err := f.judgePreview(p, Image{}); !errors.Is(err, errUnsuitable) {
			t.Errorf("%s: wrong shape not caught: %v", filepath.Base(p), err)
		}
	}
	// The on-device check runs on the preview; only an "unsuitable" verdict skips it.
	f.check = func(string, Image) error { return fmt.Errorf("%w: people fill 40%% of the picture", errUnsuitable) }
	if err := f.judgePreview(wide, Image{}); !errors.Is(err, errUnsuitable) {
		t.Errorf("people check not applied to preview: %v", err)
	}
	f.check = func(string, Image) error { return errors.New("vision broke") }
	if err := f.judgePreview(wide, Image{}); err != nil {
		t.Errorf("a failing check should leave it to the full download: %v", err)
	}
}

func TestNASAShapeFromSearch(t *testing.T) {
	cases := []struct {
		links []nasaLink
		wrong bool
	}{
		{[]nasaLink{{Rel: "canonical", Width: 2800, Height: 1400}}, false},
		{[]nasaLink{{Rel: "canonical", Width: 4096, Height: 4096}}, true},
		{[]nasaLink{{Rel: "canonical", Width: 1000, Height: 720}}, true},
		{[]nasaLink{{Rel: "canonical"}}, false}, // size unknown: the probe decides
		{[]nasaLink{{Rel: "preview", Href: "https://x/a~thumb.jpg", Width: 640, Height: 640}}, false},
	}
	for i, c := range cases {
		if got := nasaWrongShape(c.links); got != c.wrong {
			t.Errorf("case %d: wrong=%v, want %v", i, got, c.wrong)
		}
	}
	if got := nasaPreview([]nasaLink{{Rel: "alternate", Href: "https://x/a~small.jpg"}, {Rel: "preview", Href: "http://x/a~thumb.jpg"}}); got != "https://x/a~thumb.jpg" {
		t.Errorf("nasaPreview = %q", got)
	}
}
