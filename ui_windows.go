package main

import (
	"encoding/binary"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
)

// All windows (Settings, the info box and a hidden control window) live on one
// OS thread with its own message loop. Other goroutines hand work to it with uiDo.

// theApp receives actions from the window.
var theApp *App

const (
	controlClass = "WallpaperRotatorControl"
	wmRun        = WM_APP + 1 // run queued functions
	wmTimeChange = 0x001E
)

var ui struct {
	once              sync.Once
	ready             chan struct{}
	mu                sync.Mutex
	queue             []func()
	control           windows.HWND
	msgShow           uint32 // registered: a second copy asks us to show the window
	threadID          atomic.Uint32
	msgQuit           uint32 // registered: the uninstaller asks us to quit
	msgCommand        uint32 // registered: --next / --previous from another copy
	msgTaskbarCreated uint32
}

// uiDo runs f on the UI thread (soon, without waiting).
func uiDo(f func()) {
	ensureUI()
	ui.mu.Lock()
	ui.queue = append(ui.queue, f)
	ui.mu.Unlock()
	postMessage(ui.control, wmRun, 0, 0)
}

// uiCall runs f on the UI thread and waits for it.
func uiCall(f func()) {
	if windows.GetCurrentThreadId() == ui.threadID.Load() {
		f() // already on the UI thread: queueing would wait forever
		return
	}
	done := make(chan struct{})
	uiDo(func() { f(); close(done) })
	<-done
}

func ensureUI() {
	ui.once.Do(func() {
		ui.ready = make(chan struct{})
		go uiThread()
		<-ui.ready
	})
}

func uiThread() {
	lockThread()
	hr, _, _ := pCoInitializeEx.Call(0, COINIT_APARTMENTTHREADED)
	_ = hr
	icc := INITCOMMONCONTROLSEX{Size: 8, ICC: 0x4 | 0x8 | 0x10 | 0x4000 | 0x8000} // bar, tab, ... standard, link
	pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	ui.msgShow = registerMessage("WallpaperRotator.Show")
	ui.msgQuit = registerMessage("WallpaperRotator.Quit")
	ui.msgCommand = registerMessage("WallpaperRotator.Command")
	ui.msgTaskbarCreated = registerMessage("TaskbarCreated")
	if err := registerClass(controlClass, windowProc(controlProc), loadCursor(IDC_ARROW), 0); err != nil {
		log.Print("UI: ", err)
	}
	// A real (never shown) top-level window, so it hears about sign-out and shutdown too.
	ui.threadID.Store(windows.GetCurrentThreadId())
	ui.control = createWindow(WS_EX_TOOLWINDOW, controlClass, appName, WS_POPUP, 0, 0, 0, 0, 0, 0)
	if ui.control == 0 {
		log.Print("UI: couldn't create the control window; the window and info box won't work")
	}
	registerPowerNotifications(ui.control)
	registerHotkeys(ui.control)

	close(ui.ready)

	var m MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		if sw := settingsWin.hwnd; sw != 0 {
			// Ctrl+Tab / Ctrl+Shift+Tab switch tabs, as in other Windows dialogs.
			const vkTab, vkControl, vkShift, gaRoot = 0x09, 0x11, 0x10, 2
			if m.Message == WM_KEYDOWN && m.WParam == vkTab && keyDown(vkControl) {
				if root, _, _ := pGetAncestor.Call(uintptr(m.Hwnd), gaRoot); windows.HWND(root) == sw {
					step := 1
					if keyDown(vkShift) {
						step = -1
					}
					settingsWin.cyclePane(step)
					continue
				}
			}
			if r, _, _ := pIsDialogMessageW.Call(uintptr(sw), uintptr(unsafe.Pointer(&m))); r != 0 {
				continue
			}
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func registerMessage(name string) uint32 {
	r, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(u16(name))))
	return uint32(r)
}

func controlProc(h windows.HWND, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case wmRun:
		ui.mu.Lock()
		q := ui.queue
		ui.queue = nil
		ui.mu.Unlock()
		for _, f := range q {
			f()
		}
		return 0
	case WM_POWERBROADCAST:
		const pbtPowerSettingChange, pbtResumeAutomatic = 0x8013, 0x12
		switch w {
		case pbtPowerSettingChange:
			powerSettingChanged(l)
		case pbtResumeAutomatic:
			theInfoBoxWin.redraw()
		}
		return 1
	case WM_WTSSESSION_CHANGE:
		sessionChanged(w)
		return 0
	case wmTimeChange: // the clock was set, or the time zone changed
		theInfoBoxWin.redraw()
		return 0
	case WM_DISPLAYCHANGE, WM_SETTINGCHANGE, WM_DPICHANGED: // resolution, scale, work area
		theInfoBoxWin.place() // redraws are coalesced, so bursts cost one
		return 0
	case WM_QUERYENDSESSION:
		return 1
	case WM_ENDSESSION:
		if w != 0 {
			setQuitReason(describeEndSession(l))
			logQuit("")
		}
		return 0
	}
	if msg == wmHotkey || (msg == ui.msgCommand && msg != 0) { // a hotkey, or --next / --previous
		switch w {
		case cmdNext:
			act((*App).Next)
		case cmdPrevious:
			act((*App).Previous)
		}
		return 0
	}
	if msg == ui.msgQuit && msg != 0 { // the uninstaller
		act(func(a *App) { a.Quit("asked to quit by the uninstaller") })
		return 0
	}
	if msg == ui.msgShow && msg != 0 {
		showPane(paneNow)
		return 0
	}
	if msg == ui.msgTaskbarCreated && msg != 0 {
		theInfoBoxWin.reattach() // Explorer restarted: the desktop windows are new
		return 0
	}
	return defWindowProc(h, msg, w, l)
}

