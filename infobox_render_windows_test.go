package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"slices"
	"strings"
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
	d.PrayerPlace, d.PrayerFlag = "Kuwait", "🇰🇼"
	d.Prayers = []infoPrayer{{Name: "Fajr", Time: "5:15"}, {Name: "Dhuhr", Time: "11:46"}, {Name: "Asr", Time: "2:41", Now: true},
		{Name: "Maghrib", Time: "4:57"}, {Name: "Isha", Time: "6:20"}}
	// Over a busy made-up wallpaper of bright and dark tiles, so the picture shows the blur.
	tiles := image.NewRGBA(image.Rect(0, 0, 512, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 512; x++ {
			c := color.RGBA{uint8(60 + x/4), uint8(150 - y/4), 90, 255}
			if (x/12+y/12)%2 == 0 {
				c = color.RGBA{230, 225, 215, 255}
			}
			tiles.SetRGBA(x, y, c)
		}
	}
	renderMu.Lock()
	img, links := renderInfoBoxLocked(d, 1.25, time.Date(2026, 12, 2, 9, 41, 0, 0, time.Local),
		func(w, h int) *image.RGBA {
			return screenPart(cloudy(tiles), image.Pt(1920, 1200), image.Rect(500, 100, 500+w, 100+h), w, h)
		})
	renderMu.Unlock()
	if a := img.RGBAAt(462, 700).A; a != 255 { // an empty spot: the blurred wallpaper covers the real one
		t.Errorf("the panel's alpha is %d, want 255", a)
	}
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
	savePNG(img, os.Getenv("INFOBOX_PNG"))
}

// TestNameTag: every icon has a name tag, drawn as white letters on black and always whole on the display.
func TestNameTag(t *testing.T) {
	_, links := renderInfoBox(infoData{City: "KUWAIT", Temp: "21°C", VPN: "off", Awake: true}, 1, time.Now())
	want := map[infoLink]string{linkVPN: "ExpressVPN is off. Click to connect", linkAwake: "Let screen sleep", linkVideo: "Video",
		linkRadio: "Radio", linkHeat: "Markets", linkReader: "Reader", linkNews: "News"}
	for _, l := range links {
		if w, icon := want[l.kind]; icon && l.y < 100 {
			if l.tip != w {
				t.Errorf("tag %q, want %q", l.tip, w)
			}
			delete(want, l.kind)
		}
	}
	if len(want) > 0 {
		t.Errorf("no tag for %v", want)
	}
	img := renderTag("Keep screen on", 2)
	savePNG(img, os.Getenv("INFOBOX_TAG_PNG"))
	b := img.Bounds()
	light := 0
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			if img.RGBAAt(x, y).G > 200 {
				light++
			}
		}
	}
	if edge := img.RGBAAt(b.Dx()/2, 4); edge.A < 250 || edge.G > 30 || light < 200 || b.Dx() < 160 {
		t.Errorf("%v, top %v, %d light pixels", b, edge, light)
	}
	screen := RECT{0, 0, 1000, 800}
	for _, c := range []struct{ on, want RECT }{
		{RECT{400, 300, 440, 340}, RECT{370, 270, 470, 298}}, // above, centred
		{RECT{400, 10, 440, 50}, RECT{370, 52, 470, 80}},     // no room above
		{RECT{0, 300, 40, 340}, RECT{2, 270, 102, 298}},      // kept on the display
		{RECT{970, 300, 1000, 340}, RECT{898, 270, 998, 298}},
	} {
		if got := tagRect(screen, c.on, 100, 28, 2); got != c.want {
			t.Errorf("tag for %v at %v, want %v", c.on, got, c.want)
		}
	}
}

func savePNG(img *image.RGBA, p string) {
	if p == "" {
		return
	}
	bg := image.NewRGBA(img.Bounds())
	draw.Draw(bg, bg.Bounds(), image.NewUniform(color.RGBA{70, 110, 150, 255}), image.Point{}, draw.Src)
	draw.Draw(bg, bg.Bounds(), img, image.Point{}, draw.Over)
	f, _ := os.Create(p)
	defer f.Close()
	_ = png.Encode(f, bg)
}

