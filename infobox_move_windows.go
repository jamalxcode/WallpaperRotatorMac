package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Where the info box sits on the main display, how large and how solid it is
// (Windows), and the frame for moving and resizing it. Clicks pass through the box
// itself, so Settings → General → Move or Resize… puts a see-through frame over it
// that can be dragged; the box follows.

const (
	moveClass                  = "WallpaperRotatorInfoMove"
	minInfoSize, maxInfoSize   = 0.6, 1.6
	minInfoAlpha, maxInfoShift = 0.4, 0.5
)

// infoLook is how the box is shown.
type infoLook struct {
	x, y    float64 // its centre's distance from the display's, as a share of the display
	size    float64 // 1 = the usual size
	opacity float64 // 1 = as drawn, less = fainter
}

func (l infoLook) clamped() infoLook {
	if l.size == 0 { // not set
		l.size = 1
	}
	if l.opacity == 0 {
		l.opacity = 1
	}
	l.x, l.y = min(max(l.x, -maxInfoShift), maxInfoShift), min(max(l.y, -maxInfoShift), maxInfoShift)
	l.size, l.opacity = min(max(l.size, minInfoSize), maxInfoSize), min(max(l.opacity, minInfoAlpha), 1)
	return l
}

var infoLookNow struct {
	sync.Mutex
	l infoLook
}

func currentInfoLook() infoLook {
	infoLookNow.Lock()
	defer infoLookNow.Unlock()
	return infoLookNow.l.clamped()
}

func setInfoLook(l infoLook) {
	infoLookNow.Lock()
	infoLookNow.l = l.clamped()
	infoLookNow.Unlock()
}

// infoBoxLookChanged takes the settings and draws the box again.
func infoBoxLookChanged(c Config) {
	setInfoLook(infoLook{c.InfoBoxShift, c.InfoBoxShiftY, c.InfoBoxSize, c.InfoBoxOpacity})
	setChosenDrives(c.InfoBoxDrives)
	theInfoBoxWin.redraw()
}

// placeBox works out the box's rectangle on a display f, whose text scale is k
// (1 = 96 DPI), and its drawing scale. It always stays whole on the display.
func placeBox(f RECT, k float64, l infoLook) (RECT, float64) {
	fw, fh := float64(f.W()), float64(f.H())
	s := math.Min(1, fw/k*ibScreenShare/ibScaleRefW) * k * l.size
	s = math.Min(s, math.Min(fw/ibW, fh/boxHeight()))
	w, h := int32(math.Round(ibW*s)), int32(math.Round(boxHeight()*s))
	x := f.Left + (f.W()-w)/2 + int32(math.Round(l.x*fw))
	x = max(min(x, f.Right-w), f.Left)
	y := f.Top + (f.H()-h)/2 + int32(math.Round(l.y*fh))
	y = max(min(y, f.Bottom-h), f.Top)
	return RECT{x, y, x + w, y + h}, s
}

// lookAt is l with the box's middle where r's is.
func (l infoLook) lookAt(f, r RECT) infoLook {
	l.x = (float64(r.Left+r.Right) - float64(f.Left+f.Right)) / 2 / float64(f.W())
	l.y = (float64(r.Top+r.Bottom) - float64(f.Top+f.Bottom)) / 2 / float64(f.H())
	return l
}

// ---- the frame (UI thread only)

type dragKind int

const (
	dragNone dragKind = iota
	dragMove
	dragSize
	dragDone // pressed on the Done button
)

type moveFrame struct {
	registered bool
	hwnd       windows.HWND // 0 = not moving
	before     infoLook     // to go back to with Esc
	reopen     bool         // the window was open
	display    RECT
	k          float64 // the display's text scale
	rect       RECT
	drag       dragKind
	from       POINT // the pointer when the drag began
	fromRect   RECT
	fromSize   float64
	hint       *image.RGBA // the instructions and the Done button
	done       RECT        // the Done button inside hint
	wheel      int
}

var moving moveFrame

// startMovingInfoBox shows the frame over the box.
func startMovingInfoBox() {
	b, m := theInfoBoxWin, &moving
	b.mu.Lock()
	on := b.on
	b.mu.Unlock()
	if m.hwnd != 0 || !on {
		return
	}
	if !m.registered {
		if err := registerClass(moveClass, windowProc(moveProc), 0, 0); err != nil {
			logOnce("info box: " + err.Error())
			return
		}
		m.registered = true
	}
	m.display = monitorInfo(primaryMonitor()).Monitor
	m.k = float64(monitorDPI(primaryMonitor())) / 96
	m.before = currentInfoLook()
	m.rect, _ = placeBox(m.display, m.k, m.before)
	m.drag, m.wheel = dragNone, 0
	m.hint, m.done = moveHint(m.k)
	m.hwnd = createWindow(WS_EX_LAYERED|WS_EX_TOOLWINDOW|WS_EX_TOPMOST, moveClass, "Move the info box", WS_POPUP, 0, 0, 0, 0, 0, 0)
	if m.hwnd == 0 {
		return
	}
	m.reopen = settingsWin.visibleHandle() != 0
	settingsWin.hide()
	for _, l := range b.linkWins {
		showWindow(l.hwnd, SW_HIDE)
	}
	m.paint()
	showWindow(m.hwnd, SW_SHOW)
	pSetForegroundWindow.Call(uintptr(m.hwnd)) // for the keyboard and the wheel
	pSetFocus.Call(uintptr(m.hwnd))
}

