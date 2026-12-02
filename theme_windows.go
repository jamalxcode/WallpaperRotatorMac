package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The window follows Windows' own appearance: light or dark app mode, high
// contrast, and the accent colour, and switches when they change.

// uiTheme holds the colours in use (COLORREF, 0x00BBGGRR).
type uiTheme struct {
	dark, highContrast bool
	bg, text, gray     uint32 // window background, text, secondary text
	note               uint32 // notes and warnings
	accent             uint32 // selected tab underline
	tile               uint32 // empty picture tiles
	line               uint32 // separators
}

func rgb(r, g, b uint8) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

func sysColor(i int) uint32 {
	c, _, _ := pGetSysColor.Call(uintptr(i))
	return uint32(c)
}

// currentTheme reads Windows' settings.
func currentTheme() uiTheme {
	if highContrastOn() {
		const colorWindowText, colorHighlight = 8, 13
		return uiTheme{highContrast: true, bg: sysColor(COLOR_WINDOW), text: sysColor(colorWindowText),
			gray: sysColor(colorWindowText), note: sysColor(colorWindowText), accent: sysColor(colorHighlight),
			tile: sysColor(COLOR_WINDOW), line: sysColor(colorWindowText)}
	}
	accent := accentColor()
	if appsUseDarkMode() {
		return uiTheme{dark: true, bg: rgb(0x20, 0x20, 0x20), text: rgb(0xFF, 0xFF, 0xFF), gray: rgb(0xC5, 0xC5, 0xC5),
			note: rgb(0xFC, 0xB9, 0x55), accent: lighten(accent, 0.45), tile: rgb(0x2D, 0x2D, 0x2D), line: rgb(0x3A, 0x3A, 0x3A)}
	}
	return uiTheme{bg: rgb(0xF9, 0xF9, 0xF9), text: rgb(0x1A, 0x1A, 0x1A), gray: rgb(0x5D, 0x5D, 0x5D),
		note: rgb(0x9D, 0x5D, 0x00), accent: accent, tile: rgb(0xE8, 0xE8, 0xEA), line: rgb(0xE0, 0xE0, 0xE0)}
}

func appsUseDarkMode() bool {
	if forcedTheme != "" {
		return forcedTheme == "dark"
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

func highContrastOn() bool {
	if forcedTheme != "" {
		return false
	}
	type highContrast struct {
		Size   uint32
		Flags  uint32
		Scheme *uint16
	}
	hc := highContrast{Size: uint32(unsafe.Sizeof(highContrast{}))}
	const spiGetHighContrast, hcfHighContrastOn = 0x42, 1
	r, _, _ := pSystemParametersInfoW.Call(spiGetHighContrast, uintptr(hc.Size), uintptr(unsafe.Pointer(&hc)), 0)
	return r != 0 && hc.Flags&hcfHighContrastOn != 0
}

// accentColor is the Windows accent colour (Settings → Personalisation → Colours).
func accentColor() uint32 {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("AccentColor"); err == nil {
			return uint32(v) & 0xFFFFFF // stored as 0xAABBGGRR
		}
	}
	return rgb(0x00, 0x67, 0xC0)
}

// lighten mixes a colour with white (a = 0..1), for accents on a dark background.
func lighten(c uint32, a float64) uint32 {
	mix := func(v uint32) uint8 { return uint8(float64(v) + (255-float64(v))*a) }
	return rgb(mix(c&0xFF), mix(c>>8&0xFF), mix(c>>16&0xFF))
}

var (
	uxtheme         = windows.NewLazySystemDLL("uxtheme.dll")
	pSetWindowTheme = uxtheme.NewProc("SetWindowTheme")
	darkModeProcs   struct {
		loaded                      bool
		setPreferredAppMode         uintptr // uxtheme ordinal 135 (Windows 10 1903+)
		allowDarkModeForWindow      uintptr // ordinal 133
		flushMenuThemes             uintptr // ordinal 136
		refreshImmersiveColorPolicy uintptr // ordinal 104
	}
)

// loadDarkMode finds uxtheme's (unnamed) dark-mode functions, used by Explorer
// and Notepad to give standard controls dark colours. Only on builds where
// they're known to be these ordinals.
func loadDarkMode() {
	if darkModeProcs.loaded {
		return
	}
	darkModeProcs.loaded = true
	if v := windows.RtlGetVersion(); v.MajorVersion < 10 || v.BuildNumber < 18362 {
		return
	}
	if uxtheme.Load() != nil {
		return
	}
	h := windows.Handle(uxtheme.Handle())
	get := func(ord uintptr) uintptr {
		p, err := windows.GetProcAddressByOrdinal(h, ord)
		if err != nil {
			return 0
		}
		return p
	}
	darkModeProcs.setPreferredAppMode = get(135)
	darkModeProcs.allowDarkModeForWindow = get(133)
	darkModeProcs.flushMenuThemes = get(136)
	darkModeProcs.refreshImmersiveColorPolicy = get(104)
}

// applyWindowTheme gives a top-level window the theme's title bar (dark or
// light, with Windows 11's Mica material) and lets its controls go dark.
func applyWindowTheme(h windows.HWND, t uiTheme) {
	loadDarkMode()
	dark := t.dark && !t.highContrast
	if p := darkModeProcs.setPreferredAppMode; p != 0 {
		mode := uintptr(0) // default
		if dark {
			mode = 2 // force dark
		}
		syscallN(p, mode)
		if f := darkModeProcs.refreshImmersiveColorPolicy; f != 0 {
			syscallN(f)
		}
		if f := darkModeProcs.flushMenuThemes; f != 0 {
			syscallN(f)
		}
	}
	if p := darkModeProcs.allowDarkModeForWindow; p != 0 {
		syscallN(p, uintptr(h), boolArg(dark))
	}
	if pDwmSetWindowAttribute.Find() == nil {
		const dwmwaUseImmersiveDarkMode, dwmwaSystemBackdropType = 20, 38
		v := int32(0)
		if dark {
			v = 1
		}
		pDwmSetWindowAttribute.Call(uintptr(h), dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&v)), 4)
		mica := int32(2) // DWMSBT_MAINWINDOW (Windows 11 22H2+; ignored elsewhere)
		if t.highContrast {
			mica = 1 // none
		}
		pDwmSetWindowAttribute.Call(uintptr(h), dwmwaSystemBackdropType, uintptr(unsafe.Pointer(&mica)), 4)
	}
}

// applyControlTheme gives one control the dark or light visual style.
func applyControlTheme(h windows.HWND, class string, t uiTheme) {
	dark := t.dark && !t.highContrast
	if p := darkModeProcs.allowDarkModeForWindow; p != 0 {
		syscallN(p, uintptr(h), boolArg(dark))
	}
	name := "Explorer"
	switch class {
	case "COMBOBOX", "EDIT":
		name = "CFD"
	case "msctls_trackbar32", "STATIC":
		name = ""
	}
	if name != "" && pSetWindowTheme.Find() == nil {
		if dark {
			name = "DarkMode_" + name
		}
		pSetWindowTheme.Call(uintptr(h), uintptr(unsafe.Pointer(u16(name))), 0)
	}
	const wmThemeChanged = 0x031A
	sendMessage(h, wmThemeChanged, 0, 0)
}

func syscallN(p uintptr, args ...uintptr) uintptr {
	r, _, _ := syscallNRaw(p, args...)
	return r
}
