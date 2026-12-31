package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// renderInfoBox draws the info box like the macOS one (infobox_darwin.m). The
// layout is in the same design units (740 × 691: the Mac's 633 plus the PC line) and scaled by s to pixels.
// brightness(x, y, w, h) gives how bright the wallpaper is behind a part of the
// box (design units), 0..1, or -1 if unknown.

const (
	ibW, ibH, ibPad = 740.0, 633.0 + ibStatsH, 28.0
	ibRows          = 11
	ibRowY          = 226.0
	ibRowPitch      = 27.0
	ibStatsRule     = ibRowY + ibRows*ibRowPitch + 14
	ibStatsH        = 58.0 // the PC line (infobox_stats_windows.go)
	ibFootRule      = ibStatsRule + ibStatsH
	ibScaleRefW     = 828.0
	ibScreenShare   = 0.44
	ibPanelAlpha    = 0.30  // the shade over the blurred wallpaper
	ibPlainAlpha    = 0.40  // the shade alone, when the wallpaper can't be read
	ibPrayerY       = 106.0 // the prayer line, under the time and weather
	ibPrayerH       = 64.0  // everything below it moves down by this much
)

// prayersShown: the box on screen has its prayer line, so it's taller.
var prayersShown atomic.Bool

// prayerRoom is the prayer line's height, 0 when it's off.
func prayerRoom() float64 {
	if prayersShown.Load() {
		return ibPrayerH
	}
	return 0
}

func boxHeight() float64 { return ibH + prayerRoom() }

// statsTop is where the PC line starts in the box.
func statsTop() float64 { return ibStatsRule + prayerRoom() }

type infoLink int

const (
	linkClock infoLink = iota
	linkWeather
	linkHeat
	linkVideo
	linkRadio
	linkReader
	linkNews
	linkAwake   // the coffee cup: Keep Screen On
	linkChart   // a row's mini chart: its TradingView page (url)
	linkPrayer  // the prayer row: rahmahinstitute.com
	linkTasks   // CPU, GPU and memory: Task Manager
	linkBattery // power settings
	linkDrive   // a drive: its folder (url)
	linkVPN     // the shield: ExpressVPN on or off
)

type linkRect struct {
	kind       infoLink
	x, y, w, h float64 // design units
	url        string  // linkChart and linkDrive only
	tip        string  // shown while pointing at it (linkVPN only)
}

var (
	ibPrimary   = color.RGBA{255, 255, 255, 255}
	ibSecondary = white(0.9, 1)
	ibUp        = rgba(0.42, 0.66, 1.0, 1)
	ibDown      = rgba(0.96, 0.70, 0.29, 1)
	ibAlert     = rgba(1.0, 0.45, 0.42, 1)
)

// weatherEmoji stands in for the SF Symbols the Mac uses.
var weatherEmoji = map[string]string{
	"sun.max": "☀", "moon.stars": "🌙", "moon": "🌙", "cloud.sun": "⛅", "cloud.moon": "☁",
	"cloud": "☁", "cloud.fog": "🌫", "cloud.drizzle": "🌦", "cloud.heavyrain": "🌧", "cloud.rain": "🌧",
	"cloud.snow": "🌨", "cloud.sun.rain": "🌦", "cloud.moon.rain": "🌧", "cloud.bolt.rain": "⛈",
	"sun.haze": "🌫", "moon.haze": "🌫",
}

func st(size float64, w weight, col color.RGBA, kern float64) textStyle {
	return textStyle{size: size, w: w, col: col, kern: kern}
}

func timeIn(zone string, now time.Time) string {
	if zone == "" {
		return now.Format(clockLayout())
	}
	loc := cachedLocation(zone)
	if loc == nil {
		return "--:--"
	}
	return now.In(loc).Format(clockLayout())
}

var zoneCache sync.Map // zone name → *time.Location (parsing tzdata each minute is wasteful)

