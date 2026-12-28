package main

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

// The app's window: tabs for the current picture, recent pictures, sources,
// DeviantArt and general options. It mirrors the macOS window (settings_darwin.m),
// plus a Recent tab for the picture grid the Mac shows in its menu.

const (
	paneNow = iota
	paneRecent
	paneSources
	paneDeviant
	paneGeneral
)

var paneNames = []string{"Now Showing", "Recent", "Sources", "DeviantArt", "General"}

// pivotWidths are the tabs' widths in DIPs.
var pivotWidths = []int{104, 70, 76, 90, 76}

var weightNames = []string{"Off", "Rarely", "Sometimes", "Normal", "Often", "Very often"}

const settingsClass = "WallpaperRotatorWindow"

// Control IDs.
const (
	idTab = 100 + iota
	idThumb
	idTitle
	idCredit
	idPrev
	idNext
	idBan
	idOpen
	idSave
	idPause
	idNote
	idRecentHint
	idIntervalLabel
	idInterval
	idWeightsHeader
	idDAHelp
	idDAID
	idDASecret
	idDAConnect
	idDAStatus
	idDASkipAI
	idDARemove
	idLogin
	idKeepRunning
	idKeepAwake
	idSep1
	idInfoBox
	idInfoHelp
	idSep2
	idUpdates
	idVersion
	idOpenLog
	idFolderLabel
	idFolderChange
	idFolderDefault
	idSep3
	idHealth
	idInfoMove
	idInfoReset
	idInfoDrives
	idPrayers
	idHotkeys
	idDesc
	idInfoOpacityLabel
	idInfoOpacity
	idInfoOpacityHint
)

const (
	idRecent0      = 200 // 9 thumbnails
	idPivot0       = 300 // the tabs
	idRecentLabel0 = 220 // 9 captions
	idSrcName0     = 240
	idSrcSlider0   = 260
	idSrcValue0    = 280
)

const (
	thumbW, thumbH = 440, 248 // the current picture, in DIPs
	winW           = 500      // client size in DIPs
	winH           = 566
)

type fontKind int

const (
	fontNormal fontKind = iota
	fontHeader
	fontTitle
)

// ctl is one child control and where it goes, in DIPs.
type ctl struct {
	hwnd       windows.HWND
	class      string
	id         int
	pane       int // -1 = every pane
	x, y, w, h int
	font       fontKind
	gray       bool // secondary text colour
	orange     bool // notes
}

type settingsState struct {
	title, credit             string
	hasImage, busy, canGoBack bool
	interval                  int
	weights                   []int
	paused, keepRunning       bool
	keepAwake, infoBox        bool
	prayers                   bool // prayer times in the info box
	login                     LoginStatus
	note                      string
	daID, daStatus            string
	daHasSecret, daSkipAI     bool
	folder                    string // where pictures are kept now
	customFolder              bool
	folderAway                string // the chosen folder, while its drive is missing
	health                    string // sources resting after errors
	description               string // about the current picture
	infoOpacity               float64
	infoDrives                string // see Config.InfoBoxDrives
}

type thumbBitmap struct {
	src   image.Image // decoded small copy, kept to redraw at a new size
	ready *image.RGBA // already scaled to the control (made off the UI thread)
	bmp   windows.Handle
	w     int
	h     int
}

type settingsWindow struct {
	mu sync.Mutex // guards thumbPath, recentPaths and recentCache (used from other goroutines)

	hwnd                         windows.HWND
	sourceLabels, intervalLabels []string
	ctls                         []*ctl
	byID                         map[int]*ctl
	pane, lastSettingsPane       int
	dpi                          int
	fonts                        [3]windows.Handle
	bgBrush                      windows.Handle
	theme                        uiTheme
	state                        settingsState

	thumbPath   string
	thumb       thumbBitmap
	recentPaths []string
	recentTitle []string
	recent      [recentCount]thumbBitmap
	recentCache map[string]image.Image
	recentGen   int // newest loadRecent call; older ones are dropped
	// the latest Recent list, and whether the Recent tab is on screen (both under mu)
	pendingPaths, pendingTitles []string
	recentShowing               bool
	sentWeights                 map[int]int
	shown                       atomic.Uintptr // hwnd, readable from any goroutine (alert's owner)
	dpiNow                      atomic.Int32   // the window's DPI, for scaling thumbnails off the UI thread
	tileCols                    atomic.Uint64  // theme tile and background colours, for thumbnails made off the UI thread
}

var settingsWin = &settingsWindow{
	lastSettingsPane: paneSources,
	recentCache:      map[string]image.Image{},
	sentWeights:      map[int]int{},
	state:            settingsState{title: "Starting…", interval: -1},
}

var settingsProcPtr uintptr

func (sw *settingsWindow) init(sourceLabels, intervalLabels []string) {
	sw.sourceLabels, sw.intervalLabels = sourceLabels, intervalLabels
	settingsProcPtr = windowProc(sw.proc)
	if err := registerClass(settingsClass, settingsProcPtr, loadCursor(IDC_ARROW), 0); err != nil {
		log.Print("window class: ", err)
	}
}

func (sw *settingsWindow) visibleHandle() windows.HWND {
	h := windows.HWND(sw.shown.Load())
	if h == 0 {
		return 0
	}
	if v, _, _ := pIsWindowVisible.Call(uintptr(h)); v == 0 {
		return 0
	}
	return h
}

// ---- building

func (sw *settingsWindow) add(pane int, class, text string, style uint32, exStyle uint32, id, x, y, w, h int) *ctl {
	c := &ctl{id: id, class: class, pane: pane, x: x, y: y, w: w, h: h}
	c.hwnd = createWindow(exStyle, class, text, WS_CHILD|style, 0, 0, 0, 0, sw.hwnd, uintptr(id))
	sw.ctls = append(sw.ctls, c)
	sw.byID[id] = c
	return c
}

func (sw *settingsWindow) label(pane, id int, text string, x, y, w, h int) *ctl {
	return sw.add(pane, "STATIC", text, SS_LEFT|SS_NOPREFIX, 0, id, x, y, w, h)
}

func (sw *settingsWindow) button(pane, id int, text string, x, y, w, h int) *ctl {
	return sw.add(pane, "BUTTON", text, BS_PUSHBUTTON|WS_TABSTOP, 0, id, x, y, w, h)
}

// checkLabel is added to a checkbox's ID for its text label.
const checkLabel = 1000

// checkbox is a box plus a separate clickable label: a themed checkbox draws its
// own text in black even in dark mode, so the text is a label we can colour.
// The box keeps the text as its accessible name (screen readers announce it).
func (sw *settingsWindow) checkbox(pane, id int, text string, x, y, w, h int) *ctl {
	return sw.checkboxStyle(pane, id, text, BS_AUTOCHECKBOX, x, y, w, h)
}

