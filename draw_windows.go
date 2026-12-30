package main

// Drawing helpers for the info box: anti-aliased shapes, text with Windows
// fonts, colour emoji (COLR/CPAL in Segoe UI Emoji), blur and outlines.
// Everything is drawn in pure Go into premultiplied RGBA images.

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// ---- fonts

type weight int

const (
	wRegular weight = iota
	wMedium
	wSemibold
	wBold
)

var fonts struct {
	once  sync.Once
	byW   map[weight]*opentype.Font
	faces sync.Map // faceKey → font.Face
	emoji *colrFont
}

type faceKey struct {
	w    weight
	size float64
}

func fontsDir() string {
	if d := os.Getenv("WINDIR"); d != "" {
		return filepath.Join(d, "Fonts")
	}
	return `C:\Windows\Fonts`
}

func loadFonts() {
	fonts.byW = map[weight]*opentype.Font{}
	load := func(name string, fallback []byte) *opentype.Font {
		if b, err := os.ReadFile(filepath.Join(fontsDir(), name)); err == nil {
			if f, err := opentype.Parse(b); err == nil {
				return f
			}
		}
		f, _ := opentype.Parse(fallback)
		return f
	}
	fonts.byW[wRegular] = load("segoeui.ttf", goregular.TTF)
	fonts.byW[wSemibold] = load("seguisb.ttf", gobold.TTF)
	fonts.byW[wMedium] = fonts.byW[wSemibold]
	fonts.byW[wBold] = load("segoeuib.ttf", gobold.TTF)
}

// The colour emoji font (Segoe UI Emoji, 13 MB) is loaded only to draw an emoji
// at a size not drawn before, and let go after each drawing of the box: the box
// uses a handful of emoji, kept as small ready-made images.
var emojiFontMu sync.Mutex

func emojiFont() *colrFont {
	if fonts.emoji == nil {
		if b, err := os.ReadFile(filepath.Join(fontsDir(), "seguiemj.ttf")); err == nil {
			fonts.emoji = parseCOLR(b)
		}
	}
	return fonts.emoji
}

// releaseEmojiFont lets the emoji font go (it's reloaded if ever needed again).
func releaseEmojiFont() {
	emojiFontMu.Lock()
	fonts.emoji = nil
	emojiFontMu.Unlock()
}

type emojiKey struct {
	r  rune
	px float64
}

// emojiGlyph is one emoji drawn once: its colours, its shape (for the outline
// and glow), where its top-left sits relative to the pen, and its advance.
type emojiGlyph struct {
	col  *image.RGBA
	mask *image.Alpha
	off  image.Point
	adv  float64
}

var emojiGlyphs = map[emojiKey]*emojiGlyph{}

func emojiGlyphFor(r rune, px float64) *emojiGlyph {
	emojiFontMu.Lock()
	defer emojiFontMu.Unlock()
	k := emojiKey{r, math.Round(px*4) / 4}
	if g, ok := emojiGlyphs[k]; ok {
		return g
	}
	e := emojiFont()
	if e == nil {
		return nil
	}
	pad := int(px/2) + 4
	size := int(px*1.6) + 2*pad
	rect := image.Rect(0, 0, size, size)
	g := &emojiGlyph{col: image.NewRGBA(rect), mask: image.NewAlpha(rect), off: image.Pt(-pad, -(pad + int(px)))}
	g.adv = renderEmojiInto(e, r, float64(pad), float64(pad+int(px)), k.px, g.col, g.mask)
	emojiGlyphs[k] = g
	return g
}