// TestPrayerLineDrawn: the box grows by the prayer line, which is tinted green and clickable, the current prayer is on blue,
// and the click areas below move down with what they're over.
func TestPrayerLineDrawn(t *testing.T) {
	d := infoData{City: "KUWAIT", Updated: "08:50"}
	now := time.Date(2026, 12, 2, 13, 41, 0, 0, time.Local)
	before, linksBefore := renderInfoBox(d, 1, now)
	d.PrayerPlace, d.PrayerFlag = "Kuwait", "🇰🇼"
	d.Prayers = []infoPrayer{{Name: "Fajr", Time: "5:15"}, {Name: "Dhuhr", Time: "11:46"}, {Name: "Asr", Time: "2:41", Now: true},
		{Name: "Maghrib", Time: "4:57"}, {Name: "Isha", Time: "6:20"}}
	img, links := renderInfoBox(d, 1, now)
	if got := img.Bounds().Dy() - before.Bounds().Dy(); got != ibPrayerH {
		t.Errorf("the box grew by %d", got)
	}
	at := slices.IndexFunc(links, func(l linkRect) bool { return l.kind == linkPrayer })
	if at < 0 || slices.ContainsFunc(linksBefore, func(l linkRect) bool { return l.kind == linkPrayer }) {
		t.Fatalf("the prayer row should be a click area only when it's on: %v, before %v", links, linksBefore)
	}
	row := links[at]
	links = slices.Delete(slices.Clone(links), at, at+1)
	for _, l := range links {
		if l.x < row.x+row.w && row.x < l.x+l.w && l.y < row.y+row.h && row.y < l.y+l.h {
			t.Errorf("the prayer row %v overlaps %v", row, l)
		}
	}
	if p := img.RGBAAt(int(row.x)+12, int(row.y)+int(row.h)-8); int(p.G) < int(p.R)+25 || int(p.G) < int(p.B)+15 || p.A > 200 {
		t.Errorf("the prayer row isn't a see-through green: %v", p)
	}
	last := len(links) - 1
	if len(links) != len(linksBefore) || links[last].y != linksBefore[last].y+ibPrayerH || links[0] != linksBefore[0] {
		t.Errorf("click areas %v, before %v", links, linksBefore)
	}
	blue := func(col int) (sum int) { // in the column of one prayer
		w := 136 // of 5
		for y := int(ibPrayerY) + 4; y < int(ibPrayerY+ibPrayerH)-4; y++ {
			for x := int(ibPad) + col*w; x < int(ibPad)+(col+1)*w; x++ {
				p := img.RGBAAt(x, y)
				sum += int(p.B) - int(p.R)
			}
		}
		return sum
	}
	if blue(2) < blue(1)+50000 || blue(2) < blue(3)+50000 {
		t.Errorf("the current prayer isn't on blue: %d %d %d", blue(1), blue(2), blue(3))
	}
}

// TestFlags: every place in the list has a flag picture.
func TestFlags(t *testing.T) {
	for _, line := range strings.Split(zoneTab, "\n") {
		if code, _, ok := strings.Cut(line, "\t"); ok && len(code) == 2 && flagPicture(flagEmoji(code)) == nil {
			t.Errorf("no flag for %s", code)
		}
	}
	if flagPicture("") != nil || flagPicture("🔥") != nil {
		t.Error("a flag for something that isn't a country")
	}
}

