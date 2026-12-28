package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

// TestPrayerTimes compares with the times aladhan.com gives for the same places and methods.
func TestPrayerTimes(t *testing.T) {
	for _, c := range []struct{ zone, day, want string }{
		{"Asia/Kuwait", "2026-12-28", "05:16 11:50 14:39 16:58 18:20"},
		{"Asia/Kuwait", "2026-06-21", "03:14 11:50 15:24 18:51 20:23"},
		{"Asia/Kuwait", "2026-02-20", "05:03 12:02 15:15 17:41 18:58"},
		{"Asia/Riyadh", "2026-12-28", "05:12 11:55 14:53 17:13 18:43"},
		{"Asia/Riyadh", "2026-02-20", "05:05 12:07 15:23 17:51 19:51"}, // Ramadan: Isha two hours after Maghrib
		{"Europe/London", "2026-12-28", "06:02 12:02 13:41 15:58 17:55"},
		{"Europe/London", "2026-06-21", "02:31 13:02 17:25 21:22 23:27"}, // never fully dark: by share of the night
		{"America/New_York", "2026-12-28", "05:57 11:58 14:18 16:36 17:58"},
		{"America/New_York", "2026-06-21", "03:45 12:58 16:58 20:31 22:11"},
		{"Africa/Cairo", "2026-06-21", "04:08 12:57 16:32 19:59 21:33"},
		{"Europe/Istanbul", "2026-12-28", "06:49 13:11 15:29 17:50 19:17"},
		{"Asia/Singapore", "2026-12-28", "05:41 13:06 16:31 19:08 20:22"},
		{"Australia/Sydney", "2026-12-28", "04:00 12:56 16:41 20:08 21:45"},
	} {
		p, ok := findZone(c.zone)
		if !ok {
			t.Errorf("%s: not found", c.zone)
			continue
		}
		day, _ := time.Parse(time.DateOnly, c.day)
		got, ok := p.prayers(day.Date())
		if !ok {
			t.Errorf("%s %s: no times", c.zone, c.day)
			continue
		}
		for i, w := range strings.Fields(c.want) {
			want, _ := time.ParseInLocation("2006-01-02 15:04", c.day+" "+w, p.loc)
			if off := got[i].Sub(want).Minutes(); math.Abs(off) > 1 {
				t.Errorf("%s %s %s: %s, want %s", c.zone, c.day, prayerNames[i], got[i].Format("2006-01-02 15:04"), w)
			}
		}
	}
}

// TestPrayerOrder: every place in the list, all year: five times in order, on the right day.
func TestPrayerOrder(t *testing.T) {
	for _, line := range strings.Split(zoneTab, "\n") {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) < 3 || f[0][0] == '#' {
			continue
		}
		p, ok := findZone(f[2])
		if !ok {
			continue // newer than Go's time zones
		}
		for d := 1; d <= 365; d += 13 {
			got, ok := p.prayers(2026, 1, d)
			if !ok {
				if math.Abs(p.lat) < 64 {
					t.Errorf("%s day %d: no times", f[2], d)
				}
				continue
			}
			if got[1].YearDay() != d {
				t.Errorf("%s day %d: Dhuhr on %v", f[2], d, got[1])
			}
			for i := 1; i < 5; i++ {
				if !got[i].After(got[i-1]) {
					t.Errorf("%s day %d: %v", f[2], d, got)
				}
			}
		}
	}
}

func TestPrayerLine(t *testing.T) {
	p, _ := findZone("Asia/Kuwait")
	at := func(clock string) (next string, l []infoPrayer) {
		now, _ := time.ParseInLocation("2006-01-02 15:04", "2026-12-28 "+clock, p.loc)
		l = p.line(now, "3:04")
		for _, x := range l {
			if x.Next {
				next += x.Name
				if x.Soon {
					next += " soon"
				}
			}
		}
		return next, l
	}
	for clock, want := range map[string]string{"00:10": "Fajr", "08:00": "Dhuhr", "13:59": "Asr", "14:30": "Asr soon", "14:45": "Maghrib", "23:00": "Fajr"} {
		if got, l := at(clock); got != want || len(l) != 5 {
			t.Errorf("%s: next is %q, want %q (%v)", clock, got, want, l)
		}
	}
	if _, ok := findZone("Etc/UTC"); ok {
		t.Error("Etc/UTC isn't a place")
	}
}

// TestPrayerSwitch: the line leaves the box's data when it's turned off.
func TestPrayerSwitch(t *testing.T) {
	was := infoPrayers
	defer func() { infoPrayers = was }()
	infoPrayers = func(time.Time) []infoPrayer { return []infoPrayer{{Name: "Fajr"}} }
	b := newInfoBox()
	for _, on := range []bool{true, false} {
		b.prayers = on
		b.fill(time.Now())
		if (len(b.data.Prayers) > 0) != on {
			t.Errorf("switch %v: %v", on, b.data.Prayers)
		}
	}
}

func TestPlaceName(t *testing.T) {
	for _, c := range [][3]string{{"Kuwait", "KW", "Kuwait"}, {"Riyadh", "SA", "Riyadh, Saudi Arabia"}, {"Singapore", "SG", "Singapore"}, {"Atlantis", "??", "Atlantis"}} {
		if got := placeName(c[0], c[1]); got != c[2] {
			t.Errorf("%s %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestFlagEmoji(t *testing.T) {
	for code, want := range map[string]string{"KW": "🇰🇼", "SA": "🇸🇦", "PS": "🇵🇸", "IL": "🇵🇸", "": ""} {
		if got := flagEmoji(code); got != want {
			t.Errorf("%s: %s, want %s", code, got, want)
		}
	}
}
