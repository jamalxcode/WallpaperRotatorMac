package main

// Thin Win32 bindings used by the Windows build. Everything is called through
// syscall so the app builds without cgo.

import (
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	wtsapi32 = windows.NewLazySystemDLL("wtsapi32.dll")
	msimg32  = windows.NewLazySystemDLL("msimg32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	pRegisterClassExW               = user32.NewProc("RegisterClassExW")
	pCreateWindowExW                = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                 = user32.NewProc("DefWindowProcW")
	pDestroyWindow                  = user32.NewProc("DestroyWindow")
	pShowWindow                     = user32.NewProc("ShowWindow")
	pGetMessageW                    = user32.NewProc("GetMessageW")
	pTranslateMessage               = user32.NewProc("TranslateMessage")
	pDispatchMessageW               = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW               = user32.NewProc("IsDialogMessageW")
	pPostMessageW                   = user32.NewProc("PostMessageW")
	pSendMessageW                   = user32.NewProc("SendMessageW")
	pRegisterWindowMessageW         = user32.NewProc("RegisterWindowMessageW")
	pFindWindowW                    = user32.NewProc("FindWindowW")
	pFindWindowExW                  = user32.NewProc("FindWindowExW")
	pEnumWindows                    = user32.NewProc("EnumWindows")
	pSetWindowPos                   = user32.NewProc("SetWindowPos")
	pGetWindowRect                  = user32.NewProc("GetWindowRect")
	pGetClientRect                  = user32.NewProc("GetClientRect")
	pMoveWindow                     = user32.NewProc("MoveWindow")
	pSetParent                      = user32.NewProc("SetParent")
	pGetWindow                      = user32.NewProc("GetWindow")
	pMapWindowPoints                = user32.NewProc("MapWindowPoints")
	pSetWindowTextW                 = user32.NewProc("SetWindowTextW")
	pGetWindowTextW                 = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW           = user32.NewProc("GetWindowTextLengthW")
	pEnableWindow                   = user32.NewProc("EnableWindow")
	pInvalidateRect                 = user32.NewProc("InvalidateRect")
	pUpdateLayeredWindow            = user32.NewProc("UpdateLayeredWindow")
	pSetForegroundWindow            = user32.NewProc("SetForegroundWindow")
	pIsWindowVisible                = user32.NewProc("IsWindowVisible")
	pGetDC                          = user32.NewProc("GetDC")
	pReleaseDC                      = user32.NewProc("ReleaseDC")
	pBeginPaint                     = user32.NewProc("BeginPaint")
	pEndPaint                       = user32.NewProc("EndPaint")
	pFillRect                       = user32.NewProc("FillRect")
	pGetSysColorBrush               = user32.NewProc("GetSysColorBrush")
	pGetSysColor                    = user32.NewProc("GetSysColor")
	pLoadCursorW                    = user32.NewProc("LoadCursorW")
	pSetCursor                      = user32.NewProc("SetCursor")
	pLoadIconW                      = user32.NewProc("LoadIconW")
	pLoadImageW                     = user32.NewProc("LoadImageW")
	pSetTimer                       = user32.NewProc("SetTimer")
	pKillTimer                      = user32.NewProc("KillTimer")
	pTrackMouseEvent                = user32.NewProc("TrackMouseEvent")
	pGetCursorPos                   = user32.NewProc("GetCursorPos")
	pScreenToClient                 = user32.NewProc("ScreenToClient")
	pMonitorFromWindow              = user32.NewProc("MonitorFromWindow")
	pMonitorFromPoint               = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW                = user32.NewProc("GetMonitorInfoW")
	pEnumDisplayMonitors            = user32.NewProc("EnumDisplayMonitors")
	pGetDpiForWindow                = user32.NewProc("GetDpiForWindow")
	pSetProcessDpiAwarenessContext  = user32.NewProc("SetProcessDpiAwarenessContext")
	pCreatePopupMenu                = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                    = user32.NewProc("AppendMenuW")
	pTrackPopupMenu                 = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                    = user32.NewProc("DestroyMenu")
	pMessageBoxW                    = user32.NewProc("MessageBoxW")
	pRegisterPowerSettingNotif      = user32.NewProc("RegisterPowerSettingNotification")
	pGetKeyState                    = user32.NewProc("GetKeyState")
	pSendMessageTimeoutW            = user32.NewProc("SendMessageTimeoutW")
	pSystemParametersInfoW          = user32.NewProc("SystemParametersInfoW")
	pGetSystemMetrics               = user32.NewProc("GetSystemMetrics")
	pSetLayeredWindowAttributes     = user32.NewProc("SetLayeredWindowAttributes")
	pGetClassNameW                  = user32.NewProc("GetClassNameW")
	pAllowSetForegroundWindow       = user32.NewProc("AllowSetForegroundWindow")
	pGetWindowLongPtrW              = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtrW              = user32.NewProc("SetWindowLongPtrW")
	pAdjustWindowRectExForDpi       = user32.NewProc("AdjustWindowRectExForDpi")
	pDrawTextW                      = user32.NewProc("DrawTextW")
	pIsIconic                       = user32.NewProc("IsIconic")
	pGetForegroundWindow            = user32.NewProc("GetForegroundWindow")
	pBringWindowToTop               = user32.NewProc("BringWindowToTop")
	pSetFocus                       = user32.NewProc("SetFocus")
	pCreateCompatibleDC             = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC                       = gdi32.NewProc("DeleteDC")
	pSelectObject                   = gdi32.NewProc("SelectObject")
	pDeleteObject                   = gdi32.NewProc("DeleteObject")
	pCreateDIBSection               = gdi32.NewProc("CreateDIBSection")
	pCreateFontW                    = gdi32.NewProc("CreateFontW")
	pCreateSolidBrush               = gdi32.NewProc("CreateSolidBrush")
	pBitBlt                         = gdi32.NewProc("BitBlt")
	pSetBkMode                      = gdi32.NewProc("SetBkMode")
	pSetTextColor                   = gdi32.NewProc("SetTextColor")
	pCreatePen                      = gdi32.NewProc("CreatePen")
	pMoveToEx                       = gdi32.NewProc("MoveToEx")
	pLineTo                         = gdi32.NewProc("LineTo")
	pRoundRect                      = gdi32.NewProc("RoundRect")
	pGetStockObject                 = gdi32.NewProc("GetStockObject")
	pAlphaBlend                     = msimg32.NewProc("AlphaBlend")
	pGetModuleHandleW               = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW                   = kernel32.NewProc("CreateMutexW")
	pPowerCreateRequest             = kernel32.NewProc("PowerCreateRequest")
	pPowerSetRequest                = kernel32.NewProc("PowerSetRequest")
	pPowerClearRequest              = kernel32.NewProc("PowerClearRequest")
	pGetDynamicTimeZoneInformation  = kernel32.NewProc("GetDynamicTimeZoneInformation")
	pShellExecuteW                  = shell32.NewProc("ShellExecuteW")
	pSHOpenFolderAndSelectItems     = shell32.NewProc("SHOpenFolderAndSelectItems")
	pILCreateFromPathW              = shell32.NewProc("ILCreateFromPathW")
	pILFree                         = shell32.NewProc("ILFree")
	pCoInitializeEx                 = ole32.NewProc("CoInitializeEx")
	pCoUninitialize                 = ole32.NewProc("CoUninitialize")
	pCoCreateInstance               = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree                  = ole32.NewProc("CoTaskMemFree")
	pInitCommonControlsEx           = comctl32.NewProc("InitCommonControlsEx")
	pTaskDialogIndirect             = comctl32.NewProc("TaskDialogIndirect")
	pWTSRegisterSessionNotification = wtsapi32.NewProc("WTSRegisterSessionNotification")
	pDwmSetWindowAttribute          = dwmapi.NewProc("DwmSetWindowAttribute")
)

// Window messages and styles used here.
const (
	WM_CREATE            = 0x0001
	WM_DESTROY           = 0x0002
	WM_SIZE              = 0x0005
	WM_SETFOCUS          = 0x0007
	WM_PAINT             = 0x000F
	WM_CLOSE             = 0x0010
	WM_QUERYENDSESSION   = 0x0011
	WM_ERASEBKGND        = 0x0014
	WM_SETTINGCHANGE     = 0x001A
	WM_ENDSESSION        = 0x0016
	WM_SETCURSOR         = 0x0020
	WM_MOUSEACTIVATE     = 0x0021
	WM_DRAWITEM          = 0x002B
	WM_SETFONT           = 0x0030
	WM_NOTIFY            = 0x004E
	WM_CONTEXTMENU       = 0x007B
	WM_DISPLAYCHANGE     = 0x007E
	WM_NCHITTEST         = 0x0084
	WM_KEYDOWN           = 0x0100
	WM_COMMAND           = 0x0111
	WM_TIMER             = 0x0113
	WM_HSCROLL           = 0x0114
	WM_CTLCOLOREDIT      = 0x0133
	WM_CTLCOLORBTN       = 0x0135
	WM_CTLCOLORDLG       = 0x0136
	WM_CTLCOLORSTATIC    = 0x0138
	WM_MOUSEMOVE         = 0x0200
	WM_LBUTTONDOWN       = 0x0201
	WM_LBUTTONUP         = 0x0202
	WM_RBUTTONUP         = 0x0205
	WM_POWERBROADCAST    = 0x0218
	WM_MOUSELEAVE        = 0x02A3
	WM_WTSSESSION_CHANGE = 0x02B1
	WM_DPICHANGED        = 0x02E0
	WM_USER              = 0x0400
	WM_APP               = 0x8000
	DM_GETDEFID          = WM_USER + 0

	WS_OVERLAPPED   = 0x00000000
	WS_POPUP        = 0x80000000
	WS_CHILD        = 0x40000000
	WS_VISIBLE      = 0x10000000
	WS_CLIPSIBLINGS = 0x04000000
	WS_CLIPCHILDREN = 0x02000000
	WS_CAPTION      = 0x00C00000
	WS_SYSMENU      = 0x00080000
	WS_MINIMIZEBOX  = 0x00020000
	WS_TABSTOP      = 0x00010000
	WS_GROUP        = 0x00020000
	WS_BORDER       = 0x00800000

	WS_EX_TOPMOST       = 0x00000008
	WS_EX_TRANSPARENT   = 0x00000020
	WS_EX_TOOLWINDOW    = 0x00000080
	WS_EX_CLIENTEDGE    = 0x00000200
	WS_EX_CONTROLPARENT = 0x00010000
	WS_EX_APPWINDOW     = 0x00040000
	WS_EX_LAYERED       = 0x00080000
	WS_EX_NOACTIVATE    = 0x08000000

	SW_HIDE           = 0
	SW_SHOWNORMAL     = 1
	SW_SHOWNOACTIVATE = 4
	SW_SHOW           = 5
	SW_RESTORE        = 9

	SWP_NOSIZE     = 0x0001
	SWP_NOMOVE     = 0x0002
	SWP_NOZORDER   = 0x0004
	SWP_NOACTIVATE = 0x0010
	SWP_SHOWWINDOW = 0x0040
	SWP_HIDEWINDOW = 0x0080

	GW_HWNDPREV = 3

	BS_PUSHBUTTON     = 0x0
	BS_DEFPUSHBUTTON  = 0x1
	BS_AUTOCHECKBOX   = 0x3
	BS_AUTO3STATE     = 0x6
	BN_CLICKED        = 0
	BM_GETCHECK       = 0x00F0
	BM_SETCHECK       = 0x00F1
	BM_SETSTYLE       = 0x00F4
	BST_CHECKED       = 1
	BST_INDETERMINATE = 2

	SS_LEFT        = 0x0
	SS_OWNERDRAW   = 0xD
	SS_ETCHEDHORZ  = 0x10
	SS_NOTIFY      = 0x100
	SS_ENDELLIPSIS = 0x4000
	SS_NOPREFIX    = 0x80
	STN_CLICKED    = 0
	STN_DBLCLK     = 1

	ES_AUTOHSCROLL  = 0x80
	ES_PASSWORD     = 0x20
	EM_SETCUEBANNER = 0x1501

	CBS_DROPDOWNLIST = 0x3
	CB_ADDSTRING     = 0x0143
	CB_GETCURSEL     = 0x0147
	CB_SETCURSEL     = 0x014E
	CBN_SELCHANGE    = 1

	TBS_AUTOTICKS   = 0x1
	TBM_GETPOS      = WM_USER
	TBM_SETPOS      = WM_USER + 5
	TBM_SETRANGE    = WM_USER + 6
	TBM_SETPAGESIZE = WM_USER + 21

	TCM_FIRST       = 0x1300
	TCM_INSERTITEMW = TCM_FIRST + 62
	TCM_GETCURSEL   = TCM_FIRST + 11
	TCM_SETCURSEL   = TCM_FIRST + 12
	TCM_ADJUSTRECT  = TCM_FIRST + 40
	TCN_SELCHANGE   = 0xFFFFFDD9 // -551 as a 32-bit UINT
	TCIF_TEXT       = 0x1

	IDC_ARROW = 32512
	IDC_HAND  = 32649

	COLOR_WINDOW   = 5
	COLOR_BTNFACE  = 15
	COLOR_GRAYTEXT = 17

	TRANSPARENT  = 1
	ULW_ALPHA    = 2
	AC_SRC_OVER  = 0
	AC_SRC_ALPHA = 1

	MA_NOACTIVATE = 3
	HTCLIENT      = 1

	TME_LEAVE = 2

	MONITOR_DEFAULTTOPRIMARY = 1
	MONITOR_DEFAULTTONEAREST = 2

	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100
	MF_STRING       = 0x0
	MF_SEPARATOR    = 0x800

	DT_LEFT         = 0x0
	DT_WORDBREAK    = 0x10
	DT_NOPREFIX     = 0x800
	DT_END_ELLIPSIS = 0x8000
	DT_CALCRECT     = 0x400
)

type POINT struct{ X, Y int32 }

type RECT struct{ Left, Top, Right, Bottom int32 }

func (r RECT) W() int32 { return r.Right - r.Left }
func (r RECT) H() int32 { return r.Bottom - r.Top }

type MSG struct {
	Hwnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
	private uint32
}

type WNDCLASSEXW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type PAINTSTRUCT struct {
	Hdc         windows.Handle
	Erase       int32
	RcPaint     RECT
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

type MONITORINFO struct {
	Size    uint32
	Monitor RECT
	Work    RECT
	Flags   uint32
}

type BITMAPINFOHEADER struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type BLENDFUNCTION struct {
	BlendOp, BlendFlags, SourceConstantAlpha, AlphaFormat byte
}

type DRAWITEMSTRUCT struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemAction uint32
	ItemState  uint32
	HwndItem   windows.HWND
	HDC        windows.Handle
	RcItem     RECT
	ItemData   uintptr
}

type NMHDR struct {
	HwndFrom windows.HWND
	IDFrom   uintptr
	Code     uint32 // UINT: negative notification codes arrive as their 32-bit pattern
}

type TRACKMOUSEEVENT struct {
	Size      uint32
	Flags     uint32
	HwndTrack windows.HWND
	HoverTime uint32
}

type TCITEMW struct {
	Mask      uint32
	State     uint32
	StateMask uint32
	Text      *uint16
	TextMax   int32
	Image     int32
	LParam    uintptr
}

type INITCOMMONCONTROLSEX struct {
	Size uint32
	ICC  uint32
}

func u16(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func loword(v uintptr) uint32 { return uint32(v) & 0xffff }
func hiword(v uintptr) uint32 { return (uint32(v) >> 16) & 0xffff }

// uintptrescapes keeps memory passed as uintptr(unsafe.Pointer(...)) alive and in
// place for the call (needed for any wrapper around a syscall).
//
//go:uintptrescapes
func sendMessage(h windows.HWND, msg uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(uintptr(h), uintptr(msg), w, l)
	return r
}

//go:uintptrescapes
func postMessage(h windows.HWND, msg uint32, w, l uintptr) {
	pPostMessageW.Call(uintptr(h), uintptr(msg), w, l)
}

func setWindowText(h windows.HWND, s string) {
	pSetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(u16(s))))
}

