package main

import (
	"bufio"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
)

// matteMaxPx caps the matted picture's height: it's shrunk to the screen
// afterwards anyway, and decoding no larger keeps memory low.
const matteMaxPx = 2400

// matteIfNeeded puts a square or portrait picture in the middle of a 16:10
// canvas filled with a blurred, darkened copy of itself, so it fills the screen
// without cropping. Screen-shaped pictures are returned unchanged.
func matteIfNeeded(path string) (string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return path, err
	}
	cfg, _, err := image.DecodeConfig(fh)
	fh.Close()
	if err != nil {
		return path, err
	}
	if goodShape(cfg.Width, cfg.Height) {
		return path, nil
	}
	src, ok := smallImage(path, matteMaxPx) // decoded by the system at the size needed
	if !ok {
		return path, errUnsuitable
	}
	canvas := matte(src)
	dst := strings.TrimSuffix(path, filepath.Ext(path)) + ".jpg"
	tmp := dst + ".matte"
	out, err := os.Create(tmp)
	if err != nil {
		return path, err
	}
	bw := bufio.NewWriter(out)
	err = jpeg.Encode(bw, canvas, &jpeg.Options{Quality: 90})
	if err == nil {
		err = bw.Flush()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.Remove(tmp)
		return path, err
	}
	if dst != path {
		os.Remove(path)
	}
	return dst, nil
}

// matte draws src centred on a 16:10 canvas of its own height (a 4% margin
// above and below), over a copy blown up to cover the canvas, blurred by going
// through a tiny size, and darkened so the picture stands out.
func matte(src image.Image) *image.RGBA {
	b := src.Bounds()
	h := b.Dy() * 108 / 100
	w := h * 16 / 10
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))

	// Background: shrink to ~32 px wide and stretch back up; bilinear scaling of
	// so few pixels gives a smooth, Gaussian-like blur at almost no cost.
	tw := 32
	th := max(1, tw*h/w)
	tiny := image.NewRGBA(image.Rect(0, 0, tw, th))
	// Crop the source to the canvas shape first, so the blur covers it without stretching.
	cropH := b.Dx() * h / w
	crop := image.Rect(b.Min.X, b.Min.Y+(b.Dy()-cropH)/2, b.Max.X, b.Min.Y+(b.Dy()+cropH)/2)
	xdraw.ApproxBiLinear.Scale(tiny, tiny.Bounds(), src, crop, xdraw.Src, nil)
	xdraw.BiLinear.Scale(canvas, canvas.Bounds(), tiny, tiny.Bounds(), xdraw.Src, nil)
	xdraw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{0, 0, 0, 115}), image.Point{}, xdraw.Over)

	at := image.Pt((w-b.Dx())/2, (h-b.Dy())/2)
	xdraw.Draw(canvas, b.Sub(b.Min).Add(at), src, b.Min, xdraw.Src)
	return canvas
}