func cachedLocation(zone string) *time.Location {
	if l, ok := zoneCache.Load(zone); ok {
		return l.(*time.Location)
	}
	l, err := time.LoadLocation(zone)
	if err != nil {
		return nil
	}
	zoneCache.Store(zone, l)
	return l
}

// renderMu lets one drawing run at a time: the cached font faces reuse their
// glyph buffers and aren't safe to share between goroutines.
var renderMu sync.Mutex

func renderInfoBox(d infoData, s float64, now time.Time, brightness func(x, y, w, h float64) float64) (*image.RGBA, []linkRect) {
	renderMu.Lock()
	defer renderMu.Unlock()
	return renderInfoBoxLocked(d, s, now, brightness, nil)
}

// renderInfoBoxLocked is renderInfoBox for callers already holding renderMu.
// cloud(w, h) gives the blurred wallpaper behind the box at that size (nil if unknown).
func renderInfoBoxLocked(d infoData, s float64, now time.Time, brightness func(x, y, w, h float64) float64, cloud func(w, h int) *image.RGBA) (*image.RGBA, []linkRect) {
	defer releaseEmojiFont() // the emoji drawn are kept as images; the 13 MB font isn't
	// The drawing layers (~30 MB at high DPI) are used once a minute for a fraction
	// of a second: let them go rather than hold them in between.
	defer freeDrawingBuffersLocked()
	down := 0.0 // how far everything below the prayer line moves
	if len(d.Prayers) > 0 {
		down = ibPrayerH
	}
	W, H := int(math.Round(ibW*s)), int(math.Round((ibH+down)*s))
	c := newCanvas(W, H, s)
	var links []linkRect
	link := func(k infoLink, x, y, w, h float64) {
		links = append(links, linkRect{kind: k, x: x - 8, y: y - 4, w: w + 16, h: h + 8})
	}

	// panel
	shade := ibPlainAlpha
	if cloud != nil {
		if img := cloud(W, H); img != nil {
			fillPolys(c.base, [][]pt{c.roundRect(0, 0, ibW, ibH+down, 26)}, img)
			shade = ibPanelAlpha
		}
	}
	c.fillRoundRect(c.base, 0, 0, ibW, ibH+down, 26, rgba(0.07, 0.075, 0.09, shade))
	c.strokeRoundRect(c.base, 0.5, 0.5, ibW-1, ibH+down-1, 25.5, 1, white(1, 0.22)) // a glassy edge

	// ---- local time, date and weather
	timeW := c.text(now.Format(clockLayout()), ibPad-2, 18, -1, st(46, wSemibold, ibPrimary, 0.5))
	date := strings.ToUpper(now.Format(dateLayout()))
	dateW := c.text(d.City+" · "+date, ibPad, 72, -1, st(17, wRegular, ibSecondary, 1))
	link(linkClock, ibPad-2, 20, math.Max(timeW, dateW)+2, 76)

	right := ibW - ibPad
	tempW, rangeW := 0.0, 0.0
	if d.Temp != "" {
		tempW = c.text(d.Temp, right, 24, 1, st(32, wSemibold, ibPrimary, 0))
	}
	if d.Range != "" {
		rangeW = c.text(d.Range, right, 70, 1, st(17, wRegular, ibSecondary, 0))
	}
	weatherLeft := right - math.Max(tempW, rangeW)
	if e := weatherEmoji[d.Icon]; e != "" {
		// Just left of the temperature, so it stays clear of the 📰 however long the forecast line is.
		iconRight := right - tempW - 14
		ew := c.measure(e, st(30, wRegular, ibPrimary, 0))
		c.text(e, iconRight-ew, 26, -1, st(30, wRegular, ibPrimary, 0))
		link(linkWeather, iconRight-ew, 24, right-iconRight+ew, 70)
		weatherLeft = math.Min(iconRight-ew, right-rangeW)
	} else if d.Temp != "" {
		link(linkWeather, right-math.Max(tempW, rangeW), 24, math.Max(tempW, rangeW), 70)
	}

	// ---- VPN shield (with ExpressVPN), coffee cup (Keep Screen On), TV, radio, heat, book and newspaper, centred between the time and the weather
	timeRight := ibPad + math.Max(timeW, dateW)
	gapEnd := right
	if weatherLeft > timeRight {
		gapEnd = weatherLeft - 14 // a little air before the weather
	}
	gapMid := (timeRight + gapEnd) / 2
	type icon struct {
		e string
		k infoLink
	}
	media := []icon{{"☕", linkAwake}, {"📺", linkVideo}, {"📻", linkRadio}, {"🔥", linkHeat}, {"📖", linkReader}, {"📰", linkNews}}
	smallest := 0.54
	if d.VPN != "" { // ExpressVPN's shield comes first
		media = append([]icon{{"🛡", linkVPN}}, media...)
		smallest = 0.47
	}
	n := float64(len(media))
	step := math.Max(56, math.Min(80, (gapEnd-timeRight-56)/(n-1)))
	// Long city names (or the shield) leave less than full-size emoji need: draw them smaller
	// instead of over the text.
	fit := math.Max(smallest, math.Min(1, (gapEnd-timeRight)/(56*n)))
	if fit < 1 {
		step = 56 * fit
	}
	top := 26 + (1-fit)*27 // same middle line at any size
	for i, m := range media {
		cx := gapMid + (float64(i)-(n-1)/2)*step
		style := st(46*fit, wRegular, ibPrimary, 0)
		if m.k == linkVPN {
			ew := c.shield(m.e, cx, top, style, d.VPN)
			ew = math.Min(ew, step-16)
			link(m.k, cx-ew/2, top, ew, 52*fit)
			links[len(links)-1].tip = vpnTip(d.VPN, d.VPNPlace)
			continue
		}
		glow := white(1, 1)
		if m.k == linkAwake {
			if d.Awake {
				glow = color.RGBA{255, 158, 26, 255}
			} else {
				style.recolour = emptyCup
			}
		}
		c.aura(m.e, cx, top, style, glow)
		ew := c.text(m.e, cx, top, 0, style)
		if m.k == linkAwake && d.Awake {
			c.steam(cx-2*fit, top+15*fit, fit)
		}
		ew = math.Min(ew, step-16) // link adds 8 a side: no overlap, so an icon's edge never opens its neighbour
		link(m.k, cx-ew/2, top, ew, 52*fit)
	}
	c.rule(106)
	if down > 0 {
		c.prayers(d.Prayers, d.PrayerPlace, d.PrayerFlag)
		link(linkPrayer, ibPad, ibPrayerY+7, ibW-2*ibPad, ibPrayerH-14) // the green band
		c.rule(106 + down)
	}

	// ---- world clocks
	clocks := []struct{ name, zone string }{
		{"NEW YORK", "America/New_York"}, {"LONDON", "Europe/London"}, {"SINGAPORE", "Asia/Singapore"}, {"TOKYO", "Asia/Tokyo"},
	}
	colW := (ibW - 2*ibPad) / float64(len(clocks))
	for i, k := range clocks {
		cx := ibPad + colW*(float64(i)+0.5)
		c.text(k.name, cx, 114+down, 0, st(16, wRegular, ibSecondary, 1))
		c.text(timeIn(k.zone, now), cx, 134+down, 0, st(25, wSemibold, ibPrimary, 0.5))
	}
	link(linkClock, ibPad, 113+down, ibW-2*ibPad, 53)
	c.rule(175 + down)

	// ---- this month and next
	calW := 7 * 46.0
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	monthGap := 14.0
	monthW := (calW - monthGap) / 2
	c.month(first, now.Day(), ibPad, monthW, down)
	c.month(first.AddDate(0, 1, 0), 0, ibPad+monthW+monthGap, monthW, down)

	// ---- markets
	mx, mr := ibPad+calW+36, ibW-ibPad
	c.text("MARKETS", mx, 196+down, -1, st(17, wMedium, ibPrimary, 1))
	c.text("DAY %", mr, 196+down, 1, st(17, wRegular, ibSecondary, 1))
	for i, m := range d.Markets {
		if i >= ibRows {
			break
		}
		y := ibRowY + down + ibRowPitch*float64(i)
		shade := white(0, 0.32)
		if i%2 == 1 {
			shade = white(1, 0.07)
		}
		c.fillRoundRect(c.base, mx-8, y-2, mr-mx+16, ibRowPitch-1, 6, shade)
		c.text(m.Sym, mx, y, -1, st(17, wMedium, ibPrimary, 0.5))
		if !m.OK {
			c.text("—", mr, y, 1, st(17, wRegular, ibSecondary, 0))
			continue
		}
		up := m.Chg >= 0
		flat := m.Yield && math.Round(m.Chg*100) == 0
		col := ibDown
		switch {
		case flat:
			col = ibSecondary
		case up:
			col = ibUp
		}
		c.spark(m.Spark, mx+70, y+2, 62, 18, col)
		if m.Chart != "" && len(m.Spark) >= 2 { // clicking the mini chart opens it on TradingView
			links = append(links, linkRect{kind: linkChart, x: mx + 66, y: y - 1, w: 70, h: 24, url: m.Chart})
		}
		arrow, sign := "▼", "−"
		if up {
			arrow, sign = "▲", "+"
		}
		var pct string
		switch {
		case flat:
			pct = "0 bp"
		case m.Yield:
			pct = fmt.Sprintf("%s %s%.0f bp", arrow, sign, math.Abs(math.Round(m.Chg*100)))
		default:
			pct = fmt.Sprintf("%s %s%.2f%%", arrow, sign, math.Abs(m.Chg))
		}
		pctW := c.text(pct, mr, y, 1, st(17, wRegular, col, 0))
		c.text(m.Price, mr-math.Max(112, pctW+16), y+1, 1, st(15, wRegular, ibSecondary, 0))
	}
	c.rule(ibStatsRule + down) // the PC line goes below it, in its own window
	foot := ibFootRule + down
	c.rule(foot)

	// ---- footer
	c.text(d.Status, ibPad, foot+16, -1, st(16, wRegular, ibSecondary, 0))
	heat := "Loading prices…"
	if d.Updated != "" {
		heat = "Prices " + d.Updated + " · heat.sala.company"
	}
	heatW := c.text(heat, mr, foot+16, 1, st(16, wRegular, ibSecondary, 0))
	link(linkHeat, mr-heatW, foot+16, heatW, 22)

	out := c.compose()

	// ---- the picture on the desktop now, on a solid tab
	if d.Picture != "" || d.Credit != "" {
		c.pictureTab(out, d.Picture, d.Credit, foot, brightness)
	}
	return out, links
}