func (sw *settingsWindow) checkboxStyle(pane, id int, text string, style uint32, x, y, w, h int) *ctl {
	box := sw.add(pane, "BUTTON", text, style|WS_TABSTOP, 0, id, x, y+(h-20)/2, 16, 20) // just the box
	sw.add(pane, "STATIC", text, SS_LEFT|SS_NOPREFIX|SS_NOTIFY, 0, id+checkLabel, x+22, y+(h-20)/2+1, w-22, 20)
	return box
}

func (sw *settingsWindow) build() {
	sw.byID = map[int]*ctl{}
	style := uint32(WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX | WS_CLIPCHILDREN)
	sw.hwnd = createWindow(WS_EX_CONTROLPARENT|WS_EX_APPWINDOW, settingsClass, appName, style,
		-0x80000000, -0x80000000, 600, 600, 0, 0) // CW_USEDEFAULT
	if sw.hwnd == 0 {
		log.Print("couldn't create the window")
		return
	}
	sw.shown.Store(uintptr(sw.hwnd))
	sw.dpi = dpiFor(sw.hwnd)
	sw.dpiNow.Store(int32(sw.dpi))

	// Pivot-style tabs (as in Windows 11 Settings): text with an accent underline
	// under the selected one. Ctrl+Tab and Ctrl+Shift+Tab switch them.
	px := 22
	for i, n := range paneNames {
		w := pivotWidths[i]
		sw.add(-1, "BUTTON", n, 0xB /*BS_OWNERDRAW*/ |WS_TABSTOP, 0, idPivot0+i, px, 8, w, 34)
		px += w + 4
	}

	const L, inner = 30, 440
	// ---- Now Showing
	sw.add(paneNow, "STATIC", "", SS_OWNERDRAW|SS_NOTIFY, 0, idThumb, L, 50, thumbW, thumbH)
	sw.label(paneNow, idTitle, "", L, 306, inner, 42).font = fontTitle
	c := sw.label(paneNow, idCredit, "", L, 348, inner, 20)
	c.gray = true
	// & marks each button's Alt-key shortcut (underlined while Alt is held).
	// a few lines about the picture, when the source has them
	sw.add(paneNow, "STATIC", "", SS_LEFT|SS_NOPREFIX|0x2000 /*SS_EDITCONTROL: wrap like an edit box*/, 0, idDesc, L, 370, inner, 54).gray = true
	sw.button(paneNow, idPrev, "◀  &Previous", L, 426, 104, 30)
	sw.add(paneNow, "BUTTON", "&Next  ▶", BS_DEFPUSHBUTTON|WS_TABSTOP, 0, idNext, L+110, 426, 104, 30)
	sw.button(paneNow, idBan, "Never &Show This Again", L+220, 426, 170, 30)
	sw.button(paneNow, idOpen, "&Open Image Page", L, 462, 140, 30)
	sw.button(paneNow, idSave, "Save to Pi&ctures", L+146, 462, 140, 30)
	sw.checkbox(paneNow, idPause, "Pause automatic changes", L, 500, 300, 22)
	sw.label(paneNow, idNote, "", L, 524, inner, 34).orange = true

	// ---- Recent
	sw.label(paneRecent, idRecentHint, "Your last nine wallpapers, newest first. Click one to see it full size; right-click it to put it back on the desktop.", L, 50, inner, 36).gray = true
	for i := 0; i < recentCount; i++ {
		col, row := i%3, i/3
		x, y := L+col*150, 92+row*138
		sw.add(paneRecent, "STATIC", "", SS_OWNERDRAW|SS_NOTIFY, 0, idRecent0+i, x, y, 140, 98)
		cap := sw.add(paneRecent, "STATIC", "", SS_LEFT|SS_NOPREFIX|SS_ENDELLIPSIS, 0, idRecentLabel0+i, x, y+102, 140, 32)
		cap.gray = true
	}

	// ---- Sources
	sw.label(paneSources, idIntervalLabel, "Change every", L, 56, 100, 22)
	combo := sw.add(paneSources, "COMBOBOX", "", CBS_DROPDOWNLIST|WS_TABSTOP|0x00200000 /*WS_VSCROLL*/, 0, idInterval, L+110, 52, 150, 300)
	for _, s := range sw.intervalLabels {
		sendMessage(combo.hwnd, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(u16(s))))
	}
	sw.label(paneSources, idWeightsHeader, "How often each source appears", L, 96, inner, 22).font = fontHeader
	for i, name := range sw.sourceLabels {
		y := 126 + i*32
		sw.label(paneSources, idSrcName0+i, name, L, y+5, 236, 22)
		sl := sw.add(paneSources, "msctls_trackbar32", "", TBS_AUTOTICKS|WS_TABSTOP, 0, idSrcSlider0+i, L+240, y, 130, 30)
		sendMessage(sl.hwnd, TBM_SETRANGE, 1, uintptr(5<<16))
		sendMessage(sl.hwnd, TBM_SETPAGESIZE, 0, 1)
		sw.label(paneSources, idSrcValue0+i, "", L+374, y+5, 70, 22).gray = true
	}
	// Sources resting after an error (an API that changed, a used-up daily key).
	sw.label(paneSources, idHealth, "", L, 126+len(sw.sourceLabels)*32+2, inner, 34).orange = true

	// ---- DeviantArt
	sw.label(paneDeviant, idDAHelp, "Art on DeviantArt belongs to its artists (not public domain). Get free keys at "+
		"deviantart.com/developers → Register Application (Client type: Confidential). You enter them once per PC.",
		L, 52, inner, 54).gray = true
	id := sw.add(paneDeviant, "EDIT", "", ES_AUTOHSCROLL|WS_TABSTOP, WS_EX_CLIENTEDGE, idDAID, L, 114, 130, 26)
	sendMessage(id.hwnd, EM_SETCUEBANNER, 0, uintptr(unsafe.Pointer(u16("Client ID"))))
	sw.add(paneDeviant, "EDIT", "", ES_AUTOHSCROLL|ES_PASSWORD|WS_TABSTOP, WS_EX_CLIENTEDGE, idDASecret, L+136, 114, 200, 26)
	sw.button(paneDeviant, idDAConnect, "Connect", L+342, 112, 98, 30)
	sw.label(paneDeviant, idDAStatus, "", L, 150, inner, 40).gray = true
	sw.checkbox(paneDeviant, idDASkipAI, "Skip AI-generated DeviantArt art", L, 194, 320, 22)
	sw.button(paneDeviant, idDARemove, "Remove Keys…", L, 226, 130, 30)

	// ---- General
	// Not automatic: the app decides the next state (off → on; on or blocked → see SetLogin).
	sw.checkboxStyle(paneGeneral, idLogin, "Start Wallpaper Rotator when I sign in", 0x5 /*BS_3STATE*/, L, 54, inner, 22)
	sw.checkbox(paneGeneral, idKeepRunning, "Keep changing on energy saver and metered connections", L, 82, inner, 22)
	sw.checkbox(paneGeneral, idKeepAwake, "Keep the screen on (don't let the display or the PC sleep)", L, 110, inner, 22)
	sw.add(paneGeneral, "STATIC", "", SS_OWNERDRAW, 0, idSep1, L, 144, inner, 2)
	sw.checkbox(paneGeneral, idInfoBox, "Show the info box on the desktop", L, 156, inner, 22)
	sw.label(paneGeneral, idInfoHelp, "A clock, weather, world times, the month, market moves from heat.sala.company "+
		"and this PC, on the main display. Other windows stay on top.", L, 182, inner, 40).gray = true
	sw.button(paneGeneral, idInfoMove, "Move or Resize…", L, 226, 130, 30)
	sw.button(paneGeneral, idInfoReset, "Reset", L+136, 226, 76, 30)
	sw.button(paneGeneral, idInfoDrives, "Drives…", L+218, 226, 90, 30)
	sw.checkbox(paneGeneral, idPrayers, "Prayer times", L+320, 230, inner-320, 22)
	sw.label(paneGeneral, idInfoOpacityLabel, "Opacity", L, 266, 70, 22)
	op := sw.add(paneGeneral, "msctls_trackbar32", "", TBS_AUTOTICKS|WS_TABSTOP, 0, idInfoOpacity, L+70, 262, 250, 30)
	sendMessage(op.hwnd, TBM_SETRANGE, 1, uintptr(opacitySteps<<16))
	sendMessage(op.hwnd, TBM_SETPAGESIZE, 0, 1)
	sw.label(paneGeneral, idInfoOpacityHint, "", L+326, 266, 120, 22).gray = true
	sw.add(paneGeneral, "STATIC", "", SS_OWNERDRAW, 0, idSep2, L, 298, inner, 2)
	sw.label(paneGeneral, idFolderLabel, "", L, 310, inner, 36)
	sw.button(paneGeneral, idFolderChange, "Change…", L, 348, 110, 30)
	sw.button(paneGeneral, idFolderDefault, "Use Default", L+116, 348, 110, 30)
	sw.add(paneGeneral, "STATIC", "", SS_OWNERDRAW, 0, idSep3, L, 390, inner, 2)
	sw.button(paneGeneral, idUpdates, "Check for Updates…", L, 404, 150, 30)
	sw.button(paneGeneral, idOpenLog, "Open Log", L+156, 404, 100, 30)
	sw.label(paneGeneral, idVersion, "Wallpaper Rotator "+appVersion(), L, 444, inner, 22).gray = true
	sw.label(paneGeneral, idHotkeys, hotkeyText(), L, 468, inner, 22).gray = true

	sw.layout()
	sw.applyTheme()
	sw.selectPane(paneNow)
	sw.apply()
	sw.place()
}

