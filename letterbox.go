package main

import (
	"bufio"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
)

// letterbox puts a picture in the middle of a black 16:10 canvas with room
// around it, so filling any common screen shape (16:9 to 3:2) never crops it.
// Used for whole-Earth views. The result is a JPEG; its path is returned.
func letterbox(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return path, err
	}
	src, _, err := image.Decode(bufio.NewReader(f))
	f.Close()
	if err != nil {
		return path, err
	}
	b := src.Bounds()
	h := b.Dy() * 23 / 20 // a 15% border above and below
	w := max(h*16/10, b.Dx()*23/20)
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	at := image.Pt((w-b.Dx())/2, (h-b.Dy())/2)
	draw.Draw(canvas, b.Sub(b.Min).Add(at), src, b.Min, draw.Src)
	dst := strings.TrimSuffix(path, filepath.Ext(path)) + ".jpg"
	tmp := dst + ".box"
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
	if err != nil {
		os.Remove(tmp)
		return path, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return path, err
	}
	if dst != path {
		os.Remove(path)
	}
	return dst, nil
}