func getWindowText(h windows.HWND) string {
	n, _, _ := pGetWindowTextLengthW.Call(uintptr(h))
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), n+1)
	return windows.UTF16ToString(buf)
}

func enableWindow(h windows.HWND, on bool) {
	pEnableWindow.Call(uintptr(h), boolArg(on))
}

func showWindow(h windows.HWND, cmd int) { pShowWindow.Call(uintptr(h), uintptr(cmd)) }

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

func moduleHandle() windows.Handle {
	h, _, _ := pGetModuleHandleW.Call(0)
	return windows.Handle(h)
}

func windowRect(h windows.HWND) RECT {
	var r RECT
	pGetWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r
}

func clientRect(h windows.HWND) RECT {
	var r RECT
	pGetClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r
}

func classNameOf(h windows.HWND) string {
	buf := make([]uint16, 128)
	pGetClassNameW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), 128)
	return windows.UTF16ToString(buf)
}

func dpiFor(h windows.HWND) int {
	if pGetDpiForWindow.Find() == nil && h != 0 {
		if d, _, _ := pGetDpiForWindow.Call(uintptr(h)); d != 0 {
			return int(d)
		}
	}
	return 96
}

func monitorInfo(m uintptr) MONITORINFO {
	mi := MONITORINFO{Size: uint32(unsafe.Sizeof(MONITORINFO{}))}
	pGetMonitorInfoW.Call(m, uintptr(unsafe.Pointer(&mi)))
	return mi
}

