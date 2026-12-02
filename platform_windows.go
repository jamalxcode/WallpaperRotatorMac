package main

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ---- Wallpaper (IDesktopWallpaper, Windows 8+)

var (
	clsidDesktopWallpaper = mustGUID("{C2CF3110-460E-4fc1-B9D0-8A1C0C9CC4BD}")
	iidDesktopWallpaper   = mustGUID("{B92B56A9-8B55-4E14-9A89-0199BBB6F93B}")
)

const dwposFill = 4

var mainDisplayOnly bool

func setMainDisplayOnly(on bool) { mainDisplayOnly = on }

// watchSpaces: Windows has no per-desktop wallpapers to keep in step.
func watchSpaces() {}

// setWallpaper shows path on every display (or only the main one), scaled to
// fill the screen and cropped, like macOS.
func setWallpaper(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	var werr error
	withCOM(COINIT_APARTMENTTHREADED, func() {
		dw, err := coCreate(clsidDesktopWallpaper, iidDesktopWallpaper)
		if err != nil {
			werr = err
			return
		}
		defer dw.Release()
		// Set it on each display by its ID (a nil "all displays" ID doesn't
		// stick on some PCs), then choose Fill.
		var ids []*uint16
		if mainDisplayOnly {
			if id := primaryMonitorID(dw); id != nil {
				ids = append(ids, id)
			}
		} else {
			var n uint32
			dw.call(6, uintptr(unsafe.Pointer(&n))) // GetMonitorDevicePathCount
			for i := uint32(0); i < n; i++ {
				var id *uint16
				if hr := dw.call(5, uintptr(i), uintptr(unsafe.Pointer(&id))); int32(hr) >= 0 && id != nil {
					ids = append(ids, id)
				}
			}
		}
		if len(ids) == 0 {
			ids = []*uint16{nil}
		}
		// A display that's listed but gone (a laptop just undocked) may fail; that's
		// fine as long as one display took it.
		ok := 0
		for _, id := range ids {
			if hr := dw.call(3, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(u16(abs)))); int32(hr) < 0 {
				werr = fmt.Errorf("setting the wallpaper failed (0x%08X)", uint32(hr))
			} else {
				ok++
			}
			if id != nil {
				pCoTaskMemFree.Call(uintptr(unsafe.Pointer(id)))
			}
		}
		if ok > 0 {
			werr = nil
		}
		dw.call(10, dwposFill) // SetPosition
	})
	if werr != nil {
		// Fallback: the classic call (all displays), with Fill set in the registry.
		if k, _, err := registry.CreateKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.SET_VALUE); err == nil {
			_ = k.SetStringValue("WallpaperStyle", "10")
			_ = k.SetStringValue("TileWallpaper", "0")
			k.Close()
		}
		const spiSetDeskWallpaper, spifUpdateIni, spifSendChange = 0x14, 1, 2
		if r, _, err := pSystemParametersInfoW.Call(spiSetDeskWallpaper, 0, uintptr(unsafe.Pointer(u16(abs))), spifUpdateIni|spifSendChange); r == 0 {
			return errors.Join(werr, err)
		}
	}
	return nil
}

// primaryMonitorID finds the device path of the display at (0, 0) — the main one.
func primaryMonitorID(dw comObject) *uint16 {
	var n uint32
	dw.call(6, uintptr(unsafe.Pointer(&n))) // GetMonitorDevicePathCount
	for i := uint32(0); i < n; i++ {
		var id *uint16
		if hr := dw.call(5, uintptr(i), uintptr(unsafe.Pointer(&id))); int32(hr) < 0 || id == nil {
			continue
		}
		var r RECT
		if hr := dw.call(7, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&r))); int32(hr) >= 0 &&
			r.Left <= 0 && r.Top <= 0 && r.Right > 0 && r.Bottom > 0 {
			return id
		}
		pCoTaskMemFree.Call(uintptr(unsafe.Pointer(id)))
	}
	return nil
}

// ---- System state

// SystemState is what Windows tells us about whether changing wallpapers makes sense.
type SystemState struct {
	Locked, ScreensAsleep, LowPower, Expensive, Online bool
}

var sysState = struct {
	sync.Mutex
	st      SystemState
	f       func(SystemState)
	started bool
}{st: SystemState{Online: true}}

// updateSystemState changes part of the state and reports it if it changed.
func updateSystemState(change func(*SystemState)) {
	sysState.Lock()
	old := sysState.st
	change(&sysState.st)
	st, f, started := sysState.st, sysState.f, sysState.started
	// Inside the lock, so the box hears about lock/unlock in the order they happened
	// (the network watcher updates the state from another goroutine).
	theInfoBoxWin.screenChanged(st.Locked || st.ScreensAsleep)
	sysState.Unlock()
	if started && f != nil && st != old {
		deliverSystemState(f, st)
	}
}

func currentSystemState() SystemState {
	sysState.Lock()
	defer sysState.Unlock()
	return sysState.st
}