func face(w weight, sizePx float64) font.Face {
	fonts.once.Do(loadFonts)
	k := faceKey{w, math.Round(sizePx*4) / 4}
	if f, ok := fonts.faces.Load(k); ok {
		return f.(font.Face)
	}
	f, err := opentype.NewFace(fonts.byW[w], &opentype.FaceOptions{Size: k.size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	fonts.faces.Store(k, f)
	return f
}

// ---- canvas

// canvas holds the layers of one drawing, in pixels. s converts design units to pixels.
type canvas struct {
	s          float64
	w, h       int
	base       *image.RGBA  // shapes under everything
	lineShadow *image.Alpha // soft dark edge under lines
	lines      *image.RGBA  // rules, grids and chart lines
	textMask   *image.Alpha // every outlined character, for the outline and glow
	fills      *image.RGBA  // text and emoji colours
}

// lastCanvas is reused by the next drawing of the same size: the box is redrawn
// every minute, and fresh full-size layers each time made ~100 MB of garbage.
// Drawing is serialised by renderMu, so one canvas is enough.
var lastCanvas *canvas

func newCanvas(w, h int, s float64) *canvas {
	if c := lastCanvas; c != nil && c.w == w && c.h == h {
		c.s = s
		clear(c.base.Pix)
		clear(c.lineShadow.Pix)
		clear(c.lines.Pix)
		clear(c.textMask.Pix)
		clear(c.fills.Pix)
		return c
	}
	r := image.Rect(0, 0, w, h)
	c := &canvas{s: s, w: w, h: h, base: image.NewRGBA(r), lineShadow: image.NewAlpha(r),
		lines: image.NewRGBA(r), textMask: image.NewAlpha(r), fills: image.NewRGBA(r)}
	lastCanvas = c
	return c
}

// floatBufs recycles the large float buffers blurs use (also only under renderMu).
var floatBufs [][]float32

func getFloats(n int) []float32 {
	for i, b := range floatBufs {
		if cap(b) >= n {
			floatBufs = append(floatBufs[:i], floatBufs[i+1:]...)
			return b[:n]
		}
	}
	return make([]float32, n)
}

// putFloats returns a buffer from blur or alphaFloats once it's no longer used.
func putFloats(b []float32) {
	if len(floatBufs) < 6 {
		floatBufs = append(floatBufs, b)
	}
}

func rgba(r, g, b, a float64) color.RGBA {
	// premultiplied
	return color.RGBA{uint8(r*a*255 + 0.5), uint8(g*a*255 + 0.5), uint8(b*a*255 + 0.5), uint8(a*255 + 0.5)}
}

func white(v, a float64) color.RGBA { return rgba(v, v, v, a) }

// ---- shapes (design coordinates)

type pt struct{ x, y float64 }

// polys fills closed polygons (any winding) into dst with c.
func fillPolys(dst draw.Image, polys [][]pt, src image.Image) {
	if len(polys) == 0 {
		return
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range polys {
		for _, q := range p {
			minX, minY, maxX, maxY = math.Min(minX, q.x), math.Min(minY, q.y), math.Max(maxX, q.x), math.Max(maxY, q.y)
		}
	}
	b := dst.Bounds()
	x0, y0 := max(int(math.Floor(minX)), b.Min.X), max(int(math.Floor(minY)), b.Min.Y)
	x1, y1 := min(int(math.Ceil(maxX))+1, b.Max.X), min(int(math.Ceil(maxY))+1, b.Max.Y)
	if x1 <= x0 || y1 <= y0 {
		return
	}
	r := vector.NewRasterizer(x1-x0, y1-y0)
	for _, p := range polys {
		if signedArea(p) < 0 { // same winding everywhere, so overlaps add up instead of cancelling
			p = reversed(p)
		}
		r.MoveTo(float32(p[0].x-float64(x0)), float32(p[0].y-float64(y0)))
		for _, q := range p[1:] {
			r.LineTo(float32(q.x-float64(x0)), float32(q.y-float64(y0)))
		}
		r.ClosePath()
	}
	r.Draw(dst, image.Rect(x0, y0, x1, y1), src, image.Point{x0, y0})
}

func signedArea(p []pt) float64 {
	a := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		a += p[i].x*p[j].y - p[j].x*p[i].y
	}
	return a / 2
}

func reversed(p []pt) []pt {
	out := make([]pt, len(p))
	for i := range p {
		out[i] = p[len(p)-1-i]
	}
	return out
}

// roundRect returns a rounded rectangle as a polygon, in pixels.
func (c *canvas) roundRect(x, y, w, h, rad float64) []pt {
	s := c.s
	x, y, w, h, rad = x*s, y*s, w*s, h*s, math.Min(rad*s, math.Min(w, h)/2)
	var p []pt
	arc := func(cx, cy, a0 float64) {
		for i := 0; i <= 8; i++ {
			a := a0 + float64(i)/8*math.Pi/2
			p = append(p, pt{cx + rad*math.Cos(a), cy + rad*math.Sin(a)})
		}
	}
	arc(x+w-rad, y+rad, -math.Pi/2)
	arc(x+w-rad, y+h-rad, 0)
	arc(x+rad, y+h-rad, math.Pi/2)
	arc(x+rad, y+rad, math.Pi)
	return p
}

func (c *canvas) circle(cx, cy, r float64) []pt { // pixels
	var p []pt
	n := max(8, int(r*4))
	for i := 0; i < n; i++ {
		a := float64(i) / float64(n) * 2 * math.Pi
		p = append(p, pt{cx + r*math.Cos(a), cy + r*math.Sin(a)})
	}
	return p
}

func (c *canvas) fillRoundRect(dst draw.Image, x, y, w, h, rad float64, col color.Color) {
	fillPolys(dst, [][]pt{c.roundRect(x, y, w, h, rad)}, image.NewUniform(col))
}

// strokeRoundRect draws a rounded outline lw design units wide, centred on the edge.
func (c *canvas) strokeRoundRect(dst draw.Image, x, y, w, h, rad, lw float64, col color.Color) {
	outer := c.roundRect(x-lw/2, y-lw/2, w+lw, h+lw, rad+lw/2)
	inner := c.roundRect(x+lw/2, y+lw/2, w-lw, h-lw, math.Max(rad-lw/2, 0))
	// even-odd by hand: the ring is outer minus inner, in masks just its size
	r := polyBounds(outer).Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	m := image.NewAlpha(r)
	fillPolys(m, [][]pt{outer}, image.Opaque)
	hole := image.NewAlpha(r)
	fillPolys(hole, [][]pt{inner}, image.Opaque)
	for i := range m.Pix {
		m.Pix[i] = uint8(int(m.Pix[i]) * (255 - int(hole.Pix[i])) / 255)
	}
	draw.DrawMask(dst, r, image.NewUniform(col), image.Point{}, m, r.Min, draw.Over)
}

// polyBounds is the pixel rectangle around a polygon.
func polyBounds(p []pt) image.Rectangle {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, q := range p {
		minX, minY, maxX, maxY = math.Min(minX, q.x), math.Min(minY, q.y), math.Max(maxX, q.x), math.Max(maxY, q.y)
	}
	return image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX))+1, int(math.Ceil(maxY))+1)
}

