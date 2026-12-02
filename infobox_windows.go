package main

import (
	"encoding/json"
	"fmt"
	"image"
	"log"
	"math"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The desktop info box on Windows: a see-through window in the middle of the
// main display. It's placed inside the desktop's wallpaper window (behind the
// icons, like on the Mac), or just above the desktop if that isn't possible.
// Each link gets a small invisible window above the icons that catches clicks.

const (
	infoClass = "WallpaperRotatorInfoBox"
	linkClass = "WallpaperRotatorInfoLink"
)

type infoBoxWindow struct {
	mu        sync.Mutex
	on        bool
	data      infoData
	screenOff bool
	gen       int // render generation; stale renders are dropped
	timer     *time.Timer

	// UI thread only
	hwnd     windows.HWND
	parent   windows.HWND // the desktop window it's inside, or 0
	classes  bool
	linkWins []*linkWindow
	rect     RECT // where the box is, in screen pixels
	scale    float64
}

var theInfoBoxWin = &infoBoxWindow{}

// infoBoxSet shows (with the given JSON, see infoData) or hides the desktop info box.
func infoBoxSet(on bool, data string) {
	b := theInfoBoxWin
	var d infoData
	_ = json.Unmarshal([]byte(data), &d)
	b.mu.Lock()
	wasOn := b.on
	b.on, b.data = on, d
	b.mu.Unlock()
	if !on {
		b.stopTick()
		uiDo(b.hideAll)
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
		if !off {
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
	mi := monitorInfo(primaryMonitor())
	f := mi.Monitor
	dpi := monitorDPI(primaryMonitor())
	k := float64(dpi) / 96
	logicalW := float64(f.W()) / k
	scale := math.Min(1, logicalW*ibScreenShare/ibScaleRefW)
	s := scale * k
	w, h := int32(math.Round(ibW*s)), int32(math.Round(ibH*s))
	x := f.Left + (f.W()-w)/2
	y := f.Top + (f.H()-h)/2
	return RECT{x, y, x + w, y + h}, s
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
	gen, d := b.gen, b.data
	b.mu.Unlock()
	go func() {
		rect, s := placement()
		mon := monitorInfo(primaryMonitor()).Monitor
		bright := func(x, y, w, h float64) float64 {
			if d.File == "" {
				return -1
			}
			on := RECT{rect.Left + int32(x*s), rect.Top + int32(y*s), rect.Left + int32((x+w)*s), rect.Top + int32((y+h)*s)}
			return wallpaperBrightness(d.File, mon, on)
		}
		img, links := renderInfoBox(d, s, time.Now(), bright)
		b.mu.Lock()
		stale := gen != b.gen || !b.on
		b.mu.Unlock()
		if stale {
			return
		}
		uiDo(func() { b.show(img, links, rect, s) })
	}()
}

func (b *infoBoxWindow) place() { b.redraw() }

// reattach finds the desktop again (after Explorer restarts) and redraws.
func (b *infoBoxWindow) reattach() {
	if b.hwnd != 0 {
		pDestroyWindow.Call(uintptr(b.hwnd))
		b.hwnd, b.parent = 0, 0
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
		b.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, infoClass, "Info Box", WS_POPUP, 0, 0, 0, 0, 0, 0)
		if p := desktopWallpaperWindow(); p != 0 {
			const gwlStyle = ^uintptr(16 - 1)
			pSetWindowLongPtrW.Call(uintptr(b.hwnd), gwlStyle, WS_CHILD)
			pSetParent.Call(uintptr(b.hwnd), uintptr(p))
			if got, _, _ := pGetParent.Call(uintptr(b.hwnd)); windows.HWND(got) == p {
				b.parent = p
				log.Print("info box: inside the desktop, behind the icons")
			} else {
				pDestroyWindow.Call(uintptr(b.hwnd))
				b.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, infoClass, "Info Box", WS_POPUP, 0, 0, 0, 0, 0, 0)
			}
		}
		if b.parent == 0 {
			log.Print("info box: just above the desktop")
		}
	}
	b.rect, b.scale = rect, s

	// position: in the parent's client coordinates when inside the desktop
	pos := POINT{rect.Left, rect.Top}
	if b.parent != 0 {
		pMapWindowPoints.Call(0, uintptr(b.parent), uintptr(unsafe.Pointer(&pos)), 1)
		pSetWindowPos.Call(uintptr(b.hwnd), 0, uintptr(pos.X), uintptr(pos.Y), uintptr(rect.W()), uintptr(rect.H()), SWP_NOACTIVATE|SWP_NOZORDER|SWP_SHOWWINDOW)
	} else {
		pSetWindowPos.Call(uintptr(b.hwnd), aboveDesktop(), uintptr(pos.X), uintptr(pos.Y), uintptr(rect.W()), uintptr(rect.H()), SWP_NOACTIVATE|SWP_SHOWWINDOW)
	}
	updateLayered(b.hwnd, img, b.parent == 0, rect)

	// click areas
	for i, l := range links {
		if i == len(b.linkWins) {
			b.linkWins = append(b.linkWins, newLinkWindow())
		}
		lw := b.linkWins[i]
		lw.kind = l.kind
		r := RECT{rect.Left + int32(l.x*s), rect.Top + int32(l.y*s), rect.Left + int32((l.x+l.w)*s), rect.Top + int32((l.y+l.h)*s)}
		lw.place(r, int32(10*s))
	}
	for i := len(links); i < len(b.linkWins); i++ {
		showWindow(b.linkWins[i].hwnd, SW_HIDE)
	}
}

func (b *infoBoxWindow) hideAll() {
	if b.hwnd != 0 {
		showWindow(b.hwnd, SW_HIDE)
	}
	for _, l := range b.linkWins {
		showWindow(l.hwnd, SW_HIDE)
	}
}

// updateLayered paints a premultiplied image into a layered window.
func updateLayered(h windows.HWND, img *image.RGBA, topLevel bool, rect RECT) {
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
	blend := BLENDFUNCTION{AC_SRC_OVER, 0, 255, AC_SRC_ALPHA}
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

// desktopWallpaperWindow returns the window Explorer draws the wallpaper in
// (behind the icons), asking Explorer to create it if needed.
func desktopWallpaperWindow() windows.HWND {
	progman, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16("Progman"))), 0)
	if progman == 0 {
		return 0
	}
	var res uintptr
	const smtoNormal = 0
	pSendMessageTimeoutW.Call(progman, 0x052C, 0xD, 0x1, smtoNormal, 1000, uintptr(unsafe.Pointer(&res)))
	pSendMessageTimeoutW.Call(progman, 0x052C, 0, 0, smtoNormal, 1000, uintptr(unsafe.Pointer(&res)))
	// Windows 11 24H2 and later: a WorkerW inside Progman, below the icons.
	if w, _, _ := pFindWindowExW.Call(progman, 0, uintptr(unsafe.Pointer(u16("WorkerW"))), 0); w != 0 {
		return windows.HWND(w)
	}
	// Earlier: the top-level WorkerW right after the one that holds the icons.
	var worker uintptr
	cb := windowsCallback(func(h, _ uintptr) uintptr {
		if dv, _, _ := pFindWindowExW.Call(h, 0, uintptr(unsafe.Pointer(u16("SHELLDLL_DefView"))), 0); dv != 0 {
			worker, _, _ = pFindWindowExW.Call(0, h, uintptr(unsafe.Pointer(u16("WorkerW"))), 0)
		}
		return 1
	})
	pEnumWindows.Call(cb, 0)
	return windows.HWND(worker)
}