// TestCoffeeCup: the cup sits between the time and 📺, in colour with an amber
// glow while the screen is kept on, and empty when it isn't.
func TestCoffeeCup(t *testing.T) {
	warmth := func(awake bool) int { // how much redder than blue the cup's area is
		d := infoData{City: "KUWAIT", Temp: "21°C", Range: "17° / 26° · Clear", Icon: "sun.max", Awake: awake}
		img, links := renderInfoBox(d, 1.25, time.Date(2026, 12, 2, 9, 41, 0, 0, time.Local))
		if awake {
			savePNG(img, os.Getenv("INFOBOX_AWAKE_PNG"))
		}
		var clock, cup, tv *linkRect
		for i := range links {
			switch l := &links[i]; {
			case l.kind == linkClock && clock == nil:
				clock = l
			case l.kind == linkAwake:
				cup = l
			case l.kind == linkVideo:
				tv = l
			}
		}
		if clock == nil || cup == nil || tv == nil || cup.x < clock.x+clock.w-20 || cup.x >= tv.x {
			t.Fatalf("clock %+v, cup %+v, TV %+v", clock, cup, tv)
		}
		sum := 0
		for y := int(cup.y * 1.25); y < int((cup.y+cup.h)*1.25); y++ {
			for x := int(cup.x * 1.25); x < int((cup.x+cup.w/2)*1.25); x++ { // left half: clear of the TV's glow
				c := img.RGBAAt(x, y)
				sum += int(c.R) - int(c.B)
			}
		}
		return sum
	}
	if on, off := warmth(true), warmth(false); on < off+10000 {
		t.Errorf("cup on (%d) should be much warmer than off (%d)", on, off)
	}
}

// TestRenderInfoBoxConcurrently: the app may start a redraw while another runs.
func TestRenderInfoBoxConcurrently(t *testing.T) {
	d := infoData{City: "KUWAIT", Temp: "21°C", Picture: "A picture", Credit: "Someone"}
	done := make(chan bool)
	for i := 0; i < 6; i++ {
		go func() {
			renderInfoBox(d, 1, time.Now())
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

// TestIconGlow: the white glow shows beside the icons, outside their dark outline.
func TestIconGlow(t *testing.T) {
	img, links := renderInfoBox(infoData{City: "KUWAIT", Temp: "21°C"}, 1.25, time.Now())
	for _, l := range links {
		if l.kind != linkNews { // the last icon: nothing glows to its right
			continue
		}
		y, brightest := int((l.y+l.h/2)*1.25), 0
		for x := int((l.x + l.w - 12) * 1.25); x < int((l.x+l.w+8)*1.25); x++ {
			brightest = max(brightest, int(img.RGBAAt(x, y).B))
		}
		if brightest < 90 {
			t.Errorf("brightest beside the newspaper is %d of 255", brightest)
		}
	}
}

// TestIconLinks: the icons' click areas are in order, side by side, and clear of
// the time and the weather, with and without the shield.
func TestIconLinks(t *testing.T) {
	for _, vpn := range []string{"", "on"} {
		_, links := renderInfoBox(infoData{City: "KUWAIT", Temp: "21°C", Range: "15° / 21° · Partly cloudy", Icon: "sun.max", VPN: vpn}, 1, time.Now())
		at := map[infoLink]linkRect{}
		for _, l := range links {
			if l.y < 100 {
				at[l.kind] = l
			}
		}
		order := []infoLink{linkAwake, linkVideo, linkRadio, linkHeat, linkReader, linkNews}
		if vpn != "" {
			order = append([]infoLink{linkVPN}, order...)
		}
		for i, k := range order {
			l, ok := at[k]
			if !ok {
				t.Fatalf("shield %q: no click area for icon %d", vpn, i)
			}
			if i > 0 {
				if p := at[order[i-1]]; l.x < p.x+p.w-0.01 {
					t.Errorf("shield %q: icon %d at %.1f overlaps the one ending at %.1f", vpn, i, l.x, p.x+p.w)
				}
			}
		}
		if last, w := at[linkNews], at[linkWeather]; last.x+last.w > w.x {
			t.Errorf("shield %q: the newspaper ends at %.1f, over the weather at %.1f", vpn, last.x+last.w, w.x)
		}
	}
}