// ---- fonts, colours and layout (DPI-aware)

func (sw *settingsWindow) px(v int) int32 { return int32((v*sw.dpi + 48) / 96) }

func (sw *settingsWindow) makeFonts() {
	for _, f := range sw.fonts {
		if f != 0 {
			pDeleteObject.Call(uintptr(f))
		}
	}
	mk := func(pt, weight int) windows.Handle {
		h := -int32((pt*sw.dpi + 36) / 72)
		f, _, _ := pCreateFontW.Call(uintptr(h), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5 /*CLEARTYPE*/, 0,
			uintptr(unsafe.Pointer(u16("Segoe UI"))))
		return windows.Handle(f)
	}
	sw.fonts[fontNormal] = mk(9, 400)
	sw.fonts[fontHeader] = mk(9, 600)
	sw.fonts[fontTitle] = mk(12, 600)
}

func (sw *settingsWindow) layout() {
	sw.makeFonts()
	for _, c := range sw.ctls {
		pMoveWindow.Call(uintptr(c.hwnd), uintptr(sw.px(c.x)), uintptr(sw.px(c.y)), uintptr(sw.px(c.w)), uintptr(sw.px(c.h)), 1)
		sendMessage(c.hwnd, WM_SETFONT, uintptr(sw.fonts[c.font]), 1)
	}
	// size the window to the client area we want
	r := RECT{0, 0, sw.px(winW), sw.px(winH)}
	style, _, _ := pGetWindowLongPtrW.Call(uintptr(sw.hwnd), ^uintptr(16-1)) // GWL_STYLE = -16
	ex, _, _ := pGetWindowLongPtrW.Call(uintptr(sw.hwnd), ^uintptr(20-1))    // GWL_EXSTYLE = -20
	if pAdjustWindowRectExForDpi.Find() == nil {
		pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), style, 0, ex, uintptr(sw.dpi))
	}
	pSetWindowPos.Call(uintptr(sw.hwnd), 0, 0, 0, uintptr(r.W()), uintptr(r.H()), SWP_NOMOVE|SWP_NOZORDER|SWP_NOACTIVATE)
	sw.rescaleThumbs()
}

func (sw *settingsWindow) center() {
	mi := monitorInfo(primaryMonitor())
	if h := sw.hwnd; h != 0 {
		if m, _, _ := pMonitorFromPoint.Call(0, MONITOR_DEFAULTTOPRIMARY); m != 0 {
			mi = monitorInfo(m)
		}
	}
	wr := windowRect(sw.hwnd)
	x := mi.Work.Left + (mi.Work.W()-wr.W())/2
	y := mi.Work.Top + (mi.Work.H()-wr.H())/2
	pSetWindowPos.Call(uintptr(sw.hwnd), 0, uintptr(x), uintptr(y), 0, 0, SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE)
}

func (sw *settingsWindow) selectPane(p int) {
	if p < 0 || p >= len(paneNames) {
		p = paneNow
	}
	sw.pane = p
	if p != paneNow {
		sw.lastSettingsPane = p
	}
	for i := range paneNames {
		pInvalidateRect.Call(uintptr(sw.byID[idPivot0+i].hwnd), 0, 1)
	}
	for _, c := range sw.ctls {
		if c.pane < 0 {
			showWindow(c.hwnd, SW_SHOW)
		} else if c.pane == p {
			showWindow(c.hwnd, SW_SHOWNOACTIVATE)
		} else {
			showWindow(c.hwnd, SW_HIDE)
		}
	}
	sw.applyRecent() // draws the grid on the Recent tab; notes that it's hidden otherwise
}

// show opens the window. pane -1 = the settings tab used last.
func (sw *settingsWindow) show(pane int) {
	if sw.hwnd == 0 {
		sw.build()
		if sw.hwnd == 0 {
			return
		}
	}
	if pane < 0 {
		pane = sw.lastSettingsPane
	}
	sw.selectPane(pane)
	if ic, _, _ := pIsIconic.Call(uintptr(sw.hwnd)); ic != 0 {
		showWindow(sw.hwnd, SW_RESTORE)
	} else {
		showWindow(sw.hwnd, SW_SHOW)
	}
	pSetForegroundWindow.Call(uintptr(sw.hwnd))
	pBringWindowToTop.Call(uintptr(sw.hwnd))
	sw.applyRecent() // the grid isn't drawn while the window is hidden
}