// rule is a thin light line across the box with a soft dark edge.
func (c *canvas) rule(y float64) {
	c.fillRect(c.lineShadow, ibPad, y+1, ibW-2*ibPad, 2, image.White)
	c.fillRect(c.lines, ibPad, y, ibW-2*ibPad, 1, white(1, 0.55))
}

// prayers draws the day's prayers in one row. The one whose time it is sits on a blue
// highlight whose edge is a Gaussian blur (the next one's time turns amber in its last minutes); the others
// get a wide dark shadow, on top of the usual outline, so they read on any picture.
func (c *canvas) prayers(list []infoPrayer, place, flag string) {
	const y, gap = ibPrayerY + 13, 7.0
	// a see-through green band behind the whole row
	c.fillRoundRect(c.base, ibPad-8, ibPrayerY+3, ibW-2*ibPad+16, ibPrayerH-6, 8, rgba(0.16, 0.70, 0.38, 0.30))
	colW := (ibW - 2*ibPad) / float64(len(list))
	for i, p := range list {
		na, ta := st(18, wRegular, ibSecondary, 0.3), st(18, wSemibold, ibPrimary, 0.3)
		if p.Now {
			na, ta = st(18, wSemibold, ibPrimary, 0.3), st(18, wBold, ibPrimary, 0.3)
		}
		if p.Soon {
			ta.col = rgba(1, 0.80, 0.36, 1)
		}
		nameW := c.measure(p.Name, na)
		w := nameW + gap + c.measure(p.Time, ta)
		x := ibPad + colW*(float64(i)+0.5) - w/2
		if p.Now {
			c.softSpot(x-7, y-1, w+14, 24, 7, 1.2, white(0, 0.6))
			c.softSpot(x-7, y-1, w+14, 24, 5, 2, rgba(0.24, 0.45, 0.78, 1))
		} else {
			c.softSpot(x-2, y+3, w+4, 18, 6, 1.2, white(0, 0.5))
		}
		c.text(p.Name, x, y, -1, na)
		c.text(p.Time, x+nameW+gap, y, -1, ta)
	}
	if place != "" { // where the times are for, small underneath
		const top, high, gap = ibPrayerY + 41, 13.0, 6.0
		place = "Prayer times · " + place
		style := st(12, wRegular, ibSecondary, 0.3)
		pic, wide := flagPicture(flag), 0.0
		if pic != nil {
			wide = high * float64(pic.Bounds().Dx()) / float64(pic.Bounds().Dy())
		}
		x := (ibW - c.measure(place, style) - gap - wide) / 2
		w := c.text(place, x, top, -1, style)
		if pic != nil {
			c.picture(pic, x+w+gap, top+1.5, wide, high)
		}
	}
}

