package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var fileTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestConfigMigratesSourcesToWeights(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := `{"interval_minutes": 10, "sources": {"NASA": false, "Wildlife": true, "DeviantArt": true},
	         "deviantart_client_secret": "s3cret"}`
	os.WriteFile(path, []byte(old), 0o644)

	c := loadConfigFrom(path)
	if c.IntervalMin != 10 {
		t.Errorf("interval = %d, want 10", c.IntervalMin)
	}
	want := map[string]int{"NASA": 0, "Wildlife": 3, "DeviantArt": 3, "Cleveland": 2}
	for k, w := range want {
		if c.Weights[k] != w {
			t.Errorf("weight[%s] = %d, want %d", k, c.Weights[k], w)
		}
	}
	if c.LegacySources != nil {
		t.Error("legacy sources map should be dropped after migration")
	}
	if c.LegacySecret != "s3cret" {
		t.Error("legacy secret should be readable so the app can move it to its own file")
	}

	c.LegacySecret = ""
	c.saveTo(path)
	// Windows has no Unix modes; the folder is per-user there.
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("config permissions = %v, want 0600", fi.Mode().Perm())
	}
	b, _ := os.ReadFile(path)
	if saved := string(b); strings.Contains(saved, "s3cret") || strings.Contains(saved, `"sources"`) {
		t.Errorf("saved config still has legacy fields: %s", saved)
	}
}

func TestConfigDefaultsAndClamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte(`{"interval_minutes": 0, "weights": {"NASA": 9, "Wikimedia": -2}}`), 0o644)
	c := loadConfigFrom(path)
	if c.IntervalMin != 4 {
		t.Errorf("interval default = %d, want 4", c.IntervalMin)
	}
	if c.Weights["NASA"] != maxWeight || c.Weights["Wikimedia"] != 0 {
		t.Errorf("weights not clamped: %v", c.Weights)
	}
	if c.Weights["DeviantArt"] != 0 {
		t.Error("DeviantArt should default to off")
	}
}

func TestIDSetLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seen.json")
	s := loadIDSet(path, 3)
	for _, id := range []string{"a", "b", "c", "d", "d"} {
		s.Add(id)
	}
	if s.Has("a") || !s.Has("b") || !s.Has("d") {
		t.Errorf("limit not applied: %v", s.ids)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("saves should wait a moment, so several changes become one write")
	}
	flushSaves()
	if reloaded := loadIDSet(path, 3); !reloaded.Has("c") || reloaded.Has("a") {
		t.Error("IDSet not persisted correctly")
	}
}

func TestHistory(t *testing.T) {
	dir := t.TempDir()
	mk := func(n string) Shown {
		p := filepath.Join(dir, n+".jpg")
		os.WriteFile(p, []byte("x"), 0o644)
		return Shown{ID: n, Path: p}
	}
	h := loadHistory(filepath.Join(dir, "history.json"))
	if _, ok := h.Back(); ok {
		t.Error("Back on empty history should fail")
	}
	h.Push(mk("1"))
	h.Push(mk("2"))
	h.Push(mk("3"))
	if prev, ok := h.Back(); !ok || prev.ID != "2" {
		t.Errorf("Back = %v %v, want 2", prev.ID, ok)
	}
	h.Remove("2")
	if h.Len() != 1 {
		t.Errorf("after Remove, Len = %d, want 1", h.Len())
	}
	os.Remove(filepath.Join(dir, "1.jpg"))
	if loadHistory(filepath.Join(dir, "history.json")).Len() != 0 {
		t.Error("entries whose file is gone should be dropped on load")
	}
	for i := 0; i < historyLen+5; i++ {
		h.Push(mk(string(rune('a' + i%26))))
	}
	if h.Len() != historyLen {
		t.Errorf("history not capped: %d", h.Len())
	}
}

func TestAutoPauseReason(t *testing.T) {
	cases := []struct {
		cfg  Config
		sys  SystemState
		want string
	}{
		{Config{}, SystemState{Online: true}, ""},
		{Config{Paused: true}, SystemState{}, "Paused"},
		{Config{}, SystemState{Locked: true}, "Paused while the screen is locked"},
		{Config{}, SystemState{ScreensAsleep: true}, "Paused while the display is asleep"},
		{Config{}, SystemState{LowPower: true}, lowPowerPauseText},
		{Config{KeepRunning: true}, SystemState{LowPower: true, Expensive: true}, ""},
		{Config{}, SystemState{Expensive: true}, expensivePauseText},
	}
	for _, c := range cases {
		a := &App{cfg: c.cfg, sys: c.sys}
		if got := a.autoPauseReason(); got != c.want {
			t.Errorf("autoPauseReason(%+v, %+v) = %q, want %q", c.cfg, c.sys, got, c.want)
		}
	}
}

func TestRotateLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.log")
	os.WriteFile(p, make([]byte, 100), 0o644)
	rotateLog(p, 50)
	if _, err := os.Stat(p + ".1"); err != nil {
		t.Error("big log should be rotated")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("rotated log should be moved away")
	}
}