func (sw *settingsWindow) hide() {
	if sw.hwnd != 0 {
		sw.rememberPlace()
		showWindow(sw.hwnd, SW_HIDE)
		sw.mu.Lock()
		sw.recentShowing = false
		sw.mu.Unlock()
	}
}

// place puts the window where it was last time, if that's still on a screen;
// otherwise in the middle of the main one.
func (sw *settingsWindow) place() {
	if a := theApp; a != nil {
		a.mu.Lock()
		x, y, saved := a.cfg.WindowX, a.cfg.WindowY, a.cfg.WindowPlaced
		a.mu.Unlock()
		const monitorDefaultToNull = 0
		if m, _, _ := pMonitorFromPoint.Call(uintptr(uint32(x+40))|uintptr(uint32(y+20))<<32, monitorDefaultToNull); saved && m != 0 {
			// keep all of it on that screen (it may have grown, or the screen shrunk)
			wk, wr := monitorInfo(m).Work, windowRect(sw.hwnd)
			x = max(min(x, wk.Right-wr.W()), wk.Left)
			y = max(min(y, wk.Bottom-wr.H()), wk.Top)
			pSetWindowPos.Call(uintptr(sw.hwnd), 0, uintptr(x), uintptr(y), 0, 0, SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE)
			return
		}
	}
	sw.center()
}

// rememberPlace saves where the window is (when it's hidden or moved).
func (sw *settingsWindow) rememberPlace() {
	if ic, _, _ := pIsIconic.Call(uintptr(sw.hwnd)); ic != 0 {
		return
	}
	r := windowRect(sw.hwnd)
	act(func(a *App) {
		a.mu.Lock()
		changed := !a.cfg.WindowPlaced || a.cfg.WindowX != r.Left || a.cfg.WindowY != r.Top
		a.mu.Unlock()
		if changed {
			a.update(func(c *Config) { c.WindowX, c.WindowY, c.WindowPlaced = r.Left, r.Top, true })
		}
	})
}

// cyclePane moves to the next (or previous) tab: Ctrl+Tab / Ctrl+Shift+Tab.
func (sw *settingsWindow) cyclePane(step int) {
	sw.selectPane((sw.pane + step + len(paneNames)) % len(paneNames))
	if c := sw.byID[idPivot0+sw.pane]; c != nil {
		pSetFocus.Call(uintptr(c.hwnd))
	}
}

// applyTheme sets the colours, title bar and control styles from Windows' settings.
func (sw *settingsWindow) applyTheme() {
	sw.theme = currentTheme()
	sw.tileCols.Store(uint64(sw.theme.tile) | uint64(sw.theme.bg)<<32)
	if sw.bgBrush != 0 {
		pDeleteObject.Call(uintptr(sw.bgBrush))
	}
	b, _, _ := pCreateSolidBrush.Call(uintptr(sw.theme.bg))
	sw.bgBrush = windows.Handle(b)
	applyWindowTheme(sw.hwnd, sw.theme)
	for _, c := range sw.ctls {
		applyControlTheme(c.hwnd, c.class, sw.theme)
	}
	sw.rescaleThumbs() // tiles have the background colour in their corners
	const rdwInvalidate, rdwErase, rdwAllChildren, rdwFrame = 0x1, 0x4, 0x80, 0x400
	pRedrawWindow.Call(uintptr(sw.hwnd), 0, 0, rdwInvalidate|rdwErase|rdwAllChildren|rdwFrame)
}

var pRedrawWindow = user32.NewProc("RedrawWindow")

// ---- state → controls

func (sw *settingsWindow) set(id int, text string) {
	if c := sw.byID[id]; c != nil && getWindowText(c.hwnd) != text {
		setWindowText(c.hwnd, text)
	}
}

func (sw *settingsWindow) enable(id int, on bool) {
	if c := sw.byID[id]; c != nil {
		enableWindow(c.hwnd, on)
	}
	if c := sw.byID[id+checkLabel]; c != nil { // a checkbox's label
		enableWindow(c.hwnd, on)
	}
}

func (sw *settingsWindow) check(id int, state int) {
	if c := sw.byID[id]; c != nil {
		sendMessage(c.hwnd, BM_SETCHECK, uintptr(state), 0)
	}
}

func checked(on bool) int {
	if on {
		return BST_CHECKED
	}
	return 0
}

func (sw *settingsWindow) apply() {
	if sw.hwnd == 0 {
		return
	}
	s := &sw.state
	sw.set(idTitle, s.title)
	sw.set(idCredit, s.credit)
	sw.enable(idNext, !s.busy)
	sw.enable(idPrev, !s.busy && s.canGoBack)
	sw.enable(idBan, !s.busy && s.hasImage)
	sw.enable(idOpen, s.hasImage)
	sw.enable(idSave, s.hasImage)
	sw.check(idPause, checked(s.paused))
	sw.set(idNote, s.note)
	sw.set(idHealth, s.health)
	sw.set(idDesc, clipWords(s.description, 210)) // three lines
	if s.interval >= 0 {
		sendMessage(sw.byID[idInterval].hwnd, CB_SETCURSEL, uintptr(s.interval), 0)
	}
	for i := range sw.sourceLabels {
		w := 0
		if i < len(s.weights) {
			w = min(max(s.weights[i], 0), 5)
		}
		setSlider(sw.byID[idSrcSlider0+i].hwnd, w)
		sw.sentWeights[i] = w
		sw.set(idSrcValue0+i, weightNames[w])
	}
	sw.check(idKeepRunning, checked(s.keepRunning))
	sw.check(idKeepAwake, checked(s.keepAwake))
	sw.check(idInfoBox, checked(s.infoBox))
	sw.check(idPrayers, checked(s.prayers))
	switch s.login {
	case LoginOn:
		sw.check(idLogin, BST_CHECKED)
	case LoginNeedsApproval:
		sw.check(idLogin, BST_INDETERMINATE)
	default:
		sw.check(idLogin, 0)
	}
	sw.enable(idLogin, s.login != LoginUnavailable)
	if f, _, _ := pGetFocusProc.Call(); windows.HWND(f) != sw.byID[idDAID].hwnd {
		sw.set(idDAID, s.daID)
	}
	cue := "Client secret"
	if s.daHasSecret {
		cue = "Saved on this PC"
	}
	sendMessage(sw.byID[idDASecret].hwnd, EM_SETCUEBANNER, 1, uintptr(unsafe.Pointer(u16(cue))))
	sw.set(idDAStatus, s.daStatus)
	sw.check(idDASkipAI, checked(s.daSkipAI))
	sw.enable(idDARemove, s.daID != "" || s.daHasSecret)
	sw.set(idFolderLabel, "Pictures are kept in "+s.folder+`  (new ones in \images, saved ones in \Saved)`)
	if !s.customFolder {
		sw.set(idFolderLabel, "Pictures are kept in the app's folder: "+s.folder)
	}
	if s.folderAway != "" {
		sw.set(idFolderLabel, s.folderAway+" isn't available. For now pictures are kept in "+s.folder)
	}
	sw.enable(idFolderDefault, s.customFolder)
	setSlider(sw.byID[idInfoOpacity].hwnd, opacityStep(s.infoOpacity))
	sw.set(idInfoOpacityHint, fmt.Sprintf("%.0f%%", s.infoOpacity*100))
	for _, id := range []int{idInfoMove, idInfoReset, idInfoDrives, idPrayers, idInfoOpacity} {
		sw.enable(id, s.infoBox)
	}
	// Screen readers name the picture tiles by their title (owner-drawn, so the
	// text isn't shown, only announced).
	sw.set(idThumb, "Current wallpaper: "+s.title)
	pInvalidateRect.Call(uintptr(sw.byID[idThumb].hwnd), 0, 0)
}

