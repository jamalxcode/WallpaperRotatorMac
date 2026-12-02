package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Keeping the app present on Windows: restart after a crash or hang, a Start
// menu shortcut (so it can be pinned to Start), and the tray icon shown in the
// taskbar corner rather than hidden under "^".

var pRegisterApplicationRestart = kernel32.NewProc("RegisterApplicationRestart")

// registerRestart asks Windows to start the app again if it crashes or stops
// responding (after it has run for a minute). Not after updates or reboots:
// sign-in start covers those.
func registerRestart() {
	const restartNoPatch, restartNoReboot = 4, 8
	cmd := u16("--login") // come back quietly, like at sign-in
	if hr, _, _ := pRegisterApplicationRestart.Call(uintptr(unsafe.Pointer(cmd)), restartNoPatch|restartNoReboot); int32(hr) < 0 {
		log.Printf("restart after a crash: not available (0x%08X)", uint32(hr))
	}
}

// runningFromTemp reports whether this copy runs from a temporary folder (opened
// straight from a zip), where shortcuts and sign-in entries shouldn't point.
func runningFromTemp() bool {
	exe := strings.ToLower(exePath())
	tmp := strings.ToLower(os.TempDir())
	return exe == "" || strings.HasPrefix(exe, tmp)
}

var (
	clsidShellLink  = mustGUID("{00021401-0000-0000-C000-000000000046}")
	iidShellLinkW   = mustGUID("{000214F9-0000-0000-C000-000000000046}")
	iidPersistFile  = mustGUID("{0000010b-0000-0000-C000-000000000046}")
	startMenuFolder = func() string {
		if d, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0); err == nil {
			return d
		}
		return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs")
	}
)

// ensureStartMenuShortcut makes (or repoints) "Wallpaper Rotator" in the Start
// menu's program list, so it shows up in Start search and can be pinned.
func ensureStartMenuShortcut() {
	exe := exePath()
	if runningFromTemp() {
		return
	}
	lnk := filepath.Join(startMenuFolder(), appName+".lnk")
	withCOM(COINIT_APARTMENTTHREADED, func() {
		link, err := coCreate(clsidShellLink, iidShellLinkW)
		if err != nil {
			log.Print("Start menu shortcut: ", err)
			return
		}
		defer link.Release()
		var pf uintptr
		iid := iidPersistFile
		if hr := link.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&pf))); int32(hr) < 0 {
			return
		}
		file := comObject(pf)
		defer file.Release()
		// Leave a shortcut that already points here alone.
		if _, err := os.Stat(lnk); err == nil {
			if hr := file.call(5, uintptr(unsafe.Pointer(u16(lnk))), 0); int32(hr) >= 0 { // Load
				buf := make([]uint16, windows.MAX_PATH)
				link.call(3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0) // GetPath
				if strings.EqualFold(windows.UTF16ToString(buf), exe) {
					return
				}
			}
		}
		link.call(20, uintptr(unsafe.Pointer(u16(exe))))                             // SetPath
		link.call(9, uintptr(unsafe.Pointer(u16(filepath.Dir(exe)))))                // SetWorkingDirectory
		link.call(7, uintptr(unsafe.Pointer(u16("Changes your desktop wallpaper")))) // SetDescription
		link.call(17, uintptr(unsafe.Pointer(u16(exe))), 0)                          // SetIconLocation
		if hr := file.call(6, uintptr(unsafe.Pointer(u16(lnk))), 1); int32(hr) < 0 { // Save
			log.Printf("Start menu shortcut: saving failed (0x%08X)", uint32(hr))
			return
		}
		log.Print("Start menu shortcut: ", lnk)
	})
}

// showTrayIconOnce moves the tray icon out of the "^" overflow into the taskbar
// corner, once (Windows 11 keeps this per app in NotifyIconSettings). If the user
// hides it again later, that choice stays. Windows only creates the entry after
// the icon has been shown, so this checks for a while after start.
func showTrayIconOnce(done func()) {
	exe := exePath()
	if exe == "" || runningFromTemp() {
		return
	}
	go func() {
		for i := 0; i < 12; i++ {
			time.Sleep(5 * time.Second)
			if promoteTrayIcon(exe) {
				done()
				return
			}
		}
	}()
}

