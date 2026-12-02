// Wallpaper Rotator: a menu-bar app (macOS) and system-tray app (Windows) that
// changes the desktop wallpaper every few minutes with public-domain pictures
// (and optionally DeviantArt).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"fyne.io/systray"
)

func main() {
	once := flag.Bool("once", false, "change the wallpaper once and exit (no menu bar icon)")
	dry := flag.Bool("dry", false, "with --once: download only, don't set the wallpaper")
	only := flag.String("source", "", "with --once: use only this source (NASA, Wildlife, Wikimedia, Cleveland, Smithsonian, DeviantArt)")
	checkFile := flag.String("check", "", "run the on-device image check on a file and print the result")
	imageFolder := flag.String("image-folder", "", `keep pictures in this folder from now on ("default" for the app's own)`)
	platformFlags()
	flag.Parse()

	migrateLegacy()
	if *imageFolder != "" {
		c := loadConfig()
		c.ImageFolder = *imageFolder
		if *imageFolder == "default" {
			c.ImageFolder = ""
		}
		c.save()
	}
	folderErr := useImageFolder(loadConfig().ImageFolder)
	_ = os.MkdirAll(cacheDir, 0o755)
	rotateLog(logPath, 2<<20)
	if lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		// The file first: a GUI build on Windows has no stderr, and MultiWriter
		// stops at the first writer that fails.
		log.SetOutput(io.MultiWriter(lf, quietWriter{os.Stderr}))
	}
	if folderErr != nil {
		log.Print("picture folder unavailable, using the default: ", folderErr)
	}

	if *checkFile != "" {
		r, ok := visionCheck(*checkFile)
		fmt.Printf("ran=%v people=%.0f%% swimsuit=%.2f skull=%.2f\n", ok, r.HumanArea*100, r.Swimsuit, r.Skull)
		for _, kind := range []string{KindSpace, KindNature, KindArt} {
			fmt.Printf("  as %-6s → %v\n", kind, orOK(visionVerdict(kind, r)))
		}
		return
	}

	a := NewApp()
	if *once {
		runOnce(a, *only, *dry)
		return
	}

	// single instance: if already running, ask that copy to show its Settings window
	if !acquireSingleInstance() {
		log.Print("already running; asking it to show its window")
		askRunningInstanceToShowSettings()
		return
	}

	theApp = a
	markRunning()
	watchSignals()
	a.logDeviantKeys()
	watchLaunch()
	systray.Run(a.onReady, func() {})
	logQuit("") // quits from the app's own menus, ⌘Q, signals and updates end the loop here
}

func (a *App) onReady() {
	a.menu = buildMenu(a)
	a.mu.Lock()
	keepAwake := a.cfg.KeepAwake
	a.mu.Unlock()
	setKeepAwake(keepAwake)
	var srcLabels, ivLabels []string
	for _, s := range a.sources {
		srcLabels = append(srcLabels, sourceLabels[s.Name()])
	}
	for _, m := range intervals {
		ivLabels = append(ivLabels, intervalLabel(m))
	}
	settingsInit(srcLabels, ivLabels)
	a.mu.Lock()
	menuBar, dock := !a.cfg.HideMenuBarIcon, !a.cfg.HideDockIcon
	a.mu.Unlock()
	settingsSetPresence(menuBar, dock)
	a.mu.Lock()
	infoOn := a.cfg.InfoBox
	a.mu.Unlock()
	theInfoBox.set(infoOn)
	a.syncUI()
	a.refreshStatus(false)
	a.mu.Lock()
	hasKeys := a.cfg.DeviantArtClientID != ""
	a.cfg.WelcomeShown = true
	a.cfg.save()
	a.mu.Unlock()
	if hasKeys {
		a.refreshDeviant("Keys saved on this " + thisDevice + ".")
	} else {
		a.refreshDeviant("Not connected.")
	}

	watchSpaces()
	go a.Run()
}

func runOnce(a *App, only string, dry bool) {
	weights := a.weights()
	if only != "" {
		weights = map[string]int{}
		for _, s := range a.sources {
			if strings.EqualFold(s.Name(), only) {
				weights[s.Name()] = 1
			}
		}
	}
	img, path, err := a.fetcher.Fetch(context.Background(), a.sources, weights)
	if err == nil && !dry {
		err = setWallpaper(path)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("%s\n  %s · %s [%s]\n  %s\n  %s\n", img.Title, img.Credit, img.Source, img.Kind, img.PageURL, path)
}

// quietWriter ignores write errors (stderr may not exist).
type quietWriter struct{ w io.Writer }

func (q quietWriter) Write(p []byte) (int, error) {
	_, _ = q.w.Write(p)
	return len(p), nil
}

func orOK(err error) string {
	if err == nil {
		return "OK"
	}
	return err.Error()
}