var pGetFocusProc = user32.NewProc("GetFocus")

// ---- thumbnails

// loadThumb decodes the current picture in the background when it changes.
func (sw *settingsWindow) loadThumb(path string) {
	sw.mu.Lock()
	if path == sw.thumbPath {
		sw.mu.Unlock()
		return
	}
	sw.thumbPath = path
	sw.mu.Unlock()
	dpi := int(sw.dpiNow.Load())
	colors := sw.tileColors()
	go func() {
		var img image.Image
		var ready *image.RGBA
		if path != "" {
			img, _ = smallImage(path, 1000)
		}
		if img != nil && dpi > 0 { // scale here, not on the window's thread
			px := func(v int) int { return (v*dpi + 48) / 96 }
			ready = thumbImage(img, px(thumbW), px(thumbH), false, int32(px(8)), colors)
		}
		uiDo(func() {
			sw.mu.Lock()
			current := sw.thumbPath == path
			sw.mu.Unlock()
			if !current {
				return
			}
			sw.thumb.setSource(img)
			sw.thumb.ready = ready
			sw.renderThumb(&sw.thumb, idThumb, false)
		})
	}()
}

// loadRecent decodes the recent pictures (cached by path) in the background.
//
// Only while the Recent tab is on screen: otherwise the list is just noted and
// decoded when the tab is opened (most changes happen with the window closed).
func (sw *settingsWindow) loadRecent(paths, titles []string) {
	paths = append([]string(nil), paths...)
	titles = append([]string(nil), titles...)
	sw.mu.Lock()
	sw.recentGen++
	gen := sw.recentGen
	sw.pendingPaths, sw.pendingTitles = paths, titles
	showing := sw.recentShowing
	if !showing {
		sw.recentCache = map[string]image.Image{} // nothing to show: keep no thumbnails
	}
	sw.mu.Unlock()
	if !showing {
		return
	}
	go func() {
		imgs := make([]image.Image, len(paths))
		for i, p := range paths {
			sw.mu.Lock()
			img, ok := sw.recentCache[p]
			sw.mu.Unlock()
			if !ok {
				img, _ = smallImage(p, 360)
				sw.mu.Lock()
				sw.recentCache[p] = img
				sw.mu.Unlock()
			}
			imgs[i] = img
		}
		sw.mu.Lock() // forget pictures no longer in the list
		if gen != sw.recentGen {
			sw.mu.Unlock()
			return // a newer list is on its way
		}
		keep := map[string]bool{}
		for _, p := range paths {
			keep[p] = true
		}
		for p := range sw.recentCache {
			if !keep[p] {
				delete(sw.recentCache, p)
			}
		}
		sw.mu.Unlock()
		uiDo(func() {
			sw.mu.Lock()
			stale := gen != sw.recentGen
			sw.mu.Unlock()
			if stale {
				return
			}
			sw.recentPaths, sw.recentTitle = paths, titles
			for i := range sw.recent {
				var img image.Image
				if i < len(imgs) {
					img = imgs[i]
				}
				sw.recent[i].setSource(img)
			}
			sw.applyRecent()
		})
	}()
}

func (sw *settingsWindow) applyRecent() {
	// Drawn only while the Recent tab is on screen (it's redrawn when opened).
	showing := sw.hwnd != 0 && sw.pane == paneRecent && sw.visibleHandle() != 0
	sw.mu.Lock()
	wasShowing := sw.recentShowing
	sw.recentShowing = showing
	paths, titles := sw.pendingPaths, sw.pendingTitles
	sw.mu.Unlock()
	if !showing {
		return
	}
	if !wasShowing && len(paths) > 0 { // just opened: decode the latest list now
		sw.loadRecent(paths, titles)
	}
	for i := range sw.recent {
		title := ""
		if i < len(sw.recentTitle) {
			title = sw.recentTitle[i]
		}
		sw.set(idRecentLabel0+i, title)
		sw.set(idRecent0+i, title) // the tile's name for screen readers
		sw.renderThumb(&sw.recent[i], idRecent0+i, true)
	}
}

func (t *thumbBitmap) setSource(img image.Image) {
	t.src = img
	t.free()
}

func (t *thumbBitmap) free() {
	if t.bmp != 0 {
		pDeleteObject.Call(uintptr(t.bmp))
		t.bmp = 0
	}
}

func (sw *settingsWindow) rescaleThumbs() {
	if sw.byID == nil {
		return
	}
	sw.thumb.free()
	sw.renderThumb(&sw.thumb, idThumb, false)
	for i := range sw.recent {
		sw.recent[i].free()
	}
	sw.applyRecent() // only if the Recent tab is showing
}

// renderThumb scales the picture into a bitmap the size of its control: whole
// (letterboxed) for the main picture, filling and cropped for the grid.
func (sw *settingsWindow) renderThumb(t *thumbBitmap, id int, fill bool) {
	c := sw.byID[id]
	if c == nil {
		return
	}
	defer pInvalidateRect.Call(uintptr(c.hwnd), 0, 1)
	t.free()
	if t.src == nil {
		return
	}
	cw, ch := int(sw.px(c.w)), int(sw.px(c.h))
	canvas := t.ready
	t.ready = nil
	if canvas == nil || canvas.Bounds().Dx() != cw || canvas.Bounds().Dy() != ch {
		canvas = thumbImage(t.src, cw, ch, fill, sw.px(8), sw.tileColors())
	}
	t.bmp, t.w, t.h = dibFromRGBA(canvas, false), cw, ch
}