// stopMoving takes the frame away, keeping the new place or going back.
func stopMoving(keep bool) {
	m := &moving
	if m.hwnd == 0 {
		return
	}
	h := m.hwnd
	m.hwnd, m.hint = 0, nil // first: destroying it sends WM_KILLFOCUS
	pReleaseCapture.Call()
	pDestroyWindow.Call(uintptr(h))
	l := currentInfoLook()
	if !keep {
		l = m.before
		setInfoLook(l)
	}
	if keep && l != m.before {
		act(func(a *App) { a.SetInfoBoxLook(l.x, l.y, l.size) })
	} else {
		theInfoBoxWin.redraw() // also brings the click areas back
	}
	if m.reopen {
		settingsWin.show(paneGeneral)
	}
}

// apply moves or resizes the frame and the box under it.
func (m *moveFrame) apply(l infoLook) {
	b := theInfoBoxWin
	old := currentInfoLook()
	r, s := placeBox(m.display, m.k, l)
	l = l.lookAt(m.display, r) // where it ended up, kept on the display
	setInfoLook(l)
	m.rect = r
	m.paint()
	if l.size != old.size {
		b.redraw()
		return
	}
	// Moving only: slide the drawn windows, without drawing them again.
	b.rect = r
	const flags = SWP_NOSIZE | SWP_NOZORDER | SWP_NOACTIVATE
	if b.hwnd != 0 {
		pSetWindowPos.Call(uintptr(b.hwnd), 0, uintptr(r.Left), uintptr(r.Top), 0, 0, flags)
	}
	if b.statsHwnd != 0 {
		pSetWindowPos.Call(uintptr(b.statsHwnd), 0, uintptr(r.Left), uintptr(r.Top+int32(math.Round(statsTop()*s))), 0, 0, flags)
	}
}

// resizedTo is the look when the frame's bottom right corner is dragged by
// (dx, dy), its top left corner staying where it is.
func resizedTo(f RECT, k float64, l infoLook, from RECT, fromSize float64, dx, dy int32) infoLook {
	grow := math.Max(float64(from.W()+dx)/float64(from.W()), float64(from.H()+dy)/float64(from.H()))
	l.size = min(max(fromSize*grow, minInfoSize), maxInfoSize)
	r, _ := placeBox(f, k, l)
	return l.lookAt(f, RECT{from.Left, from.Top, from.Left + r.W(), from.Top + r.H()})
}

// at says what a press at a screen point would do.
func (m *moveFrame) at(p POINT) dragKind {
	grip := int32(28 * m.k)
	hx, hy := m.hintAt()
	d := RECT{hx + m.done.Left, hy + m.done.Top, hx + m.done.Right, hy + m.done.Bottom}
	switch {
	case p.X >= d.Left && p.X < d.Right && p.Y >= d.Top && p.Y < d.Bottom:
		return dragDone
	case p.X >= m.rect.Right-grip && p.Y >= m.rect.Bottom-grip:
		return dragSize
	}
	return dragMove
}

// hintAt is where the instructions go: the middle of the frame, in screen pixels.
func (m *moveFrame) hintAt() (x, y int32) {
	b := m.hint.Bounds()
	return m.rect.Left + (m.rect.W()-int32(b.Dx()))/2, m.rect.Top + (m.rect.H()-int32(b.Dy()))/2
}

// paint draws the frame: a dark see-through sheet with a border, a grip in the
// bottom right corner and the instructions.
func (m *moveFrame) paint() {
	w, h := int(m.rect.W()), int(m.rect.H())
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := func(r image.Rectangle, c color.RGBA) {
		draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
	}
	line := max(int(2*m.k), 1)
	fill(img.Bounds(), white(1, 0.9))
	fill(img.Bounds().Inset(line), white(0, 0.45))
	grip := int(22 * m.k)
	for y := range grip { // a triangle in the corner
		fill(image.Rect(w-1-y, h-grip+y, w, h-grip+y+1), white(1, 0.9))
	}
	hx, hy := m.hintAt()
	at := image.Pt(int(hx-m.rect.Left), int(hy-m.rect.Top))
	draw.Draw(img, m.hint.Bounds().Add(at), m.hint, image.Point{}, draw.Over)
	updateLayered(m.hwnd, img, true, m.rect, 1)
}

