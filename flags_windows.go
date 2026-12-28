package main

import (
	"embed"
	"image"
	"image/draw"
	"image/png"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Windows' emoji font has no flags (it shows the country's letters), so they're
// built in as small pictures: see assets/flags/README.md.
//
//go:embed assets/flags/*.png
var flagFiles embed.FS

// flagPicture is the picture for a flag emoji, nil if there's none.
func flagPicture(emoji string) image.Image {
	r := []rune(emoji)
	if len(r) != 2 {
		return nil
	}
	code := string([]rune{r[0] - 0x1F1E6 + 'A', r[1] - 0x1F1E6 + 'A'})
	f, err := flagFiles.Open("assets/flags/" + code + ".png")
	if err != nil {
		return nil
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil
	}
	return img
}

// picture draws an image with the same dark outline as the text (design units).
func (c *canvas) picture(img image.Image, x, y, w, h float64) {
	px := func(v float64) int { return int(math.Round(v * c.s)) }
	at := image.Rect(px(x), px(y), px(x+w), px(y+h))
	small := image.NewRGBA(image.Rect(0, 0, at.Dx(), at.Dy()))
	xdraw.CatmullRom.Scale(small, small.Rect, img, img.Bounds(), draw.Src, nil)
	draw.Draw(c.fills, at, small, image.Point{}, draw.Over)
	draw.DrawMask(c.textMask, at, image.Opaque, image.Point{}, small, image.Point{}, draw.Over)
}
