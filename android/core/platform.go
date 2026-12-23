package core

import (
	"bufio"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sync/atomic"
	"time"
	_ "time/tzdata" // some phones' zone files are in a format or place Go can't read
)

// What the shared files expect from each system. The real folders are set by
// Start, once Android has said where the app may keep its files.

func appSupportDir() string { return os.TempDir() }
func appLogPath() string    { return "" }
func picturesDir() string   { return os.TempDir() }

const daKeychainAccount = "" // the Mac's Keychain; keys here are files in the app's private folder

func keychainGet(string) string { return "" }
func keychainDelete(string)     {}

// letterbox and matteIfNeeded leave pictures as they are: the live wallpaper
// frames each one itself, since a folding phone has two very different screens.
func letterbox(path string) (string, error)     { return path, nil }
func matteIfNeeded(path string) (string, error) { return path, nil }

// smallImage has Android decode the picture no larger than maxPx, so a
// 100-megapixel original never has to fit in memory.
func smallImage(path string, maxPx int) (image.Image, bool) {
	if host == nil {
		return nil, false
	}
	tmp, err := os.CreateTemp("", "small-*.png")
	if err != nil {
		return nil, false
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	if !host.Shrink(path, tmp.Name(), maxPx) {
		return nil, false
	}
	f, err := os.Open(tmp.Name())
	if err != nil {
		return nil, false
	}
	defer f.Close()
	img, _, err := image.Decode(bufio.NewReader(f))
	return img, err == nil
}

// Region settings, passed in from Android.
var (
	zoneName   atomic.Value // string
	fahrenheit atomic.Bool
	clock24    atomic.Bool
)

func localTZ() string {
	s, _ := zoneName.Load().(string)
	return s
}

func useFahrenheit() bool { return fahrenheit.Load() }

func clockLayout() string {
	if clock24.Load() {
		return "15:04"
	}
	return "3:04 PM"
}

func setZone(tz string) {
	if tz == localTZ() {
		return
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		time.Local = loc // Go doesn't read Android's zone by itself
	}
	zoneName.Store(tz)
}

// The info box asks the app whether downloads are on hold, and pushes to a
// window. Here Android's scheduler decides when to run, and the widget asks.
type holdApp struct{}

func (holdApp) autoPauseReason() string { return "" }

var theApp *holdApp

func infoBoxSet(bool, string) {}