func promoteTrayIcon(exe string) bool {
	const base = `Control Panel\NotifyIconSettings`
	k, err := registry.OpenKey(registry.CURRENT_USER, base, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, n := range names {
		sk, err := registry.OpenKey(registry.CURRENT_USER, base+`\`+n, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			continue
		}
		path, _, _ := sk.GetStringValue("ExecutablePath")
		if strings.EqualFold(path, exe) {
			err := sk.SetDWordValue("IsPromoted", 1)
			sk.Close()
			if err == nil {
				log.Print("tray icon: shown in the taskbar corner")
			}
			return err == nil
		}
		sk.Close()
	}
	return false
}

// ---- Settings → Apps entry and uninstall

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\WallpaperRotator`

// registerUninstallEntry lists the app in Settings → Apps → Installed apps (and
// Control Panel's Programs), with an Uninstall that runs this program.
func registerUninstallEntry() {
	exe := exePath()
	if runningFromTemp() {
		return
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("DisplayName", appName)
	_ = k.SetStringValue("DisplayIcon", exe+",0")
	_ = k.SetStringValue("DisplayVersion", appVersion())
	_ = k.SetStringValue("Publisher", "jamalxcode")
	_ = k.SetStringValue("InstallLocation", filepath.Dir(exe))
	_ = k.SetStringValue("UninstallString", `"`+exe+`" --uninstall`)
	_ = k.SetStringValue("URLInfoAbout", "https://github.com/jamalxcode/WallpaperRotatorMac")
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	if fi, err := os.Stat(exe); err == nil {
		_ = k.SetDWordValue("EstimatedSize", uint32(fi.Size()/1024))
	}
}

var uninstall bool

// runUninstall removes the app after asking: quits a running copy, removes the
// sign-in start, Start menu shortcut and Apps entry, optionally the settings and
// downloaded pictures (saved favourites are always kept), then the program.
func runUninstall() {
	choice := alert("Uninstall Wallpaper Rotator?",
		"This removes the program, its Start menu shortcut and starting at sign-in.\n\n"+
			"Pictures you saved with Save to Pictures are kept either way.",
		"Uninstall", "Uninstall and Delete Settings and Downloads", "Cancel")
	if choice != 1 && choice != 2 {
		return
	}
	// ask a running copy to quit, and wait (up to 10 s) for it to go
	if h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16(controlClass))), 0); h != 0 {
		postMessage(windows.HWND(h), registerMessage("WallpaperRotator.Quit"), 0, 0)
		for i := 0; i < 50; i++ {
			if h2, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16(controlClass))), 0); h2 == 0 {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	_ = setLoginItem(false)
	_ = os.Remove(filepath.Join(startMenuFolder(), appName+".lnk"))
	_ = registry.DeleteKey(registry.CURRENT_USER, uninstallKey)
	if choice == 2 {
		if folder := loadConfig().ImageFolder; folder != "" {
			_ = os.RemoveAll(filepath.Join(folder, "images")) // downloads only; Saved stays
		}
		_ = os.RemoveAll(supportDir)
	}
	// The program can't delete itself while running: a hidden command does it a
	// moment after this exits (and removes its folder if that's then empty).
	exe := exePath()
	cmd := `ping 127.0.0.1 -n 3 > nul & del /f /q "` + exe + `" & rmdir "` + filepath.Dir(exe) + `"`
	if err := startHidden("cmd.exe", "/c "+cmd); err != nil {
		log.Print("uninstall: ", err)
	}
	alert("Wallpaper Rotator was removed", "Thanks for using it.", "OK")
}

// startHidden starts a program with no window and doesn't wait for it.
func startHidden(program, args string) error {
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	cmdline, _ := windows.UTF16PtrFromString(`"` + program + `" ` + args)
	const createNoWindow, detached = 0x08000000, 0x00000008
	err := windows.CreateProcess(nil, cmdline, nil, nil, false, createNoWindow|detached, nil, nil, &si, &pi)
	if err == nil {
		windows.CloseHandle(pi.Process)
		windows.CloseHandle(pi.Thread)
	}
	return err
}