// thumbImage scales a picture into a cw×ch rounded tile: whole (letterboxed),
// or filling and cropped for the grid.
func thumbImage(src image.Image, cw, ch int, fill bool, radius int32, colors uint64) *image.RGBA {
	tile, bg := uint32(colors), uint32(colors>>32)
	col := func(c uint32) color.RGBA { return color.RGBA{uint8(c), uint8(c >> 8), uint8(c >> 16), 0xFF} }
	b := src.Bounds()
	k := min(float64(cw)/float64(b.Dx()), float64(ch)/float64(b.Dy()))
	if fill {
		k = max(float64(cw)/float64(b.Dx()), float64(ch)/float64(b.Dy()))
	}
	dw, dh := int(float64(b.Dx())*k+0.5), int(float64(b.Dy())*k+0.5)
	canvas := image.NewRGBA(image.Rect(0, 0, cw, ch))
	xdraw.Draw(canvas, canvas.Bounds(), image.NewUniform(col(tile)), image.Point{}, xdraw.Src)
	r := image.Rect((cw-dw)/2, (ch-dh)/2, (cw-dw)/2+dw, (ch-dh)/2+dh)
	xdraw.CatmullRom.Scale(canvas, r, src, b, xdraw.Over, nil)
	roundCorners(canvas, radius, col(bg))
	return canvas
}

// tileColors packs the theme's tile and background colours for thumbImage
// (readable from any goroutine).
func (sw *settingsWindow) tileColors() uint64 {
	if v := sw.tileCols.Load(); v != 0 {
		return v
	}
	return uint64(rgb(0xE8, 0xE8, 0xEA)) | uint64(rgb(0xF9, 0xF9, 0xF9))<<32
}

// roundCorners paints the corners outside a rounded rectangle in bg.
func roundCorners(img *image.RGBA, r int32, bg color.RGBA) {
	rad := float64(r)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	for y := 0; y < int(r); y++ {
		for x := 0; x < int(r); x++ {
			dx, dy := rad-float64(x)-0.5, rad-float64(y)-0.5
			d := dx*dx + dy*dy
			if d <= (rad-1)*(rad-1) {
				continue
			}
			a := min(max((sqrt(d)-(rad-1)), 0), 1) // 0 inside → 1 outside
			for _, p := range [][2]int{{x, y}, {w - 1 - x, y}, {x, h - 1 - y}, {w - 1 - x, h - 1 - y}} {
				o := img.PixOffset(p[0], p[1])
				for k, v := range []uint8{bg.R, bg.G, bg.B} {
					img.Pix[o+k] = uint8(float64(img.Pix[o+k])*(1-a) + float64(v)*a)
				}
			}
		}
	}
}

// dibFromRGBA makes a 32-bit top-down DIB section from an image (premultiplied
// when alpha is true, for UpdateLayeredWindow / AlphaBlend).
func dibFromRGBA(img *image.RGBA, alpha bool) windows.Handle {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	bmi := BITMAPINFOHEADER{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	hb, _, _ := pCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hb == 0 || bits == nil {
		if hb != 0 {
			pDeleteObject.Call(hb)
		}
		return 0
	}
	dst := unsafe.Slice((*byte)(bits), w*h*4)
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		out := dst[y*w*4 : (y+1)*w*4]
		for x := 0; x < w*4; x += 4 {
			out[x], out[x+1], out[x+2] = row[x+2], row[x+1], row[x]
			if alpha {
				out[x+3] = row[x+3]
			} else {
				out[x+3] = 255
			}
		}
	}
	return windows.Handle(hb)
}

func (sw *settingsWindow) drawItem(d *DRAWITEMSTRUCT) {
	var t *thumbBitmap
	switch {
	case d.CtlID >= idPivot0 && d.CtlID < idPivot0+uint32(len(paneNames)):
		sw.drawPivot(d, int(d.CtlID-idPivot0))
		return
	case d.CtlID == idSep1 || d.CtlID == idSep2 || d.CtlID == idSep3:
		r := d.RcItem
		fillRectColor(d.HDC, &r, sw.theme.bg)
		r.Bottom = r.Top + 1
		fillRectColor(d.HDC, &r, sw.theme.line)
		return
	case d.CtlID == idThumb:
		t = &sw.thumb
	case d.CtlID >= idRecent0 && d.CtlID < idRecent0+recentCount:
		t = &sw.recent[d.CtlID-idRecent0]
	default:
		return
	}
	r := d.RcItem
	if t.bmp == 0 {
		fillRectColor(d.HDC, &r, sw.theme.tile)
		return
	}
	mem, _, _ := pCreateCompatibleDC.Call(uintptr(d.HDC))
	old, _, _ := pSelectObject.Call(mem, uintptr(t.bmp))
	pBitBlt.Call(uintptr(d.HDC), uintptr(r.Left), uintptr(r.Top), uintptr(min(int32(t.w), r.W())), uintptr(min(int32(t.h), r.H())), mem, 0, 0, 0x00CC0020)
	pSelectObject.Call(mem, old)
	pDeleteDC.Call(mem)
}

// ---- messages

func (sw *settingsWindow) proc(h windows.HWND, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case WM_CLOSE:
		sw.hide()
		return 0
	case WM_ERASEBKGND:
		var r RECT
		pGetClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
		pFillRect.Call(w, uintptr(unsafe.Pointer(&r)), uintptr(sw.background()))
		return 1
	case WM_CTLCOLORSTATIC, WM_CTLCOLORBTN, WM_CTLCOLOREDIT, wmCtlColorListBox:
		c := sw.ctlByHandle(windows.HWND(l))
		pSetBkMode.Call(w, TRANSPARENT)
		t := sw.theme
		switch {
		case c != nil && c.orange:
			pSetTextColor.Call(w, uintptr(t.note))
		case c != nil && c.gray:
			pSetTextColor.Call(w, uintptr(t.gray))
		default:
			pSetTextColor.Call(w, uintptr(t.text))
		}
		if c != nil && !isWindowEnabled(c.hwnd) {
			pSetTextColor.Call(w, uintptr(t.gray))
		}
		if msg == WM_CTLCOLOREDIT || msg == wmCtlColorListBox {
			pSetBkMode.Call(w, 2) // OPAQUE: edit fields need their background painted
			const setBkColor = 0
			pSetBkColor.Call(w, uintptr(t.bg))
		}
		return uintptr(sw.background())
	case WM_DRAWITEM:
		sw.drawItem((*DRAWITEMSTRUCT)(unsafe.Pointer(l)))
		return 1
	case WM_SETTINGCHANGE, wmSysColorChange, wmThemeChanged:
		// light/dark switched ("ImmersiveColorSet"), high contrast, or colours changed
		sw.applyTheme()
		return defWindowProc(h, msg, w, l)
	case wmExitSizeMove:
		sw.rememberPlace()
		return 0
	case WM_HSCROLL:
		if c := sw.ctlByHandle(windows.HWND(l)); c != nil && c.id == idInfoOpacity {
			v := opacityAt(int(sendMessage(c.hwnd, TBM_GETPOS, 0, 0)))
			sw.set(idInfoOpacityHint, fmt.Sprintf("%.0f%%", v*100))
			const tbEndTrack = 8
			if sliderCommitted(loword(w), tbEndTrack) && v != sw.state.infoOpacity {
				sw.state.infoOpacity = v
				act(func(a *App) { a.SetInfoBoxOpacity(v) })
			}
			return 0
		}
		if c := sw.ctlByHandle(windows.HWND(l)); c != nil && c.id >= idSrcSlider0 && c.id < idSrcSlider0+len(sw.sourceLabels) {
			i := c.id - idSrcSlider0
			v := int(sendMessage(c.hwnd, TBM_GETPOS, 0, 0))
			sw.set(idSrcValue0+i, weightNames[min(max(v, 0), 5)])
			const tbEndTrack = 8
			if sliderCommitted(loword(w), tbEndTrack) && sw.sentWeights[i] != v {
				sw.sentWeights[i] = v
				act(func(a *App) {
					if i < len(a.sources) {
						a.SetWeight(a.sources[i].Name(), v)
					}
				})
			}
		}
		return 0
	case WM_COMMAND:
		sw.command(int(loword(w)), hiword(w), windows.HWND(l))
		return 0
	case WM_CONTEXTMENU:
		if c := sw.ctlByHandle(windows.HWND(w)); c != nil && c.id >= idRecent0 && c.id < idRecent0+recentCount {
			sw.recentMenu(c.id - idRecent0)
			return 0
		}
	case DM_GETDEFID:
		const dcHasDefID = 0x534B
		switch sw.pane {
		case paneNow:
			return dcHasDefID<<16 | idNext
		case paneDeviant:
			return dcHasDefID<<16 | idDAConnect
		}
		return 0
	case WM_DPICHANGED:
		sw.dpi = int(hiword(w))
		sw.dpiNow.Store(int32(sw.dpi))
		r := (*RECT)(unsafe.Pointer(l))
		pSetWindowPos.Call(uintptr(h), 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.W()), uintptr(r.H()), SWP_NOZORDER|SWP_NOACTIVATE)
		sw.layout()
		return 0
	}
	return defWindowProc(h, msg, w, l)
}

