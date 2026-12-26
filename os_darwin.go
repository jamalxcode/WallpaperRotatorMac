package main

import (
	"bytes"
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"
)

// macOS versions of the small OS-specific pieces the shared code uses
// (os_windows.go has the Windows ones).

const (
	thisDevice = "Mac"
	trayName   = "menu-bar"

	recentMenuTip     = "Click to open in Preview, ⌥-click to use as wallpaper"
	keepAwakeTip      = "Don't let the display or the Mac sleep (caffeinate)"
	loginApprovalNote = "To start at login, allow Wallpaper Rotator in System Settings → General → Login Items."

	menuHeader   = "WallpaperRotate"
	menuQuit     = "Quit Wallpaper Rotator"
	menuShowItem = true

	lowPowerPauseText  = "Paused: Low Power Mode is on"
	expensivePauseText = "Paused: on a phone hotspot or Low Data Mode"
)

func appSupportDir() string {
	return filepath.Join(home, "Library", "Application Support", "WallpaperRotator")
}
func appLogPath() string  { return filepath.Join(home, "Library", "Logs", "WallpaperRotator.log") }
func picturesDir() string { return filepath.Join(home, "Pictures") }

var cmdNextFlag, cmdPrevFlag bool

func platformFlags() {
	flag.BoolVar(&cmdNextFlag, "next", false, "tell the running copy to show the next picture")
	flag.BoolVar(&cmdPrevFlag, "previous", false, "tell the running copy to go back to the previous picture")
}

// migrateLegacy moves data from the old "Wallpaper Changer" install, once.
func migrateLegacy() {
	old := filepath.Join(home, "Library", "Application Support", legacyDirName)
	if _, err := os.Stat(supportDir); os.IsNotExist(err) {
		if _, err := os.Stat(old); err == nil {
			_ = os.Rename(old, supportDir)
		}
	}
	_ = os.Remove(filepath.Join(home, "Library", "Logs", "WallpaperChanger.log"))
	// The old app could write a LaunchAgent; login is now handled by SMAppService.
	_ = os.Remove(filepath.Join(home, "Library", "LaunchAgents", legacyBundleID+".plist"))
}

// otherCopyRunning: true when another copy holds the app lock (tested without keeping it).
func otherCopyRunning() bool {
	lock, err := os.OpenFile(filepath.Join(supportDir, "app.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return false
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return true
	}
	_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	return false
}

// acquireSingleInstance takes the app lock; false if another copy holds it.
func acquireSingleInstance() bool {
	lock, err := os.OpenFile(filepath.Join(supportDir, "app.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return true
	}
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		lock.Close()
		return false
	}
	instanceLock = lock // kept open: closing the file (or the GC finalising it) drops the lock
	return true
}

var instanceLock *os.File

func openURL(u string)       { _ = exec.Command("open", u).Start() }
func revealFile(path string) { _ = exec.Command("open", "-R", path).Start() }

// openImages opens the pictures in Preview, the first one shown.
func openImages(paths []string) error {
	return exec.Command("/usr/bin/open", append([]string{"-a", "Preview"}, paths...)...).Run()
}

// setupRecentMenu: the grid of pictures is drawn by settings_darwin.m below this label.
func setupRecentMenu(_ *App, label *systray.MenuItem) { label.Disable() }

func showKeepAwake(on bool) {
	if on {
		systray.SetTitle("☕") // shown next to the icon while the screen is kept on
	} else {
		systray.SetTitle("")
	}
}

// localTZ is the Mac's time zone name, e.g. "Asia/Kuwait".
func localTZ() string {
	if p, err := os.Readlink("/etc/localtime"); err == nil {
		if _, after, ok := strings.Cut(p, "zoneinfo/"); ok {
			return after
		}
	}
	return ""
}

// trayIcon is the menu-bar icon (PNG on macOS).
func trayIcon() []byte { return menuIcon() }

// savedDirLabel is where Save to Pictures copies to, with ~ for the home folder.
func savedDirLabel() string { return strings.Replace(savedPicturesDir(), home, "~", 1) }

// infoBoxLookChanged: the Mac's info box stays centred at its own size (the settings are Windows-only).
func infoBoxLookChanged(Config) {}

// notify: the window's note says the same; the Mac app shows no notifications.
func notify(title, text string) { log.Printf("%s: %s", title, text) }

// quitApp ends the app. An open alert is closed first: stopping the app during
// its modal loop would only stop the alert and leave the app running.
func quitApp() {
	abortModal()
	systray.Quit()
}

// runPlatformTool handles --next / --previous: the running copy does the work.
func runPlatformTool() bool {
	if !cmdNextFlag && !cmdPrevFlag {
		return false
	}
	if !otherCopyRunning() {
		fmt.Fprintln(os.Stderr, "Wallpaper Rotator isn't running")
		return true
	}
	cmd := "next"
	if cmdPrevFlag {
		cmd = "previous"
	}
	askRunningInstance(cmd)
	return true
}

// menuHeaderAction: the menu's title item opens Settings on the Mac.
func menuHeaderAction() { showSettings() }

// startupDelay: macOS starts login items when it's ready; no extra wait.
func startupDelay() time.Duration { return 0 }

var pausedIcon struct {
	sync.Mutex
	shown, set bool
}

// showPausedIcon puts a small pause mark on the menu-bar icon while changes are
// on hold (paused by hand, or locked / Low Power Mode / hotspot).
func showPausedIcon(paused bool) {
	pausedIcon.Lock()
	defer pausedIcon.Unlock()
	if pausedIcon.set && pausedIcon.shown == paused {
		return
	}
	pausedIcon.shown, pausedIcon.set = paused, true
	if !paused {
		systray.SetIcon(trayIcon())
		return
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, pausedMark(renderIcon(64)))
	systray.SetIcon(buf.Bytes())
}