// softSpot is a rounded patch with a Gaussian-blurred edge (sigma in design units);
// dense above 1 keeps its middle solid.
func (c *canvas) softSpot(x, y, w, h, sigma, dense float64, col color.RGBA) {
	poly := c.roundRect(x, y, w, h, h/2)
	area := polyBounds(poly).Inset(-int(math.Ceil(3 * sigma * c.s))).Intersect(c.base.Bounds())
	shape := image.NewAlpha(area)
	fillPolys(shape, [][]pt{poly}, image.Opaque)
	m := blur(shape, sigma*c.s)
	for i := range m {
		m[i] = float32(math.Min(1, float64(m[i])*dense))
	}
	paintMaskAt(c.base, m, area.Dx(), area.Dy(), area.Min, col)
	putFloats(m)
}

// month draws one month as a compact grid with today highlighted (today 0 = none).
func (c *canvas) month(first time.Time, today int, x0, width, down float64) {
	const headH, rowH = 24.0, 31.5
	top, headY, gridTop := 196+down, 222+down, 218+down
	cellW := width / 7
	c.text(strings.ToUpper(first.Format("January 2006")), x0, top, -1, st(13, wMedium, ibPrimary, 0.8))

	bottom := gridTop + headH + 6*rowH
	grid := white(1, 0.38)
	for col := 1; col < 7; col++ {
		x := math.Round(x0+float64(col)*cellW) + 0.5
		c.dotted(c.lines, x, gridTop, x, bottom, 1, 2.5, grid)
		c.dotted(c.lineShadowRGBA(), x, gridTop, x, bottom, 1, 2.5, image.White)
	}
	for row := 1; row < 6; row++ {
		y := math.Round(gridTop+headH+float64(row)*rowH) + 0.5
		c.dotted(c.lines, x0, y, x0+width, y, 1, 2.5, grid)
	}
	hy := math.Round(gridTop+headH) + 0.5
	c.dotted(c.lines, x0, hy, x0+width, hy, 1, 2.5, white(1, 0.6))

	for i, d := range []string{"S", "M", "T", "W", "T", "F", "S"} {
		c.text(d, x0+cellW*(float64(i)+0.5), headY+2, 0, st(12, wRegular, ibSecondary, 0))
	}
	offset := int(first.Weekday())
	days := first.AddDate(0, 1, -1).Day()
	for day := 1; day <= days; day++ {
		slot := offset + day - 1
		col, row := slot%7, slot/7
		cellX, cellY := x0+cellW*float64(col), gridTop+headH+rowH*float64(row)
		w := wRegular
		if day == today {
			c.fillRoundRect(c.base, cellX+1.5, cellY+2.5, cellW-3, rowH-5, 5, rgba(0.30, 0.50, 0.78, 0.95))
			w = wBold
		}
		c.text(fmt.Sprint(day), cellX+cellW/2, cellY+(rowH-17)/2, 0, st(13, w, ibPrimary, 0))
	}
}

