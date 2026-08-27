// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build windows

package ui

import (
	"errors"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Win32 bindings for the editable window and clipboard. Only the standard
// library and golang.org/x/sys/windows are used (no cgo), so the binary stays a
// single self-contained file linked with -H=windowsgui. The windowing and
// clipboard entry points are not wrapped by x/sys/windows, so they are bound via
// LazyProc; MessageBox, GetModuleHandle-equivalents, and the UTF-16 helpers come
// from x/sys/windows directly.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")

	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procShowWindow           = user32.NewProc("ShowWindow")
	procUpdateWindow         = user32.NewProc("UpdateWindow")
	procGetClientRect        = user32.NewProc("GetClientRect")
	procMoveWindow           = user32.NewProc("MoveWindow")
	procSendMessageW         = user32.NewProc("SendMessageW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procSetFocus             = user32.NewProc("SetFocus")
	procIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	procAdjustWindowRect     = user32.NewProc("AdjustWindowRect")
	procLoadCursorW          = user32.NewProc("LoadCursorW")
	procGetSysColor          = user32.NewProc("GetSysColor")
	procGetSysColorBrush     = user32.NewProc("GetSysColorBrush")
	procOpenClipboard        = user32.NewProc("OpenClipboard")
	procEmptyClipboard       = user32.NewProc("EmptyClipboard")
	procSetClipboardData     = user32.NewProc("SetClipboardData")
	procCloseClipboard       = user32.NewProc("CloseClipboard")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")

	procGetStockObject = gdi32.NewProc("GetStockObject")

	procShellExecuteW = shell32.NewProc("ShellExecuteW")
	procSetBkColor    = gdi32.NewProc("SetBkColor")
	procSetTextColor  = gdi32.NewProc("SetTextColor")
)

// Win32 constants (only those used here).
const (
	csVRedraw = 0x0001 // repaint the whole client area on a height change
	csHRedraw = 0x0002 // ... and on a width change, so a resize leaves no artifacts

	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsBorder           = 0x00800000
	wsTabStop          = 0x00010000

	esAutoHScroll = 0x0080 // scroll a single-line edit sideways past its width

	bsDefPushButton = 0x0001
	bsAutoCheckbox  = 0x0003 // checkbox that toggles its own state on click

	bmGetCheck = 0x00F0
	bmSetCheck = 0x00F1
	bstChecked = 1

	ssLeft        = 0x0000 // left-aligned static text
	ssCenterImage = 0x0200 // vertically centre the (single-line) static text

	wmCreate        = 0x0001
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmGetMinMaxInfo = 0x0024
	wmSetFont       = 0x0030
	wmCommand       = 0x0111
	wmKeyDown       = 0x0100

	// Sent to the parent before a STATIC — and before a checkbox, which is a
	// BUTTON that paints its label like one — draws itself, asking for the
	// background brush to use. DefWindowProc answers with the dialog face
	// (COLOR_BTNFACE, light grey), which is why an unhandled WM_CTLCOLORSTATIC
	// leaves grey patches on a COLOR_WINDOW-white window.
	wmCtlColorStatic = 0x0138

	swShow       = 5
	swShowNormal = 1

	// ShellExecute reports success as a value *above* 32; anything at or below
	// is an error code (SE_ERR_NOASSOC = 31 when nothing is registered to open
	// the file type, which is the likely outcome for a .toml).
	shellExecOK     = 32
	vkEscape        = 0x1B
	cfUnicodeText   = 13
	gmemMoveable    = 0x0002
	colorWindow     = 5
	colorWindowText = 8
	idcArrow        = 32512
	defaultGUIFont  = 17
	smCxScreen      = 0
	smCyScreen      = 1

	mbOK        = 0x0000
	mbIconError = 0x0010
	mbIconInfo  = 0x0040

	// Child-control identifiers, delivered in WM_COMMAND's low word. The row
	// controls take a block each, indexed by line: idCheckBase+i is the i-th
	// line's include checkbox, idEditBase+i its edit.
	idCopy      = 1002
	idVer       = 1003
	idSettings  = 1004
	idCheckBase = 2000
	idEditBase  = 3000
)

// wndClassExW mirrors the Win32 WNDCLASSEXW struct (field order and sizes must
// match the C ABI exactly).
type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     windows.Handle
	hIcon         windows.Handle
	hCursor       windows.Handle
	hbrBackground windows.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       windows.Handle
}

// rect mirrors Win32 RECT; msg mirrors MSG; point mirrors POINT.
type rect struct {
	left, top, right, bottom int32
}

type point struct {
	x, y int32
}

// minMaxInfo mirrors Win32 MINMAXINFO, the struct WM_GETMINMAXINFO points at.
type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type msg struct {
	hwnd    windows.HWND
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

// mustUTF16Ptr converts a compile-time-constant string (class/control names,
// which never contain a NUL) to a *uint16, panicking only on the impossible.
func mustUTF16Ptr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		panic("ui: bad UTF-16 literal: " + s)
	}
	return p
}

// toCRLF normalises line endings to CRLF, which is what Win32 EDIT controls and
// the Windows clipboard expect (a bare \n shows as one line / a control glyph).
func toCRLF(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// loWord extracts the low 16 bits (the control id in WM_COMMAND's wParam).
func loWord(v uintptr) uint16 { return uint16(v & 0xFFFF) }

// messageBox shows a modal MessageBox via the x/sys/windows wrapper.
func messageBox(text, caption string, flags uint32) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	c := mustUTF16Ptr(caption)
	_, _ = windows.MessageBox(0, t, c, flags)
}

// OpenInEditor hands a file to the shell, which opens it in whatever the user
// has associated with the type — Notepad, VS Code, whatever is registered for
// .toml. An error here is expected on a clean machine (nothing is associated
// with .toml by default), so the caller is told rather than the failure being
// swallowed: knowing where the file is beats not opening it.
func OpenInEditor(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbOpenPtr)),
		uintptr(unsafe.Pointer(p)),
		0, 0, swShowNormal,
	)
	if r <= shellExecOK {
		return errors.New("ui: no application is associated with this file type")
	}
	runtime.KeepAlive(p)
	return nil
}

// clipboardSetText places s on the clipboard as CF_UNICODETEXT. The text is
// copied into a GMEM_MOVEABLE HGLOBAL, which the clipboard takes ownership of on
// a successful SetClipboardData (so it must not be freed then); every failure
// path frees it. RtlMoveMemory copies from the Go slice into the locked global,
// keeping the conversion at pointer→uintptr (no uintptr→pointer that vet flags).
func clipboardSetText(s string) error {
	u16, err := windows.UTF16FromString(toCRLF(s))
	if err != nil {
		return err
	}
	size := uintptr(len(u16) * 2)

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if hMem == 0 {
		return errors.New("ui: GlobalAlloc failed")
	}
	dst, _, _ := procGlobalLock.Call(hMem)
	if dst == 0 {
		procGlobalFree.Call(hMem)
		return errors.New("ui: GlobalLock failed")
	}
	procRtlMoveMemory.Call(dst, uintptr(unsafe.Pointer(&u16[0])), size)
	runtime.KeepAlive(u16)
	procGlobalUnlock.Call(hMem)

	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		procGlobalFree.Call(hMem)
		return errors.New("ui: OpenClipboard failed")
	}
	procEmptyClipboard.Call()
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		procCloseClipboard.Call()
		procGlobalFree.Call(hMem)
		return errors.New("ui: SetClipboardData failed")
	}
	procCloseClipboard.Call()
	return nil
}
