package main

import (
	"encoding/json"
	"image"
	"log"
	"math"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The desktop info box on Windows: a see-through window in the middle of the
// main display, kept just above the desktop and below every other window, and
// click-through. Each link gets a small invisible window that catches clicks.

const (
	infoClass = "WallpaperRotatorInfoBox"
	linkClass = "WallpaperRotatorInfoLink"
)

type infoBoxWindow struct {
	mu         sync.Mutex
	on         bool
	data       infoData
	screenOff  bool
	gen        int // render generation; stale renders are dropped
	lastRedraw time.Time
	timer      *time.Timer
	statsStop  chan struct{} // ends the PC line's loop
	statsPoke  chan struct{}

	// UI thread only
	hwnd      windows.HWND
	parent    windows.HWND // the desktop window it's inside, or 0
	classes   bool
	linkWins  []*linkWindow
	rect      RECT // where the box is, in screen pixels
	scale     float64
	statsHwnd windows.HWND // the PC line
}

var theInfoBoxWin = &infoBoxWindow{statsPoke: make(chan struct{}, 1)}

// infoBoxSet shows (with the given JSON, see infoData) or hides the desktop info box.
func infoBoxSet(on bool, data string) {
	b := theInfoBoxWin
	var d infoData
	_ = json.Unmarshal([]byte(data), &d)
	b.mu.Lock()
	wasOn := b.on
	b.on, b.data = on, d
	prayersShown.Store(len(d.Prayers) > 0)
	if on && b.statsStop == nil {
		b.statsStop = make(chan struct{})
		go b.statsLoop(b.statsStop)
	} else if !on && b.statsStop != nil {
		close(b.statsStop)
		b.statsStop = nil
	}
	b.mu.Unlock()
	if !on {
		b.stopTick()
		uiDo(b.hideAll)
		go freeDrawingBuffers()
		return
	}
	if !wasOn {
		b.scheduleTick()
	}
	b.redraw()
}

// screenChanged pauses redraws while the screen is locked or asleep.
func (b *infoBoxWindow) screenChanged(off bool) {
	b.mu.Lock()
	was := b.screenOff
	b.screenOff = off
	on := b.on
	b.mu.Unlock()
	if was && !off && on {
		b.redraw()
		b.scheduleTick()
	}
}

// scheduleTick redraws just after each new minute so the clocks stay right.
func (b *infoBoxWindow) scheduleTick() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.timer != nil {
		b.timer.Stop()
	}
	now := time.Now()
	next := now.Truncate(time.Minute).Add(time.Minute + 200*time.Millisecond)
	b.timer = time.AfterFunc(next.Sub(now), func() {
		b.mu.Lock()
		on, off := b.on, b.screenOff
		b.mu.Unlock()
		if !on {
			return
		}
		// The data loop often pushed a change (the US market line) a moment ago,
		// which already redrew this minute's clocks.
		b.mu.Lock()
		recent := !b.lastRedraw.Before(time.Now().Truncate(time.Minute)) // already drawn this minute
		b.mu.Unlock()
		if !off && !recent {
			b.redraw()
		}
		b.scheduleTick()
	})
}

func (b *infoBoxWindow) stopTick() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
}

// placement works out where the box goes on the main display and its scale.
func placement() (RECT, float64) {
	return placeBox(monitorInfo(primaryMonitor()).Monitor, float64(monitorDPI(primaryMonitor()))/96, currentInfoLook())
}

// ownByDesktop makes the desktop window h's owner. Windows keeps an owned window
// above its owner, so the box stays just above the desktop (also after "show
// desktop") and below every app, with no z-order fights (Rainmeter does the same).
func ownByDesktop(h windows.HWND) {
	if d := desktopIconsWindow(); d != 0 {
		const gwlpHwndParent = ^uintptr(8 - 1) // -8
		pSetWindowLongPtrW.Call(uintptr(h), gwlpHwndParent, uintptr(d))
	}
}

