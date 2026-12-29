package main

/*
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#include <stdlib.h>
#include "settings_darwin.h"
*/
import "C"

import (
	"log"
	"strconv"
	"strings"
	"unsafe"
)

// theApp receives actions from the Settings window.
var theApp *App

//export goLaunchKind
func goLaunchKind(atLogin C.int) {
	if atLogin != 0 {
		log.Print("started at login; Settings stays hidden")
	} else {
		log.Print("started by the user; showing Settings")
	}
}

//export goRecentClicked
func goRecentClicked(index, option C.int) {
	a := theApp
	if a == nil {
		return
	}
	if option != 0 {
		go a.ShowRecent(int(index))
	} else {
		go a.OpenRecentInPreview(int(index))
	}
}

// setRecentGrid shows these pictures (newest first) in the menu's grid.
func setRecentGrid(paths, titles []string) {
	withCString(recentMenuTitle, func(anchor *C.char) {
		withCString(strings.Join(paths, "\n"), func(p *C.char) {
			withCString(strings.Join(titles, "\n"), func(t *C.char) {
				C.wcSetRecent(anchor, p, t)
			})
		})
	})
}

//export goQuitting
func goQuitting(detail *C.char) { logQuit(C.GoString(detail)) }

//export goSettingsAction
func goSettingsAction(action, index, value C.int) {
	a := theApp
	if a == nil {
		return
	}
	i, on := int(index), value != 0
	// Called on the main thread: hand off so we never block the UI.
	go func() {
		switch action {
		case C.WCActionNext:
			a.Next()
		case C.WCActionPrevious:
			a.Previous()
		case C.WCActionBan:
			a.Ban()
		case C.WCActionOpenPage:
			a.OpenPage()
		case C.WCActionSave:
			a.SaveCurrent()
		case C.WCActionInterval:
			if i >= 0 && i < len(intervals) {
				a.SetInterval(intervals[i])
			}
		case C.WCActionWeight:
			if i >= 0 && i < len(a.sources) {
				a.SetWeight(a.sources[i].Name(), int(value))
			}
		case C.WCActionPause:
			a.SetPaused(on)
		case C.WCActionKeepRunning:
			a.SetKeepRunning(on)
		case C.WCActionLogin:
			a.SetLogin(on)
		case C.WCActionSkipAI:
			a.SetSkipAI(on)
		case C.WCActionQuit:
			a.Quit("Quit chosen in the app (menu or ⌘Q)")
		case C.WCActionCheckUpdates:
			a.CheckForUpdates()
		case C.WCActionRemoveDeviantKeys:
			a.RemoveDeviantKeys()
		case C.WCActionPresence:
			a.SetPresence(i != 0, on)
		case C.WCActionInfoBox:
			a.SetInfoBox(on)
		case C.WCActionPrayers:
			a.SetPrayers(on)
		case C.WCActionInfoOpacity:
			a.SetInfoBoxOpacity(float64(value) / 100)
		case C.WCActionInfoReset:
			a.ResetInfoBoxLook()
		case C.WCActionToggleAwake:
			a.ToggleKeepAwake()
		case C.WCActionToggleVPN:
			a.ToggleVPN()
		}
	}()
}

// goInfoBoxMoved gets the box's new place and size when Move or Resize… is done.
//
//export goInfoBoxMoved
func goInfoBoxMoved(x, y, size C.double) {
	if a := theApp; a != nil {
		go a.SetInfoBoxLook(float64(x), float64(y), float64(size))
	}
}

//export goSettingsDeviantKeys
func goSettingsDeviantKeys(id, secret *C.char) {
	a := theApp
	if a == nil {
		return
	}
	i, s := C.GoString(id), C.GoString(secret) // copy before returning to Objective-C
	go a.SetDeviantKeys(i, s)
}

func withCString(s string, f func(*C.char)) {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	f(cs)
}

func settingsInit(sourceLabels, intervalLabels []string) {
	withCString(strings.Join(sourceLabels, "\n"), func(src *C.char) {
		withCString(strings.Join(intervalLabels, "\n"), func(iv *C.char) {
			C.wcInit(src, iv)
		})
	})
	C.wcInstallReopenHandlers()
	if a := theApp; a != nil {
		a.mu.Lock()
		c := a.cfg
		a.mu.Unlock()
		infoBoxLookChanged(c)
	}
}

