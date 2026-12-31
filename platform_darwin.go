package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=13.0
#cgo LDFLAGS: -mmacosx-version-min=13.0 -framework AppKit -framework Network -framework Security -framework ServiceManagement -framework Vision -framework ImageIO -framework Accelerate
#include <stdlib.h>
#include "platform_darwin.h"
*/
import "C"

import (
	"errors"
	"image"
	"runtime"
	"strconv"
	"unsafe"
)

// Keep main() on the main OS thread so AppKit calls work in --once mode too.
func init() { runtime.LockOSThread() }

func cErr(e *C.char) error {
	if e == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(e))
	return errors.New(C.GoString(e))
}

func setWallpaper(path string) error {
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	return cErr(C.wpSetWallpaper(cs))
}

func setMainDisplayOnly(on bool) {
	v := 0
	if on {
		v = 1
	}
	C.wpSetMainDisplayOnly(C.int(v))
}

func watchSpaces() { C.wpStartSpaceWatcher() }

// SystemState is what macOS tells us about whether changing wallpapers makes sense.
type SystemState struct {
	Locked, ScreensAsleep, LowPower, Expensive, Online bool
}

var onSystemState func(SystemState)

//export goSystemState
func goSystemState(locked, asleep, lowPower, expensive, online C.int) {
	st := SystemState{locked != 0, asleep != 0, lowPower != 0, expensive != 0, online != 0}
	if f := onSystemState; f != nil {
		deliverSystemState(f, st) // in order, off the main thread
	}
}

func startSystemMonitor(f func(SystemState)) {
	onSystemState = f
	C.wpStartSystemMonitor()
}

type LoginStatus int

const (
	LoginOff LoginStatus = iota
	LoginOn
	LoginNeedsApproval
	LoginUnavailable
)

func loginStatus() LoginStatus   { return LoginStatus(C.wpLoginStatus()) }
func openLoginItemsSettings()    { C.wpOpenLoginItemsSettings() }
func setLoginItem(on bool) error { return cErr(C.wpLoginSet(cbool(on))) }

func keychainSet(account, secret string) error {
	ca, cs := C.CString(account), C.CString(secret)
	defer C.free(unsafe.Pointer(ca))
	defer C.free(unsafe.Pointer(cs))
	if st := C.wpKeychainSet(ca, cs); st != 0 {
		return errors.New("Keychain error " + strconv.Itoa(int(st)))
	}
	return nil
}

func keychainGet(account string) string {
	ca := C.CString(account)
	defer C.free(unsafe.Pointer(ca))
	p := C.wpKeychainGet(ca)
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func keychainDelete(account string) {
	ca := C.CString(account)
	defer C.free(unsafe.Pointer(ca))
	C.wpKeychainDelete(ca)
}

// visionCheck runs Apple Vision on an image file. ok=false if it couldn't run.
func visionCheck(path string) (VisionResult, bool) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	var area, swim, skull C.double
	if C.wpVisionCheck(cp, &area, &swim, &skull) == 0 {
		return VisionResult{}, false
	}
	return VisionResult{HumanArea: float64(area), Swimsuit: float64(swim), Skull: float64(skull)}, true
}

// smallImage returns a copy of an image file no larger than maxPx on its longest
// side, decoded by ImageIO (which can skip most of a big JPEG's data), so the
// full picture never lands in Go's memory.
func smallImage(path string, maxPx int) (image.Image, bool) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	var w, h C.int
	buf := C.wpThumbRGBA(cp, C.int(maxPx), &w, &h)
	if buf == nil {
		return nil, false
	}
	defer C.free(unsafe.Pointer(buf))
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	copy(img.Pix, unsafe.Slice((*byte)(unsafe.Pointer(buf)), int(w)*int(h)*4))
	return img, true
}

// fitToScreens shrinks a downloaded picture to just cover the largest display.
// macOS keeps the current wallpaper decoded in memory (for every Space and
// display), so a 6000-pixel picture on a 3000-pixel screen costs it about four
// times the memory it needs; decoding it on each change is slower too.
func fitToScreens(path string) bool {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	return C.wpFitToScreens(cp) == 1
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// useFahrenheit: the info box shows °F when that's the Mac's temperature setting.
func useFahrenheit() bool { return C.wpUseFahrenheit() != 0 }

// clockLayout is the Go time layout for times the box shows from Go (the prices
// time), following the Mac's 12- or 24-hour setting like its clocks do.
func clockLayout() string {
	if C.wpUses12Hour() != 0 {
		return "3:04 PM"
	}
	return "15:04"
}