func (sw *settingsWindow) background() windows.Handle {
	if sw.bgBrush == 0 {
		b, _, _ := pGetSysColorBrush.Call(COLOR_WINDOW)
		sw.bgBrush = windows.Handle(b)
	}
	return sw.bgBrush
}

const (
	wmSysColorChange  = 0x0015
	wmThemeChanged    = 0x031A
	wmExitSizeMove    = 0x0232
	wmCtlColorListBox = 0x0134
)

var (
	pSetBkColor      = gdi32.NewProc("SetBkColor")
	pIsWindowEnabled = user32.NewProc("IsWindowEnabled")
	pGetTextExtent   = gdi32.NewProc("GetTextExtentPoint32W")
	pSetDCBrushColor = gdi32.NewProc("SetDCBrushColor")
	pGetAncestor     = user32.NewProc("GetAncestor")
)

func isWindowEnabled(h windows.HWND) bool {
	r, _, _ := pIsWindowEnabled.Call(uintptr(h))
	return r != 0
}

func fillRectColor(dc windows.Handle, r *RECT, c uint32) {
	br, _, _ := pCreateSolidBrush.Call(uintptr(c))
	pFillRect.Call(uintptr(dc), uintptr(unsafe.Pointer(r)), br)
	pDeleteObject.Call(br)
}

// drawPivot draws one tab: its name (stronger when selected) with an accent bar
// under the selected one, and a focus rectangle when it has keyboard focus.
func (sw *settingsWindow) drawPivot(d *DRAWITEMSTRUCT, i int) {
	t := sw.theme
	r := d.RcItem
	fillRectColor(d.HDC, &r, t.bg)
	selected := i == sw.pane
	font := sw.fonts[fontNormal]
	col := t.gray
	if selected {
		font, col = sw.fonts[fontHeader], t.text
	}
	old, _, _ := pSelectObject.Call(uintptr(d.HDC), uintptr(font))
	pSetBkMode.Call(uintptr(d.HDC), TRANSPARENT)
	pSetTextColor.Call(uintptr(d.HDC), uintptr(col))
	text := u16(paneNames[i])
	tr := r
	tr.Bottom -= sw.px(4)
	const dtCenter, dtVCenter, dtSingleLine = 0x1, 0x4, 0x20
	pDrawTextW.Call(uintptr(d.HDC), uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(&tr)), dtCenter|dtVCenter|dtSingleLine|DT_NOPREFIX)
	if selected {
		var sz struct{ cx, cy int32 }
		pGetTextExtent.Call(uintptr(d.HDC), uintptr(unsafe.Pointer(text)), uintptr(len(paneNames[i])), uintptr(unsafe.Pointer(&sz)))
		bw := min(sz.cx, r.W()) * 2 / 3
		bar := RECT{r.Left + (r.W()-bw)/2, r.Bottom - sw.px(3), r.Left + (r.W()+bw)/2, r.Bottom}
		fillRectColor(d.HDC, &bar, t.accent)
	}
	pSelectObject.Call(uintptr(d.HDC), old)
	const odsFocus = 0x10
	if d.ItemState&odsFocus != 0 {
		pDrawFocusRect.Call(uintptr(d.HDC), uintptr(unsafe.Pointer(&r)))
	}
}

var pDrawFocusRect = user32.NewProc("DrawFocusRect")

func (sw *settingsWindow) ctlByHandle(h windows.HWND) *ctl {
	for _, c := range sw.ctls {
		if c.hwnd == h {
			return c
		}
	}
	return nil
}

// act runs an App action off the UI thread.
func act(f func(a *App)) {
	if a := theApp; a != nil {
		go f(a)
	}
}

func (sw *settingsWindow) isChecked(id int) bool {
	return sendMessage(sw.byID[id].hwnd, BM_GETCHECK, 0, 0) == BST_CHECKED
}