func TestSaveTargetKeepsDifferentPictures(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(t.TempDir(), "a.jpg"), filepath.Join(t.TempDir(), "b.jpg")
	os.WriteFile(a, []byte("picture A"), 0o644)
	os.WriteFile(b, []byte("picture B"), 0o644)

	p, saved := saveTarget(dir, "Sunset", ".jpg", a)
	if saved || filepath.Base(p) != "Sunset.jpg" {
		t.Fatalf("first save = %s %v, want Sunset.jpg false", p, saved)
	}
	copyFile(a, p)
	if p, saved = saveTarget(dir, "Sunset", ".jpg", a); !saved || filepath.Base(p) != "Sunset.jpg" {
		t.Errorf("same picture again = %s %v, want Sunset.jpg true", p, saved)
	}
	p, saved = saveTarget(dir, "Sunset", ".jpg", b)
	if saved || filepath.Base(p) != "Sunset_2.jpg" {
		t.Fatalf("different picture, same title = %s %v, want Sunset_2.jpg false", p, saved)
	}
	copyFile(b, p)
	if got, _ := os.ReadFile(filepath.Join(dir, "Sunset.jpg")); string(got) != "picture A" {
		t.Error("first picture was overwritten")
	}
}

func TestConfigSurvivesBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	c := loadConfigFrom(path)
	c.IntervalMin, c.DeviantArtClientID = 30, "my-id"
	c.saveTo(path)
	c.IntervalMin = 10
	c.saveTo(path) // the 30-minute version becomes config.json.bak

	if got := loadConfigFrom(path); got.IntervalMin != 10 || got.DeviantArtClientID != "my-id" {
		t.Fatalf("loaded %d %q, want 10 my-id", got.IntervalMin, got.DeviantArtClientID)
	}
	os.WriteFile(path, []byte(`{"interval_minutes": 1`), 0o600) // half-written
	if got := loadConfigFrom(path); got.IntervalMin != 30 || got.DeviantArtClientID != "my-id" {
		t.Errorf("after a broken config.json got %d %q, want the backup (30 my-id)", got.IntervalMin, got.DeviantArtClientID)
	}
	os.Remove(path)
	if got := loadConfigFrom(path); got.DeviantArtClientID != "my-id" {
		t.Errorf("after a missing config.json got ID %q, want my-id from the backup", got.DeviantArtClientID)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("temporary file left behind")
	}
}

func TestForgetsAfterADay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seen.json")
	s := loadSeenSet(path, 100, forgetAfter)
	ago := func(d time.Duration) int64 { return time.Now().Add(-d).Unix() }
	s.add("old", seenNote{at: ago(25 * time.Hour)})
	s.add("bad", seenNote{at: ago(time.Hour), down: true})
	s.add("today", seenNote{at: ago(23 * time.Hour)})
	if s.Has("old") || !s.Has("today") || !s.Has("bad") || len(s.ids) != 2 {
		t.Errorf("remembers %v, want bad and today", s.ids)
	}
	flushSaves()
	r := loadSeenSet(path, 100, forgetAfter)
	if _, shown := r.ShownAt("today"); !shown || !r.Has("bad") {
		t.Errorf("reloaded %v", r.set)
	}
	if _, shown := r.ShownAt("bad"); shown {
		t.Error("the turned-down mark should be saved")
	}
	r.Add("today")
	if at, _ := r.ShownAt("today"); time.Since(at) > time.Minute || len(r.ids) != 2 {
		t.Errorf("shown again: %v, %v", at, r.ids)
	}

	l := loadHashSet("", 10, forgetAfter)
	l.addAt(0, time.Now().Add(-25*time.Hour))
	l.addAt(^uint64(0), time.Now().Add(-time.Hour))
	if l.Near(0) || !l.Near(^uint64(0)) {
		t.Error("fingerprints should last a day")
	}
}

func TestHistoryLastsADay(t *testing.T) {
	useTestFolders(t)
	dir := imagesDir()
	_ = os.MkdirAll(dir, 0o755)
	file := func(ago time.Duration) string {
		p := filepath.Join(dir, fmt.Sprintf("%d-x.jpg", time.Now().Add(-ago).UnixNano()))
		_ = os.WriteFile(p, []byte("x"), 0o644)
		return p
	}
	mine := filepath.Join(dir, "my own photo.jpg")
	_ = os.WriteFile(mine, []byte("x"), 0o644)
	h := loadHistory("")
	old, today := file(30*time.Hour), file(2*time.Hour)
	h.items = []Shown{{ID: "old", Path: old}, {ID: "today", Path: today}} // no dates: from before v1.24.0
	h.Push(Shown{ID: "new", Path: file(0)})
	if all := h.All(); len(all) != 2 || all[0].ID != "today" || all[1].At == 0 {
		t.Errorf("history %+v", all)
	}
	pruneCache(historyLen, h.All())
	if _, err := os.Stat(old); err == nil {
		t.Error("yesterday's picture is still on disk")
	}
	for _, p := range []string{today, mine} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
}

func TestForgetOldLists(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"seen.json", "seen.json.bak", "fingerprints-v2.json", "banned.json", "config.json"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("[]"), 0o644)
	}
	forgetOldLists(dir)
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 2 {
		t.Errorf("left %v, want the banned list and the settings", left)
	}
}
