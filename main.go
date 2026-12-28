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
	"path/filepath"
	"runtime/debug"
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
	if runPlatformTool() { // tools and commands (Windows: --snapshot, --next, --uninstall…)
		return
	}
	// A soft cap: the garbage collector works harder as the app nears it, so a
	// burst of picture work doesn't leave the process holding memory it no longer uses.
	debug.SetMemoryLimit(160 << 20)
	// Collect garbage at half the usual growth: the app is idle almost all the
	// time, so the extra collections cost little and the heap stays smaller.
	debug.SetGCPercent(50)

	migrateLegacy()
	// --image-folder: an absolute path (the app may later start in another folder),
	// saved once this copy knows it's the only one running (below).
	newFolder := ""
	if *imageFolder != "" && *imageFolder != "default" {
		if abs, err := filepath.Abs(*imageFolder); err == nil {
			newFolder = abs
		}
	}
	folder := loadConfig().ImageFolder
	if *imageFolder != "" {
		folder = newFolder
	}
	folderErr := useImageFolder(folder)
	_ = os.MkdirAll(imagesDir(), 0o755)
	rotateLog(logPath, 2<<20)
	openLog()
	// The file first: a GUI build on Windows has no stderr, and MultiWriter
	// stops at the first writer that fails.
	log.SetOutput(io.MultiWriter(logWriter{}, quietWriter{os.Stderr}))
	// A crash's error and stack go to crash.log (a GUI program has no console to show them).
	if cf, err := os.OpenFile(filepath.Join(supportDir, "crash.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_ = debug.SetCrashOutput(cf, debug.CrashOptions{})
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

	if *once {
		a := NewApp()
		runOnce(a, *only, *dry)
		flushSaves()
		return
	}

	// Single instance, checked before any state file is read: after an update the
	// new copy waits here until the old one has finished saving and quit. If
	// already running, ask that copy to show its window.
	if !acquireSingleInstance() {
		if *imageFolder != "" {
			// The running copy would overwrite config.json with its own setting.
			log.Print("already running; quit it first to change the picture folder with --image-folder")
		} else {
			log.Print("already running; asking it to show its window")
		}
		askRunningInstanceToShowSettings()
		return
	}
	a := NewApp()
	if *imageFolder != "" {
		a.mu.Lock()
		a.cfg.ImageFolder = newFolder
		a.cfg.save()
		a.mu.Unlock()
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
	theInfoBox.setAwake(keepAwake)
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
	infoOn, prayers := a.cfg.InfoBox, !a.cfg.HidePrayers
	a.mu.Unlock()
	theInfoBox.setPrayers(prayers)
	settingsSetPrayers(prayers)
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
		flushSaves()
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