var enumCB struct {
	once sync.Once
	ptr  uintptr
	f    func(h, l uintptr) uintptr
}

// windowsCallback reuses one EnumWindows callback (callbacks are limited).
func windowsCallback(f func(h, l uintptr) uintptr) uintptr {
	enumCB.once.Do(func() {
		enumCB.ptr = windowProcEnum(func(h, l uintptr) uintptr { return enumCB.f(h, l) })
	})
	enumCB.f = f
	return enumCB.ptr
}

// desktopIconsWindow is the top-level window that holds the desktop icons.
func desktopIconsWindow() windows.HWND {
	var found uintptr
	pEnumWindows.Call(windowsCallback(func(h, _ uintptr) uintptr {
		if dv, _, _ := pFindWindowExW.Call(h, 0, uintptr(unsafe.Pointer(u16("SHELLDLL_DefView"))), 0); dv != 0 {
			found = h
			return 0
		}
		return 1
	}), 0)
	return windows.HWND(found)
}

// aboveDesktop is the z-order position just above the desktop: SetWindowPos
// puts a window below its insert-after window, so that's the one above the desktop.
func aboveDesktop() uintptr {
	d := desktopIconsWindow()
	if d == 0 {
		return 1 // HWND_BOTTOM
	}
	prev, _, _ := pGetWindow.Call(uintptr(d), GW_HWNDPREV)
	if prev == 0 {
		return 0 // HWND_TOP
	}
	return prev
}