// ours reports whether h is the box or one of its click areas.
func (b *infoBoxWindow) ours(h uintptr) bool {
	if windows.HWND(h) == b.hwnd || windows.HWND(h) == b.statsHwnd {
		return true
	}
	for _, l := range b.linkWins {
		if windows.HWND(h) == l.hwnd {
			return true
		}
	}
	return false
}

var pGetDpiForMonitor = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")

func monitorDPI(m uintptr) int {
	if pGetDpiForMonitor.Find() == nil {
		var x, y uint32
		if hr, _, _ := pGetDpiForMonitor.Call(m, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); int32(hr) >= 0 && x > 0 {
			return int(x)
		}
	}
	return 96
}

// redraw renders the box in the background, then shows it.
func (b *infoBoxWindow) redraw() {
	b.mu.Lock()
	if !b.on || b.screenOff {
		b.mu.Unlock()
		return
	}
	b.gen++
	b.lastRedraw = time.Now()
	gen, d := b.gen, b.data
	b.mu.Unlock()
	go func() {
		// Redraws queue on renderMu; skip the work if a newer one is waiting.
		renderMu.Lock()
		defer renderMu.Unlock()
		if b.stale(gen) {
			return
		}
		rect, s := placement()
		mon := monitorInfo(primaryMonitor()).Monitor
		img, links := renderInfoBoxLocked(d, s, time.Now().In(localLocation()), func(w, h int) *image.RGBA {
			return cloudBehind(d.File, mon, rect, w, h)
		})
		links = append(links, statsLinks(readStats(pcStats{}))...)
		uiDo(func() {
			if !b.stale(gen) { // checked here, so a box turned off meanwhile stays off
				b.show(img, links, rect, s)
			}
		})
	}()
}

func (b *infoBoxWindow) stale(gen int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return gen != b.gen || !b.on
}

var localLoc struct {
	sync.Mutex
	name string
	loc  *time.Location
}

// localLocation is the PC's time zone as it is now. Go reads time.Local once at
// start, so after a time zone change (travel, automatic time zone) the clock and
// calendar would keep the old one while the city and weather follow the new one.
func localLocation() *time.Location {
	name := localTZ()
	localLoc.Lock()
	defer localLoc.Unlock()
	if name == "" {
		return time.Local
	}
	if name != localLoc.name {
		if l, err := time.LoadLocation(name); err == nil {
			localLoc.name, localLoc.loc = name, l
		} else {
			return time.Local
		}
	}
	return localLoc.loc
}

func (b *infoBoxWindow) place() { b.redraw() }

// reattach finds the desktop again (after Explorer restarts) and redraws.
func (b *infoBoxWindow) reattach() {
	if b.hwnd != 0 {
		pDestroyWindow.Call(uintptr(b.hwnd))
		b.hwnd, b.parent = 0, 0
	}
	if b.statsHwnd != 0 {
		pDestroyWindow.Call(uintptr(b.statsHwnd))
		b.statsHwnd = 0
	}
	for _, l := range b.linkWins {
		ownByDesktop(l.hwnd) // the desktop window is new
	}
	b.redraw()
}

func (b *infoBoxWindow) registerClasses() {
	if b.classes {
		return
	}
	b.classes = true
	_ = registerClass(infoClass, windowProc(func(h windows.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case WM_NCHITTEST:
			return ^uintptr(0) // HTTRANSPARENT: clicks go through
		case WM_MOUSEACTIVATE:
			return MA_NOACTIVATE
		}
		return defWindowProc(h, msg, w, l)
	}), loadCursor(IDC_ARROW), 0)
	_ = registerClass(linkClass, windowProc(linkProc), loadCursor(IDC_HAND), 0)
}

