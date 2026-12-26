package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Windows versions of the small OS-specific pieces the shared code uses
// (os_darwin.go has the macOS ones).

const (
	thisDevice        = "PC"
	trayName          = "system-tray"
	recentMenuTip     = "Click to open in Photos, Shift-click to use as wallpaper"
	keepAwakeTip      = "Don't let the display or the PC sleep"
	loginApprovalNote = "Start at login is turned off in Task Manager → Startup apps (or Settings → Apps → Startup). Turn Wallpaper Rotator on there."

	// Windows tray menus start with "Open <app>" and end with "Exit".
	menuHeader   = "Open Wallpaper Rotator"
	menuQuit     = "Exit"
	menuShowItem = false

	lowPowerPauseText  = "Paused: energy saver is on"
	expensivePauseText = "Paused: on a metered connection"
)

// savedDirLabel is where Save to Pictures copies to.
func savedDirLabel() string { return savedPicturesDir() }

// version is set at build time: go build -ldflags "-X main.version=1.10.0".
var version = ""

var (
	launchedAtLogin bool
	afterUpdate     bool
)

func platformFlags() {
	flag.BoolVar(&launchedAtLogin, "login", false, "started by Windows at sign-in (keeps the window hidden)")
	flag.BoolVar(&afterUpdate, "updated", false, "started by the updater (wait for the old copy to quit)")
	flag.StringVar(&snapshotDir, "snapshot", "", "developer: save pictures of the window's tabs to this folder and exit")
	flag.BoolVar(&uninstall, "uninstall", false, "remove Wallpaper Rotator (Settings → Apps runs this)")
	flag.BoolVar(&cmdNextFlag, "next", false, "tell the running copy to show the next picture")
	flag.BoolVar(&cmdPrevFlag, "previous", false, "tell the running copy to go back to the previous picture")
}

func lockThread()   { runtime.LockOSThread() }
func unlockThread() { runtime.UnlockOSThread() }

func localAppData() string {
	if d, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0); err == nil {
		return d
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return d
	}
	return filepath.Join(home, "AppData", "Local")
}

// Everything lives in %LOCALAPPDATA%\WallpaperRotator (pictures are big, so not
// the roaming profile).
func appSupportDir() string { return filepath.Join(localAppData(), "WallpaperRotator") }
func appLogPath() string {
	return filepath.Join(localAppData(), "WallpaperRotator", "WallpaperRotator.log")
}

// picturesDir is the user's Pictures folder, wherever it really is (OneDrive moves it).
func picturesDir() string {
	if d, err := windows.KnownFolderPath(windows.FOLDERID_Pictures, 0); err == nil {
		return d
	}
	return filepath.Join(home, "Pictures")
}

func migrateLegacy() {}

// ---- single instance

var instanceMutex windows.Handle