func (c *canvas) fillRect(dst draw.Image, x, y, w, h float64, col color.Color) {
	s := c.s
	fillPolys(dst, [][]pt{{{x * s, y * s}, {(x + w) * s, y * s}, {(x + w) * s, (y + h) * s}, {x * s, (y + h) * s}}}, image.NewUniform(col))
}

// polyline strokes a line through points (design units) lw wide with round joins.
func (c *canvas) polyline(dst draw.Image, pts []pt, lw float64, col color.Color) {
	s := c.s
	hw := lw * s / 2
	var polys [][]pt
	for i := 0; i+1 < len(pts); i++ {
		a, b := pt{pts[i].x * s, pts[i].y * s}, pt{pts[i+1].x * s, pts[i+1].y * s}
		dx, dy := b.x-a.x, b.y-a.y
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		nx, ny := -dy/l*hw, dx/l*hw
		polys = append(polys, []pt{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}})
	}
	for _, p := range pts {
		polys = append(polys, c.circle(p.x*s, p.y*s, hw))
	}
	fillPolys(dst, polys, image.NewUniform(col))
}

// dotted draws a 1-pixel dotted line: dots `on` long every on+off (design units).
func (c *canvas) dotted(dst draw.Image, x0, y0, x1, y1, on, off float64, col color.Color) {
	l := math.Hypot(x1-x0, y1-y0)
	if l == 0 {
		return
	}
	// Dots are one pixel thick, so they're plain pixel rectangles: drawing each
	// as a vector shape made thousands of small allocations per redraw.
	ux, uy := (x1-x0)/l, (y1-y0)/l
	src := image.NewUniform(col)
	s := c.s
	for d := 0.0; d < l; d += on + off {
		e := math.Min(d+on, l)
		ax, ay, bx, by := (x0+ux*d)*s, (y0+uy*d)*s, (x0+ux*e)*s, (y0+uy*e)*s
		var r image.Rectangle
		if ux != 0 { // horizontal
			y := int(math.Floor(ay))
			r = image.Rect(int(math.Round(ax)), y, max(int(math.Round(bx)), int(math.Round(ax))+1), y+1)
		} else {
			x := int(math.Floor(ax))
			r = image.Rect(x, int(math.Round(ay)), x+1, max(int(math.Round(by)), int(math.Round(ay))+1))
		}
		draw.Draw(dst, r, src, image.Point{}, draw.Over)
	}
}

