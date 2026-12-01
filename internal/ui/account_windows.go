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
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The iso3200.net dialog, from the bottom bar's "iso3200.net…" button. Modal:
// the main window is disabled while it is open. Logged out, it asks for a key:
//
//	Log in, and the window tells you when a photograph names a camera or lens …
//	Key: [•••••••••••••••••••••••••]  [Open the key page]
//	<status>
//	                                  [Log in]  [Close]
//
// Logged in, it says whose collection it has and offers Sync now / Log out.
// Login and Sync go online, so they run off this thread: the dialog disables
// its buttons and waits for wmAccount. Whatever the dialog changed, the window
// reads the photograph again on close (Account.Reload), so the notes under the
// rows say what the new collection says.
//
// Ported from kmd-exif's internal/winui, where it was built and verified first.

var (
	acctHwnd    windows.HWND
	acctText    windows.HWND
	acctKeyLbl  windows.HWND
	acctKey     windows.HWND
	acctPage    windows.HWND
	acctStatus  windows.HWND
	acctLogin   windows.HWND
	acctSync    windows.HWND
	acctLogout  windows.HWND
	acctClose   windows.HWND
	acctBusy    bool
	acctChanged bool // the collection changed: read the photograph again on close

	acctResult = make(chan acctDone, 1)
	acctClass  sync.Once
	acctErr    error

	acctClassPtr     = mustUTF16Ptr("contextexifAccount")
	acctProcCallback = windows.NewCallback(acctProc)
)

type acctDone struct {
	msg string
	err error
}

const (
	acctW, acctH = 540, 300
	acctBtnW     = 96
	acctTextH    = 120
	acctPageW    = 140
	acctLabelW   = 36
	acctGap      = 8
)

// accountDialog shows the dialog and returns when it is closed.
func accountDialog() {
	if req.Account == nil || acctHwnd != 0 {
		return
	}
	acctClass.Do(func() { acctErr = registerAcctClass() })
	if acctErr != nil {
		ShowError(acctErr.Error())
		return
	}
	style := uintptr(wsPopup | wsCaption | wsSysMenu)
	r := rect{0, 0, acctW, acctH}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, wsExDlgModalFrame)
	w, h := r.right-r.left, r.bottom-r.top
	var m rect
	procGetWindowRect.Call(uintptr(mainHwnd), uintptr(unsafe.Pointer(&m)))
	x, y := m.left+(m.right-m.left-w)/2, m.top+(m.bottom-m.top-h)/3
	title := mustUTF16Ptr("iso3200.net — " + appName)
	hwnd, _, _ := procCreateWindowExW.Call(wsExDlgModalFrame,
		uintptr(unsafe.Pointer(acctClassPtr)), uintptr(unsafe.Pointer(title)),
		style, uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(mainHwnd), 0, uintptr(hInstance), 0)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		ShowError("The iso3200.net window couldn't be opened.")
		return
	}
	acctHwnd, acctChanged = windows.HWND(hwnd), false
	enable(mainHwnd, false)
	procShowWindow.Call(hwnd, swShow)
	showAccount("")

	var msgv msg
	for acctHwnd != 0 {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msgv)), 0, 0, 0)
		if int32(r) <= 0 {
			procPostQuitMessage.Call(msgv.wParam) // let the main loop see the quit
			break
		}
		// Enter and Esc arrive as WM_COMMAND idOK / idCancel through this.
		if handled, _, _ := procIsDialogMessageW.Call(uintptr(acctHwnd), uintptr(unsafe.Pointer(&msgv))); handled != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msgv)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msgv)))
	}
	if acctChanged && req.Account.Reload != nil {
		if lines := req.Account.Reload(); lines != nil {
			rebuild(lines)
		}
	}
}

func registerAcctClass() error {
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		lpfnWndProc:   acctProcCallback,
		hInstance:     hInstance,
		hCursor:       windows.Handle(cursor),
		hbrBackground: windows.Handle(colorBtnFace + 1),
		lpszClassName: acctClassPtr,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return errors.New("ui: RegisterClassEx (iso3200.net) failed")
	}
	return nil
}

func acctProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCreate:
		acctCreate(windows.HWND(hwnd))
		return 0
	case wmCommand:
		if acctBusy {
			return 0
		}
		a := req.Account
		switch loWord(wParam) {
		case idOK:
			if !a.State().LoggedIn {
				key := controlText(acctKey)
				acctRun("Checking the key with iso3200.net…", func() (string, error) { return a.Login(key) })
			}
		case idAcctSync:
			acctRun("Fetching your collection from iso3200.net…", a.Sync)
		case idAcctLogout:
			acctRun("", a.Logout)
		case idAcctPage:
			openURL(a.State().TokensURL)
		case idCancel:
			acctCloseDialog()
		}
		return 0
	case wmAccount:
		d := <-acctResult
		acctBusy = false
		if d.err != nil {
			showAccount(d.err.Error())
		} else {
			acctChanged = true
			setText(acctKey, "")
			showAccount(d.msg)
		}
		return 0
	case wmClose:
		if !acctBusy {
			acctCloseDialog()
		}
		return 0
	case wmDestroy:
		acctHwnd = 0 // not PostQuitMessage: that would end the app, not the dialog
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

