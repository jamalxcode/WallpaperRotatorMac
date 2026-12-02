package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// The Windows release: WallpaperRotator.exe in a zip.
const updateAsset = "WallpaperRotator-Windows.zip"

// isVersionedZip matches WallpaperRotator-Windows-1.2.3.zip.
func isVersionedZip(name string) bool {
	return strings.HasPrefix(name, "WallpaperRotator-Windows-") && strings.HasSuffix(name, ".zip")
}

func versionedZipName(v string) string { return "WallpaperRotator-Windows-" + v + ".zip" }

// installUpdate downloads the release zip, checks the program inside, swaps it
// in for the running one and restarts. Windows lets a running .exe be renamed
// (not deleted), so the old copy is moved aside and removed at the next start.
func installUpdate(zipURL, checksum string) error {
	exe := exePath()
	if exe == "" || !strings.EqualFold(filepath.Ext(exe), ".exe") {
		return errors.New("can't find this program's file")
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
	newExe, err := extractExe(zipPath, dir)
	if err != nil {
		return err
	}

	staged := exe + ".update"
	old := exe + ".old"
	_ = os.Remove(staged)
	_ = os.Remove(old)
	if err := copyFile(newExe, staged); err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("couldn't copy into %s: %w", filepath.Dir(exe), err)
	}
	if err := renameRetrying(exe, old); err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("couldn't replace the program: %w", err)
	}
	if err := renameRetrying(staged, exe); err != nil {
		_ = os.Rename(old, exe)
		_ = os.Remove(staged)
		return fmt.Errorf("couldn't replace the program: %w", err)
	}
	log.Printf("updated %s; restarting", exe)

	// The new copy waits for this one to let go of the single-instance lock.
	cmd := exec.Command(exe, "--updated")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	if err := cmd.Start(); err != nil {
		alert("Update installed", "Open Wallpaper Rotator again to use the new version.", "OK")
	}
	setQuitReason("restarting to finish an update")
	quitApp()
	return nil
}

// extractExe takes WallpaperRotator.exe out of the zip and checks that it is a
// Windows program that calls itself Wallpaper Rotator.
func extractExe(zipPath, dir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("couldn't open the update: %w", err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.EqualFold(filepath.Base(f.Name), "WallpaperRotator.exe") {
			continue
		}
		if f.UncompressedSize64 > maxUpdate {
			return "", errors.New("the update is too large")
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		b, err := io.ReadAll(io.LimitReader(rc, maxUpdate+1)) // reading to the end also checks the zip's CRC
		rc.Close()
		if err != nil {
			return "", err
		}
		if len(b) > maxUpdate || uint64(len(b)) != f.UncompressedSize64 {
			return "", errors.New("the update is damaged or too large")
		}
		if len(b) < 2 || b[0] != 'M' || b[1] != 'Z' || !bytes.Contains(b, []byte(bundleID)) {
			return "", errors.New("the download isn't a Wallpaper Rotator program")
		}
		out := filepath.Join(dir, "WallpaperRotator.exe")
		if err := os.WriteFile(out, b, 0o755); err != nil {
			return "", err
		}
		return out, nil
	}
	return "", errors.New("the update has no WallpaperRotator.exe")
}

// renameRetrying renames, trying again for a couple of seconds: antivirus often
// holds a freshly written program file for a moment.
func renameRetrying(from, to string) error {
	var err error
	for i := 0; i < 10; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// cleanUpdateLeftovers removes what an update leaves behind: the old program and
// temporary download folders (the app quits before it can delete them).
func cleanUpdateLeftovers() {
	_ = os.Remove(exePath() + ".old")
	if dirs, err := filepath.Glob(filepath.Join(os.TempDir(), "wallpaper-rotator-update-*")); err == nil {
		for _, d := range dirs {
			_ = os.RemoveAll(d)
		}
	}
}