// primaryMonitor returns the main display (the one with the taskbar's Start button).
func primaryMonitor() uintptr {
	m, _, _ := pMonitorFromPoint.Call(0, MONITOR_DEFAULTTOPRIMARY)
	return m
}

var monitorsCB struct {
	sync.Mutex
	once sync.Once
	ptr  uintptr
	out  []RECT
}

// allMonitors lists every display's full rectangle, in pixels.
func allMonitors() []RECT {
	monitorsCB.Lock()
	defer monitorsCB.Unlock()
	monitorsCB.once.Do(func() {
		monitorsCB.ptr = syscall.NewCallback(func(m, hdc, rc, data uintptr) uintptr {
			monitorsCB.out = append(monitorsCB.out, monitorInfo(m).Monitor)
			return 1
		})
	})
	monitorsCB.out = nil
	pEnumDisplayMonitors.Call(0, 0, monitorsCB.ptr, 0)
	return monitorsCB.out
}

// windowProcEnum wraps an EnumWindows callback.
func windowProcEnum(f func(h, l uintptr) uintptr) uintptr { return syscall.NewCallback(f) }

// windowProc wraps a Go window procedure. Callbacks are a limited resource, so
// make one per window class, once.
func windowProc(f func(h windows.HWND, msg uint32, w, l uintptr) uintptr) uintptr {
	return syscall.NewCallback(func(h windows.HWND, msg uint32, w, l uintptr) uintptr {
		return f(h, msg, w, l)
	})
}

