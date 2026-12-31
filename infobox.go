package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"math"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The info box is a panel in the middle of the main display that sits on the
// wallpaper (below windows and desktop icons): the local time and weather,
// world clocks, the month and market moves from heat.sala.company. The clocks
// and calendar are drawn by the window itself (settings_darwin.m); this file
// supplies the weather, prices and the US market line.

const heatURL = "https://heat.sala.company/"

// Shown in this order. Crypto comes from heat's data.json, funds from etfs.json,
// oil from energy.json and 10-year government bond yields from rates.json (the
// rates page; Rate is its country id). Yahoo is Yahoo Finance's symbol, for the
// day's line (heat has daily closes only); yields draw their last month instead.
var infoSymbols = []struct{ Sym, File, Yahoo, Rate string }{
	{"BTC", "data.json", "BTC-USD", ""},
	{"ZEC", "data.json", "ZEC-USD", ""},
	{"XAUT", "data.json", "XAUT-USD", ""},
	{"SPY", "etfs.json", "SPY", ""},
	{"QQQ", "etfs.json", "QQQ", ""},
	{"DIA", "etfs.json", "DIA", ""},
	{"XSD", "etfs.json", "XSD", ""},
	{"AIQ", "etfs.json", "AIQ", ""},
	{"US10Y", ratesFile, "", "us"},
	{"EU10Y", ratesFile, "", "ea"},
	{"WTI", "energy.json", "CL=F", ""},
}

// tradingViewSymbols: each row's chart on TradingView, opened when its mini chart is clicked.
var tradingViewSymbols = map[string]string{
	"BTC":   "BITSTAMP:BTCUSD",
	"ZEC":   "COINBASE:ZECUSD",
	"XAUT":  "OKX:XAUTUSDT",
	"SPY":   "AMEX:SPY",
	"QQQ":   "NASDAQ:QQQ",
	"DIA":   "AMEX:DIA",
	"XSD":   "AMEX:XSD",
	"AIQ":   "NASDAQ:AIQ",
	"US10Y": "TVC:US10Y",
	"EU10Y": "TVC:EU10Y",
	"WTI":   "TVC:USOIL",
}

// chartURL is the TradingView chart for a row's symbol ("" if there's none).
func chartURL(sym string) string {
	tv := tradingViewSymbols[sym]
	if tv == "" {
		return ""
	}
	return "https://www.tradingview.com/chart/?symbol=" + url.QueryEscape(tv)
}

const (
	ratesFile  = "rates.json"
	ratesEvery = time.Hour
)

// yieldDays is how many daily yields the mini chart shows (about a month of trading days).
const yieldDays = 22

const yahooSpark = "https://query1.finance.yahoo.com/v7/finance/spark?"

const (
	infoPriceEvery   = 10 * time.Minute // heat rebuilds its data every 10 minutes
	infoWeatherEvery = 30 * time.Minute
)

type infoMarket struct {
	Sym   string    `json:"sym"`
	Price string    `json:"price"`
	Chg   float64   `json:"chg"`
	OK    bool      `json:"ok"`
	Spark []float64 `json:"spark,omitempty"` // the day's prices, oldest first, for the mini chart
	Yield bool      `json:"yield,omitempty"` // a bond yield: Price is a %, Chg is the day's change in points
	Chart string    `json:"chart,omitempty"` // its TradingView chart, opened by clicking the mini chart
}

// infoData is what the window shows, sent to it as JSON.
type infoData struct {
	City        string       `json:"city"`
	Temp        string       `json:"temp"`
	Range       string       `json:"range"`
	Icon        string       `json:"icon"` // SF Symbol name
	Status      string       `json:"status"`
	Picture     string       `json:"picture"` // title of the wallpaper on the desktop now
	Credit      string       `json:"credit"`
	File        string       `json:"pictureFile,omitempty"` // the wallpaper's file, to judge how bright it is behind the picture line
	Updated     string       `json:"updated"`
	Awake       bool         `json:"awake,omitempty"`       // Keep Screen On, shown by the coffee cup (Mac and Windows)
	VPN         string       `json:"vpn,omitempty"`         // ExpressVPN: on, off, connecting, disconnecting or missing (not installed); empty = no shield (Mac and Windows)
	VPNPlace    string       `json:"vpnPlace,omitempty"`    // where it's connected to
	Prayers     []infoPrayer `json:"prayers,omitempty"`     // the prayer line; empty = not shown
	PrayerPlace string       `json:"prayerPlace,omitempty"` // the city and country they're for
	PrayerFlag  string       `json:"prayerFlag,omitempty"`  // and its flag emoji
	Markets     []infoMarket `json:"markets"`
}

