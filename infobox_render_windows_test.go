package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
	"time"
)

// TestRenderInfoBox draws the box with sample data. Set INFOBOX_PNG to a file
// path to look at the result (drawn over a mid-grey background).
func TestRenderInfoBox(t *testing.T) {
	d := infoData{City: "KUWAIT", Temp: "21°C", Range: "17° / 26° · Clear", Icon: "sun.max",
		Status: "US market opens in 3 h 30 min", Picture: "Pillars of Creation & friends",
		Credit: "NASA, ESA · NASA", Updated: "08:50"}
	for i, s := range infoSymbols {
		d.Markets = append(d.Markets, infoMarket{Sym: s.Sym, Price: "1,234.56", Chg: float64(i%3) - 1.2, OK: i != 4,
			Spark: []float64{1, 3, 2, 5, 4, 6, 5, 7}, Yield: s.Rate != "", Chart: chartURL(s.Sym)})
	}
	img, links := renderInfoBox(d, 1.25, time.Date(2026, 12, 2, 9, 41, 0, 0, time.Local), func(x, y, w, h float64) float64 { return 0.2 })
	if img.Bounds().Dx() != 925 || len(links) < 5 {
		t.Fatalf("size %v, %d links", img.Bounds(), len(links))
	}
	charts := 0 // every row shown with a mini chart can be clicked through to TradingView
	for _, l := range links {
		if l.kind == linkChart {
			charts++
		}
	}
	if charts != len(infoSymbols)-1 { // row 4 is drawn as missing ("—"), so it has no chart
		t.Fatalf("%d chart links, want %d", charts, len(infoSymbols)-1)
	}
	if p := os.Getenv("INFOBOX_PNG"); p != "" {
		bg := image.NewRGBA(img.Bounds())
		draw.Draw(bg, bg.Bounds(), image.NewUniform(color.RGBA{70, 110, 150, 255}), image.Point{}, draw.Src)
		draw.Draw(bg, bg.Bounds(), img, image.Point{}, draw.Over)
		f, _ := os.Create(p)
		defer f.Close()
		_ = png.Encode(f, bg)
	}
}

// TestRenderInfoBoxConcurrently: the app may start a redraw while another runs.
func TestRenderInfoBoxConcurrently(t *testing.T) {
	d := infoData{City: "KUWAIT", Temp: "21°C", Picture: "A picture", Credit: "Someone"}
	done := make(chan bool)
	for i := 0; i < 6; i++ {
		go func() {
			renderInfoBox(d, 1, time.Now(), nil)
			done <- true
		}()
	}
	for i := 0; i < 6; i++ {
		<-done
	}
}

func TestWorldClockZones(t *testing.T) {
	for _, z := range []string{"America/New_York", "Europe/London", "Asia/Singapore", "Asia/Tokyo"} {
		if timeIn(z, time.Now()) == "--:--" {
			t.Errorf("no time zone data for %s", z)
		}
	}
}