func defWindowProc(h windows.HWND, msg uint32, w, l uintptr) uintptr {
	r, _, _ := pDefWindowProcW.Call(uintptr(h), uintptr(msg), w, l)
	return r
}

func registerClass(name string, proc uintptr, cursor uintptr, bg uintptr) error {
	wc := WNDCLASSEXW{
		Size:       uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		WndProc:    proc,
		Instance:   moduleHandle(),
		ClassName:  u16(name),
		Cursor:     windows.Handle(cursor),
		Background: windows.Handle(bg),
	}
	if ic, _, _ := pLoadIconW.Call(uintptr(moduleHandle()), 1); ic != 0 { // the exe's icon (resource 1)
		wc.Icon, wc.IconSm = windows.Handle(ic), windows.Handle(ic)
	}
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}
	return nil
}

func createWindow(exStyle uint32, class, title string, style uint32, x, y, w, h int32, parent windows.HWND, id uintptr) windows.HWND {
	r, _, _ := pCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(u16(class))),
		uintptr(unsafe.Pointer(u16(title))), uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), id, uintptr(moduleHandle()), 0)
	return windows.HWND(r)
}

func loadCursor(id uintptr) uintptr {
	c, _, _ := pLoadCursorW.Call(0, id)
	return c
}

// ---- COM helpers