// show puts the rendered box on screen (UI thread).
func (b *infoBoxWindow) show(img *image.RGBA, links []linkRect, rect RECT, s float64) {
	b.registerClasses()
	if b.hwnd == 0 {
		// A click-through window kept just above the desktop and below every other
		// window. (Putting it inside Explorer's wallpaper window, behind the icons,
		// varies between Windows versions and didn't show on Windows 11 25H2.)
		b.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, infoClass, "Info Box", WS_POPUP, 0, 0, 0, 0, 0, 0)
		ownByDesktop(b.hwnd)
		log.Print("info box: shown just above the desktop")
	}
	// Windows that vanished (Explorer restarting can take owned windows with it)
	// are made again.
	if b.hwnd != 0 && !isWindow(b.hwnd) {
		b.hwnd = 0
	}
	kept := b.linkWins[:0]
	for _, l := range b.linkWins {
		if isWindow(l.hwnd) {
			kept = append(kept, l)
		} else {
			delete(linkWins, l.hwnd)
		}
	}
	b.linkWins = kept
	if b.hwnd == 0 {
		b.registerClasses()
		b.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, infoClass, "Info Box", WS_POPUP, 0, 0, 0, 0, 0, 0)
		ownByDesktop(b.hwnd)
	}
	oldScale := b.scale
	if moving.hwnd != 0 { // it may have been dragged on since this was drawn
		if r, now := placement(); now == s {
			rect = r
		}
	}
	b.rect, b.scale = rect, s
	// Desktop ownership is set when a window is made; if the desktop wasn't ready
	// then (sign-in) or Explorer restarted, set it again.
	reown(b.hwnd)
	for _, l := range b.linkWins {
		reown(l.hwnd)
	}

	// position: in the parent's client coordinates when inside the desktop
	pos := POINT{rect.Left, rect.Top}
	if b.parent != 0 {
		pMapWindowPoints.Call(0, uintptr(b.parent), uintptr(unsafe.Pointer(&pos)), 1)
		pSetWindowPos.Call(uintptr(b.hwnd), 0, uintptr(pos.X), uintptr(pos.Y), uintptr(rect.W()), uintptr(rect.H()), SWP_NOACTIVATE|SWP_NOZORDER|SWP_SHOWWINDOW)
	} else {
		pSetWindowPos.Call(uintptr(b.hwnd), aboveDesktop(), uintptr(pos.X), uintptr(pos.Y), uintptr(rect.W()), uintptr(rect.H()), SWP_NOACTIVATE|SWP_SHOWWINDOW)
	}
	updateLayered(b.hwnd, img, b.parent == 0, rect, currentInfoLook().opacity)
	b.followStats(oldScale)
	// The drawing's memory is garbage now; hand it back to Windows instead of
	// keeping it reserved until the next redraw a minute from now.
	go debug.FreeOSMemory()

	if moving.hwnd != 0 {
		return // the click areas come back when the moving is done
	}

	// click areas
	for i, l := range links {
		if i == len(b.linkWins) {
			b.linkWins = append(b.linkWins, newLinkWindow())
		}
		lw := b.linkWins[i]
		lw.kind, lw.url = l.kind, l.url
		r := RECT{rect.Left + int32(l.x*s), rect.Top + int32(l.y*s), rect.Left + int32((l.x+l.w)*s), rect.Top + int32((l.y+l.h)*s)}
		lw.place(r, int32(10*s))
		lw.setTip(l.tip)
	}
	for i := len(links); i < len(b.linkWins); i++ {
		b.linkWins[i].hide()
	}
}

func (b *infoBoxWindow) hideAll() {
	if b.hwnd != 0 {
		showWindow(b.hwnd, SW_HIDE)
	}
	if b.statsHwnd != 0 {
		showWindow(b.statsHwnd, SW_HIDE)
	}
	for _, l := range b.linkWins {
		l.hide()
	}
}