func (sw *settingsWindow) command(id int, code uint32, h windows.HWND) {
	if id >= idPivot0 && id < idPivot0+len(paneNames) {
		sw.selectPane(id - idPivot0)
		return
	}
	if c := sw.byID[id-checkLabel]; id >= checkLabel && c != nil && code == STN_CLICKED {
		// a checkbox's label was clicked: click the box (it reports itself)
		const bmClick = 0x00F5
		if isWindowEnabled(c.hwnd) {
			pSetFocus.Call(uintptr(c.hwnd))
			sendMessage(c.hwnd, bmClick, 0, 0)
		}
		return
	}
	switch id {
	case 2: // IDCANCEL (Esc)
		sw.hide()
	case idNext:
		act((*App).Next)
	case idPrev:
		act((*App).Previous)
	case idBan:
		act((*App).Ban)
	case idOpen:
		act((*App).OpenPage)
	case idSave:
		act((*App).SaveCurrent)
	case idPause:
		on := sw.isChecked(idPause)
		act(func(a *App) { a.SetPaused(on) })
	case idInterval:
		if code == CBN_SELCHANGE {
			i := int(sendMessage(sw.byID[idInterval].hwnd, CB_GETCURSEL, 0, 0))
			act(func(a *App) {
				if i >= 0 && i < len(intervals) {
					a.SetInterval(intervals[i])
				}
			})
		}
	case idDAConnect:
		cid := trimSpace(getWindowText(sw.byID[idDAID].hwnd))
		sec := trimSpace(getWindowText(sw.byID[idDASecret].hwnd))
		if cid == "" { // keep what was typed; removing keys is Remove Keys…
			sw.state.daStatus = "❌ Enter the client ID too."
			sw.apply()
			return
		}
		setWindowText(sw.byID[idDASecret].hwnd, "") // the secret is saved to its own file, not kept in the window
		sw.state.daID, sw.state.daStatus = cid, "Connecting…"
		sw.apply()
		act(func(a *App) { a.SetDeviantKeys(cid, sec) })
	case idDASkipAI:
		on := sw.isChecked(idDASkipAI)
		act(func(a *App) { a.SetSkipAI(on) })
	case idDARemove:
		act((*App).RemoveDeviantKeys)
	case idLogin:
		// Off → on. On → off. Turned off in Startup apps (shown half-checked) → on,
		// which opens Startup apps so it can be allowed again.
		on := sw.state.login != LoginOn
		act(func(a *App) { a.SetLogin(on) })
	case idKeepRunning:
		on := sw.isChecked(idKeepRunning)
		act(func(a *App) { a.SetKeepRunning(on) })
	case idKeepAwake:
		on := sw.isChecked(idKeepAwake)
		act(func(a *App) { a.SetKeepAwake(on) })
	case idInfoBox:
		on := sw.isChecked(idInfoBox)
		act(func(a *App) { a.SetInfoBox(on) })
	case idPrayers:
		on := sw.isChecked(idPrayers)
		act(func(a *App) { a.SetPrayers(on) })
	case idInfoMove:
		startMovingInfoBox()
	case idInfoReset:
		act(func(a *App) { a.SetInfoBoxLook(0, 0, 1) })
	case idInfoDrives:
		sw.drivesMenu()
	case idUpdates:
		act((*App).CheckForUpdates)
	case idOpenLog:
		go revealFile(logPath) // Explorer can take a while; don't block the window
	case idFolderChange:
		if dir := pickFolder(sw.hwnd, "Choose where Wallpaper Rotator keeps its pictures"); dir != "" {
			act(func(a *App) { a.SetImageFolder(dir) })
		}
	case idFolderDefault:
		act(func(a *App) { a.SetImageFolder("") })
	case idThumb:
		if code == STN_DBLCLK { // double-click: the picture full size in Photos
			act((*App).OpenCurrentPicture)
		}
	default:
		if id >= idRecent0 && id < idRecent0+recentCount && code == STN_CLICKED {
			i := id - idRecent0
			act(func(a *App) { a.OpenRecentInPreview(i) })
		}
	}
}

// The opacity slider goes from minInfoAlpha to 1 in steps of 5%.
const opacitySteps = 12

func opacityStep(v float64) int { return int(math.Round((v - minInfoAlpha) / 0.05)) }

func opacityAt(step int) float64 { return math.Round((minInfoAlpha+float64(step)*0.05)*100) / 100 }

// drivesMenu lists the drives, the ones in the info box ticked.
func (sw *settingsWindow) drivesMenu() {
	letters := sw.state.infoDrives
	shown, all := listDrives(letters, maxDrives), listDrives("", 26)
	ticked := map[string]bool{}
	for _, d := range shown {
		ticked[d.root] = true
	}
	const mfGrayed, mfChecked = 0x1, 0x8
	m, _, _ := pCreatePopupMenu.Call()
	defer pDestroyMenu.Call(m)
	for i, d := range all {
		name, flags := d.root[:2]+"  "+d.freeText(), uintptr(MF_STRING)
		if d.total == 0 {
			name = d.root[:2] + "  Empty"
		}
		if ticked[d.root] {
			flags |= mfChecked
		} else if len(shown) >= maxDrives {
			flags |= mfGrayed // untick one first
		}
		pAppendMenuW.Call(m, flags, uintptr(i+1), uintptr(unsafe.Pointer(u16(name))))
	}
	pAppendMenuW.Call(m, MF_SEPARATOR, 0, 0)
	auto := uintptr(MF_STRING)
	if letters == "" {
		auto |= mfChecked
	}
	const autoID = 100
	pAppendMenuW.Call(m, auto, autoID, uintptr(unsafe.Pointer(u16(fmt.Sprintf("Automatic (the first %d)", maxDrives)))))
	r := windowRect(sw.byID[idInfoDrives].hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(m, TPM_RETURNCMD|TPM_RIGHTBUTTON, uintptr(r.Left), uintptr(r.Bottom), 0, uintptr(sw.hwnd), 0)
	switch {
	case cmd == autoID:
		letters = ""
	case cmd >= 1 && int(cmd) <= len(all):
		letters = toggleDrive(letters, shown, all[cmd-1].root[:1])
	default:
		return
	}
	act(func(a *App) { a.SetInfoBoxDrives(letters) })
}

func (sw *settingsWindow) recentMenu(i int) {
	if i >= len(sw.recentPaths) {
		return
	}
	m, _, _ := pCreatePopupMenu.Call()
	defer pDestroyMenu.Call(m)
	pAppendMenuW.Call(m, MF_STRING, 1, uintptr(unsafe.Pointer(u16("Use as Wallpaper"))))
	pAppendMenuW.Call(m, MF_STRING, 2, uintptr(unsafe.Pointer(u16("Open in Photos"))))
	var pt POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	cmd, _, _ := pTrackPopupMenu.Call(m, TPM_RETURNCMD|TPM_RIGHTBUTTON, uintptr(pt.X), uintptr(pt.Y), 0, uintptr(sw.hwnd), 0)
	switch cmd {
	case 1:
		act(func(a *App) { a.ShowRecent(i) })
	case 2:
		act(func(a *App) { a.OpenRecentInPreview(i) })
	}
}

func sqrt(v float64) float64    { return math.Sqrt(v) }
func trimSpace(s string) string { return strings.TrimSpace(s) }

// sliderCommitted: a drag ends with TB_ENDTRACK, but the mouse wheel and the
// keyboard send a single step (TB_LINEUP … TB_BOTTOM) that is the final value.
func sliderCommitted(code uint32, endTrack uint32) bool {
	const tbThumbTrack = 5
	return code == endTrack || code != tbThumbTrack && code < endTrack
}

var pGetCapture = user32.NewProc("GetCapture")

// setSlider moves a slider, unless the user is dragging it right now.
func setSlider(h windows.HWND, v int) {
	if c, _, _ := pGetCapture.Call(); windows.HWND(c) == h {
		return
	}
	sendMessage(h, TBM_SETPOS, 1, uintptr(v))
}