// aura is a soft glow around a clickable emoji, following its shape as on the
// Mac, so it reads as a button. It reaches past the emoji's dark outline.
func (c *canvas) aura(e string, cx, top float64, st textStyle, col color.RGBA) {
	px := st.size * c.s
	g := emojiGlyphFor([]rune(e)[0], px)
	if g == nil {
		return
	}
	// where text() puts the emoji
	left, baseline := (cx-c.measure(e, st)/2)*c.s, (top+st.size*0.95)*c.s
	at := image.Pt(int(math.Floor(left)), int(math.Floor(baseline))).Add(g.off)
	b := g.mask.Bounds()
	m := blur(dilate(g.mask, 5*c.s), 4.5*c.s)
	paintMaskAt(c.base, m, b.Dx(), b.Dy(), at, col)
	putFloats(m)
}

// shield draws the VPN shield: grey with a white glow while off, amber with three dots
// while it's changing, green with a tick while on. Without
// ExpressVPN: grey with a blue download arrow. Returns its width.
func (c *canvas) shield(e string, cx, top float64, style textStyle, state string) float64 {
	tint, glow := white(1, 1), white(1, 1)
	switch state {
	case "on":
		tint, glow = rgba(0.45, 1, 0.62, 1), rgba(0.13, 0.70, 0.34, 1)
	case "connecting", "disconnecting":
		tint, glow = rgba(1, 0.80, 0.40, 1), rgba(0.95, 0.60, 0.10, 1)
	}
	style.recolour = tinted(tint)
	c.aura(e, cx, top, style, glow)
	w := c.text(e, cx, top, 0, style)
	if state == "off" {
		return w
	}
	if state == "missing" {
		glow = rgba(0.16, 0.47, 0.96, 1) // the badge is blue
	}
	// the badge at its lower right, u = 1 at full size
	u := style.size / 46
	x, y, r := cx+14*u, top+39*u, 10*u
	disc := func(x, y, r float64, col color.RGBA) {
		fillPolys(c.fills, [][]pt{c.circle(x*c.s, y*c.s, r*c.s)}, image.NewUniform(col))
	}
	disc(x, y, r+0.75*u, white(1, 1))
	disc(x, y, r-0.75*u, glow)
	if state == "on" {
		c.polyline(c.fills, []pt{{x - 4.6*u, y + 0.2*u}, {x - 1.4*u, y + 3.6*u}, {x + 4.8*u, y - 3.6*u}}, 2.6*u, white(1, 1))
	} else if state == "missing" { // a download arrow
		c.polyline(c.fills, []pt{{x, y - 5*u}, {x, y + 4.6*u}}, 2.6*u, white(1, 1))
		c.polyline(c.fills, []pt{{x - 4.2*u, y + 0.6*u}, {x, y + 4.8*u}, {x + 4.2*u, y + 0.6*u}}, 2.6*u, white(1, 1))
	} else {
		for i := -1.0; i <= 1; i++ {
			disc(x+5*i*u, y, 1.6*u, white(1, 1))
		}
	}
	return w
}

