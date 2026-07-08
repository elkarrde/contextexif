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
	"unsafe"

	"golang.org/x/sys/windows"
)

// The editable window (docs/DESIGN.md §"Editable window"): a single window with
// a multiline EDIT pre-filled with the formatted block and a "Copy" button.
// Nothing is ever written back to the image file. The window auto-copies to the
// clipboard on open, so click-away/Esc is enough for the default output; the
// edit box is for optional tweaks, and "Copy" re-copies the edited text.
//
// The app shows exactly one window then exits, on a single OS-locked thread, so
// the control handles and initial text live in package state read by the window
// procedure.
var (
	hInstance     windows.Handle
	mainHwnd      windows.HWND
	editHwnd      windows.HWND
	copyHwnd      windows.HWND
	verHwnd       windows.HWND
	guiFont       uintptr
	editTextPtr   *uint16 // CRLF-normalised initial text, set before window creation
	titleTextPtr  *uint16 // "<file> · ContextEXIF" caption, set before window creation
	footerTextPtr *uint16 // "ContextEXIF <version>" label, set before window creation

	classNamePtr  = mustUTF16Ptr("contextexifWindow")
	editClassPtr  = mustUTF16Ptr("EDIT")
	buttonClass   = mustUTF16Ptr("BUTTON")
	staticClass   = mustUTF16Ptr("STATIC")
	copyLabelPtr  = mustUTF16Ptr("Copy")
	wndProcCallbk = windows.NewCallback(wndProc)
)

// appName is the display spelling of the product, used in the window caption,
// the version label, and the MessageBox captions.
const appName = "ContextEXIF"

// Present shows the editable window, pre-filled with text, and copies text to
// the clipboard on open. fileName titles the window ("<file> · ContextEXIF") and
// version labels the footer. It returns after the window is closed (Esc or the
// close box); an error means the window could not be created, in which case the
// caller surfaces it via ShowError.
func Present(fileName, version, text string) error {
	runtime.LockOSThread() // Win32 UI is thread-affine: keep the loop on one thread.
	defer runtime.UnlockOSThread()

	editTextPtr = mustUTF16Ptr(toCRLF(text))
	titleTextPtr = mustUTF16Ptr(fileName + " · " + appName)
	footerTextPtr = mustUTF16Ptr(appName + " " + version)

	h, _, _ := procGetModuleHandleW.Call(0)
	hInstance = windows.Handle(h)
	if err := registerWindowClass(); err != nil {
		return err
	}

	if err := createMainWindow(); err != nil {
		return err
	}

	// Auto-copy on open (best-effort: the window still opens, "Copy" is the
	// fallback if the clipboard is momentarily held by another app).
	_ = clipboardSetText(text)

	procShowWindow.Call(uintptr(mainHwnd), swShow)
	procUpdateWindow.Call(uintptr(mainHwnd))
	procSetFocus.Call(uintptr(editHwnd)) // land the caret in the edit box on open
	runMessageLoop()
	return nil
}

// ShowError displays a modal error MessageBox. Used both for the invocation
// contract ("Select exactly one JPEG.") and for read/parse failures — under
// -H=windowsgui there is no console, so a dialog is the only visible channel.
func ShowError(msg string) { messageBox(msg, appName, mbIconError|mbOK) }

// Info displays a modal informational MessageBox (install/uninstall confirmation
// — again, the only visible channel under -H=windowsgui).
func Info(msg string) { messageBox(msg, appName, mbIconInfo|mbOK) }

// registerWindowClass registers the top-level window class once per process.
func registerWindowClass() error {
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		style:         csHRedraw | csVRedraw,
		lpfnWndProc:   wndProcCallbk,
		hInstance:     hInstance,
		hCursor:       windows.Handle(cursor),
		hbrBackground: windows.Handle(colorWindow + 1),
		lpszClassName: classNamePtr,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return errors.New("ui: RegisterClassEx failed")
	}
	return nil
}

// createMainWindow creates the centred top-level window. Its WM_CREATE handler
// builds the child controls, so on return mainHwnd/editHwnd are populated.
func createMainWindow() error {
	const w, h = 560, 250
	x, y := centredOrigin(w, h)
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classNamePtr)),
		uintptr(unsafe.Pointer(titleTextPtr)),
		wsOverlappedWindow,
		uintptr(x), uintptr(y), w, h,
		0, 0, uintptr(hInstance), 0,
	)
	if hwnd == 0 {
		return errors.New("ui: CreateWindowEx failed")
	}
	mainHwnd = windows.HWND(hwnd)
	return nil
}