type GUID = windows.GUID

func mustGUID(s string) GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

// comObject is a COM interface pointer; method n is the n-th vtable slot.
type comObject uintptr

// Out-parameters are passed as uintptr(unsafe.Pointer(&x)); uintptrescapes moves
// them to the heap so a stack move during the call can't leave Windows writing
// into freed memory.
//
//go:uintptrescapes
func (o comObject) call(n int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(o))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(n)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(o)}, args...)...)
	return r
}

func (o comObject) Release() {
	if o != 0 {
		o.call(2)
	}
}

const (
	COINIT_APARTMENTTHREADED = 0x2
	COINIT_MULTITHREADED     = 0x0
	CLSCTX_ALL               = 0x17
)

func coCreate(clsid, iid GUID) (comObject, error) {
	var obj uintptr
	hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, CLSCTX_ALL,
		uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&obj)))
	if int32(hr) < 0 {
		return 0, syscall.Errno(hr)
	}
	return comObject(obj), nil
}

// withCOM runs f on a locked OS thread with COM initialised.
func withCOM(apartment uintptr, f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		lockThread()
		defer unlockThread()
		hr, _, _ := pCoInitializeEx.Call(0, apartment)
		if int32(hr) >= 0 {
			defer pCoUninitialize.Call()
		}
		f()
	}()
	<-done
}

func syscallNRaw(p uintptr, args ...uintptr) (uintptr, uintptr, syscall.Errno) {
	return syscall.SyscallN(p, args...)
}