// updateLayered paints a premultiplied image into a layered window; opacity
// (0..1) fades all of it.
func updateLayered(h windows.HWND, img *image.RGBA, topLevel bool, rect RECT, opacity float64) {
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bmp := dibFromRGBA(img, true)
	if bmp == 0 {
		return
	}
	defer pDeleteObject.Call(uintptr(bmp))
	old, _, _ := pSelectObject.Call(mem, uintptr(bmp))
	defer pSelectObject.Call(mem, old)
	size := struct{ cx, cy int32 }{int32(img.Bounds().Dx()), int32(img.Bounds().Dy())}
	src := POINT{}
	blend := BLENDFUNCTION{AC_SRC_OVER, 0, byte(math.Round(opacity * 255)), AC_SRC_ALPHA}
	var dst uintptr
	pos := POINT{rect.Left, rect.Top}
	if topLevel {
		dst = uintptr(unsafe.Pointer(&pos))
	}
	if r, _, err := pUpdateLayeredWindow.Call(uintptr(h), screen, dst, uintptr(unsafe.Pointer(&size)), mem,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), ULW_ALPHA); r == 0 {
		log.Print("info box: UpdateLayeredWindow: ", err)
	}
}

// ---- the desktop's windows

var enumCB struct {
	sync.Mutex // one enumeration at a time: the callback reads f
	once       sync.Once
	ptr        uintptr
	f          func(h, l uintptr) uintptr
}

// enumWindows calls f for each top-level window (one shared callback, since
// Windows callbacks are limited) until f returns 0.
func enumWindows(f func(h, l uintptr) uintptr) {
	enumCB.Lock()
	defer enumCB.Unlock()
	enumCB.once.Do(func() {
		enumCB.ptr = windowProcEnum(func(h, l uintptr) uintptr { return enumCB.f(h, l) })
	})
	enumCB.f = f
	pEnumWindows.Call(enumCB.ptr, 0)
}

var defViewClass = u16("SHELLDLL_DefView")

var desktopCache struct {
	sync.Mutex
	h  windows.HWND
	at time.Time
}

// desktopIconsWindow is the top-level window that holds the desktop icons. It's
// looked up at most every couple of seconds (each lookup walks every window).
func desktopIconsWindow() windows.HWND {
	desktopCache.Lock()
	defer desktopCache.Unlock()
	if desktopCache.h != 0 && time.Since(desktopCache.at) < 2*time.Second {
		if ok, _, _ := pIsWindow.Call(uintptr(desktopCache.h)); ok != 0 {
			return desktopCache.h
		}
	}
	var found uintptr
	enumWindows(func(h, _ uintptr) uintptr {
		if dv, _, _ := pFindWindowExW.Call(h, 0, uintptr(unsafe.Pointer(defViewClass)), 0); dv != 0 {
			found = h
			return 0
		}
		return 1
	})
	desktopCache.h, desktopCache.at = windows.HWND(found), time.Now()
	return desktopCache.h
}

var pIsWindow = user32.NewProc("IsWindow")

func isWindow(h windows.HWND) bool {
	if h == 0 {
		return false
	}
	ok, _, _ := pIsWindow.Call(uintptr(h))
	return ok != 0
}

// aboveDesktop is the z-order position just above the desktop: SetWindowPos
// puts a window below its insert-after window, so that's the one above the desktop.
func aboveDesktop() uintptr {
	d := desktopIconsWindow()
	if d == 0 {
		return 1 // HWND_BOTTOM
	}
	prev, _, _ := pGetWindow.Call(uintptr(d), GW_HWNDPREV)
	for prev != 0 && theInfoBoxWin.ours(prev) { // skip our own windows already there
		prev, _, _ = pGetWindow.Call(prev, GW_HWNDPREV)
	}
	if prev == 0 {
		return 0 // HWND_TOP
	}
	return prev
}

// ---- the blurred wallpaper behind the box

// cloudCache keeps the whole wallpaper, small and blurred, until it changes.
var cloudCache struct {
	sync.Mutex
	src string
	img *image.RGBA
}

