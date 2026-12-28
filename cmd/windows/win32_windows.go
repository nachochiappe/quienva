package main

import (
	"syscall"
	"unsafe"
)

// The desktop client targets 64-bit Windows 10 and 11.
var (
	user   = syscall.NewLazyDLL("user32.dll")
	kernel = syscall.NewLazyDLL("kernel32.dll")
	gdi    = syscall.NewLazyDLL("gdi32.dll")
	shell  = syscall.NewLazyDLL("shell32.dll")
	dwmSet = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

	copyMemory       = kernel.NewProc("RtlMoveMemory")
	createMutex      = kernel.NewProc("CreateMutexW")
	getModuleHandle  = kernel.NewProc("GetModuleHandleW")
	registerClass    = user.NewProc("RegisterClassW")
	createWindow     = user.NewProc("CreateWindowExW")
	destroyWindow    = user.NewProc("DestroyWindow")
	defWindowProc    = user.NewProc("DefWindowProcW")
	getMessage       = user.NewProc("GetMessageW")
	translateMessage = user.NewProc("TranslateMessage")
	dispatchMessage  = user.NewProc("DispatchMessageW")
	isDialogMessage  = user.NewProc("IsDialogMessageW")
	postMessage      = user.NewProc("PostMessageW")
	sendMessage      = user.NewProc("SendMessageW")
	postQuit         = user.NewProc("PostQuitMessage")
	registerMessage  = user.NewProc("RegisterWindowMessageW")
	getKeyState      = user.NewProc("GetKeyState")
	registerHotKey   = user.NewProc("RegisterHotKey")
	unregisterHotKey = user.NewProc("UnregisterHotKey")
	loadCursor       = user.NewProc("LoadCursorW")
	loadImage        = user.NewProc("LoadImageW")
	getDpi           = user.NewProc("GetDpiForWindow")
	getCursorPos     = user.NewProc("GetCursorPos")
	monitorFromPoint = user.NewProc("MonitorFromPoint")
	getMonitorInfo   = user.NewProc("GetMonitorInfoW")
	setWindowPos     = user.NewProc("SetWindowPos")
	setForeground    = user.NewProc("SetForegroundWindow")
	setFocus         = user.NewProc("SetFocus")
	getFocus         = user.NewProc("GetFocus")
	showWindow       = user.NewProc("ShowWindow")
	isVisible        = user.NewProc("IsWindowVisible")
	setText          = user.NewProc("SetWindowTextW")
	readText         = user.NewProc("GetWindowTextW")
	messageBox       = user.NewProc("MessageBoxW")
	createPopupMenu  = user.NewProc("CreatePopupMenu")
	appendMenu       = user.NewProc("AppendMenuW")
	trackPopupMenu   = user.NewProc("TrackPopupMenu")
	destroyMenu      = user.NewProc("DestroyMenu")
	drawText         = user.NewProc("DrawTextW")
	drawFocus        = user.NewProc("DrawFocusRect")
	createFont       = gdi.NewProc("CreateFontW")
	createBrush      = gdi.NewProc("CreateSolidBrush")
	selectObject     = gdi.NewProc("SelectObject")
	getStockObject   = gdi.NewProc("GetStockObject")
	setTextColor     = gdi.NewProc("SetTextColor")
	setBackground    = gdi.NewProc("SetBkColor")
	roundRect        = gdi.NewProc("RoundRect")
	notifyIcon       = shell.NewProc("Shell_NotifyIconW")
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}
type message struct {
	Window         uintptr
	ID             uint32
	WParam, LParam uintptr
	Time           uint32
	Point          point
	Private        uint32
}
type windowClass struct {
	Style                              uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
}
type drawItem struct {
	Type, ID, Index, Action, State uint32
	Window, DC                     uintptr
	Area                           rect
	Data                           uintptr
}
type notification struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Timeout             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

func utf(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func caption(hwnd uintptr, s string) {
	setText.Call(hwnd, uintptr(unsafe.Pointer(utf(s))))
}

func value(hwnd uintptr) string {
	var buf [256]uint16
	readText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:])
}

func dialog(hwnd uintptr, text string, flags uintptr) uintptr {
	answer, _, _ := messageBox.Call(hwnd, uintptr(unsafe.Pointer(utf(text))), uintptr(unsafe.Pointer(utf("Quién va"))), flags)
	return answer
}