// ---- text

type textStyle struct {
	size  float64 // points (design units)
	w     weight
	col   color.RGBA
	kern  float64 // extra space after each character, design units
	plain bool    // no outline or glow (text on the solid tab)
	// recolour changes an emoji's own colours: the cup without its coffee, the VPN shield
	recolour func(*image.RGBA) *image.RGBA
	target   *image.RGBA
}

// measure returns the width of s in design units.
func (c *canvas) measure(s string, st textStyle) float64 {
	f := face(st.w, st.size*c.s)
	if f == nil {
		return 0
	}
	var w fixed.Int26_6
	prev := rune(-1)
	n := 0
	for _, r := range s {
		if isEmoji(r) {
			w += fixed.Int26_6(emojiAdvance(r, st.size*c.s) * 64)
		} else if r == 0xFE0F {
			continue
		} else {
			if prev >= 0 {
				w += f.Kern(prev, r)
			}
			a, _ := f.GlyphAdvance(r)
			w += a
		}
		prev = r
		n++
	}
	return float64(w)/64/c.s + st.kern*float64(n)
}

// text draws s with its top at y (like a Cocoa line box); align -1 left of x,
// 0 centred on x, 1 right of x. Returns its width in design units.
func (c *canvas) text(s string, x, y float64, align int, st textStyle) float64 {
	if s == "" {
		return 0
	}
	w := c.measure(s, st)
	left := x
	switch align {
	case 0:
		left = x - w/2
	case 1:
		left = x - w
	}
	c.drawRun(s, left, y, w+1, st)
	return w
}

