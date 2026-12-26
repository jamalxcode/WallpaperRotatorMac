package main

import (
	"fmt"
	"image"
	"log"
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The info box's PC line (Windows): processor, memory, battery and free space on
// each drive. It changes every couple of seconds while the rest of the box is redrawn
// once a minute, so it has its own small window lying exactly over its place in
// the box: a full redraw every time would keep the processor busy for nothing.

const (
	statsEvery = 2 * time.Second
	maxDrives  = 3 // more wouldn't fit across the box
)

type pcStats struct {
	cpu, ram   float64 // percent
	hasBattery bool
	battery    int // percent
	pluggedIn  bool
	drives     []driveSpace
	idle, busy uint64 // processor time so far, in 100 ns
}

type driveSpace struct {
	root        string // `C:\`
	free, total uint64 // total 0: no card or disk inserted
}

var (
	pGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	pGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	pGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
)

// readStats takes a new reading; processor use is measured since prev.
func readStats(prev pcStats) pcStats {
	d := pcStats{drives: readDrives()}
	var idle, kernel, user windows.Filetime
	if r, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r != 0 {
		ticks := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
		d.idle = ticks(idle)
		d.busy = ticks(kernel) + ticks(user) - d.idle // kernel time includes idle time
		if d.busy >= prev.busy && d.idle >= prev.idle {
			d.cpu = percent(d.busy-prev.busy, d.busy-prev.busy+d.idle-prev.idle)
		}
	}
	var m struct { // MEMORYSTATUSEX
		length, load     uint32
		total, available uint64
		_                [5]uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	if r, _, _ := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		d.ram = percent(m.total-m.available, m.total)
	}
	var p struct { // SYSTEM_POWER_STATUS
		acLine, flag, percent, saver byte
		life, fullLife               uint32
	}
	if r, _, _ := pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&p))); r != 0 {
		const noBattery, unknown = 128, 255
		d.hasBattery = p.flag != unknown && p.flag&noBattery == 0 && p.percent <= 100
		d.battery, d.pluggedIn = int(p.percent), p.acLine == 1
	}
	return d
}

