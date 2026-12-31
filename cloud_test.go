package main

import (
	"image"
	"image/color"
	"testing"
)

// TestCloudy: a hard edge turns into a gradual one, a flat picture stays as it is, right up to its borders.
func TestCloudy(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 512, 288))
	for y := 0; y < 288; y++ {
		for x := 0; x < 512; x++ {
			v := uint8(40)
			if x >= 256 {
				v = 200
			}
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	c := cloudy(img)
	for _, p := range []struct{ x, y, want int }{{0, 0, 40}, {200, 287, 40}, {511, 144, 200}, {320, 0, 200}} {
		if got := int(c.RGBAAt(p.x, p.y).R); got != p.want {
			t.Errorf("at %d,%d: %d, want %d", p.x, p.y, got, p.want)
		}
	}
	if a, b := c.RGBAAt(252, 100).R, c.RGBAAt(259, 100).R; a < 60 || a >= b || b > 180 {
		t.Errorf("the edge isn't blurred: %d then %d", a, b)
	}
}

// TestScreenPart: a 4:3 picture on a 16:9 screen is cropped at the top and bottom, and the
// middle of the screen shows the middle of the picture.
func TestScreenPart(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x / 2), uint8(y / 2), 0, 255})
		}
	}
	screen := image.Pt(1600, 900)
	near := func(got uint8, want int) bool { d := int(got) - want; return d >= -1 && d <= 1 }
	all := screenPart(img, screen, image.Rect(0, 0, 1600, 900), 160, 90)
	if c := all.RGBAAt(0, 0); !near(c.R, 0) || !near(c.G, 19) || c.A != 255 {
		t.Errorf("top left is %v", c)
	}
	if c := all.RGBAAt(159, 89); !near(c.R, 199) || !near(c.G, 130) {
		t.Errorf("bottom right is %v", c)
	}
	if c := screenPart(img, screen, image.Rect(700, 350, 900, 550), 200, 200).RGBAAt(100, 100); !near(c.R, 100) || !near(c.G, 75) {
		t.Errorf("the middle is %v", c)
	}
	if screenPart(img, image.Pt(0, 0), image.Rect(0, 0, 1, 1), 1, 1) != nil {
		t.Error("no screen should give no picture")
	}
}
