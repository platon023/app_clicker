package main

import (
	"syscall"
	"unsafe"
)

const (
	wmDestroy = 0x0002
	wmSetFont = 0x0030
	wmTimer   = 0x0113
	wmHotkey  = 0x0312

	wsCaption      = 0x00c00000
	wsChild        = 0x40000000
	wsMinimizeBox  = 0x00020000
	wsSystemMenu   = 0x00080000
	wsTabStop      = 0x00010000
	wsVisible      = 0x10000000
	wsExClientEdge = 0x00000200
	cwUseDefault   = 0x80000000

	esAutoHScroll  = 0x0080
	esNumber       = 0x2000
	emSetLimit     = 0x00c5
	emSetSel       = 0x00b1
	bsAutoCheckbox = 0x0003
	bmGetCheck     = 0x00f0
	bmSetCheck     = 0x00f1
	bstChecked     = 1
	ssEtchedHorz   = 0x0010

	idiApplication  = 32512
	idcArrow        = 32512
	colorButtonFace = 15
	swShow          = 5
	logPixelsY      = 90
	defaultGUIFont  = 17

	vkF1                  = 0x70
	vkF10                 = 0x79
	vkF11                 = 0x7a
	modNoRepeat           = 0x4000
	eventSystemForeground = 0x0003
	winEventOutOfContext  = 0
	inputKeyboard         = 1
	keyEventUp            = 0x0002
	mbIconError           = 0x0010
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	getModuleHandle          = kernel32.NewProc("GetModuleHandleW")
	getCurrentProcessID      = kernel32.NewProc("GetCurrentProcessId")
	registerClass            = user32.NewProc("RegisterClassW")
	createWindowEx           = user32.NewProc("CreateWindowExW")
	defWindowProc            = user32.NewProc("DefWindowProcW")
	showWindow               = user32.NewProc("ShowWindow")
	destroyWindow            = user32.NewProc("DestroyWindow")
	adjustWindowRectEx       = user32.NewProc("AdjustWindowRectEx")
	loadIcon                 = user32.NewProc("LoadIconW")
	loadCursor               = user32.NewProc("LoadCursorW")
	getMessage               = user32.NewProc("GetMessageW")
	translateMessage         = user32.NewProc("TranslateMessage")
	dispatchMessage          = user32.NewProc("DispatchMessageW")
	isDialogMessage          = user32.NewProc("IsDialogMessageW")
	sendMessage              = user32.NewProc("SendMessageW")
	postQuitMessage          = user32.NewProc("PostQuitMessage")
	enableWindow             = user32.NewProc("EnableWindow")
	setFocus                 = user32.NewProc("SetFocus")
	getWindowText            = user32.NewProc("GetWindowTextW")
	setWindowText            = user32.NewProc("SetWindowTextW")
	messageBox               = user32.NewProc("MessageBoxW")
	registerHotKey           = user32.NewProc("RegisterHotKey")
	unregisterHotKey         = user32.NewProc("UnregisterHotKey")
	setTimer                 = user32.NewProc("SetTimer")
	killTimer                = user32.NewProc("KillTimer")
	setWinEventHook          = user32.NewProc("SetWinEventHook")
	unhookWinEvent           = user32.NewProc("UnhookWinEvent")
	getForegroundWindow      = user32.NewProc("GetForegroundWindow")
	getWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	getShellWindow           = user32.NewProc("GetShellWindow")
	sendInput                = user32.NewProc("SendInput")
	setProcessDPIAware       = user32.NewProc("SetProcessDPIAware")
	getDC                    = user32.NewProc("GetDC")
	releaseDC                = user32.NewProc("ReleaseDC")
	getDeviceCaps            = gdi32.NewProc("GetDeviceCaps")
	createFont               = gdi32.NewProc("CreateFontW")
	getStockObject           = gdi32.NewProc("GetStockObject")
	deleteObject             = gdi32.NewProc("DeleteObject")
)

type winPoint struct {
	x, y int32
}

type winRect struct {
	left, top, right, bottom int32
}

type winMessage struct {
	window  uintptr
	id      uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	point   winPoint
	private uint32
}

type windowClass struct {
	style       uint32
	windowProc  uintptr
	classExtra  int32
	windowExtra int32
	instance    uintptr
	icon        uintptr
	cursor      uintptr
	background  uintptr
	menuName    *uint16
	className   *uint16
}

type keyboardInput struct {
	virtualKey uint16
	scanCode   uint16
	flags      uint32
	time       uint32
	extraInfo  uintptr
}

// Win32 INPUT has a 32-byte union on x64. KEYBDINPUT uses the first 24 bytes.
type winInput struct {
	kind     uint32
	keyboard keyboardInput
	_        [8]byte
}

func wide(s string) *uint16 {
	value, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return value
}

func setText(window uintptr, text string) {
	setWindowText.Call(window, uintptr(unsafe.Pointer(wide(text))))
}

func windowText(window uintptr) string {
	var buf [32]uint16
	count, _, _ := getWindowText.Call(window, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:count])
}

func foregroundWindow() uintptr {
	window, _, _ := getForegroundWindow.Call()
	return window
}

func injectKey(key functionKey) bool {
	virtualKey := uint16(vkF1 + int(key) - 1)
	events := [2]winInput{
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: virtualKey}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: virtualKey, flags: keyEventUp}},
	}
	sent, _, _ := sendInput.Call(2, uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	if sent == 1 {
		// Release the key if Windows accepted only the key-down event.
		sendInput.Call(1, uintptr(unsafe.Pointer(&events[1])), unsafe.Sizeof(events[1]))
	}
	return sent == 2
}