// ---- the API the shared code uses (settings_darwin.go on macOS)

// settingsInit prepares the window; it opens now unless Windows started the app at sign-in.
func settingsInit(sourceLabels, intervalLabels []string) {
	cleanUpdateLeftovers()
	if !runningFromTemp() {
		keepLoginPathCurrent()
	}
	registerRestart()
	registerUninstallEntry()
	go ensureStartMenuShortcut()
	if a := theApp; a != nil {
		a.mu.Lock()
		shown := a.cfg.TrayIconShown
		a.mu.Unlock()
		if !shown {
			showTrayIconOnce(func() { a.update(func(c *Config) { c.TrayIconShown = true }) })
		}
	}
	if a := theApp; a != nil {
		a.mu.Lock()
		c := a.cfg
		a.mu.Unlock()
		infoBoxLookChanged(c)
	}
	uiCall(func() { settingsWin.init(sourceLabels, intervalLabels) })
	systray.SetOnTapped(func() { showPane(paneNow) })
	if launchedAtLogin {
		log.Print("started at sign-in; the window stays hidden")
	} else {
		log.Print("started by the user; showing the window")
		showPane(paneNow)
	}
}

func showSettings() { showPane(-1) }
func showMain()     { showPane(paneNow) }

func showPane(p int) { uiDo(func() { settingsWin.show(p) }) }

// settingsSetPresence: on Windows the tray icon always stays (there's no Dock).
func settingsSetPresence(menuBar, dock bool) {}

// watchLaunch: how the app was started comes from the --login flag on Windows.
func watchLaunch() {}

func settingsSetStatus(title, credit, imagePath string, hasImage, busy, canGoBack bool) {
	settingsWin.loadThumb(imagePath)
	uiDo(func() {
		s := &settingsWin.state
		s.title, s.credit, s.hasImage, s.busy, s.canGoBack = title, credit, hasImage, busy, canGoBack
		settingsWin.apply()
	})
}

func settingsSetState(intervalIndex int, weights []int, paused bool, login LoginStatus, keepRunning bool, note string) {
	w := append([]int(nil), weights...)
	keepAwake, infoBox, custom, opacity, drives := false, false, false, 1.0, ""
	if a := theApp; a != nil {
		a.mu.Lock()
		keepAwake, infoBox, custom = a.cfg.KeepAwake, a.cfg.InfoBox, a.cfg.ImageFolder != ""
		opacity, drives = infoLook{opacity: a.cfg.InfoBoxOpacity}.clamped().opacity, a.cfg.InfoBoxDrives
		a.mu.Unlock()
	}
	folder := filepath.Dir(imagesDir())
	away := ""
	if dir, gone := chosenImageFolder(); gone {
		away = dir
	}
	uiDo(func() {
		s := &settingsWin.state
		s.interval, s.weights, s.paused, s.login, s.keepRunning, s.note = intervalIndex, w, paused, login, keepRunning, note
		s.keepAwake, s.infoBox = keepAwake, infoBox
		s.folderAway = away
		s.folder, s.customFolder, s.infoOpacity, s.infoDrives = folder, custom, opacity, drives
		settingsWin.apply()
	})
}

// settingsSetPrayers ticks the General tab's prayer times box.
func settingsSetPrayers(on bool) {
	uiDo(func() {
		settingsWin.state.prayers = on
		settingsWin.apply()
	})
}

func settingsSetDeviantArt(id string, hasSecret, skipAI bool, status string) {
	uiDo(func() {
		s := &settingsWin.state
		s.daID, s.daHasSecret, s.daSkipAI, s.daStatus = id, hasSecret, skipAI, status
		settingsWin.apply()
	})
}

func settingsSetDeviantStatus(status string) {
	uiDo(func() { settingsWin.state.daStatus = status; settingsWin.apply() })
}