// acquireSingleInstance takes a per-user named mutex; false if another copy has it.
// After an update the new copy waits (up to 20 s) for the old one to let go.
func acquireSingleInstance() bool {
	name := u16(`Local\` + bundleID)
	for i := 0; ; i++ {
		h, _, err := pCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(name)))
		if h != 0 && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			instanceMutex = windows.Handle(h)
			return true
		}
		if h != 0 {
			windows.CloseHandle(windows.Handle(h))
		}
		if !afterUpdate || i >= 100 {
			return false
		}
		sleepMillis(200)
	}
}

// ---- opening things

func shellOpen(target, args string) error {
	var a uintptr
	if args != "" {
		a = uintptr(unsafe.Pointer(u16(args)))
	}
	r, _, _ := pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(target))), a, 0, SW_SHOWNORMAL)
	if r <= 32 {
		return fmt.Errorf("couldn't open %s (error %d)", target, r)
	}
	return nil
}

func openURL(u string) {
	if err := shellOpen(u, ""); err != nil {
		log.Print(err)
	}
}

// revealFile opens the file's folder in File Explorer with the file selected.
func revealFile(path string) {
	withCOM(COINIT_APARTMENTTHREADED, func() {
		pidl, _, _ := pILCreateFromPathW.Call(uintptr(unsafe.Pointer(u16(path))))
		if pidl == 0 {
			_ = shellOpen(filepath.Dir(path), "")
			return
		}
		defer pILFree.Call(pidl)
		if hr, _, _ := pSHOpenFolderAndSelectItems.Call(pidl, 0, 0, 0); int32(hr) < 0 {
			_ = shellOpen(filepath.Dir(path), "")
		}
	})
}

// openImages opens the first picture in the default viewer (Photos), which can
// step through the others in the same folder.
func openImages(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	p := paths[0]
	// With no working viewer for the type (say the default app was uninstalled),
	// Windows shows "How do you want to open this file?", which then keeps
	// taking the foreground from our window. Use the web browser instead, and
	// File Explorer if there's no browser either.
	if _, ok := assocExecutable(filepath.Ext(p)); ok {
		return shellOpen(p, "")
	}
	if browser, ok := assocExecutable("https"); ok {
		log.Printf("no picture viewer for %s files; opening it in the web browser", filepath.Ext(p))
		return shellOpen(browser, `"`+p+`"`)
	}
	log.Printf("no picture viewer for %s files; showing it in File Explorer", filepath.Ext(p))
	revealFile(p)
	return nil
}

var pAssocQueryStringW = windows.NewLazySystemDLL("shlwapi.dll").NewProc("AssocQueryStringW")

// assocExecutable is the program Windows opens a file type (".jpg") or
// protocol ("https") with; false when there's none or it's gone.
func assocExecutable(assoc string) (string, bool) {
	const assocStrExecutable = 2
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	hr, _, _ := pAssocQueryStringW.Call(0, assocStrExecutable, uintptr(unsafe.Pointer(u16(assoc))), uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	exe := windows.UTF16ToString(buf)
	if int32(hr) < 0 || exe == "" || strings.EqualFold(filepath.Base(exe), "OpenWith.exe") {
		return "", false
	}
	if _, err := os.Stat(exe); err != nil {
		return "", false
	}
	return exe, true
}

// ---- tray menu pieces

var recentItems []*systray.MenuItem

// setupRecentMenu turns the "Recent Wallpapers" item into a submenu with one
// entry per recent picture (Windows menus can't show the Mac's picture grid;
// the window's Recent tab has the thumbnails).
func setupRecentMenu(a *App, label *systray.MenuItem) {
	for i := 0; i < recentCount; i++ {
		item := label.AddSubMenuItem("", "")
		item.Hide()
		recentItems = append(recentItems, item)
		go func(i int) {
			for range item.ClickedCh {
				if keyDown(0x10) { // Shift
					go a.ShowRecent(i)
				} else {
					go a.OpenRecentInPreview(i)
				}
			}
		}(i)
	}
	label.AddSeparator()
	more := label.AddSubMenuItem("Show All Recent…", "Open the Recent tab of the window")
	go func() {
		for range more.ClickedCh {
			showPane(paneRecent)
		}
	}()
}

func keyDown(vk int) bool {
	r, _, _ := pGetKeyState.Call(uintptr(vk))
	return int16(r) < 0
}

// showKeepAwake: Windows trays have no title next to the icon; the tooltip says it.
func showKeepAwake(bool) {}

// trayIcon is the icon for the tray and the menu, as a .ico (Windows needs ICO).
func trayIcon() []byte {
	return icoFromImages(renderIcon(16), renderIcon(20), renderIcon(24), renderIcon(32), renderIcon(48), renderIcon(64))
}

// ---- keychain: macOS only (the secret is in a file on every OS)

func keychainSet(account, secret string) error { return errors.New("no keychain on Windows") }
func keychainGet(account string) string        { return "" }
func keychainDelete(account string)            {}

// ---- start at login: HKCU\...\Run

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runValue = "WallpaperRotator"

type LoginStatus int

const (
	LoginOff LoginStatus = iota
	LoginOn
	LoginNeedsApproval // registered, but turned off in Task Manager → Startup apps
	LoginUnavailable
)

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

func loginCommand() string { return `"` + exePath() + `" --login` }

func loginStatus() LoginStatus {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return LoginOff
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runValue)
	if err != nil || v == "" {
		return LoginOff
	}
	// Task Manager's Startup apps switch: the first byte is 2 (or 6) when on, 3 when off.
	if a, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`, registry.QUERY_VALUE); err == nil {
		defer a.Close()
		if b, _, err := a.GetBinaryValue(runValue); err == nil && len(b) > 0 && b[0]&1 == 1 {
			return LoginNeedsApproval
		}
	}
	return LoginOn
}

func setLoginItem(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return k.SetStringValue(runValue, loginCommand())
}