// drawRun draws s from (left, top), cutting it short with "…" past maxW.
func (c *canvas) drawRun(s string, left, top, maxW float64, st textStyle) {
	px := st.size * c.s
	f := face(st.w, px)
	if f == nil {
		return
	}
	if c.measure(s, st) > maxW {
		// the longest start of s that fits with "…" (binary search: titles can be long)
		rs := []rune(s)
		lo, hi := 0, len(rs)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if c.measure(string(rs[:mid])+"…", st) <= maxW {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		s = string(rs[:lo]) + "…"
	}
	baseline := (top + st.size*0.95) * c.s // SF's ascender; keeps the Mac layout's spacing
	dot := fixed.Point26_6{X: fixed.Int26_6(left * c.s * 64), Y: fixed.Int26_6(baseline * 64)}
	fill := c.fills
	if st.target != nil {
		fill = st.target
	}
	src := image.NewUniform(st.col)
	prev := rune(-1)
	for _, r := range s {
		if r == 0xFE0F {
			continue
		}
		if isEmoji(r) {
			adv := c.drawEmoji(r, float64(dot.X)/64, baseline, px, fill, !st.plain, st.recolour)
			dot.X += fixed.Int26_6(adv * 64)
		} else {
			if prev >= 0 {
				dot.X += f.Kern(prev, r)
			}
			dr, mask, mp, adv, ok := f.Glyph(dot, r)
			if ok {
				if !st.plain {
					draw.DrawMask(c.textMask, dr, image.Opaque, image.Point{}, mask, mp, draw.Over)
				}
				draw.DrawMask(fill, dr, src, image.Point{}, mask, mp, draw.Over)
			}
			dot.X += adv
		}
		dot.X += fixed.Int26_6(st.kern * c.s * 64)
		prev = r
	}
}

// ---- colour emoji (COLR v0 + CPAL)

type colrFont struct {
	f       *sfnt.Font
	base    map[uint16][2]uint16 // glyph → first layer, layer count
	layers  []byte               // layer records
	palette []color.RGBA
	buf     sfnt.Buffer
	mu      sync.Mutex
}

func parseCOLR(b []byte) *colrFont {
	f, err := sfnt.Parse(b)
	if err != nil || len(b) < 12 {
		return nil
	}
	tables := map[string][]byte{}
	n := int(binary.BigEndian.Uint16(b[4:]))
	for i := 0; i < n && 12+16*i+16 <= len(b); i++ {
		rec := b[12+16*i:]
		off, ln := int(binary.BigEndian.Uint32(rec[8:])), int(binary.BigEndian.Uint32(rec[12:]))
		if off+ln <= len(b) {
			tables[string(rec[:4])] = b[off : off+ln]
		}
	}
	colr, cpal := tables["COLR"], tables["CPAL"]
	cf := &colrFont{f: f, base: map[uint16][2]uint16{}}
	if len(colr) >= 14 && len(cpal) >= 14 {
		nb := int(binary.BigEndian.Uint16(colr[2:]))
		bo := int(binary.BigEndian.Uint32(colr[4:]))
		lo := int(binary.BigEndian.Uint32(colr[8:]))
		nl := int(binary.BigEndian.Uint16(colr[12:]))
		for i := 0; i < nb && bo+6*i+6 <= len(colr); i++ {
			r := colr[bo+6*i:]
			cf.base[binary.BigEndian.Uint16(r)] = [2]uint16{binary.BigEndian.Uint16(r[2:]), binary.BigEndian.Uint16(r[4:])}
		}
		if lo+4*nl <= len(colr) {
			cf.layers = colr[lo : lo+4*nl]
		}
		entries := int(binary.BigEndian.Uint16(cpal[2:]))
		recOff := int(binary.BigEndian.Uint32(cpal[8:]))
		first := int(binary.BigEndian.Uint16(cpal[12:]))
		for i := 0; i < entries; i++ {
			p := recOff + 4*(first+i)
			if p+4 > len(cpal) {
				break
			}
			bl, g, r, a := cpal[p], cpal[p+1], cpal[p+2], cpal[p+3]
			cf.palette = append(cf.palette, color.RGBA{uint8(int(r) * int(a) / 255), uint8(int(g) * int(a) / 255), uint8(int(bl) * int(a) / 255), a})
		}
	}
	return cf
}

func isEmoji(r rune) bool {
	return r >= 0x1F000 || (r >= 0x2600 && r <= 0x27BF) || r == 0x2B50 || r == 0x2B55
}

func emojiAdvance(r rune, px float64) float64 {
	if g := emojiGlyphFor(r, px); g != nil {
		return g.adv
	}
	return px
}

// drawEmoji draws one emoji with its colour layers at (x, baseline) in pixels.
// Returns its advance in pixels.
func (c *canvas) drawEmoji(r rune, x, baseline, px float64, dst *image.RGBA, outlined bool, recolour func(*image.RGBA) *image.RGBA) float64 {
	g := emojiGlyphFor(r, px)
	if g == nil {
		return px
	}
	at := image.Pt(int(math.Floor(x)), int(math.Floor(baseline))).Add(g.off)
	rect := g.col.Bounds().Add(at)
	col := g.col
	if recolour != nil {
		col = recolour(g.col)
	}
	draw.Draw(dst, rect, col, image.Point{}, draw.Over)
	if outlined {
		draw.DrawMask(c.textMask, rect, image.Opaque, image.Point{}, g.mask, image.Point{}, draw.Over)
	}
	return g.adv
}

// emptyCup is the coffee cup emoji without its coffee: whatever is brown becomes
// the inside of the cup, a grey wall and a lighter bottom.
func emptyCup(src *image.RGBA) *image.RGBA {
	brownness := func(p []uint8) int { return int(p[0]) - int(p[2]) }
	most, coffee := 0, [3]float64{}
	for i := 0; i+3 < len(src.Pix); i += 4 {
		if p := src.Pix[i : i+4]; p[3] == 255 && brownness(p) > most {
			most, coffee = brownness(p), [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
		}
	}
	if most < 20 {
		return src // no coffee found in this font's cup
	}
	area := image.Rectangle{}
	each := func(f func(x, y int, p []uint8)) {
		b := src.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				i := src.PixOffset(x, y)
				f(x, y, src.Pix[i:i+4])
			}
		}
	}
	each(func(x, y int, p []uint8) {
		if brownness(p) > most/2 {
			area = area.Union(image.Rect(x, y, x+1, y+1))
		}
	})
	out := image.NewRGBA(src.Rect)
	copy(out.Pix, src.Pix)
	each(func(x, y int, p []uint8) {
		k := min(float64(brownness(p))/float64(most), 1) // less than 1 along the smooth edge
		if k <= 0 {
			return
		}
		u := (float64(x-area.Min.X) + 0.5) / float64(area.Dx())
		v := (float64(y-area.Min.Y) + 0.5) / float64(area.Dy())
		shade := 150 - 35*v // the wall, darker further down
		d := math.Hypot((u-0.5)/0.30, (v-0.64)/0.27)
		shade += (205 - shade) * min(max((1.04-d)/0.08, 0), 1) // the bottom
		o := out.PixOffset(x, y)
		for c := 0; c < 3; c++ {
			out.Pix[o+c] = uint8(min(max(float64(p[c])+k*(shade-coffee[c]), 0), float64(p[3])))
		}
	})
	return out
}

