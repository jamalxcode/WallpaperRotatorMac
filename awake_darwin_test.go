package main

import (
	"path/filepath"
	"testing"
)

// TestCoffeeCupTogglesKeepAwake: a click on the cup starts caffeinate, saves the
// choice and fills the cup; the next one undoes it.
func TestCoffeeCupTogglesKeepAwake(t *testing.T) {
	old := configPath
	configPath = filepath.Join(t.TempDir(), "config.json")
	defer func() { configPath = old }()
	defer setKeepAwake(false)

	a := &App{cfg: Config{Weights: map[string]int{}}}
	for i, want := range []bool{true, false, true} {
		a.ToggleKeepAwake()
		awake.mu.Lock()
		running := awake.cmd != nil
		awake.mu.Unlock()
		theInfoBox.mu.Lock()
		cup := theInfoBox.data.Awake
		theInfoBox.mu.Unlock()
		if saved := loadConfig().KeepAwake; running != want || cup != want || saved != want {
			t.Fatalf("click %d: caffeinate %v, cup %v, saved %v; want %v", i+1, running, cup, saved, want)
		}
	}
}