// steam draws three wisps rising from the coffee, fading out at the top. x is the
// middle, y the coffee's surface, u the size (1 = the 46 pt emoji).
func (c *canvas) steam(x, y, u float64) {
	k := u * c.s
	area := image.Rect(int((x-14*u)*c.s), int((y-36*u)*c.s), int((x+14*u)*c.s), int((y+5*u)*c.s))
	m := image.NewAlpha(image.Rect(0, 0, area.Dx(), area.Dy()))
	for _, w := range [][3]float64{{-7, 23, 0.4}, {0, 30, 0.7}, {7, 24, 1.0}} { // place, height, phase
		for i := 0; i <= 120; i++ {
			t := float64(i) / 120
			rad := (0.6 + 1.3*math.Sin(math.Pi*math.Min(1, t*1.1))) * k
			px := x*c.s + (w[0]+2.1*math.Sin(2*math.Pi*t*1.15+w[2]))*k - float64(area.Min.X)
			py := y*c.s - w[1]*t*k - float64(area.Min.Y)
			a := 0.95 * math.Min(1, (0.6+t)) * math.Min(1, (1-t)/0.3)
			for yy := int(py - rad - 1); yy <= int(py+rad+1); yy++ {
				for xx := int(px - rad - 1); xx <= int(px+rad+1); xx++ {
					if !(image.Point{xx, yy}.In(m.Rect)) {
						continue
					}
					edge := math.Min(1, math.Max(0, rad+0.5-math.Hypot(float64(xx)+0.5-px, float64(yy)+0.5-py)))
					if v := uint8(255 * a * edge); v > m.AlphaAt(xx, yy).A {
						m.SetAlpha(xx, yy, color.Alpha{A: v})
					}
				}
			}
		}
	}
	soft := blur(m, 0.4*k)
	paintMaskAt(c.fills, soft, area.Dx(), area.Dy(), area.Min, white(1, 1))
	putFloats(soft)
}