// setRecentGrid shows these pictures (newest first) in the tray submenu and the Recent tab.
func setRecentGrid(paths, titles []string) {
	for i, item := range recentItems {
		if i < len(paths) {
			item.SetTitle(menuTitle(titles[i], 60))
			item.Show()
		} else {
			item.Hide()
		}
	}
	settingsWin.loadRecent(paths, titles)
}

// menuTitle shortens a title for a menu and escapes "&" (menus treat it as a shortcut marker).
func menuTitle(s string, n int) string { return strings.ReplaceAll(trunc(s, n), "&", "&&") }

func askRunningInstanceToShowSettings() {
	h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16(controlClass))), 0)
	if h == 0 {
		return
	}
	pAllowSetForegroundWindow.Call(^uintptr(0)) // ASFW_ANY: let it come to the front
	postMessage(windows.HWND(h), registerMessage("WallpaperRotator.Show"), 0, 0)
}

// appVersion is the version stamped in at build time, or "0" for a dev build.
func appVersion() string {
	if version != "" {
		return version
	}
	return "0"
}

func bundlePath() string { return exePath() }

// ---- alerts

// alert shows a modal message from a background goroutine and returns the
// 1-based index of the button pressed.
// alertMu shows alerts one at a time (two at once would fight over their owner window).
var alertMu sync.Mutex

func alert(title, message string, buttons ...string) int {
	alertMu.Lock()
	defer alertMu.Unlock()
	if len(buttons) == 0 {
		buttons = []string{"OK"}
	}
	lockThread()
	defer unlockThread()
	owner := settingsWin.visibleHandle()
	if pTaskDialogIndirect.Find() == nil {
		if r, ok := taskDialog(owner, title, message, buttons); ok {
			return r
		}
	}
	// Without Common Controls 6 (no manifest): a plain message box.
	const mbOK, mbOKCancel, mbYesNoCancel, mbIconInfo, mbSetForeground = 0, 1, 3, 0x40, 0x10000
	style, text := uintptr(mbOK), message
	switch len(buttons) {
	case 2:
		style = mbOKCancel
		text += "\n\nOK: " + buttons[0] + "    Cancel: " + buttons[1]
	case 3:
		style = mbYesNoCancel
		text += "\n\nYes: " + buttons[0] + "    No: " + buttons[1] + "    Cancel: " + buttons[2]
	}
	r, _, _ := pMessageBoxW.Call(uintptr(owner), uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), style|mbIconInfo|mbSetForeground)
	switch r {
	case 1, 6: // IDOK, IDYES
		return 1
	case 7: // IDNO
		return 2
	case 2: // IDCANCEL
		return len(buttons)
	}
	return len(buttons)
}

// taskDialog shows a TaskDialog with custom buttons. TASKDIALOGCONFIG is
// declared with 1-byte packing, so it's laid out by hand.
func taskDialog(owner windows.HWND, title, message string, buttons []string) (int, bool) {
	btns := make([]byte, 12*len(buttons))
	texts := make([]*uint16, len(buttons))
	for i, b := range buttons {
		texts[i] = u16(b)
		binary.LittleEndian.PutUint32(btns[12*i:], uint32(100+i))
		binary.LittleEndian.PutUint64(btns[12*i+4:], uint64(uintptr(unsafe.Pointer(texts[i]))))
	}
	appTitle, main, content := u16(appName), u16(title), u16(message)
	var cfg [160]byte
	put32 := func(off int, v uint32) { binary.LittleEndian.PutUint32(cfg[off:], v) }
	put64 := func(off int, v uintptr) { binary.LittleEndian.PutUint64(cfg[off:], uint64(v)) }
	const tdfAllowCancel, tdfPositionRelative, tdfSizeToContent = 0x8, 0x1000, 0x1000000
	put32(0, 160)
	put64(4, uintptr(owner))
	put64(12, uintptr(moduleHandle()))
	flags := uint32(tdfSizeToContent)
	if owner != 0 {
		flags |= tdfPositionRelative
	}
	if len(buttons) > 1 {
		flags |= tdfAllowCancel
	}
	put32(20, flags)
	put64(28, uintptr(unsafe.Pointer(appTitle)))
	put64(36, 1) // main icon: the exe's icon resource 1 (needs TDF_USE_HICON_MAIN off: resource id)
	put64(44, uintptr(unsafe.Pointer(main)))
	put64(52, uintptr(unsafe.Pointer(content)))
	put32(60, uint32(len(buttons)))
	put64(64, uintptr(unsafe.Pointer(&btns[0])))
	put32(72, 100) // default: the first button
	var pressed int32
	hr, _, _ := pTaskDialogIndirect.Call(uintptr(unsafe.Pointer(&cfg[0])), uintptr(unsafe.Pointer(&pressed)), 0, 0)
	// cfg and btns hold these only as integers, so keep them alive through the call.
	runtime.KeepAlive(texts)
	runtime.KeepAlive(btns)
	runtime.KeepAlive(appTitle)
	runtime.KeepAlive(main)
	runtime.KeepAlive(content)
	if int32(hr) < 0 {
		return 0, false
	}
	if pressed >= 100 && int(pressed) < 100+len(buttons) {
		return int(pressed) - 99, true
	}
	return len(buttons), true // closed or Esc: the last button (Cancel / Later)
}