// tinted draws an emoji in shades of one colour, keeping its light and shadow.
func tinted(tint color.RGBA) func(*image.RGBA) *image.RGBA {
	return func(src *image.RGBA) *image.RGBA {
		out := image.NewRGBA(src.Rect)
		for i := 0; i+3 < len(src.Pix); i += 4 {
			p, o := src.Pix[i:i+4], out.Pix[i:i+4]
			light := 0.30*float64(p[0]) + 0.59*float64(p[1]) + 0.11*float64(p[2]) // never more than the alpha, as the colours are premultiplied
			o[0], o[1], o[2], o[3] = uint8(light*float64(tint.R)/255), uint8(light*float64(tint.G)/255), uint8(light*float64(tint.B)/255), p[3]
		}
		return out
	}
}

// renderEmojiInto draws an emoji's colour layers into dst (and its shape into
// mask) with the pen at (x, baseline). Returns its advance in pixels.
func renderEmojiInto(e *colrFont, r rune, x, baseline, px float64, dst *image.RGBA, mask *image.Alpha) float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	gi, err := e.f.GlyphIndex(&e.buf, r)
	if err != nil || gi == 0 {
		return px
	}
	ppem := fixed.Int26_6(px * 64)
	adv, _ := e.f.GlyphAdvance(&e.buf, gi, ppem, font.HintingNone)
	type layer struct {
		g   sfnt.GlyphIndex
		col color.RGBA
	}
	var ls []layer
	if b, ok := e.base[uint16(gi)]; ok {
		for i := int(b[0]); i < int(b[0])+int(b[1]) && 4*i+4 <= len(e.layers); i++ {
			g := binary.BigEndian.Uint16(e.layers[4*i:])
			pi := int(binary.BigEndian.Uint16(e.layers[4*i+2:]))
			col := color.RGBA{255, 255, 255, 255}
			if pi < len(e.palette) {
				col = e.palette[pi]
			}
			ls = append(ls, layer{sfnt.GlyphIndex(g), col})
		}
	} else {
		ls = []layer{{gi, color.RGBA{255, 255, 255, 255}}} // no colour data: a plain glyph
	}
	for _, l := range ls {
		segs, err := e.f.LoadGlyph(&e.buf, l.g, ppem, nil)
		if err != nil {
			continue
		}
		bb := segs.Bounds()
		x0, y0 := int(math.Floor(x+float64(bb.Min.X)/64)), int(math.Floor(baseline+float64(bb.Min.Y)/64))
		x1, y1 := int(math.Ceil(x+float64(bb.Max.X)/64))+1, int(math.Ceil(baseline+float64(bb.Max.Y)/64))+1
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		ras := vector.NewRasterizer(x1-x0, y1-y0)
		ox, oy := float32(x-float64(x0)), float32(baseline-float64(y0))
		p := func(v fixed.Point26_6) (float32, float32) { return ox + float32(v.X)/64, oy + float32(v.Y)/64 }
		open := false
		for _, sg := range segs {
			switch sg.Op {
			case sfnt.SegmentOpMoveTo:
				if open {
					ras.ClosePath()
				}
				open = true
				ras.MoveTo(p(sg.Args[0]))
			case sfnt.SegmentOpLineTo:
				ras.LineTo(p(sg.Args[0]))
			case sfnt.SegmentOpQuadTo:
				a, b := p(sg.Args[0])
				cx, cy := p(sg.Args[1])
				ras.QuadTo(a, b, cx, cy)
			case sfnt.SegmentOpCubeTo:
				a, b := p(sg.Args[0])
				c2, d := p(sg.Args[1])
				ex, ey := p(sg.Args[2])
				ras.CubeTo(a, b, c2, d, ex, ey)
			}
		}
		if open {
			ras.ClosePath()
		}
		// A Rasterizer can be drawn only once, so make a mask and use it twice.
		rect := image.Rect(x0, y0, x1, y1)
		m := image.NewAlpha(rect)
		ras.Draw(m, rect, image.Opaque, image.Point{})
		if mask != nil {
			draw.DrawMask(mask, rect, image.Opaque, image.Point{}, m, rect.Min, draw.Over)
		}
		draw.DrawMask(dst, rect, image.NewUniform(l.col), image.Point{}, m, rect.Min, draw.Over)
	}
	return float64(adv) / 64
}