// ---- wallpaper brightness behind the picture tab

var brightCache struct {
	sync.Mutex
	key string
	val float64
	img image.Image
	src string
}

// wallpaperBrightness says how bright the wallpaper is in a part of the screen,
// 0..1 (-1 unknown). The wallpaper fills the display, cropped, so the screen
// rect maps back onto the picture the same way.
func wallpaperBrightness(file string, mon, on RECT) float64 {
	key := fmt.Sprint(file, mon, on)
	brightCache.Lock()
	defer brightCache.Unlock()
	if key == brightCache.key {
		return brightCache.val
	}
	if brightCache.src != file {
		brightCache.img, _ = smallImage(file, 512)
		brightCache.src = file
	}
	img := brightCache.img
	res := -1.0
	if img != nil && mon.W() > 0 && mon.H() > 0 {
		b := img.Bounds()
		k := math.Min(float64(b.Dx())/float64(mon.W()), float64(b.Dy())/float64(mon.H()))
		ox := (float64(b.Dx()) - float64(mon.W())*k) / 2
		oy := (float64(b.Dy()) - float64(mon.H())*k) / 2
		x0 := int(ox + float64(on.Left-mon.Left)*k)
		y0 := int(oy + float64(on.Top-mon.Top)*k)
		x1 := int(ox + float64(on.Right-mon.Left)*k)
		y1 := int(oy + float64(on.Bottom-mon.Top)*k)
		var sum float64
		n := 0
		for y := max(y0, 0); y < min(y1, b.Dy()); y++ {
			for x := max(x0, 0); x < min(x1, b.Dx()); x++ {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				sum += (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / 65535
				n++
			}
		}
		if n > 0 {
			res = sum / float64(n)
		}
	}
	brightCache.key, brightCache.val = key, res
	return res
}

// ---- click areas

type linkWindow struct {
	hwnd           windows.HWND
	kind           infoLink
	hover, pressed bool
	tracking       bool
}

var linkWins = map[windows.HWND]*linkWindow{}

func newLinkWindow() *linkWindow {
	l := &linkWindow{}
	l.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, linkClass, "", WS_POPUP, 0, 0, 0, 0, 0, 0)
	linkWins[l.hwnd] = l
	l.paint()
	return l
}

var pGetParent = user32.NewProc("GetParent")
var pCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
var pSetWindowRgn = user32.NewProc("SetWindowRgn")

func (l *linkWindow) place(r RECT, radius int32) {
	pSetWindowPos.Call(uintptr(l.hwnd), aboveDesktop(), uintptr(r.Left), uintptr(r.Top), uintptr(r.W()), uintptr(r.H()), SWP_NOACTIVATE|SWP_SHOWWINDOW)
	rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, uintptr(r.W()+1), uintptr(r.H()+1), uintptr(2*radius), uintptr(2*radius))
	pSetWindowRgn.Call(uintptr(l.hwnd), rgn, 1)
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
		}
		return 0
	case WM_MOUSELEAVE:
		if l != nil {
			l.tracking, l.hover, l.pressed = false, false, false
			l.paint()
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
			go openInfoLink(l.kind)
		}
		return 0
	}
	return defWindowProc(h, msg, w, lp)
}

func openInfoLink(k infoLink) {
	switch k {
	case linkVideo:
		openURL("https://video.sala.company/")
	case linkRadio:
		openURL("https://radio.sala.company/")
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
