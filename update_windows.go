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
func installUpdate(zipURL string) error {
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
	if err := os.Rename(exe, old); err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("couldn't replace the program: %w", err)
	}
	if err := os.Rename(staged, exe); err != nil {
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
		b, err := io.ReadAll(io.LimitReader(rc, maxUpdate+1))
		rc.Close()
		if err != nil {
			return "", err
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
