package main

import (
	"bufio"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"log"
	"math"
	"os"

	xdraw "golang.org/x/image/draw"
)

// On Windows pictures are decoded and scaled in Go (macOS uses ImageIO).

// visionCheck: Apple's on-device image check has no Windows counterpart here,
// so the word filters and safe searches do the work (see README).
func visionCheck(path string) (VisionResult, bool) { return VisionResult{}, false }

// decodeImage decodes a JPEG or PNG file.
func decodeImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(bufio.NewReaderSize(f, 1<<16))
	return img, err
}

// imageSize reads only the header.
func imageSize(path string) (int, int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(bufio.NewReader(f))
	if err != nil {
		return 0, 0, false
	}
	return c.Width, c.Height, true
}

// scaleTo resizes img to w×h. Big reductions are first averaged down in whole
// blocks (fast and alias-free), then finished with Catmull-Rom.
func scaleTo(img image.Image, w, h int) *image.RGBA {
	w, h = max(w, 1), max(h, 1)
	if f := min(img.Bounds().Dx()/w, img.Bounds().Dy()/h) / 2; f >= 2 {
		img = boxDown(img, f)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return dst
}

// boxDown averages f×f blocks into single pixels.
func boxDown(img image.Image, f int) image.Image {
	b := img.Bounds()
	w, h := b.Dx()/f, b.Dy()/f
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	n := f * f
	switch src := img.(type) {
	case *image.YCbCr:
		// YCbCr→RGB is affine, so averaging Y, Cb and Cr first gives the same result.
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				var sy, scb, scr int
				for yy := 0; yy < f; yy++ {
					py := b.Min.Y + y*f + yy
					for xx := 0; xx < f; xx++ {
						px := b.Min.X + x*f + xx
						sy += int(src.Y[src.YOffset(px, py)])
						ci := src.COffset(px, py)
						scb += int(src.Cb[ci])
						scr += int(src.Cr[ci])
					}
				}
				r, g, bl := colorYCbCrToRGB(uint8(sy/n), uint8(scb/n), uint8(scr/n))
				o := dst.PixOffset(x, y)
				dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = r, g, bl, 255
			}
		}
	default:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				var sr, sg, sb, sa uint32
				for yy := 0; yy < f; yy++ {
					for xx := 0; xx < f; xx++ {
						r, g, bl, a := img.At(b.Min.X+x*f+xx, b.Min.Y+y*f+yy).RGBA()
						sr, sg, sb, sa = sr+r, sg+g, sb+bl, sa+a
					}
				}
				o := dst.PixOffset(x, y)
				nn := uint32(n) * 257
				dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = uint8(sr/nn), uint8(sg/nn), uint8(sb/nn), uint8(sa/nn)
			}
		}
	}
	return dst
}

// fitSize returns w×h scaled down so the longest side is at most maxPx.
func fitSize(w, h, maxPx int) (int, int) {
	if w <= maxPx && h <= maxPx {
		return w, h
	}
	k := float64(maxPx) / float64(max(w, h))
	return max(1, int(math.Round(float64(w)*k))), max(1, int(math.Round(float64(h)*k)))
}

// smallImage returns a copy no larger than maxPx on its longest side, turned
// upright as the camera's orientation tag says.
//
// Small sizes come from one cached 1024-pixel copy per picture, decoded by
// Windows Imaging Component at that size (see wic_windows.go).
func smallImage(path string, maxPx int) (image.Image, bool) {
	var base image.Image
	if maxPx <= cachedPx {
		if img, ok := cachedSmall(path); ok {
			base = img
		}
	}
	if base == nil {
		size := max(maxPx, cachedPx)
		if img, err := wicDecode(path, size, size); err == nil {
			base = orient(img, jpegOrientation(path))
		} else {
			full, err := decodeImage(path) // Go's decoders, if WIC can't read it
			if err != nil {
				return nil, false
			}
			b := full.Bounds()
			w, h := fitSize(b.Dx(), b.Dy(), size)
			base = orient(scaleTo(full, w, h), jpegOrientation(path))
		}
		if size == cachedPx {
			storeSmall(path, base)
		}
	}
	b := base.Bounds()
	w, h := fitSize(b.Dx(), b.Dy(), maxPx)
	if w == b.Dx() && h == b.Dy() {
		return base, true
	}
	return scaleTo(base, w, h), true
}