func acctCreate(h windows.HWND) {
	acctText = acctChild(h, staticClass, "", idAcctText, ssLeft|ssNoPrefix, 0)
	acctKeyLbl = acctChild(h, staticClass, "&Key:", idAcctKeyLbl, ssLeft|ssCenterImage, 0)
	acctKey = acctChild(h, editClassPtr, "", idAcctKey, wsTabStop|esPassword|esAutoHScroll, wsExClientEdge)
	acctPage = acctChild(h, buttonClass, "Open the key &page", idAcctPage, wsTabStop, 0)
	acctStatus = acctChild(h, staticClass, "", idAcctStatus, ssLeft|ssNoPrefix, 0)
	acctLogin = acctChild(h, buttonClass, "&Log in", idOK, wsTabStop|bsDefPushButton, 0)
	acctSync = acctChild(h, buttonClass, "&Sync now", idAcctSync, wsTabStop, 0)
	acctLogout = acctChild(h, buttonClass, "Log &out", idAcctLogout, wsTabStop, 0)
	acctClose = acctChild(h, buttonClass, "Close", idCancel, wsTabStop, 0)

	const m = margin + 4
	moveWindow(acctText, m, m, acctW-2*m, acctTextH)
	keyY := int32(m + acctTextH + acctGap)
	moveWindow(acctKeyLbl, m, keyY, acctLabelW, btnH)
	moveWindow(acctKey, m+acctLabelW, keyY+1, acctW-2*m-acctLabelW-acctGap-acctPageW, btnH-2)
	moveWindow(acctPage, acctW-m-acctPageW, keyY, acctPageW, btnH)
	moveWindow(acctStatus, m, keyY+btnH+2*acctGap, acctW-2*m, 56)
	btnY := int32(acctH - m - btnH)
	moveWindow(acctClose, acctW-m-acctBtnW, btnY, acctBtnW, btnH)
	moveWindow(acctLogin, acctW-m-2*acctBtnW-acctGap, btnY, acctBtnW, btnH)
	moveWindow(acctLogout, acctW-m-2*acctBtnW-acctGap, btnY, acctBtnW, btnH)
	moveWindow(acctSync, acctW-m-3*acctBtnW-2*acctGap, btnY, acctBtnW, btnH)
}

// acctChild makes one of the dialog's controls.
func acctChild(parent windows.HWND, class *uint16, text string, id, style, exStyle uintptr) windows.HWND {
	t := mustUTF16Ptr(text)
	h, _, _ := procCreateWindowExW.Call(exStyle,
		uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(t)),
		wsChild|wsVisible|style, 0, 0, 0, 0,
		uintptr(parent), id, uintptr(hInstance), 0)
	runtime.KeepAlive(t)
	procSendMessageW.Call(h, wmSetFont, guiFont, 1)
	return windows.HWND(h)
}

// showAccount puts the sign-in's state on the dialog, with status below it.
func showAccount(status string) {
	a := req.Account.State()
	in := a.LoggedIn
	setText(acctText, a.Text)
	setText(acctStatus, status)
	for _, c := range []struct {
		h    windows.HWND
		show bool
	}{{acctKeyLbl, !in}, {acctKey, !in}, {acctPage, !in}, {acctLogin, !in}, {acctSync, in}, {acctLogout, in}} {
		cmd := uintptr(swHide)
		if c.show {
			cmd = swShow
		}
		procShowWindow.Call(uintptr(c.h), cmd)
	}
	for _, h := range []windows.HWND{acctKey, acctPage, acctLogin, acctSync, acctLogout, acctClose} {
		enable(h, !acctBusy)
	}
	if acctBusy {
		return
	}
	if in {
		procSetFocus.Call(uintptr(acctSync))
	} else {
		procSetFocus.Call(uintptr(acctKey))
	}
}

// acctRun runs f off this thread with the dialog's buttons disabled.
func acctRun(status string, f func() (string, error)) {
	acctBusy = true
	showAccount(status)
	h := acctHwnd // closing waits for the result, so h outlives the call
	go func() {
		m, err := f()
		acctResult <- acctDone{m, err}
		procPostMessageW.Call(uintptr(h), wmAccount, 0, 0)
	}()
}

func acctCloseDialog() {
	enable(mainHwnd, true) // before the dialog goes, so the focus returns to the window
	procDestroyWindow.Call(uintptr(acctHwnd))
	procSetForegroundWindow.Call(uintptr(mainHwnd))
}

// openURL opens the key page in the default browser.
func openURL(u string) {
	if u == "" {
		return
	}
	file := mustUTF16Ptr(u)
	procShellExecuteW.Call(uintptr(acctHwnd), uintptr(unsafe.Pointer(verbOpenPtr)), uintptr(unsafe.Pointer(file)), 0, 0, swShowNormal)
	runtime.KeepAlive(file)
}

func enable(h windows.HWND, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	procEnableWindow.Call(uintptr(h), v)
}

func setText(h windows.HWND, s string) {
	t := mustUTF16Ptr(s)
	procSetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(t)))
	runtime.KeepAlive(t)
}