// keepLoginPathCurrent points the Run entry at this copy if the app was moved.
func keepLoginPathCurrent() {
	if loginStatus() == LoginOff {
		return
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if v, _, _ := k.GetStringValue(runValue); !strings.EqualFold(v, loginCommand()) {
		_ = k.SetStringValue(runValue, loginCommand())
	}
}

func openLoginItemsSettings() { openURL("ms-settings:startupapps") }

// ---- time zone: Windows names → IANA (for the city and weather)

// localTZ is the IANA name of the PC's time zone, e.g. "Asia/Kuwait".
func localTZ() string {
	var tzi [432]byte // DYNAMIC_TIME_ZONE_INFORMATION
	pGetDynamicTimeZoneInformation.Call(uintptr(unsafe.Pointer(&tzi[0])))
	// TimeZoneKeyName: WCHAR[128] after Bias(4)+StandardName(64)+StandardDate(16)+StandardBias(4)+DaylightName(64)+DaylightDate(16)+DaylightBias(4)
	key := windows.UTF16ToString((*[128]uint16)(unsafe.Pointer(&tzi[172]))[:])
	if z := windowsZonesByRegion[key+"|"+userRegion()]; z != "" {
		return z
	}
	return windowsZones[key]
}

// userRegion is the two-letter country set in Windows' region settings, e.g. "KW".
var pGetUserDefaultGeoName = kernel32.NewProc("GetUserDefaultGeoName")

func userRegion() string {
	p := pGetUserDefaultGeoName
	if p.Find() != nil {
		return ""
	}
	buf := make([]uint16, 16)
	if n, _, _ := p.Call(uintptr(unsafe.Pointer(&buf[0])), 16); n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func quitApp() { systray.Quit() }

// menuHeaderAction: "Open Wallpaper Rotator" opens the window on the current picture.
func menuHeaderAction() { showMain() }

// startupDelay: when Windows starts the app at sign-in, wait a little before
// the first download, so sign-in itself stays quick.
func startupDelay() time.Duration {
	if launchedAtLogin {
		return 45 * time.Second
	}
	return 0
}

var pausedIcon struct {
	sync.Mutex
	shown, set bool
}

// showPausedIcon puts a small pause mark on the tray icon while changes are on
// hold (paused by hand, or locked / energy saver / metered).
func showPausedIcon(paused bool) {
	pausedIcon.Lock()
	defer pausedIcon.Unlock()
	if pausedIcon.set && pausedIcon.shown == paused {
		return
	}
	pausedIcon.shown, pausedIcon.set = paused, true
	if paused {
		systray.SetIcon(icoFromImages(pausedMark(renderIcon(16)), pausedMark(renderIcon(20)), pausedMark(renderIcon(24)),
			pausedMark(renderIcon(32)), pausedMark(renderIcon(48)), pausedMark(renderIcon(64))))
	} else {
		systray.SetIcon(trayIcon())
	}
}

var pShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")

// notify shows a Windows notification from the tray icon. The icon belongs to the
// systray library, so it's found by that library's window class and icon number.
func notify(title, text string) {
	log.Printf("notification: %s: %s", title, text)
	h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16("SystrayClass"))), 0)
	for h != 0 { // another program may use the same library
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
		if pid == windows.GetCurrentProcessId() {
			break
		}
		h, _, _ = pFindWindowExW.Call(0, h, uintptr(unsafe.Pointer(u16("SystrayClass"))), 0)
	}
	if h == 0 {
		return
	}
	n := struct { // NOTIFYICONDATAW
		size             uint32
		wnd              uintptr
		id, flags, msg   uint32
		icon             uintptr
		tip              [128]uint16
		state, stateMask uint32
		info             [256]uint16
		version          uint32
		infoTitle        [64]uint16
		infoFlags        uint32
		guid             windows.GUID
		balloonIcon      uintptr
	}{wnd: h, id: systrayIconID}
	const nimModify, nifInfo, niifWarning = 1, 0x10, 2
	n.size, n.flags, n.infoFlags = uint32(unsafe.Sizeof(n)), nifInfo, niifWarning
	copy(n.info[:len(n.info)-1], windows.StringToUTF16(clipWords(text, 250)))
	copy(n.infoTitle[:len(n.infoTitle)-1], windows.StringToUTF16(clipWords(title, 60)))
	if r, _, err := pShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&n))); r == 0 {
		log.Print("notification: ", err)
	}
}

const systrayIconID = 100