// ---- blur, dilate and compositing

// blur returns a Gaussian-ish blur (three box passes) of an alpha mask as floats 0..1.
func blur(m *image.Alpha, sigma float64) []float32 {
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	a := getFloats(w * h)
	for i, v := range m.Pix {
		a[i] = float32(v) / 255
	}
	if sigma < 0.5 {
		return a
	}
	r := int(math.Round(math.Sqrt(12*sigma*sigma/3+1)-1) / 2)
	r = max(r, 1)
	tmp := getFloats(w * h)
	defer putFloats(tmp)
	for pass := 0; pass < 3; pass++ {
		boxH(a, tmp, w, h, r)
		boxV(tmp, a, w, h, r)
	}
	return a
}

func boxH(src, dst []float32, w, h, r int) {
	k := 1 / float32(2*r+1)
	for y := 0; y < h; y++ {
		row := src[y*w : (y+1)*w]
		var acc float32
		for x := -r; x <= r; x++ {
			if x >= 0 && x < w {
				acc += row[x]
			}
		}
		for x := 0; x < w; x++ {
			dst[y*w+x] = acc * k
			if o := x - r; o >= 0 {
				acc -= row[o]
			}
			if n := x + r + 1; n < w {
				acc += row[n]
			}
		}
	}
}

func boxV(src, dst []float32, w, h, r int) {
	k := 1 / float32(2*r+1)
	for x := 0; x < w; x++ {
		var acc float32
		for y := -r; y <= r; y++ {
			if y >= 0 && y < h {
				acc += src[y*w+x]
			}
		}
		for y := 0; y < h; y++ {
			dst[y*w+x] = acc * k
			if o := y - r; o >= 0 {
				acc -= src[o*w+x]
			}
			if n := y + r + 1; n < h {
				acc += src[n*w+x]
			}
		}
	}
}