// pickFolder shows the folder picker; "" if cancelled. Runs on the UI thread.
func pickFolder(owner windows.HWND, title string) string {
	type browseInfo struct {
		Owner       windows.HWND
		Root        uintptr
		DisplayName *uint16
		Title       *uint16
		Flags       uint32
		Callback    uintptr
		LParam      uintptr
		Image       int32
	}
	name := make([]uint16, windows.MAX_PATH)
	const bifReturnOnlyFSDirs, bifNewDialogStyle = 0x1, 0x40
	bi := browseInfo{Owner: owner, DisplayName: &name[0], Title: u16(title), Flags: bifReturnOnlyFSDirs | bifNewDialogStyle}
	pidl, _, _ := shell32.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(pidl)
	path := make([]uint16, windows.MAX_PATH)
	if r, _, _ := shell32.NewProc("SHGetPathFromIDListW").Call(pidl, uintptr(unsafe.Pointer(&path[0]))); r == 0 {
		return ""
	}
	return windows.UTF16ToString(path)
}

// showSourceHealth shows which sources are resting after errors (Sources tab).
func showSourceHealth(text string) {
	uiDo(func() {
		settingsWin.state.health = text
		settingsWin.apply()
	})
}

// Commands from hotkeys and from --next / --previous (the hotkey IDs double as codes).
const (
	cmdNext     = 1
	cmdPrevious = 2
	wmHotkey    = 0x0312
)

var pRegisterHotKey = user32.NewProc("RegisterHotKey")

// hotkeyNames are the shortcuts in use, shown on the General tab.
var hotkeyNames struct {
	sync.Mutex
	next, previous string
}

// registerHotkeys: next and previous picture from anywhere. Each takes the first
// combination no other program holds (PowerToys and PC makers' tools often
// take Win+Alt+arrows).
func registerHotkeys(h windows.HWND) {
	const modAlt, modCtrl, modWin, modNoRepeat = 0x1, 0x2, 0x8, 0x4000
	const vkPrior, vkNext, vkLeft, vkRight = 0x21, 0x22, 0x25, 0x27
	type combo struct {
		mod, vk uintptr
		name    string
	}
	try := func(id uintptr, combos []combo) string {
		for _, c := range combos {
			if r, _, _ := pRegisterHotKey.Call(uintptr(h), id, c.mod|modNoRepeat, c.vk); r != 0 {
				return c.name
			}
		}
		log.Printf("no free shortcut for %s", map[uintptr]string{cmdNext: "Next", cmdPrevious: "Previous"}[id])
		return ""
	}
	next := try(cmdNext, []combo{{modWin | modAlt, vkRight, "Win+Alt+→"}, {modWin | modAlt, vkNext, "Win+Alt+Page Down"}, {modCtrl | modWin | modAlt, vkRight, "Ctrl+Win+Alt+→"}})
	prev := try(cmdPrevious, []combo{{modWin | modAlt, vkLeft, "Win+Alt+←"}, {modWin | modAlt, vkPrior, "Win+Alt+Page Up"}, {modCtrl | modWin | modAlt, vkLeft, "Ctrl+Win+Alt+←"}})
	hotkeyNames.Lock()
	hotkeyNames.next, hotkeyNames.previous = next, prev
	hotkeyNames.Unlock()
	log.Printf("shortcuts: next %q, previous %q", next, prev)
}

// hotkeyText describes the shortcuts for the window.
func hotkeyText() string {
	hotkeyNames.Lock()
	defer hotkeyNames.Unlock()
	var parts []string
	if hotkeyNames.next != "" {
		parts = append(parts, hotkeyNames.next+" next picture")
	}
	if hotkeyNames.previous != "" {
		parts = append(parts, hotkeyNames.previous+" previous")
	}
	if len(parts) == 0 {
		return ""
	}
	return "Shortcuts: " + strings.Join(parts, ", ")
}

// sendCommand asks the running copy to do cmd; false if none is running.
func sendCommand(cmd uintptr) bool {
	h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16(controlClass))), 0)
	if h == 0 {
		return false
	}
	postMessage(windows.HWND(h), registerMessage("WallpaperRotator.Command"), cmd, 0)
	return true
}

// showDescription shows a few lines about the current picture (Now Showing).
func showDescription(text string) {
	uiDo(func() {
		settingsWin.state.description = text
		settingsWin.apply()
	})
}