// cloudBehind returns the blurred wallpaper behind the box, w × h pixels large, or
// nil if the wallpaper isn't known.
func cloudBehind(file string, mon, on RECT, w, h int) *image.RGBA {
	if file == "" {
		return nil
	}
	cloudCache.Lock()
	defer cloudCache.Unlock()
	if cloudCache.src != file || cloudCache.img == nil {
		cloudCache.src, cloudCache.img = file, nil
		if small, ok := smallImage(file, 512); ok {
			cloudCache.img = cloudy(small)
		}
	}
	if cloudCache.img == nil {
		return nil
	}
	at := image.Rect(int(on.Left-mon.Left), int(on.Top-mon.Top), int(on.Right-mon.Left), int(on.Bottom-mon.Top))
	return screenPart(cloudCache.img, image.Pt(int(mon.W()), int(mon.H())), at, w, h)
}

// ---- click areas

type linkWindow struct {
	hwnd           windows.HWND
	kind           infoLink
	url            string // linkChart: the TradingView page; linkDrive: the drive
	tip            string // what pointing at it says, if anything
	hover, pressed bool
	tracking       bool
	shape          [3]int32 // width, height and corner radius of its region
}

var linkWins = map[windows.HWND]*linkWindow{}

func newLinkWindow() *linkWindow {
	l := &linkWindow{}
	l.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, linkClass, "", WS_POPUP, 0, 0, 0, 0, 0, 0)
	ownByDesktop(l.hwnd)
	linkWins[l.hwnd] = l
	l.paint()
	return l
}

var pGetParent = user32.NewProc("GetParent")
var pCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
var pSetWindowRgn = user32.NewProc("SetWindowRgn")

func (l *linkWindow) place(r RECT, radius int32) {
	pSetWindowPos.Call(uintptr(l.hwnd), aboveDesktop(), uintptr(r.Left), uintptr(r.Top), uintptr(r.W()), uintptr(r.H()), SWP_NOACTIVATE|SWP_SHOWWINDOW)
	shape := [3]int32{r.W(), r.H(), radius}
	if shape == l.shape {
		return // same rounded shape as before
	}
	rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, uintptr(r.W()+1), uintptr(r.H()+1), uintptr(2*radius), uintptr(2*radius))
	if ok, _, _ := pSetWindowRgn.Call(uintptr(l.hwnd), rgn, 1); ok == 0 {
		pDeleteObject.Call(rgn) // Windows owns it only when SetWindowRgn succeeds
		return
	}
	l.shape = shape
}

// nameTag is the small black window that says what the click area under the
// pointer is, just above it, like the Mac's. Used on the UI thread only.
var nameTag struct {
	hwnd windows.HWND
	over *linkWindow // whose tag is showing or being drawn
}

// setTip sets what pointing at the area says ("" for nothing).
func (l *linkWindow) setTip(s string) {
	if s == l.tip {
		return
	}
	l.tip = s
	if nameTag.over == l { // it's being pointed at right now
		l.showTag()
	}
}

// showTag draws the area's name tag and puts it on screen, unless the pointer has left by then.
func (l *linkWindow) showTag() {
	if l.tip == "" {
		l.hideTag()
		return
	}
	nameTag.over = l
	label := l.tip
	go func() { // drawing may wait for the box's own redraw
		_, s := placement()
		s = max(s, float64(monitorDPI(primaryMonitor()))/96*0.9) // readable on a small box too
		img := renderTag(label, s)
		uiDo(func() {
			if nameTag.over != l || l.tip != label {
				return
			}
			if !isWindow(nameTag.hwnd) {
				nameTag.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOPMOST|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, infoClass, "", WS_POPUP, 0, 0, 0, 0, 0, 0)
			}
			var on RECT
			pGetWindowRect.Call(uintptr(l.hwnd), uintptr(unsafe.Pointer(&on)))
			r := tagRect(monitorInfo(primaryMonitor()).Monitor, on, int32(img.Bounds().Dx()), int32(img.Bounds().Dy()), int32(math.Round(2*s)))
			updateLayered(nameTag.hwnd, img, true, r, 1)
			showWindow(nameTag.hwnd, SW_SHOWNOACTIVATE)
		})
	}()
}

