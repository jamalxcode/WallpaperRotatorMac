package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func TestChartURL(t *testing.T) {
	for _, s := range infoSymbols {
		if !strings.HasPrefix(chartURL(s.Sym), "https://www.tradingview.com/chart/?symbol=") {
			t.Errorf("%s has no TradingView chart", s.Sym)
		}
	}
	if got := chartURL("BTC"); got != "https://www.tradingview.com/chart/?symbol=BITSTAMP%3ABTCUSD" {
		t.Errorf("BTC chart = %s", got)
	}
	if chartURL("NOPE") != "" {
		t.Error("unknown symbol should have no chart")
	}
}

func TestFormatPrice(t *testing.T) {
	for in, want := range map[float64]string{59391: "59,391", 3654.49: "3,654.49", 728.22: "728.22", 1234567.4: "1,234,567", 0.01234: "0.01234"} {
		if got := formatPrice(in); got != want {
			t.Errorf("formatPrice(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestUSMarketStatus(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	cases := map[string]string{
		"2026-11-28 10:00": "US market closed",               // Saturday
		"2026-11-26 10:00": "US market closed",               // Thanksgiving
		"2026-11-27 12:00": "US market open · closes in 1 h", // early close
		"2026-11-27 13:30": "US market closed",
		"2026-11-30 09:00": "US market opens in 30 min",
		"2026-11-30 14:15": "US market open · closes in 1 h 45 min",
		"2026-11-30 16:00": "US market closed",
	}
	for at, want := range cases {
		tm, _ := time.ParseInLocation("2006-01-02 15:04", at, ny)
		if got := usMarketStatus(tm); got != want {
			t.Errorf("%s: got %q, want %q", at, got, want)
		}
	}
}

func TestPickMarkets(t *testing.T) {
	p, c := 59391.0, -3.6
	f := &heatFile{}
	f.Markets = append(f.Markets, struct {
		Symbol string   `json:"symbol"`
		Price  *float64 `json:"current_price"`
		Chg    *float64 `json:"price_change_percentage_24h_in_currency"`
	}{"btc", &p, &c})
	got, ok := pickMarkets(map[string]*heatFile{"data.json": f})
	if ok != 1 || !got[0].OK || got[0].Price != "59,391" || got[1].OK || got[1].Sym != "ZEC" || got[3].Sym != "SPY" {
		t.Fatalf("got %+v (%d ok)", got, ok)
	}
}

func TestWeatherText(t *testing.T) {
	if s, i := weatherText(0, true, 3000); s != "Hazy" || i != "sun.haze" {
		t.Errorf("hazy: %s %s", s, i)
	}
	if s, i := weatherText(2, false, 20000); s != "Partly cloudy" || i != "cloud.moon" {
		t.Errorf("night: %s %s", s, i)
	}
}

func TestDegAndWeatherCity(t *testing.T) {
	if got := fmt.Sprintf("%.0f", deg(-0.3)); got != "0" {
		t.Errorf("deg(-0.3) printed %q", got)
	}
	for tz, want := range map[string]bool{"Asia/Kuwait": true, "Etc/UTC": false, "UTC": false, "": false} {
		if hasWeatherCity(tz) != want {
			t.Errorf("hasWeatherCity(%q) != %v", tz, want)
		}
	}
}

func TestSetPicture(t *testing.T) {
	b := newInfoBox() // off, so nothing is sent to the window
	b.setPicture("Hubble Spins\n  a Web", "NASA", "")
	if b.data.Picture != "Hubble Spins a Web" || b.data.Credit != "NASA" {
		t.Fatalf("got %q / %q", b.data.Picture, b.data.Credit)
	}
}

func TestOneLineDecodes(t *testing.T) {
	if got := oneLine("Romanet &amp; Cie,\n imp."); got != "Romanet & Cie, imp." {
		t.Errorf("got %q", got)
	}
	if got := stripHTML("<a href=x>A &amp; B</a>"); got != "A & B" {
		t.Errorf("stripHTML got %q", got)
	}
}

func TestPickYieldsAndOil(t *testing.T) {
	var rates, energy heatFile
	if err := json.Unmarshal([]byte(`{"countries":[
		{"id":"us","y10":4.94,"series":{"y10":[4.92,4.85,4.94]}},
		{"id":"ea","y10":3.3051,"series":{"y10":[3.3209,3.3053,3.3051]}}]}`), &rates); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"markets":[{"symbol":"WTI","current_price":83.66,"price_change_percentage_24h_in_currency":0.698}]}`), &energy); err != nil {
		t.Fatal(err)
	}
	got, _ := pickMarkets(map[string]*heatFile{ratesFile: &rates, "energy.json": &energy})
	by := map[string]infoMarket{}
	for _, m := range got {
		by[m.Sym] = m
	}
	us, eu, wti := by["US10Y"], by["EU10Y"], by["WTI"]
	if !us.OK || !us.Yield || us.Price != "4.94%" || math.Abs(us.Chg-0.09) > 1e-9 || len(us.Spark) != 3 {
		t.Errorf("US10Y = %+v", us)
	}
	if !eu.OK || eu.Price != "3.31%" || math.Abs(eu.Chg+0.0002) > 1e-9 {
		t.Errorf("EU10Y = %+v", eu)
	}
	if !wti.OK || wti.Yield || wti.Price != "83.66" {
		t.Errorf("WTI = %+v", wti)
	}
}

func TestSparkLines(t *testing.T) {
	var r yahooSparkReply
	err := json.Unmarshal([]byte(`{"spark":{"result":[
		{"symbol":"SPY","response":[{"indicators":{"quote":[{"close":[1,null,2,3]}]}}]},
		{"symbol":"BTC-USD","response":[{"indicators":{"quote":[{"close":[5,6,7,8]}]}}]},
		{"symbol":"DIA","response":[{"indicators":{"quote":[{"close":[null,4]}]}}]}]}}`), &r)
	if err != nil {
		t.Fatal(err)
	}
	got := r.lines(3)
	if fmt.Sprint(got["SPY"]) != "[1 2 3]" || fmt.Sprint(got["BTC-USD"]) != "[6 7 8]" {
		t.Errorf("got %v", got)
	}
	if _, ok := got["DIA"]; ok {
		t.Error("a single point is no line")
	}
}