// lineShadowRGBA lets dotted() draw into the alpha shadow layer too.
func (c *canvas) lineShadowRGBA() *alphaAsRGBA { return &alphaAsRGBA{c.lineShadow} }

// spark draws the day's prices as one line in a faint box, scaled to the day's range.
func (c *canvas) spark(pts []float64, x, y, w, h float64, col color.RGBA) {
	if len(pts) < 2 {
		return
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range pts {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	c.fillRoundRect(c.base, x, y, w, h, 3, white(0, 0.25))
	c.strokeRoundRect(c.base, x, y, w, h, 3, 1/c.s, white(1, 0.35))
	ix, iy, iw, ih := x+4, y+3, w-8, h-6
	line := make([]pt, len(pts))
	for i, v := range pts {
		f := 0.5
		if hi > lo {
			f = (v - lo) / (hi - lo)
		}
		line[i] = pt{ix + iw*float64(i)/float64(len(pts)-1), iy + ih - ih*f}
	}
	c.polyline(c.lineShadowRGBA(), line, 3.2, image.White)
	c.polyline(c.lines, line, 1.6, col)
}

// compose stacks the layers: shapes, line shadows, lines, text glow, outline, fills.
func (c *canvas) compose() *image.RGBA {
	out := c.base // composed in place: no extra full-size image
	m := blur(c.lineShadow, 1.2*c.s)
	paintMask(out, m, c.w, c.h, 0, 0, white(0, 0.6))
	putFloats(m)
	over(out, c.lines)
	outline := dilate(c.textMask, 1.1*c.s)
	m = blur(outline, 3*c.s)
	paintMask(out, m, c.w, c.h, 0, int(math.Round(c.s)), white(0, 0.9))
	putFloats(m)
	m = alphaFloats(outline)
	paintMask(out, m, c.w, c.h, 0, 0, white(0, 0.8))
	putFloats(m)
	over(out, c.fills)
	return out
}

// pictureTab draws the wallpaper's title and credit on a solid tab: white with
// black letters over a bright part of the picture, black with white letters
// over a dark one. The tab hugs its contents and is centred in the box.
func (c *canvas) pictureTab(out *image.RGBA, picture, credit string, foot float64, brightness func(x, y, w, h float64) float64) {
	y, x := foot+48, ibPad
	lum := -1.0
	if brightness != nil {
		lum = brightness(ibPad-10, y-5, ibW-2*ibPad+20, 34)
	}
	light := lum > 0.55
	ink, inkSoft, tab := white(0.05, 1), white(0.30, 1), white(1, 1)
	if !light {
		ink, inkSoft, tab = white(1, 1), white(0.80, 1), white(0.06, 1)
	}
	ta := textStyle{size: 16, w: wMedium, col: ink, plain: true}
	ca := textStyle{size: 15, w: wRegular, col: inkSoft, plain: true}
	icon := "🖼"
	iconW := c.measure(icon, textStyle{size: 16, plain: true})
	textX := x + iconW + 10
	tail := ""
	if credit != "" {
		if picture != "" {
			tail = "  ·  "
		}
		tail += credit
	}
	room := ibW - ibPad - textX
	tailW := math.Min(math.Ceil(c.measure(tail, ca)), room*0.6)
	titleW := math.Min(math.Ceil(c.measure(picture, ta)), room-tailW)
	tabW := math.Min(textX+titleW+tailW+12, ibW-ibPad+10) - (x - 10)
	shift := math.Floor((ibW-tabW)/2) - (x - 10)
	x += shift
	textX += shift

	// soft dark lift, then a halo in the tab's own colour, then the tab
	// Work in a strip just around the tab (with room for the blur), not the whole box.
	poly := c.roundRect(x-10, y-5, tabW, 34, 9)
	margin := int(math.Ceil(30 * c.s))
	area := polyBounds(poly).Inset(-margin).Intersect(out.Bounds())
	shape := image.NewAlpha(area)
	fillPolys(shape, [][]pt{poly}, image.Opaque)
	aw, ah := area.Dx(), area.Dy()
	liftA := 0.55
	if light {
		liftA = 0.35
	}
	paintMaskAt(out, blur(shape, 5*c.s), aw, ah, area.Min.Add(image.Pt(0, int(math.Round(2*c.s)))), white(0, liftA))
	halo := blur(shape, 9*c.s)
	for i := range halo {
		halo[i] = float32(math.Min(1, float64(halo[i])*2.2))
	}
	paintMaskAt(out, halo, aw, ah, area.Min, tab)
	paintMaskAt(out, alphaFloats(shape), aw, ah, area.Min, tab)

	// the tab's text has no outline, so it's drawn straight onto the result
	ic := textStyle{size: 15, plain: true, target: out}
	c.drawRun(icon, x, y+2, iconW+2, ic)
	ta.target, ca.target = out, out
	if picture != "" {
		c.drawRun(picture, textX, y+2, titleW, ta)
	}
	if tail != "" {
		c.drawRun(tail, textX+titleW, y+3, tailW, ca)
	}
}

// alphaAsRGBA lets RGBA drawing code paint into an alpha mask.
type alphaAsRGBA struct{ a *image.Alpha }

func (m *alphaAsRGBA) ColorModel() color.Model { return color.RGBAModel }
func (m *alphaAsRGBA) Bounds() image.Rectangle { return m.a.Bounds() }
func (m *alphaAsRGBA) At(x, y int) color.Color {
	v := m.a.AlphaAt(x, y).A
	return color.RGBA{v, v, v, v}
}
func (m *alphaAsRGBA) Set(x, y int, c color.Color) {
	_, _, _, a := c.RGBA()
	m.a.SetAlpha(x, y, color.Alpha{uint8(a >> 8)})
}