// dilate grows a mask by r pixels (square max filter, fractional r blends).
func dilate(m *image.Alpha, r float64) *image.Alpha {
	ri := int(math.Ceil(r))
	if ri < 1 {
		return m
	}
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	tmp := make([]uint8, w*h)
	out := image.NewAlpha(m.Bounds())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var v uint8
			for d := -ri; d <= ri; d++ {
				if xx := x + d; xx >= 0 && xx < w && m.Pix[y*w+xx] > v {
					v = m.Pix[y*w+xx]
				}
			}
			tmp[y*w+x] = v
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var v uint8
			for d := -ri; d <= ri; d++ {
				if yy := y + d; yy >= 0 && yy < h && tmp[yy*w+x] > v {
					v = tmp[yy*w+x]
				}
			}
			out.Pix[y*w+x] = v
		}
	}
	return out
}

// paintMask composites col through mask (0..1 floats) shifted by (dx, dy) pixels.
// paintMaskAt composites col through a w×h mask whose top-left pixel lands at at.
func paintMaskAt(dst *image.RGBA, mask []float32, w, h int, at image.Point, col color.RGBA) {
	b := dst.Bounds()
	for yy := 0; yy < h; yy++ {
		y := at.Y + yy
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for xx := 0; xx < w; xx++ {
			x := at.X + xx
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			a := mask[yy*w+xx]
			if a <= 0.002 {
				continue
			}
			if a > 1 {
				a = 1
			}
			o := dst.PixOffset(x, y)
			inv := 1 - float32(col.A)*a/255
			dst.Pix[o] = uint8(float32(col.R)*a + float32(dst.Pix[o])*inv)
			dst.Pix[o+1] = uint8(float32(col.G)*a + float32(dst.Pix[o+1])*inv)
			dst.Pix[o+2] = uint8(float32(col.B)*a + float32(dst.Pix[o+2])*inv)
			dst.Pix[o+3] = uint8(float32(col.A)*a + float32(dst.Pix[o+3])*inv)
		}
	}
}

func paintMask(dst *image.RGBA, mask []float32, w, h, dx, dy int, col color.RGBA) {
	for y := 0; y < h; y++ {
		sy := y - dy
		if sy < 0 || sy >= h {
			continue
		}
		for x := 0; x < w; x++ {
			sx := x - dx
			if sx < 0 || sx >= w {
				continue
			}
			a := mask[sy*w+sx]
			if a <= 0.002 {
				continue
			}
			if a > 1 {
				a = 1
			}
			o := dst.PixOffset(x, y)
			sa := float32(col.A) * a / 255
			inv := 1 - sa
			dst.Pix[o] = uint8(float32(col.R)*a + float32(dst.Pix[o])*inv)
			dst.Pix[o+1] = uint8(float32(col.G)*a + float32(dst.Pix[o+1])*inv)
			dst.Pix[o+2] = uint8(float32(col.B)*a + float32(dst.Pix[o+2])*inv)
			dst.Pix[o+3] = uint8(float32(col.A)*a + float32(dst.Pix[o+3])*inv)
		}
	}
}

func alphaFloats(m *image.Alpha) []float32 {
	out := getFloats(len(m.Pix))
	for i, v := range m.Pix {
		out[i] = float32(v) / 255
	}
	return out
}

// over composites src onto dst (both premultiplied).
func over(dst, src *image.RGBA) { draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Over) }

// freeDrawingBuffers lets the box's reusable buffers go while it's off.
func freeDrawingBuffers() {
	renderMu.Lock()
	defer renderMu.Unlock()
	freeDrawingBuffersLocked()
}

func freeDrawingBuffersLocked() {
	lastCanvas = nil
	floatBufs = nil
}