type infoPrayer struct {
	Name string `json:"name"`
	Time string `json:"time"`
	Now  bool   `json:"now,omitempty"`  // it's this prayer's time, so it's highlighted
	Soon bool   `json:"soon,omitempty"` // it starts in a few minutes
}

// infoPrayers works out the prayer line (prayer.go; not in the Android app).
var infoPrayers func(now time.Time) []infoPrayer

// infoPrayerPlace names the place they're for.
var infoPrayerPlace func() (name, flag string)

// infoVPN follows the VPN for the box until stop is closed (vpn.go; Mac and Windows).
var infoVPN func(stop chan struct{}, show func(state, place string))

type infoBox struct {
	mu      sync.Mutex
	on      bool
	stop    chan struct{}
	data    infoData
	lat     float64
	lon     float64
	located string // the city lat/lon were found for
	prayers bool   // show the prayer line
	sent    string // last data sent to the window (unchanged data isn't resent)
	// rates.json is large (~220 KB) and changes once a day, so it's kept and re-read hourly.
	rates   *heatFile
	ratesAt time.Time
}

var theInfoBox = newInfoBox()

func newInfoBox() *infoBox {
	b := &infoBox{}
	b.data.Markets, _ = pickMarkets(nil) // symbols with no figures yet
	return b
}

// set shows or hides the box, starting or stopping its refresh loop.
func (b *infoBox) set(on bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if on == b.on {
		b.pushLocked()
		return
	}
	b.on = on
	if on {
		b.stop = make(chan struct{})
		go b.loop(b.stop)
		if infoVPN != nil {
			go infoVPN(b.stop, b.setVPN)
		}
	} else {
		close(b.stop)
	}
	b.pushLocked()
}

// setPicture shows the current wallpaper's title and credit in the box.
func (b *infoBox) setPicture(title, credit, file string) {
	title, credit = oneLine(title), oneLine(credit)
	b.mu.Lock()
	defer b.mu.Unlock()
	if title == b.data.Picture && credit == b.data.Credit && file == b.data.File {
		return
	}
	b.data.Picture, b.data.Credit, b.data.File = title, credit, file
	if b.on {
		b.pushLocked()
	}
}

// setAwake fills or empties the coffee cup (Keep Screen On).
func (b *infoBox) setAwake(on bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if on == b.data.Awake {
		return
	}
	b.data.Awake = on
	if b.on {
		b.pushLocked()
	}
}

// setVPN shows the VPN's state on the shield.
func (b *infoBox) setVPN(state, place string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if state == b.data.VPN && place == b.data.VPNPlace {
		return
	}
	b.data.VPN, b.data.VPNPlace = state, place
	if b.on {
		b.pushLocked()
	}
}

// setPrayers shows or hides the prayer line.
func (b *infoBox) setPrayers(on bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prayers = on
	if b.on {
		b.pushLocked()
	}
}

// oneLine collapses line breaks and runs of spaces (some titles span lines).
// HTML codes like "&amp;" in titles saved by older versions are decoded too.
func oneLine(s string) string { return strings.Join(strings.Fields(html.UnescapeString(s)), " ") }

// pushLocked sends the data to the window, but only when it changed (or the
// box was just turned on): each send redraws the box.
func (b *infoBox) pushLocked() {
	b.fill(time.Now())
	j, _ := json.Marshal(b.data)
	if b.on && string(j) == b.sent {
		return
	}
	b.sent = string(j)
	if !b.on {
		b.sent = ""
	}
	infoBoxSet(b.on, string(j))
}