// startSystemMonitor reports lock, display sleep, battery saver and metered or
// missing networks. Lock, display and power come as window messages to the UI
// thread (ui_windows.go); the network is checked every 30 seconds.
func startSystemMonitor(f func(SystemState)) {
	sysState.Lock()
	sysState.f, sysState.started = f, true
	st := sysState.st
	sysState.Unlock()
	deliverSystemState(f, st)
	go watchNetwork()
}

var (
	clsidNetworkListManager = mustGUID("{DCB00C01-570F-4A9B-8D69-199FDBA5723B}")
	iidNetworkListManager   = mustGUID("{DCB00000-570F-4A9B-8D69-199FDBA5723B}")
	iidNetworkCostManager   = mustGUID("{DCB00008-570F-4A9B-8D69-199FDBA5723B}")
)

// NLM_CONNECTION_COST flags
const (
	costUnrestricted = 0x1
	costFixed        = 0x2
	costVariable     = 0x4
	costOverLimit    = 0x10000
	costRoaming      = 0x40000
)

func watchNetwork() {
	lockThread() // COM objects belong to this thread
	hr, _, _ := pCoInitializeEx.Call(0, COINIT_MULTITHREADED)
	if int32(hr) < 0 {
		log.Printf("network monitor: CoInitializeEx 0x%08X", uint32(hr))
		return
	}
	nlm, err := coCreate(clsidNetworkListManager, iidNetworkListManager)
	if err != nil {
		log.Print("network monitor: ", err)
		return
	}
	var cost comObject
	var p uintptr
	iid := iidNetworkCostManager
	if r := nlm.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&p))); int32(r) >= 0 {
		cost = comObject(p)
	}
	for {
		var connected int16 // VARIANT_BOOL
		online := true
		if r := nlm.call(11, uintptr(unsafe.Pointer(&connected))); int32(r) >= 0 { // get_IsConnectedToInternet
			online = connected != 0
		}
		expensive := false
		if cost != 0 {
			var c uint32
			if r := cost.call(3, uintptr(unsafe.Pointer(&c)), 0); int32(r) >= 0 && c != 0 { // GetCost
				expensive = c&(costFixed|costVariable|costOverLimit|costRoaming) != 0
			}
		}
		updateSystemState(func(s *SystemState) { s.Online, s.Expensive = online, expensive })
		time.Sleep(30 * time.Second)
	}
}

// Power setting GUIDs for RegisterPowerSettingNotification.
var (
	guidConsoleDisplayState = mustGUID("{6FE69556-704A-47A0-8F24-C28D936FDA47}")
	guidPowerSavingStatus   = mustGUID("{E00958C0-C213-4ACE-AC77-FECCED2EEEA5}")
	guidEnergySaverStatus   = mustGUID("{550E8400-E29B-41D4-A716-446655440000}")
)

var batterySaver, energySaver bool

// powerSettingChanged handles a POWERBROADCAST_SETTING from the UI thread.
func powerSettingChanged(l uintptr) {
	g := *(*GUID)(unsafe.Pointer(l))
	n := *(*uint32)(unsafe.Pointer(l + 16))
	if n < 4 {
		return
	}
	v := *(*uint32)(unsafe.Pointer(l + 20))
	switch g {
	case guidConsoleDisplayState: // 0 off, 1 on, 2 dimmed
		updateSystemState(func(s *SystemState) { s.ScreensAsleep = v == 0 })
	case guidPowerSavingStatus: // battery saver (Windows 10)
		batterySaver = v != 0
		updateSystemState(func(s *SystemState) { s.LowPower = batterySaver || energySaver })
	case guidEnergySaverStatus: // energy saver (Windows 11): 0 off, 1 standard, 2 high savings
		energySaver = v != 0
		updateSystemState(func(s *SystemState) { s.LowPower = batterySaver || energySaver })
	}
}

func registerPowerNotifications(h windows.HWND) {
	for _, g := range []GUID{guidConsoleDisplayState, guidPowerSavingStatus, guidEnergySaverStatus} {
		g := g
		pRegisterPowerSettingNotif.Call(uintptr(h), uintptr(unsafe.Pointer(&g)), 0) // DEVICE_NOTIFY_WINDOW_HANDLE
	}
	const notifyForThisSession = 0
	pWTSRegisterSessionNotification.Call(uintptr(h), notifyForThisSession)
}

func sessionChanged(w uintptr) {
	const wtsSessionLock, wtsSessionUnlock = 7, 8
	switch w {
	case wtsSessionLock:
		updateSystemState(func(s *SystemState) { s.Locked = true })
	case wtsSessionUnlock:
		updateSystemState(func(s *SystemState) { s.Locked = false })
	}
}

func sleepMillis(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }

// describeEndSession names why Windows is ending the session, for the quit log.
func describeEndSession(l uintptr) string {
	const endSessionLogoff = 0x80000000
	if uint32(l)&endSessionLogoff != 0 {
		return "Windows is signing out"
	}
	return "Windows is shutting down or restarting"
}

var loggedOnce sync.Map

func logOnce(msg string) {
	if _, done := loggedOnce.LoadOrStore(msg, true); !done {
		log.Print(msg)
	}
}