// readDrives lists the PC's own and removable drives (not network ones, which can hang).
func readDrives() []driveSpace {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []driveSpace
	for i := 0; i < 26 && len(out) < maxDrives; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		d := driveSpace{root: string(rune('A'+i)) + `:\`}
		if t := windows.GetDriveType(u16(d.root)); t != windows.DRIVE_FIXED && t != windows.DRIVE_REMOVABLE {
			continue
		}
		if windows.GetDiskFreeSpaceEx(u16(d.root), &d.free, &d.total, nil) != nil {
			d.free, d.total = 0, 0
		}
		out = append(out, d)
	}
	return out
}

func percent(part, whole uint64) float64 {
	if whole == 0 {
		return 0
	}
	return math.Min(float64(part)/float64(whole)*100, 100)
}

// statCell is one figure of the line: its name, its value and how full its bar is.
type statCell struct {
	name, value string
	full        float64 // percent
	low         bool    // running out: a full drive, an empty battery
}

func (d pcStats) cells() []statCell {
	cells := []statCell{
		{name: "CPU", value: fmt.Sprintf("%.0f%%", d.cpu), full: math.Round(d.cpu)},
		{name: "Memory", value: fmt.Sprintf("%.0f%%", d.ram), full: math.Round(d.ram)},
	}
	if d.hasBattery {
		c := statCell{name: "Battery", value: fmt.Sprintf("%d%%", d.battery), full: float64(d.battery)}
		if d.pluggedIn {
			c.value = "⚡" + c.value
		}
		c.low = d.battery <= 20 && !d.pluggedIn
		cells = append(cells, c)
	}
	for _, v := range d.drives {
		c := statCell{name: v.root[:2], value: "Empty"}
		if v.total > 0 {
			c.full = math.Round(percent(v.total-v.free, v.total))
			c.low = c.full >= 95
			c.value = fmt.Sprintf("%.0f GB free", float64(v.free)/(1<<30))
			if tb := float64(v.free) / (1 << 40); tb >= 1 {
				c.value = fmt.Sprintf("%.1f TB free", tb)
			}
		}
		cells = append(cells, c)
	}
	return cells
}

const statGap = 26.0

// statColumn is where cell i of n goes across the box (design units).
func statColumn(i, n int) (x, w float64) {
	w = (ibW - 2*ibPad - statGap*float64(n-1)) / float64(n)
	return ibPad + float64(i)*(w+statGap), w
}

// statSize is the text size at which every name and value fits its column.
func statSize(c *canvas, cells []statCell) float64 {
	size := 16.0
	fit := size
	for i, v := range cells {
		_, w := statColumn(i, len(cells))
		need := c.measure(v.name, st(size, wRegular, ibPrimary, 0)) + 6 + c.measure(v.value, st(size, wSemibold, ibPrimary, 0))
		fit = math.Min(fit, size*w/need)
	}
	return math.Floor(fit*2) / 2 // steps, so it doesn't change with every figure
}

// renderStats draws the PC line, see-through, as wide as the box and ibStatsH high.
func renderStats(cells []statCell, s float64) *image.RGBA {
	renderMu.Lock()
	defer renderMu.Unlock()
	defer freeDrawingBuffersLocked()
	defer releaseEmojiFont()
	c := newCanvas(int(math.Round(ibW*s)), int(math.Round(ibStatsH*s)), s)
	size := statSize(c, cells)
	top := 13 + (16-size)*0.95 // the same baseline at any size
	for i, v := range cells {
		x, w := statColumn(i, len(cells))
		c.text(v.name, x, top, -1, st(size, wRegular, ibSecondary, 0))
		c.text(v.value, x+w, top, 1, st(size, wSemibold, ibPrimary, 0))
		c.fillRoundRect(c.lineShadow, x-1, 38, w+2, 7, 3.5, image.White)
		c.fillRoundRect(c.lines, x, 39, w, 5, 2.5, white(1, 0.4))
		if v.full > 0 {
			col := ibUp
			if v.low {
				col = ibDown
			}
			c.fillRoundRect(c.lines, x, 39, math.Max(w*v.full/100, 5), 5, 2.5, col)
		}
	}
	return c.compose()
}

// statsLinks are the line's click areas: Task Manager, power settings and each
// drive's window.
func statsLinks(d pcStats) []linkRect {
	n := len(d.cells())
	x, _ := statColumn(0, n)
	x1, w1 := statColumn(1, n)
	links := []linkRect{{kind: linkTasks, x: x - 8, y: ibStatsRule + 8, w: x1 + w1 - x + 16, h: ibStatsH - 14}}
	add := func(i int, k infoLink, target string) {
		x, w := statColumn(i, n)
		links = append(links, linkRect{kind: k, x: x - 8, y: ibStatsRule + 8, w: w + 16, h: ibStatsH - 14, url: target})
	}
	if d.hasBattery {
		add(2, linkBattery, "")
	}
	for i, v := range d.drives {
		add(n-len(d.drives)+i, linkDrive, v.root)
	}
	return links
}

// ---- its window

// statsLoop keeps the line current while the box is on.
func (b *infoBoxWindow) statsLoop(stop chan struct{}) {
	last := readStats(pcStats{})
	last.cpu = 0
	shown := ""
	// The first reading has nothing to compare with, so the next one comes soon.
	t := time.NewTimer(300 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-b.statsPoke: // the box was drawn, perhaps at another size
			shown = ""
		case <-t.C:
			t.Reset(statsEvery)
			b.mu.Lock()
			off := b.screenOff
			b.mu.Unlock()
			if off {
				continue
			}
			before := fmt.Sprint(statsLinks(last))
			last = readStats(last)
			if fmt.Sprint(statsLinks(last)) != before {
				b.redraw() // a drive came or went: the click areas move too
			}
		}
		_, s := placement()
		cells := last.cells()
		key := fmt.Sprint(cells, s)
		if key == shown {
			continue
		}
		shown = key
		img := renderStats(cells, s)
		uiDo(func() { b.showStats(img, s) })
	}
}

// showStats puts the line in its place in the box (UI thread).
func (b *infoBoxWindow) showStats(img *image.RGBA, s float64) {
	b.mu.Lock()
	on := b.on
	b.mu.Unlock()
	if !on || b.hwnd == 0 || s != b.scale { // the box itself comes first
		return
	}
	if !isWindow(b.statsHwnd) {
		b.statsHwnd = createWindow(WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, infoClass, "Info Box PC", WS_POPUP, 0, 0, 0, 0, 0, 0)
		if b.statsHwnd == 0 {
			logOnce("info box: couldn't make the PC line's window")
			return
		}
		ownByDesktop(b.statsHwnd)
		log.Print("info box: PC line shown")
	}
	w, h := int32(img.Bounds().Dx()), int32(img.Bounds().Dy())
	x, y := b.rect.Left, b.rect.Top+int32(math.Round(ibStatsRule*s))
	at := RECT{x, y, x + w, y + h}
	if v, _, _ := pIsWindowVisible.Call(uintptr(b.statsHwnd)); v == 0 || windowRect(b.statsHwnd) != at {
		b.raiseStats(at)
	}
	updateLayered(b.statsHwnd, img, true, at)
}

func (b *infoBoxWindow) raiseStats(at RECT) {
	reown(b.statsHwnd)
	pSetWindowPos.Call(uintptr(b.statsHwnd), aboveDesktop(), uintptr(at.Left), uintptr(at.Top), uintptr(at.W()), uintptr(at.H()), SWP_NOACTIVATE|SWP_SHOWWINDOW)
}

// followStats keeps the line on the box after the box was drawn or moved (UI thread).
func (b *infoBoxWindow) followStats(oldScale float64) {
	if isWindow(b.statsHwnd) {
		if oldScale != b.scale {
			showWindow(b.statsHwnd, SW_HIDE) // drawn again at the new size in a moment
		} else {
			r := windowRect(b.statsHwnd)
			x, y := b.rect.Left, b.rect.Top+int32(math.Round(ibStatsRule*b.scale))
			b.raiseStats(RECT{x, y, x + r.W(), y + r.H()})
		}
	}
	select {
	case b.statsPoke <- struct{}{}:
	default:
	}
}
