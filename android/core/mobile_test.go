package core

import (
	"fmt"
	"os"
	"path/filepath"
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
		"goes19:x": "whole", "epic:x": "whole", "met:1": "matte", "cma:1": "matte", "si:u": "matte", "nasa:1": "fill", "commons:File:A": "fill",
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
		if got := screenCopy(u); got != want {
			t.Errorf("%s:\n got %s\nwant %s", u, got, want)
		}
	}
}