// centredOrigin returns the top-left placing a w×h window at screen centre,
// falling back to (0,0) if the screen metrics are unavailable.
func centredOrigin(w, h int32) (int32, int32) {
	sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCyScreen)
	if sw == 0 || sh == 0 {
		return 0, 0
	}
	return (int32(sw) - w) / 2, (int32(sh) - h) / 2
}

// wndProc is the window procedure. Its signature is all-uintptr as NewCallback
// requires; message constants and the WM_COMMAND control id are compared as
// such. Unhandled messages fall through to DefWindowProc.
func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCreate:
		onCreate(windows.HWND(hwnd))
		return 0
	case wmSize:
		layoutChildren(windows.HWND(hwnd))
		return 0
	case wmCommand:
		if loWord(wParam) == idCopy {
			_ = clipboardSetText(editText())
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return ret
}

// onCreate builds the multiline edit (pre-filled) and the Copy button, applies
// the GUI font, and lays them out.
func onCreate(hwnd windows.HWND) {
	font, _, _ := procGetStockObject.Call(defaultGUIFont)
	guiFont = font

	edit, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(editClassPtr)),
		uintptr(unsafe.Pointer(editTextPtr)),
		wsChild|wsVisible|wsBorder|wsVScroll|esMultiline|esAutoVScroll|esWantReturn,
		0, 0, 0, 0,
		uintptr(hwnd), idEdit, uintptr(hInstance), 0,
	)
	editHwnd = windows.HWND(edit)
	procSendMessageW.Call(edit, wmSetFont, guiFont, 1)

	btn, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(buttonClass)),
		uintptr(unsafe.Pointer(copyLabelPtr)),
		wsChild|wsVisible|wsTabStop|bsDefPushButton,
		0, 0, 0, 0,
		uintptr(hwnd), idCopy, uintptr(hInstance), 0,
	)
	copyHwnd = windows.HWND(btn)
	procSendMessageW.Call(btn, wmSetFont, guiFont, 1)

	// Version label in the bottom-left, vertically centred (SS_CENTERIMAGE) so
	// it lines up with the Copy button opposite it.
	ver, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(staticClass)),
		uintptr(unsafe.Pointer(footerTextPtr)),
		wsChild|wsVisible|ssLeft|ssCenterImage,
		0, 0, 0, 0,
		uintptr(hwnd), idVer, uintptr(hInstance), 0,
	)
	verHwnd = windows.HWND(ver)
	procSendMessageW.Call(ver, wmSetFont, guiFont, 1)

	layoutChildren(hwnd)
}

// layoutChildren positions the edit to fill the window above a bottom-right Copy
// button, re-run on every WM_SIZE so the window stays usable when resized.
func layoutChildren(hwnd windows.HWND) {
	var rc rect
	procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	const margin, btnW, btnH, verW = 8, 90, 28, 260
	w, h := rc.right, rc.bottom

	moveWindow(editHwnd, margin, margin, w-2*margin, h-3*margin-btnH)
	moveWindow(verHwnd, margin, h-margin-btnH, verW, btnH)
	moveWindow(copyHwnd, w-margin-btnW, h-margin-btnH, btnW, btnH)
}

// moveWindow repositions a child control.
func moveWindow(h windows.HWND, x, y, w, ht int32) {
	if h == 0 {
		return
	}
	procMoveWindow.Call(uintptr(h), uintptr(x), uintptr(y), uintptr(w), uintptr(ht), 1)
}

// editText reads the current (possibly edited) contents of the edit control.
func editText() string {
	n, _, _ := procGetWindowTextLengthW.Call(uintptr(editHwnd))
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(uintptr(editHwnd), uintptr(unsafe.Pointer(&buf[0])), n+1)
	runtime.KeepAlive(buf)
	return windows.UTF16ToString(buf)
}

// runMessageLoop pumps messages until WM_QUIT. Esc closes the window even while
// the edit control has focus (the control would otherwise swallow the key).
func runMessageLoop() {
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case 0, -1: // WM_QUIT or error
			return
		}
		if m.message == wmKeyDown && m.wParam == vkEscape {
			procDestroyWindow.Call(uintptr(mainHwnd))
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
