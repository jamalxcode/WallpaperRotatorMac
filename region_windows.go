package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// The info box follows Windows' region settings (Settings → Time & language →
// Language & region → Regional format): 12- or 24-hour clock, day/month order,
// and US or metric measurements for the temperature. Read at each drawing, so
// a change shows within a minute.

var pGetLocaleInfoEx = kernel32.NewProc("GetLocaleInfoEx")

// localeInfo reads one setting of the user's regional format.
func localeInfo(lcType uint32) string {
	buf := make([]uint16, 32)
	if n, _, _ := pGetLocaleInfoEx.Call(0, uintptr(lcType), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

const (
	localeITime    = 0x23 // "0" 12-hour, "1" 24-hour
	localeIDate    = 0x21 // short date order: "0" M/D/Y, "1" D/M/Y, "2" Y/M/D
	localeIMeasure = 0x0D // "0" metric, "1" US
)

// clockLayout is the Go time layout for the clocks.
func clockLayout() string {
	if forcedTheme == "" && localeInfo(localeITime) == "0" {
		return "3:04 PM"
	}
	return "15:04"
}

// dateLayout is the Go layout for the box's date line (shown in capitals).
func dateLayout() string {
	switch localeInfo(localeIDate) {
	case "0":
		return "Mon Jan 2 2006"
	case "2":
		return "Mon 2006 Jan 2"
	}
	return "Mon 2 Jan 2006"
}

func useFahrenheit() bool { return localeInfo(localeIMeasure) == "1" }