func (l *linkWindow) hideTag() {
	if nameTag.over == l {
		nameTag.over = nil
		showWindow(nameTag.hwnd, SW_HIDE)
	}
}

// hide takes the area off the screen, with its name tag.
func (l *linkWindow) hide() {
	l.hideTag()
	showWindow(l.hwnd, SW_HIDE)
}

// reown makes the desktop h's owner again if it isn't (see ownByDesktop).
func reown(h windows.HWND) {
	const gwOwner = 4
	d := desktopIconsWindow()
	if cur, _, _ := pGetWindow.Call(uintptr(h), gwOwner); d != 0 && windows.HWND(cur) != d {
		ownByDesktop(h)
	}
}

// paint: nearly clear (it must have some paint to catch clicks), lighter on hover.
func (l *linkWindow) paint() {
	a := 2
	switch {
	case l.pressed:
		a = 56
	case l.hover:
		a = 31
	}
	const lwaAlpha = 2
	pSetLayeredWindowAttributes.Call(uintptr(l.hwnd), 0, uintptr(a), lwaAlpha)
}

func linkProc(h windows.HWND, msg uint32, w, lp uintptr) uintptr {
	l := linkWins[h]
	switch msg {
	case WM_ERASEBKGND:
		var r RECT
		pGetClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
		br, _, _ := pGetStockObject.Call(0) // WHITE_BRUSH
		pFillRect.Call(w, uintptr(unsafe.Pointer(&r)), br)
		return 1
	case WM_MOUSEACTIVATE:
		return MA_NOACTIVATE
	case WM_MOUSEMOVE:
		if l != nil && !l.tracking {
			tme := TRACKMOUSEEVENT{Size: uint32(unsafe.Sizeof(TRACKMOUSEEVENT{})), Flags: TME_LEAVE, HwndTrack: h}
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			l.tracking, l.hover = true, true
			l.paint()
			l.showTag()
		}
		return 0
	case WM_MOUSELEAVE:
		if l != nil {
			l.tracking, l.hover, l.pressed = false, false, false
			l.paint()
			l.hideTag()
		}
		return 0
	case WM_LBUTTONDOWN:
		if l != nil {
			l.pressed = true
			l.paint()
		}
		return 0
	case WM_LBUTTONUP:
		if l != nil && l.pressed {
			l.pressed = false
			l.paint()
			go openInfoLink(l.kind, l.url)
		}
		return 0
	}
	return defWindowProc(h, msg, w, lp)
}

func openInfoLink(k infoLink, target string) {
	switch k {
	case linkChart:
		if strings.HasPrefix(target, "https://www.tradingview.com/") {
			openURL(target)
		}
	case linkTasks:
		openURL("taskmgr.exe")
	case linkBattery:
		openURL("ms-settings:powersleep")
	case linkDrive:
		openURL(target)
	case linkAwake:
		if a := theApp; a != nil {
			a.ToggleKeepAwake()
		}
	case linkVPN:
		if a := theApp; a != nil {
			a.ToggleVPN()
		}
	case linkVideo:
		openURL("https://video.sala.company/")
	case linkRadio:
		openURL("https://radio.sala.company/")
	case linkReader:
		openURL("https://reader.sala.company/")
	case linkNews:
		openURL("https://news.sala.company/")
	case linkPrayer:
		openURL("https://rahmahinstitute.com/prayer-times")
	case linkHeat:
		openURL(heatURL)
	case linkClock:
		if shellOpen("ms-clock:", "") != nil {
			openURL("ms-settings:dateandtime")
		}
	case linkWeather:
		if shellOpen("msnweather:", "") != nil {
			openURL("https://www.msn.com/weather")
		}
	}
}