// moveHint draws the instructions and a Done button.
func moveHint(k float64) (*image.RGBA, RECT) {
	renderMu.Lock()
	defer renderMu.Unlock()
	defer freeDrawingBuffersLocked()
	const w, h, bw, bh, by = 330.0, 136.0, 96.0, 32.0, 88.0
	c := newCanvas(int(w*k), int(h*k), k)
	c.fillRoundRect(c.base, 0, 0, w, h, 10, white(0, 0.8)) // readable over whatever is behind
	c.text("Drag to move", w/2, 10, 0, st(18, wSemibold, ibPrimary, 0))
	c.text("Drag the corner or scroll to resize", w/2, 38, 0, st(14, wRegular, ibPrimary, 0))
	c.text("Enter keeps it, Esc puts it back", w/2, 60, 0, st(14, wRegular, ibPrimary, 0))
	c.fillRoundRect(c.base, (w-bw)/2, by, bw, bh, 6, rgba(0.1, 0.45, 0.9, 1))
	c.text("Done", w/2, by+7, 0, st(15, wSemibold, ibPrimary, 0))
	out := c.compose()
	px := func(v float64) int32 { return int32(v * k) }
	return out, RECT{px((w - bw) / 2), px(by), px((w + bw) / 2), px(by + bh)}
}

func moveProc(h windows.HWND, msg uint32, w, lp uintptr) uintptr {
	m := &moving
	if m.hwnd == 0 || h != m.hwnd {
		return defWindowProc(h, msg, w, lp)
	}
	const wmKillFocus, wmMouseWheel, wmCaptureChanged = 0x0008, 0x020A, 0x0215
	var p POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	switch msg {
	case WM_SETCURSOR:
		const idcSizeAll, idcSizeNWSE = 32646, 32642
		id := uintptr(idcSizeAll)
		switch m.at(p) {
		case dragDone:
			id = IDC_HAND
		case dragSize:
			id = idcSizeNWSE
		}
		pSetCursor.Call(loadCursor(id))
		return 1
	case WM_LBUTTONDOWN:
		m.drag, m.from, m.fromRect, m.fromSize = m.at(p), p, m.rect, currentInfoLook().size
		pSetCapture.Call(uintptr(h))
		return 0
	case WM_MOUSEMOVE:
		dx, dy := p.X-m.from.X, p.Y-m.from.Y
		switch m.drag {
		case dragMove:
			r := m.fromRect
			r = RECT{r.Left + dx, r.Top + dy, r.Right + dx, r.Bottom + dy}
			m.apply(currentInfoLook().lookAt(m.display, r))
		case dragSize:
			m.apply(resizedTo(m.display, m.k, currentInfoLook(), m.fromRect, m.fromSize, dx, dy))
		}
		return 0
	case WM_LBUTTONUP:
		done := m.drag == dragDone && m.at(p) == dragDone
		m.drag = dragNone
		pReleaseCapture.Call()
		if done {
			stopMoving(true)
		}
		return 0
	case wmCaptureChanged:
		m.drag = dragNone
		return 0
	case wmMouseWheel:
		m.wheel += int(int16(hiword(w)))
		if n := m.wheel / 120; n != 0 {
			m.wheel -= n * 120
			m.resize(float64(n) * 0.05)
		}
		return 0
	case WM_KEYDOWN:
		const vkReturn, vkEscape, vkHome, vkLeft, vkUp, vkRight, vkDown = 0x0D, 0x1B, 0x24, 0x25, 0x26, 0x27, 0x28
		const vkPlus, vkMinus, vkAdd, vkSubtract = 0xBB, 0xBD, 0x6B, 0x6D
		l := currentInfoLook()
		switch w {
		case vkReturn:
			stopMoving(true)
		case vkEscape:
			stopMoving(false)
		case vkHome:
			l.x, l.y = 0, 0
			m.apply(l)
		case vkLeft:
			l.x -= 0.01
			m.apply(l)
		case vkRight:
			l.x += 0.01
			m.apply(l)
		case vkUp:
			l.y -= 0.01
			m.apply(l)
		case vkDown:
			l.y += 0.01
			m.apply(l)
		case vkPlus, vkAdd:
			m.resize(0.05)
		case vkMinus, vkSubtract:
			m.resize(-0.05)
		}
		return 0
	case wmKillFocus, WM_CLOSE: // went to another program: keep what was done
		uiDo(func() { stopMoving(true) })
		return 0
	}
	return defWindowProc(h, msg, w, lp)
}

// resize makes the box larger or smaller about its middle.
func (m *moveFrame) resize(by float64) {
	l := currentInfoLook()
	l.size += by
	m.apply(l.clamped())
}

var (
	pSetCapture     = user32.NewProc("SetCapture")
	pReleaseCapture = user32.NewProc("ReleaseCapture")
)
