package main

import (
	_ "embed"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The info box's prayer line (Mac and Windows). The times are worked out here from
// the sun's position, so they need no internet. The place is the city of the
// computer's time zone, as for the weather, and the angles are the ones that
// place's country uses. Asr is the standard one (shadow = height), not the Hanafi.

func init() { infoPrayers, infoPrayerPlace = prayerLine, prayerPlaceName }

// zoneTab is tzdata's list of time zones with their country and coordinates (public domain).
//
//go:embed assets/zone.tab
var zoneTab string

// countryTab is tzdata's list of country codes and names (public domain).
//
//go:embed assets/iso3166.tab
var countryTab string

// prayerSoon: the next prayer's time turns amber this long before it.
const prayerSoon = 15 * time.Minute

type prayerMethod struct {
	fajr, isha float64 // how far the sun is below the horizon, degrees
	ishaMin    int     // Isha this many minutes after Maghrib instead
	ramadanMin int     // the same in Ramadan, if different
	maghrib    float64 // Maghrib by angle instead of at sunset
	adjust     [5]int  // minutes the authority adds, Fajr to Isha
}

var (
	muslimWorldLeague = prayerMethod{fajr: 18, isha: 17}
	egyptian          = prayerMethod{fajr: 19.5, isha: 17.5}
	karachi           = prayerMethod{fajr: 18, isha: 18}
	northAmerica      = prayerMethod{fajr: 15, isha: 15}
	southEastAsia     = prayerMethod{fajr: 20, isha: 18}
)

// prayerMethods by country; everywhere else uses the Muslim World League's.
var prayerMethods = map[string]prayerMethod{
	"KW": {fajr: 18, isha: 17.5},
	"SA": {fajr: 18.5, ishaMin: 90, ramadanMin: 120}, // Umm al-Qura
	"QA": {fajr: 18, ishaMin: 90},
	"AE": {fajr: 18.2, isha: 18.2, adjust: [5]int{0, 3, 3, 3, 0}},
	"JO": {fajr: 18, isha: 18, adjust: [5]int{0, 0, 0, 5, 0}},
	"TR": {fajr: 18, isha: 17, adjust: [5]int{0, 5, 4, 7, 0}},
	"IR": {fajr: 17.7, isha: 14, maghrib: 4.5},
	"MA": {fajr: 19, isha: 17, adjust: [5]int{0, 0, 0, 5, 0}},
	"TN": {fajr: 18, isha: 18},
	"FR": {fajr: 12, isha: 12},
	"RU": {fajr: 16, isha: 15},
	"OM": karachi, "PK": karachi, "IN": karachi, "BD": karachi, "AF": karachi,
	"EG": egyptian, "SD": egyptian, "LY": egyptian, "SY": egyptian, "LB": egyptian, "IQ": egyptian,
	"US": northAmerica, "CA": northAmerica,
	"MY": southEastAsia, "SG": southEastAsia, "ID": southEastAsia, "BN": southEastAsia,
}

// oldZoneNames are names still in use that zone.tab lists differently.
var oldZoneNames = map[string]string{
	"America/Buenos_Aires": "America/Argentina/Buenos_Aires",
	"America/Indianapolis": "America/Indiana/Indianapolis",
	"Asia/Calcutta":        "Asia/Kolkata",
	"Asia/Katmandu":        "Asia/Kathmandu",
	"Asia/Rangoon":         "Asia/Yangon",
	"Asia/Saigon":          "Asia/Ho_Chi_Minh",
	"Europe/Kiev":          "Europe/Kyiv",
}

type prayerPlace struct {
	country  string
	lat, lon float64
	loc      *time.Location
}

var prayerPlaceNow struct {
	sync.Mutex
	tz string
	p  prayerPlace
	ok bool
}

// placeOfZone finds a time zone's city ("Asia/Kuwait"); not for ones like Etc/UTC.
func placeOfZone(tz string) (prayerPlace, bool) {
	c := &prayerPlaceNow
	c.Lock()
	defer c.Unlock()
	if tz != c.tz {
		c.tz = tz
		c.p, c.ok = findZone(tz)
	}
	return c.p, c.ok
}

func findZone(tz string) (prayerPlace, bool) {
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "" {
		return prayerPlace{}, false
	}
	for _, name := range []string{tz, oldZoneNames[tz]} {
		for _, line := range strings.Split(zoneTab, "\n") {
			f := strings.Split(strings.TrimSpace(line), "\t")
			if len(f) < 3 || f[0][0] == '#' || f[2] != name {
				continue
			}
			i := 1 + strings.IndexAny(f[1][1:], "+-") // "+2920+04759"
			if i < 1 {
				return prayerPlace{}, false
			}
			return prayerPlace{f[0], isoDegrees(f[1][:i], 2), isoDegrees(f[1][i:], 3), loc}, true
		}
	}
	return prayerPlace{}, false
}

// prayerPlaceName says where the times are for: "Riyadh, Saudi Arabia", or just "Kuwait", and the country's flag.
func prayerPlaceName() (name, flag string) {
	p, ok := placeOfZone(localTZ())
	if !ok {
		return "", ""
	}
	return placeName(localCity(), p.country), flagEmoji(p.country)
}

// flagEmoji is a country's flag: its code in regional indicator letters. The owner's
// rule: never the Israeli flag; the Palestinian one is shown instead.
func flagEmoji(code string) string {
	if code == "IL" {
		code = "PS"
	}
	if len(code) != 2 {
		return ""
	}
	return string([]rune{0x1F1E6 + rune(code[0]-'A'), 0x1F1E6 + rune(code[1]-'A')})
}

func placeName(city, code string) string {
	if code == "IL" {
		return city // the flag says the rest
	}
	for _, line := range strings.Split(countryTab, "\n") {
		if c, name, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok && c == code && !strings.EqualFold(name, city) {
			return city + ", " + name
		}
	}
	return city
}

// isoDegrees reads "+2920" or "-0740023": a sign, degrees (n digits), minutes and maybe seconds.
func isoDegrees(s string, n int) float64 {
	num := func(from, to int) float64 {
		if to > len(s) {
			return 0
		}
		v, _ := strconv.Atoi(s[from:to])
		return float64(v)
	}
	v := num(1, 1+n) + num(1+n, 3+n)/60 + num(3+n, 5+n)/3600
	if s[0] == '-' {
		return -v
	}
	return v
}

var prayerNames = [5]string{"Fajr", "Dhuhr", "Asr", "Maghrib", "Isha"}

// prayerLine is today's prayers for the info box, the one whose time it is now marked:
// Isha until Fajr, and none from sunrise (when Fajr ends) to Dhuhr. Nil where there's
// no place, or no sunset (polar summer).
func prayerLine(now time.Time) []infoPrayer {
	p, ok := placeOfZone(localTZ())
	if !ok {
		return nil
	}
	return p.line(now, strings.TrimSuffix(clockLayout(), " PM"))
}

func (p prayerPlace) line(now time.Time, layout string) []infoPrayer {
	y, m, d := now.In(p.loc).Date()
	today, sunrise, ok := p.prayers(y, m, d)
	if !ok {
		return nil
	}
	out := make([]infoPrayer, len(today))
	started := -1
	for i, t := range today {
		out[i] = infoPrayer{Name: prayerNames[i], Time: t.Format(layout)}
		if !t.After(now) {
			started = i
		} else if t.Sub(now) <= prayerSoon {
			out[i].Soon = true
		}
	}
	switch {
	case started > 0:
		out[started].Now = true
	case started == 0:
		out[0].Now = now.Before(sunrise)
	default: // before Fajr it's still last night's Isha (or Maghrib, where Isha comes after midnight)
		last := len(out) - 1
		if before, _, ok := p.prayers(y, m, d-1); ok && before[last].After(now) {
			last--
		}
		out[last].Now = true
	}
	return out
}

// prayers works out the five times on a date, and sunrise, to the minute.
func (p prayerPlace) prayers(y int, m time.Month, d int) (out [5]time.Time, rise time.Time, ok bool) {
	method, known := prayerMethods[p.country]
	if !known {
		method = muslimWorldLeague
	}
	midnight := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	jd := float64(midnight.Unix())/86400 + 2440587.5 - p.lon/360

	// Hours of local solar time; each is worked out again with the sun where it is then.
	noon := func(t float64) float64 {
		_, eq := sunAt(jd + t/24)
		return 12 - eq
	}
	// at is when the sun is angle degrees below the horizon, before (-1) or after (1) noon.
	at := func(angle, guess, side float64) float64 {
		t := guess
		for range 3 {
			decl, _ := sunAt(jd + t/24)
			t = noon(t) + side*hourAngle(p.lat, decl, -angle)
		}
		return t
	}
	const horizon = 0.833 // the sun's radius and the air's bending of its light
	sunrise, sunset := at(horizon, 6, -1), at(horizon, 18, 1)
	if math.IsNaN(sunrise) || math.IsNaN(sunset) {
		return out, rise, false
	}
	asr := 15.0
	for range 3 {
		decl, _ := sunAt(jd + asr/24)
		up := math.Atan(1/(1+math.Tan(math.Abs(p.lat-decl)*math.Pi/180))) * 180 / math.Pi
		asr = noon(asr) + hourAngle(p.lat, decl, up)
	}
	// In northern summers the sun doesn't get that far down: use a share of the
	// night instead (angle/60 of it), which is also the furthest it may be.
	night := 24 - sunset + sunrise
	byNight := func(t, from, angle, side float64) float64 {
		if most := night * angle / 60; math.IsNaN(t) || math.Abs(t-from) > most {
			return from + side*most
		}
		return t
	}
	fajr := byNight(at(method.fajr, 5, -1), sunrise, method.fajr, -1)
	maghrib := sunset
	if method.maghrib > 0 {
		maghrib = byNight(at(method.maghrib, 18, 1), sunset, method.maghrib, 1)
	}
	isha := 0.0
	if method.ishaMin > 0 {
		mins := method.ishaMin
		if method.ramadanMin > 0 && hijriMonth(midnight) == 9 {
			mins = method.ramadanMin
		}
		isha = maghrib + float64(mins)/60
	} else {
		isha = byNight(at(method.isha, 18, 1), sunset, method.isha, 1)
	}

	clock := func(h float64) time.Time {
		h -= p.lon / 15
		return midnight.Add(time.Duration(h * float64(time.Hour))).Round(time.Minute).In(p.loc)
	}
	shift := 0 // days, where the clock is far from the sun's time (Samoa, Kiribati)
	for i, h := range [5]float64{fajr, noon(12), asr, maghrib, isha} {
		out[i] = clock(h + float64(method.adjust[i])/60)
	}
	if got := out[1].YearDay(); got != midnight.YearDay() {
		shift = 1
		if out[1].Format(time.DateOnly) > midnight.Format(time.DateOnly) {
			shift = -1
		}
	}
	for i := range out {
		out[i] = out[i].Add(time.Duration(shift) * 24 * time.Hour)
	}
	return out, clock(sunrise).Add(time.Duration(shift) * 24 * time.Hour), true
}

// sunAt gives the sun's declination (degrees) and the equation of time (hours) on
// a Julian date, by the US Naval Observatory's short formula (good to about 1′).
func sunAt(jd float64) (decl, eq float64) {
	rad := math.Pi / 180
	d := jd - 2451545
	g := (357.529 + 0.98560028*d) * rad
	q := math.Mod(280.459+0.98564736*d, 360)
	l := (q + 1.915*math.Sin(g) + 0.020*math.Sin(2*g)) * rad
	e := (23.439 - 0.00000036*d) * rad
	ra := math.Atan2(math.Cos(e)*math.Sin(l), math.Cos(l)) / rad / 15
	eq = math.Mod(q/15-ra+48, 24)
	if eq > 12 {
		eq -= 24
	}
	return math.Asin(math.Sin(e)*math.Sin(l)) / rad, eq
}

// hourAngle is how many hours from noon the sun is up degrees above the horizon; NaN if it never is.
func hourAngle(lat, decl, up float64) float64 {
	rad := math.Pi / 180
	return math.Acos((math.Sin(up*rad)-math.Sin(lat*rad)*math.Sin(decl*rad))/(math.Cos(lat*rad)*math.Cos(decl*rad))) / rad / 15
}

// hijriMonth is the Islamic month (9 = Ramadan) by the arithmetic calendar, which
// can be a day off the announced one.
func hijriMonth(day time.Time) int {
	n := int(math.Floor(float64(day.Unix())/86400+2440588)) - 1948440 + 10632
	c := (n - 1) / 10631
	n = n - 10631*c + 354
	j := (10985-n)/5316*(50*n/17719) + n/5670*(43*n/15238)
	n = n - (30-j)/15*(17719*j/50) - j/16*(15238*j/43) + 29
	return 24 * n / 709
}
