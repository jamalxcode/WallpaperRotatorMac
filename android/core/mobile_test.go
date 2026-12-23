package core

import (
	"testing"
	"time"
)

func TestPricesTime(t *testing.T) {
	now := time.Date(2026, 12, 23, 9, 40, 0, 0, time.UTC)
	clock24.Store(true)
	if got := pricesTime(now.Add(-time.Hour).UnixMilli(), now); got != "08:40" {
		t.Error("today:", got)
	}
	if got := pricesTime(now.AddDate(0, 0, -4).UnixMilli(), now); got != "19 Dec" {
		t.Error("four days old:", got)
	}
}

func TestPictureFrames(t *testing.T) {
	for id, want := range map[string]string{
		"goes19:x": "whole", "epic:x": "whole", "met:1": "matte", "cma:1": "matte", "si:u": "matte", "nasa:1": "fill", "commons:File:A": "fill",
	} {
		if got := frameFor(id); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	if pictureJSON(Shown{}) != "" {
		t.Error("no picture should be empty")
	}
}
