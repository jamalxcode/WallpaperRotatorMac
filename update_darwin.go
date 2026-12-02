package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// The macOS release: a zipped, signed WallpaperRotator.app.
const updateAsset = "WallpaperRotator.zip"

// isVersionedZip matches WallpaperRotator-1.2.3.zip (but not the Windows zips).
func isVersionedZip(name string) bool {
	return strings.HasPrefix(name, "WallpaperRotator-") && strings.HasSuffix(name, ".zip") &&
		!strings.Contains(name, "Windows")
}

func versionedZipName(v string) string { return "WallpaperRotator-" + v + ".zip" }

// installUpdate downloads the release zip, checks it, swaps it in for the
// running app and restarts.
func installUpdate(zipURL, checksum string) error {
	appPath := bundlePath()
	if !strings.HasSuffix(appPath, ".app") {
		return errors.New("this copy isn't running from an app bundle")
	}
	dir, err := os.MkdirTemp("", "wallpaper-rotator-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	zipPath := filepath.Join(dir, updateAsset)
	if err := downloadTo(zipURL, zipPath); err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	if err := verifyChecksum(zipPath, checksum); err != nil {
		return err
	}
	unpacked := filepath.Join(dir, "unpacked")
	if out, err := exec.Command("/usr/bin/ditto", "-x", "-k", zipPath, unpacked).CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't unzip the update: %v %s", err, out)
	}
	newApp := filepath.Join(unpacked, "WallpaperRotator.app")
	id, err := exec.Command("/usr/libexec/PlistBuddy", "-c", "Print :CFBundleIdentifier",
		filepath.Join(newApp, "Contents", "Info.plist")).Output()
	if err != nil || strings.TrimSpace(string(id)) != bundleID {
		return errors.New("the download isn't a Wallpaper Rotator app")
	}
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", newApp).CombinedOutput(); err != nil {
		return fmt.Errorf("the download's signature is broken: %s", strings.TrimSpace(string(out)))
	}

	// Copy next to the current app first (same disk), then swap with renames.
	staged := appPath + ".update"
	old := appPath + ".old"
	_ = os.RemoveAll(staged)
	_ = os.RemoveAll(old)
	if out, err := exec.Command("/usr/bin/ditto", newApp, staged).CombinedOutput(); err != nil {
		_ = os.RemoveAll(staged)
		return fmt.Errorf("couldn't copy into %s: %v %s", filepath.Dir(appPath), err, out)
	}
	if err := os.Rename(appPath, old); err != nil {
		_ = os.RemoveAll(staged)
		return fmt.Errorf("couldn't replace the app: %w", err)
	}
	if err := os.Rename(staged, appPath); err != nil {
		_ = os.Rename(old, appPath)
		_ = os.RemoveAll(staged)
		return fmt.Errorf("couldn't replace the app: %w", err)
	}
	_ = os.RemoveAll(old)
	log.Printf("updated %s; restarting", appPath)

	// Start the new copy once this one has exited (it holds the single-instance lock).
	script := `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; /usr/bin/open "$2"`
	cmd := exec.Command("/bin/sh", "-c", script, "sh", strconv.Itoa(os.Getpid()), appPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		alert("Update installed", "Open Wallpaper Rotator again to use the new version.", "OK")
	}
	setQuitReason("restarting to finish an update")
	quitApp()
	return nil
}
