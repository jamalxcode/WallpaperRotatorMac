package main

import (
	"log"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Keep Screen On asks Windows to keep the display and the PC awake with a
// power request (what video players use). It ends when the app quits.
var awake struct {
	mu  sync.Mutex
	req windows.Handle
}

const (
	powerRequestDisplayRequired = 0
	powerRequestSystemRequired  = 1
)

// REASON_CONTEXT with a simple string.
type reasonContext struct {
	Version uint32
	Flags   uint32
	Reason  *uint16
	_       [2]uintptr // the union's larger member
}

func setKeepAwake(on bool) {
	awake.mu.Lock()
	defer awake.mu.Unlock()
	if on == (awake.req != 0) {
		return
	}
	if !on {
		pPowerClearRequest.Call(uintptr(awake.req), powerRequestDisplayRequired)
		pPowerClearRequest.Call(uintptr(awake.req), powerRequestSystemRequired)
		windows.CloseHandle(awake.req)
		awake.req = 0
		log.Print("keep screen on: off")
		return
	}
	rc := reasonContext{Version: 0, Flags: 1, Reason: u16("Wallpaper Rotator: Keep Screen On")}
	h, _, err := pPowerCreateRequest.Call(uintptr(unsafe.Pointer(&rc)))
	if h == 0 || windows.Handle(h) == windows.InvalidHandle {
		log.Print("keep screen on: ", err)
		return
	}
	pPowerSetRequest.Call(h, powerRequestDisplayRequired)
	pPowerSetRequest.Call(h, powerRequestSystemRequired)
	awake.req = windows.Handle(h)
	log.Print("keep screen on: on")
}
