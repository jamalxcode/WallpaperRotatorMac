package core

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPricesTime(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 40, 0, 0, time.UTC)
	clock24.Store(true)
	if got := pricesTime(now.Add(-time.Hour).UnixMilli(), now); got != "08:40" {
		t.Error("today:", got)
	}
	if got := pricesTime(now.AddDate(0, 0, -4).UnixMilli(), now); got != "19 Dec" {
		t.Error("four days old:", got)
	}
}

func TestPictureFrames(t *testing.T) {
	for id, want := range map[string]string{
		"goes19:x": "whole", "epic:x": "whole", "met:1": "matte", "cma:1": "matte", "si:u": "matte", "nasa:1": "fill", "apod:1": "fill", "commons:File:A": "fill",
	} {
		if got := frameFor(id); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	if pictureJSON(Shown{}) != "" {
		t.Error("no picture should be empty")
	}
}

func TestOnlyTheLastPicturesStay(t *testing.T) {
	dir, hist := t.TempDir(), filepath.Join(t.TempDir(), "history.json")
	h := loadHistory(hist)
	for i := range 12 {
		p := filepath.Join(dir, fmt.Sprintf("%d.jpg", i))
		os.WriteFile(p, []byte("x"), 0o600)
		h.Push(Shown{ID: fmt.Sprint(i), Path: p})
	}
	os.WriteFile(filepath.Join(dir, "99.jpg.part"), []byte("x"), 0o600) // an interrupted download
	keepLast(h, dir, picturesKept)

	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) != 5 {
		t.Errorf("%d files left: %v", len(files), files)
	}
	kept := loadHistory(hist).All() // drops entries whose file is gone
	if len(kept) != 5 || kept[0].ID != "7" || kept[4].ID != "11" {
		t.Errorf("history: %+v", kept)
	}
}

func TestScreenCopies(t *testing.T) {
	for u, want := range map[string]string{
		"https://assets.science.nasa.gov/content/dam/science/cds/apod/apod/2024/january/a.jpg": "https://assets.science.nasa.gov/dynamicimage/assets/science/cds/apod/apod/2024/january/a.jpg?w=3780&h=2520&fit=clip",
		"https://www.artic.edu/iiif/2/ab-12/full/3000,/0/default.jpg":                          "",
		"https://upload.wikimedia.org/wikipedia/commons/0/06/A_%28b%29.jpg":                    "https://upload.wikimedia.org/wikipedia/commons/thumb/0/06/A_%28b%29.jpg/3840px-A_%28b%29.jpg",
		"https://ids.si.edu/ids/download?id=SAAM-1_1.jpg":                                      "https://ids.si.edu/ids/deliveryService?id=SAAM-1_1&max=3000",
		"https://images-assets.nasa.gov/image/x/x~orig.jpg":                                    "",
	} {
		if got := screenCopy(u, 0, 0); got != want {
			t.Errorf("%s:\n got %s\nwant %s", u, got, want)
		}
	}
}

func TestCommonsCopiesFitTheShape(t *testing.T) {
	u := "https://upload.wikimedia.org/wikipedia/commons/0/06/A.jpg?utm_source=x"
	for size, want := range map[[2]int]string{
		{6000, 4000}: "3840px", {4000, 6000}: "1280px", {4000, 5000}: "1920px", {3000, 2000}: "", {1200, 2000}: "",
	} {
		got := screenCopy(u, size[0], size[1])
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%v: %q, want %s", size, got, want)
		}
	}
}

func TestTallPicturesFirst(t *testing.T) {
	var in []Image
	for i := range 40 {
		img := Image{Width: 3000, Height: 2000}
		if i < 10 {
			img = Image{Width: 2000, Height: 3000}
		}
		in = append(in, img)
	}
	n := 0
	out := tallFirst(in)
	for _, i := range out {
		if wide(i) {
			n++
		}
	}
	if len(out) != 15 || n != 5 {
		t.Errorf("%d pictures, %d wide", len(out), n)
	}
	if len(tallFirst(in[10:])) != 30 {
		t.Error("all wide: keep them")
	}
}

func TestPhoneShapes(t *testing.T) {
	a, b, c, d, o := minAspect, maxAspect, minSide, maxDownload, openverseAspect
	defer func() { minAspect, maxAspect, minSide, maxDownload, openverseAspect = a, b, c, d, o }()
	suitPhone()
	for size, want := range map[[2]int]bool{
		{2000, 3000}: true, {1920, 1258}: true, {1080, 2400}: true, {900, 2400}: false, {5000, 2000}: false, {1500, 1500}: false,
	} {
		if goodShape(size[0], size[1]) != want {
			t.Error(size, "want", want)
		}
	}
}

func TestNewer(t *testing.T) {
	if !Newer("1.17.0", "1.16.9") || !Newer("1.10.0", "1.9.9") || Newer("1.16.0", "1.16.0") || Newer("1.2.0", "2.0.0") || Newer("x", "1.0.0") {
		t.Error("version order")
	}
}

func TestWideArtIsTurnedDown(t *testing.T) {
	for _, c := range []struct {
		id   string
		w, h int
		ok   bool
	}{{"met:1", 150, 100, false}, {"met:1", 100, 100, true}, {"aic:1", 75, 100, true}, {"nasa:1", 150, 100, true}} {
		p := filepath.Join(t.TempDir(), "a.png")
		f, _ := os.Create(p)
		png.Encode(f, image.NewGray(image.Rect(0, 0, c.w, c.h)))
		f.Close()
		if got := artShape(p, c.id) == nil; got != c.ok {
			t.Errorf("%s %dx%d: %v", c.id, c.w, c.h, got)
		}
	}
}

func TestFeaturedPicturesMustBeScenic(t *testing.T) {
	for _, c := range []struct {
		i  Image
		ok bool
	}{
		{Image{Title: "La Fornarina by Raffaello", Desc: "Portrait of a Young Woman", Kind: KindArt, Width: 2000, Height: 3000}, false},
		{Image{Title: "La mort Saint-Innocent", Desc: "alabaster statue", Kind: KindPhoto, Width: 2000, Height: 3000}, false},
		{Image{Title: "A Delta Oasis in Kazakhstan", Desc: "Seen from space", Kind: KindPhoto, Width: 3000, Height: 3000}, true},
		{Image{Title: "Jeanne (Spring)", Kind: KindPhoto, Width: 2000, Height: 3000}, false},
		{Image{Title: "Anything", Kind: KindPhoto, Width: 3000, Height: 2000}, true},
	} {
		if suits("Wikimedia", c.i) != c.ok {
			t.Errorf("%s: want %v", c.i.Title, c.ok)
		}
	}
	if !suits("Cleveland", Image{Title: "x", Kind: KindArt, Width: 1, Height: 1}) {
		t.Error("only for Commons")
	}
}
