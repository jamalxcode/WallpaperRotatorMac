package main

import (
	"image"
	"math"

	"golang.org/x/image/draw"
)

// The info box's cloudy background on Windows: the wallpaper behind the box,
// blurred like frosted glass. (infobox_darwin.m does the same with Accelerate.)

// cloudBlur is the blur's strength as a share of the picture's longer side.
const cloudBlur = 0.0075

// cloudy returns a blurred copy of a small picture.
func cloudy(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	a, tmp := image.NewRGBA(image.Rect(0, 0, w, h)), image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(a, a.Bounds(), src, b.Min, draw.Src)
	sigma := cloudBlur * float64(max(w, h))
	r := max(1, int(math.Round((math.Sqrt(4*sigma*sigma+1)-1)/2)))
	for pass := 0; pass < 3; pass++ { // three box blurs come close to a Gaussian one
		boxRGBA(a.Pix, tmp.Pix, w, h, 4, 4*w, r)
		boxRGBA(tmp.Pix, a.Pix, h, w, 4*w, 4, r)
	}
	return a
}

// boxRGBA averages each pixel with r neighbours on both sides along lines of n
// pixels, step bytes apart. The edge pixels repeat beyond the edges.
func boxRGBA(src, dst []uint8, n, lines, step, lineStep, r int) {
	size := 2*r + 1
	for l := 0; l < lines; l++ {
		for ch := 0; ch < 4; ch++ {
			o := l*lineStep + ch
			at := func(i int) int { return int(src[o+min(max(i, 0), n-1)*step]) }
			sum := 0
			for i := -r; i <= r; i++ {
				sum += at(i)
			}
			for i := 0; i < n; i++ {
				dst[o+i*step] = uint8((sum + size/2) / size)
				sum += at(i+r+1) - at(i-r)
			}
		}
	}
}

// screenPart returns the part of a wallpaper that shows at on, a rectangle on a
// screen of the given size, w × h pixels large. The wallpaper fills the screen,
// cropped, not stretched.
func screenPart(img image.Image, screen image.Point, on image.Rectangle, w, h int) *image.RGBA {
	b := img.Bounds()
	if screen.X <= 0 || screen.Y <= 0 || b.Empty() || on.Empty() || w <= 0 || h <= 0 {
		return nil
	}
	k := math.Min(float64(b.Dx())/float64(screen.X), float64(b.Dy())/float64(screen.Y))
	ox := float64(b.Min.X) + (float64(b.Dx())-float64(screen.X)*k)/2
	oy := float64(b.Min.Y) + (float64(b.Dy())-float64(screen.Y)*k)/2
	sx, sy := float64(on.Dx())*k/float64(w), float64(on.Dy())*k/float64(h) // picture pixels per pixel drawn
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	src, ok := img.(*image.RGBA)
	if !ok {
		src = image.NewRGBA(b)
		draw.Draw(src, b, img, b.Min, draw.Src)
	}
	for y := 0; y < h; y++ {
		fy := math.Min(math.Max(oy+float64(on.Min.Y)*k+(float64(y)+0.5)*sy-0.5, float64(b.Min.Y)), float64(b.Max.Y-1))
		y0 := int(fy)
		y1, ty := min(y0+1, b.Max.Y-1), int((fy-float64(y0))*256)
		for x := 0; x < w; x++ {
			fx := math.Min(math.Max(ox+float64(on.Min.X)*k+(float64(x)+0.5)*sx-0.5, float64(b.Min.X)), float64(b.Max.X-1))
			x0 := int(fx)
			x1, tx := min(x0+1, b.Max.X-1), int((fx-float64(x0))*256)
			p, q := src.PixOffset(x0, y0), src.PixOffset(x1, y0)
			r, s := src.PixOffset(x0, y1), src.PixOffset(x1, y1)
			d := out.PixOffset(x, y)
			for c := 0; c < 3; c++ {
				top := int(src.Pix[p+c])*(256-tx) + int(src.Pix[q+c])*tx
				low := int(src.Pix[r+c])*(256-tx) + int(src.Pix[s+c])*tx
				out.Pix[d+c] = uint8((top*(256-ty) + low*ty + 1<<15) >> 16)
			}
			out.Pix[d+3] = 255
		}
	}
	return out
}