// fitToScreens shrinks a downloaded JPEG so it just covers the largest display.
// Windows keeps its own copy of the wallpaper, so this mainly saves disk and
// makes each change quicker.
func fitToScreens(path string) bool {
	var sw, sh int
	for _, m := range allMonitors() {
		sw, sh = max(sw, int(m.W())), max(sh, int(m.H()))
	}
	if sw < 1 || sh < 1 {
		return false
	}
	w, h, ok := imageSize(path)
	if !ok || w < 1 || h < 1 {
		return false
	}
	if o := jpegOrientation(path); o > 1 {
		return false // re-encoding would drop the rotation tag; leave it alone
	}
	scale := math.Max(float64(sw)/float64(w), float64(sh)/float64(h))
	if scale > 0.85 { // already about screen size (or smaller): leave it
		return false
	}
	nw, nh := int(math.Ceil(float64(w)*scale)), int(math.Ceil(float64(h)*scale))
	// Decoded straight to the target size by WIC; Go's decoder only as a fallback.
	var small image.Image
	if img, err := wicDecode(path, nw, nh); err == nil {
		small = img
	} else {
		img, err := decodeImage(path)
		if err != nil {
			return false
		}
		small = scaleTo(img, nw, nh)
	}
	tmp := path + ".fit"
	f, err := os.Create(tmp)
	if err != nil {
		return false
	}
	bw := bufio.NewWriterSize(f, 1<<16)
	err = jpeg.Encode(bw, small, &jpeg.Options{Quality: 90})
	if err == nil {
		err = bw.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		log.Print("fit to screen: ", err)
		return false
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return false
	}
	return true
}

// jpegOrientation reads the EXIF orientation (1..8) of a JPEG; 1 if none.
func jpegOrientation(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 1
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var soi [2]byte
	if _, err := io.ReadFull(r, soi[:]); err != nil || soi != [2]byte{0xFF, 0xD8} {
		return 1
	}
	for i := 0; i < 32; i++ {
		var m [4]byte
		if _, err := io.ReadFull(r, m[:]); err != nil || m[0] != 0xFF {
			return 1
		}
		size := int(binary.BigEndian.Uint16(m[2:])) - 2
		if size < 0 {
			return 1
		}
		if m[1] == 0xDA { // image data starts: no EXIF before it
			return 1
		}
		seg := make([]byte, size)
		if _, err := io.ReadFull(r, seg); err != nil {
			return 1
		}
		if m[1] != 0xE1 || len(seg) < 14 || string(seg[:6]) != "Exif\x00\x00" {
			continue
		}
		t := seg[6:]
		var bo binary.ByteOrder = binary.BigEndian
		if string(t[:2]) == "II" {
			bo = binary.LittleEndian
		}
		ifd := int(bo.Uint32(t[4:8]))
		if ifd+2 > len(t) {
			return 1
		}
		n := int(bo.Uint16(t[ifd:]))
		for e := 0; e < n; e++ {
			p := ifd + 2 + e*12
			if p+12 > len(t) {
				return 1
			}
			if bo.Uint16(t[p:]) == 0x0112 {
				if v := int(bo.Uint16(t[p+8:])); v >= 1 && v <= 8 {
					return v
				}
				return 1
			}
		}
		return 1
	}
	return 1
}

// orient turns an image upright for EXIF orientation o.
func orient(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	ow, oh := w, h
	if o >= 5 {
		ow, oh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func colorYCbCrToRGB(y, cb, cr uint8) (uint8, uint8, uint8) { return color.YCbCrToRGB(y, cb, cr) }