// fill works out what depends on the time and place.
func (b *infoBox) fill(now time.Time) {
	b.data.City = strings.ToUpper(localCity())
	b.data.Status = usMarketStatus(now)
	b.data.Prayers, b.data.PrayerPlace, b.data.PrayerFlag = nil, "", ""
	if b.prayers && infoPrayers != nil {
		b.data.Prayers = infoPrayers(now)
		if len(b.data.Prayers) > 0 {
			b.data.PrayerPlace, b.data.PrayerFlag = infoPrayerPlace()
		}
	}
}

func (b *infoBox) loop(stop chan struct{}) {
	var lastPrices, lastWeather time.Time
	for {
		now := time.Now()
		if infoOnHold() {
			// Locked, display asleep, Low Power Mode or a hotspot: no downloads;
			// catch up when that ends. The clocks keep going.
		} else if now.Sub(lastPrices) >= infoPriceEvery {
			if b.refreshPrices() {
				lastPrices = now
			} else {
				lastPrices = now.Add(-infoPriceEvery + 2*time.Minute) // try again soon
			}
		}
		if !infoOnHold() && now.Sub(lastWeather) >= infoWeatherEvery {
			if b.refreshWeather() {
				lastWeather = now
			} else {
				lastWeather = now.Add(-infoWeatherEvery + 5*time.Minute)
			}
		}
		b.mu.Lock()
		if b.on {
			b.pushLocked() // the US market and prayer lines change on the minute
		}
		b.mu.Unlock()
		// Wake just after the next whole minute, when the window redraws its
		// clocks, so a changed market line lands in the same redraw.
		now = time.Now()
		t := time.NewTimer(now.Truncate(time.Minute).Add(time.Minute + 100*time.Millisecond).Sub(now))
		select {
		case <-stop:
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// infoOnHold is true while the app holds off downloads (see autoPauseReason).
// Pausing wallpaper changes by hand doesn't stop the box.
func infoOnHold() bool {
	a := theApp
	if a == nil {
		return false
	}
	r := a.autoPauseReason()
	return r != "" && r != "Paused"
}

// heatFile is the part of heat's data files the box needs.
type heatFile struct {
	Generated int64 `json:"generated"` // ms since 1970
	Markets   []struct {
		Symbol string   `json:"symbol"`
		Price  *float64 `json:"current_price"`
		Chg    *float64 `json:"price_change_percentage_24h_in_currency"`
	} `json:"markets"`
	// rates.json only: each country's yield curve; the box uses the 10-year and its daily history.
	Countries []struct {
		ID     string   `json:"id"`
		Y10    *float64 `json:"y10"`
		Series struct {
			Y10 []float64 `json:"y10"`
		} `json:"series"`
	} `json:"countries"`
}

func (b *infoBox) refreshPrices() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	files := map[string]*heatFile{}
	b.mu.Lock()
	if b.rates != nil && time.Since(b.ratesAt) < ratesEvery {
		files[ratesFile] = b.rates
	}
	b.mu.Unlock()
	for _, s := range infoSymbols {
		if _, done := files[s.File]; done {
			continue
		}
		var f heatFile
		if err := getJSON(ctx, heatURL+s.File, &f); err != nil {
			log.Print("info box prices: ", err)
			files[s.File] = nil
			continue
		}
		files[s.File] = &f
		if s.File == ratesFile {
			b.mu.Lock()
			b.rates, b.ratesAt = &f, time.Now()
			b.mu.Unlock()
		}
	}
	markets, ok := pickMarkets(files)
	sparks := daySparks(ctx)
	var built int64 // the older of the files, so the time never flatters stale data
	for name, f := range files {
		if name == ratesFile {
			continue // kept for an hour, and yields are daily anyway
		}
		if f != nil && f.Generated > 0 && (built == 0 || f.Generated < built) {
			built = f.Generated
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if ok == 0 {
		return false
	}
	// keep the last good figure for anything missing this time
	for i := range markets {
		if !markets[i].OK && i < len(b.data.Markets) && b.data.Markets[i].OK {
			markets[i] = b.data.Markets[i]
		}
	}
	for i := range markets {
		markets[i].Chart = chartURL(markets[i].Sym)
		if markets[i].Yield && len(markets[i].Spark) >= 2 {
			continue // its line came with the yield
		}
		if sp := sparks[markets[i].Sym]; len(sp) >= 2 {
			markets[i].Spark = sp
		} else if i < len(b.data.Markets) {
			markets[i].Spark = b.data.Markets[i].Spark // keep the last good line
		}
	}
	b.data.Markets = markets
	if built > 0 {
		b.data.Updated = time.UnixMilli(built).Format(clockLayout())
	} else {
		b.data.Updated = time.Now().Format(clockLayout())
	}
	// Any figures at all count as a refresh (missing ones keep their last value);
	// otherwise one delisted symbol would make it refetch every 2 minutes forever.
	return ok > 0
}

// daySparks fetches each symbol's prices over the last day from Yahoo Finance:
// hourly over the last 24 hours for crypto (it trades around the clock), and
// every 15 minutes through the latest session for funds. Missing ones are left out.
func daySparks(ctx context.Context) map[string][]float64 {
	out := map[string][]float64{}
	var crypto, funds []string
	for _, s := range infoSymbols {
		if s.Yahoo == "" {
			continue
		} else if s.File == "data.json" {
			crypto = append(crypto, s.Yahoo)
		} else {
			funds = append(funds, s.Yahoo)
		}
	}
	for _, q := range []struct {
		syms          []string
		rng, interval string
		keep          int // newest points kept (0 = all)
	}{{crypto, "2d", "1h", 25}, {funds, "1d", "15m", 0}} {
		var r yahooSparkReply
		u := yahooSpark + url.Values{"symbols": {strings.Join(q.syms, ",")}, "range": {q.rng}, "interval": {q.interval}}.Encode()
		if err := getJSON(ctx, u, &r); err != nil {
			log.Print("info box day lines: ", err)
			continue
		}
		for sym, line := range r.lines(q.keep) {
			for _, s := range infoSymbols {
				if s.Yahoo == sym {
					out[s.Sym] = line
				}
			}
		}
	}
	return out
}

type yahooSparkReply struct {
	Spark struct {
		Result []struct {
			Symbol   string `json:"symbol"`
			Response []struct {
				Indicators struct {
					Quote []struct {
						Close []*float64 `json:"close"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"response"`
		} `json:"result"`
	} `json:"spark"`
}

// lines returns each symbol's closes with gaps (nulls) dropped, newest keep points.
func (r yahooSparkReply) lines(keep int) map[string][]float64 {
	out := map[string][]float64{}
	for _, res := range r.Spark.Result {
		if len(res.Response) == 0 || len(res.Response[0].Indicators.Quote) == 0 {
			continue
		}
		var line []float64
		for _, c := range res.Response[0].Indicators.Quote[0].Close {
			if c != nil && *c > 0 {
				line = append(line, *c)
			}
		}
		if keep > 0 && len(line) > keep {
			line = line[len(line)-keep:]
		}
		if len(line) >= 2 {
			out[res.Symbol] = line
		}
	}
	return out
}

func pickMarkets(files map[string]*heatFile) ([]infoMarket, int) {
	out := make([]infoMarket, len(infoSymbols))
	ok := 0
	for i, s := range infoSymbols {
		out[i] = infoMarket{Sym: s.Sym}
		f := files[s.File]
		if f == nil {
			continue
		}
		if s.Rate != "" {
			if m, good := pickYield(f, s.Sym, s.Rate); good {
				out[i] = m
				ok++
			}
			continue
		}
		for _, m := range f.Markets {
			if strings.EqualFold(m.Symbol, s.Sym) && m.Price != nil && m.Chg != nil {
				out[i] = infoMarket{Sym: s.Sym, Price: formatPrice(*m.Price), Chg: *m.Chg, OK: true}
				ok++
				break
			}
		}
	}
	return out, ok
}

// pickYield reads one country's 10-year yield from rates.json. Its change is
// against the previous day in the history, which ends with today's figure.
func pickYield(f *heatFile, sym, id string) (infoMarket, bool) {
	for _, c := range f.Countries {
		if c.ID != id || c.Y10 == nil {
			continue
		}
		m := infoMarket{Sym: sym, Price: fmt.Sprintf("%.2f%%", *c.Y10), OK: true, Yield: true}
		if h := c.Series.Y10; len(h) >= 2 {
			m.Chg = h[len(h)-1] - h[len(h)-2]
			m.Spark = append([]float64(nil), h[max(0, len(h)-yieldDays):]...)
		}
		return m, true
	}
	return infoMarket{}, false
}

func formatPrice(p float64) string {
	if p < 0 { // oil went below zero in April 2020
		return "-" + formatPrice(-p)
	}
	switch {
	case p >= 10000:
		return commas(fmt.Sprintf("%.0f", p))
	case p >= 1:
		return commas(fmt.Sprintf("%.2f", p))
	default:
		return fmt.Sprintf("%.4g", p)
	}
}

var nyOnce struct {
	sync.Once
	loc *time.Location
}

// newYork is the NYSE's time zone, loaded once (it's parsed from tzdata each time).
func newYork() *time.Location {
	nyOnce.Do(func() { nyOnce.loc, _ = time.LoadLocation("America/New_York") })
	return nyOnce.loc
}

// commas puts thousands separators in a plain decimal number.
func commas(s string) string {
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if frac != "" {
		b.WriteString("." + frac)
	}
	return b.String()
}

// hasWeatherCity is false for zones like Etc/UTC that aren't a place.
func hasWeatherCity(tz string) bool {
	return tz != "" && !strings.HasPrefix(tz, "Etc/") && strings.Contains(tz, "/")
}

// localCity is the city part of the time zone, e.g. "Kuwait" or "New York".
func localCity() string {
	tz := localTZ()
	if tz == "" {
		return "Local time"
	}
	return strings.ReplaceAll(filepath.Base(tz), "_", " ")
}

func (b *infoBox) refreshWeather() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b.mu.Lock()
	located, lat, lon := b.located, b.lat, b.lon
	b.mu.Unlock()
	city := localCity()
	if !hasWeatherCity(localTZ()) {
		b.mu.Lock()
		b.data.Temp, b.data.Range, b.data.Icon = "", "", ""
		b.mu.Unlock()
		return true
	}
	if located != city {
		// A new place: don't show the old place's weather under its name meanwhile.
		b.mu.Lock()
		b.data.Temp, b.data.Range, b.data.Icon = "", "", ""
		b.mu.Unlock()
		var g struct {
			Results []struct {
				Latitude    float64 `json:"latitude"`
				Longitude   float64 `json:"longitude"`
				FeatureCode string  `json:"feature_code"`
			} `json:"results"`
		}
		if err := getJSON(ctx, "https://geocoding-api.open-meteo.com/v1/search?count=5&name="+url.QueryEscape(city), &g); err != nil || len(g.Results) == 0 {
			log.Printf("info box: finding %q for the weather: %v", city, err)
			return false
		}
		r := g.Results[0]
		for _, c := range g.Results { // prefer a city over a country's centre
			if strings.HasPrefix(c.FeatureCode, "PPL") {
				r = c
				break
			}
		}
		lat, lon = r.Latitude, r.Longitude
		b.mu.Lock()
		b.lat, b.lon, b.located = lat, lon, city
		b.mu.Unlock()
	}
	var w struct {
		Current struct {
			Temp       float64 `json:"temperature_2m"`
			Code       int     `json:"weather_code"`
			IsDay      int     `json:"is_day"`
			Visibility float64 `json:"visibility"`
		} `json:"current"`
		Daily struct {
			Max []float64 `json:"temperature_2m_max"`
			Min []float64 `json:"temperature_2m_min"`
		} `json:"daily"`
	}
	u := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.3f&longitude=%.3f"+
		"&current=temperature_2m,weather_code,is_day,visibility&daily=temperature_2m_max,temperature_2m_min"+
		"&timezone=auto&forecast_days=1", lat, lon)
	if err := getJSON(ctx, u, &w); err != nil {
		log.Print("info box weather: ", err)
		return false
	}
	text, icon := weatherText(w.Current.Code, w.Current.IsDay != 0, w.Current.Visibility)
	b.mu.Lock()
	defer b.mu.Unlock()
	// °F where the system uses US measurements (Windows region settings).
	unit, conv := "C", func(c float64) float64 { return c }
	if useFahrenheit() {
		unit, conv = "F", func(c float64) float64 { return c*9/5 + 32 }
	}
	b.data.Temp = fmt.Sprintf("%.0f°%s", deg(conv(w.Current.Temp)), unit)
	b.data.Range = text
	if len(w.Daily.Max) > 0 && len(w.Daily.Min) > 0 {
		b.data.Range = fmt.Sprintf("%.0f° / %.0f° · %s", deg(conv(w.Daily.Min[0])), deg(conv(w.Daily.Max[0])), text)
	}
	b.data.Icon = icon
	return true
}

// deg rounds a temperature, never giving "-0".
func deg(t float64) float64 {
	r := math.Round(t)
	if r == 0 {
		return 0
	}
	return r
}

// weatherText turns a WMO weather code into words and an SF Symbol.
// Clear or cloudy skies with under 5 km visibility are called hazy.
func weatherText(code int, day bool, visibility float64) (string, string) {
	pick := func(d, n string) string {
		if day {
			return d
		}
		return n
	}
	if code <= 3 && visibility > 0 && visibility < 5000 {
		return "Hazy", pick("sun.haze", "moon.haze")
	}
	switch {
	case code == 0:
		return "Clear", pick("sun.max", "moon.stars")
	case code == 1:
		return "Mostly clear", pick("sun.max", "moon")
	case code == 2:
		return "Partly cloudy", pick("cloud.sun", "cloud.moon")
	case code == 3:
		return "Cloudy", "cloud"
	case code == 45 || code == 48:
		return "Fog", "cloud.fog"
	case code >= 51 && code <= 57:
		return "Drizzle", "cloud.drizzle"
	case code == 65 || code == 67:
		return "Heavy rain", "cloud.heavyrain"
	case code >= 61 && code <= 67:
		return "Rain", "cloud.rain"
	case code >= 71 && code <= 77, code == 85, code == 86:
		return "Snow", "cloud.snow"
	case code >= 80 && code <= 82:
		return "Showers", pick("cloud.sun.rain", "cloud.moon.rain")
	case code >= 95:
		return "Thunderstorms", "cloud.bolt.rain"
	}
	return "", pick("sun.max", "moon")
}

// NYSE holidays and 1 pm early closes.
var (
	nyseHolidays = map[string]bool{
		"2026-01-01": true, "2026-01-19": true, "2026-02-16": true, "2026-04-03": true, "2026-05-25": true,
		"2026-06-19": true, "2026-07-03": true, "2026-09-07": true, "2026-11-26": true, "2026-12-25": true,
		"2027-01-01": true, "2027-01-18": true, "2027-02-15": true, "2027-03-26": true, "2027-05-31": true,
		"2027-06-18": true, "2027-07-05": true, "2027-09-06": true, "2027-11-25": true, "2027-12-24": true,
	}
	nyseEarlyClose = map[string]bool{"2026-11-27": true, "2026-12-24": true, "2027-11-26": true}
)

func usMarketStatus(now time.Time) string {
	ny := newYork()
	if ny == nil {
		return ""
	}
	t := now.In(ny)
	day := t.Format("2006-01-02")
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday || nyseHolidays[day] {
		return "US market closed"
	}
	mins := t.Hour()*60 + t.Minute()
	closeAt := 16 * 60
	if nyseEarlyClose[day] {
		closeAt = 13 * 60
	}
	switch {
	case mins < 9*60+30:
		return fmt.Sprintf("US market opens in %s", untilText(9*60+30-mins))
	case mins < closeAt:
		return fmt.Sprintf("US market open · closes in %s", untilText(closeAt-mins))
	}
	return "US market closed"
}

func untilText(m int) string {
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}