// showSettings opens the window on the settings tab used last; showMain on the current picture.
func showSettings() { C.wcShow(-1) }
func showMain()     { C.wcShow(0) }

func settingsSetPresence(menuBar, dock bool) { C.wcSetPresence(cbool(menuBar), cbool(dock)) }

// infoBoxSet shows (with the given JSON, see infoData) or hides the desktop info box.
func infoBoxSet(on bool, data string) {
	withCString(data, func(d *C.char) { C.wcSetInfoBox(cbool(on), d) })
}

// watchLaunch must run on the main thread before systray.Run.
func watchLaunch() { C.wcWatchLaunch() }

func settingsSetStatus(title, credit, imagePath string, hasImage, busy, canGoBack bool) {
	withCString(title, func(t *C.char) {
		withCString(credit, func(c *C.char) {
			withCString(imagePath, func(p *C.char) {
				C.wcSetStatus(t, c, p, cbool(hasImage), cbool(busy), cbool(canGoBack))
			})
		})
	})
}

func settingsSetState(intervalIndex int, weights []int, paused bool, login LoginStatus, keepRunning bool, note string) {
	parts := make([]string, len(weights))
	for i, w := range weights {
		parts[i] = strconv.Itoa(w)
	}
	withCString(strings.Join(parts, ","), func(ws *C.char) {
		withCString(note, func(n *C.char) {
			C.wcSetState(C.int(intervalIndex), ws, cbool(paused), C.int(login), cbool(keepRunning), n)
		})
	})
}

func settingsSetDeviantArt(id string, hasSecret, skipAI bool, status string) {
	withCString(id, func(ci *C.char) {
		withCString(status, func(st *C.char) {
			C.wcSetDeviantArt(ci, cbool(hasSecret), cbool(skipAI), st)
		})
	})
}

func settingsSetDeviantStatus(status string) {
	withCString(status, func(st *C.char) { C.wcSetDeviantStatus(st) })
}

// infoBoxLookChanged takes the box's place, size and opacity from the settings.
func infoBoxLookChanged(c Config) {
	l := lookFrom(c)
	C.wcSetInfoLook(C.double(l.x), C.double(l.y), C.double(l.size), C.double(l.opacity))
}

// settingsSetPrayers ticks the General tab's prayer times box.
func settingsSetPrayers(on bool) { C.wcSetPrayers(cbool(on)) }

func askRunningInstanceToShowSettings() { C.wcPostShowToRunningInstance() }

// alert shows a modal alert from a background goroutine and returns the
// 1-based index of the button pressed.
func alert(title, message string, buttons ...string) int {
	cs := make([]*C.char, 3)
	for i := 0; i < 3 && i < len(buttons); i++ {
		cs[i] = C.CString(buttons[i])
		defer C.free(unsafe.Pointer(cs[i]))
	}
	var r C.int
	withCString(title, func(t *C.char) {
		withCString(message, func(m *C.char) {
			r = C.wcAlert(t, m, cs[0], cs[1], cs[2])
		})
	})
	return int(r)
}

func takeCString(p *C.char) string {
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

// appVersion is the bundle's version, or "0" when not running from the app.
func appVersion() string {
	if v := takeCString(C.wcAppVersion()); v != "" {
		return v
	}
	return "0"
}

func bundlePath() string { return takeCString(C.wcBundlePath()) }

// abortModal closes an open alert so a quit request reaches the app.
func abortModal() { C.wcAbortModal() }

// showDescription shows a few lines about the current picture (Now Showing).
func showDescription(text string) {
	withCString(text, func(t *C.char) { C.wcSetDescription(t) })
}

// showSourceHealth shows which sources are resting after errors (Sources tab).
func showSourceHealth(text string) {
	withCString(text, func(t *C.char) { C.wcSetSourceHealth(t) })
}

// goHotkeysRegistered logs which global shortcuts this Mac gave the app (the
// first combination nobody else holds).
//
//export goHotkeysRegistered
func goHotkeysRegistered(next, prev *C.char) {
	n, p := C.GoString(next), C.GoString(prev)
	if n == "" || p == "" {
		log.Printf("shortcuts: some are taken by other apps (next %q, previous %q)", n, p)
		return
	}
	log.Printf("shortcuts: next %s, previous %s", n, p)
}

// askRunningInstance tells the running copy to show the next or previous picture.
func askRunningInstance(command string) {
	withCString(command, func(c *C.char) { C.wcPostCommandToRunningInstance(c) })
}
