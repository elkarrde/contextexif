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

// The editable window (docs/DESIGN.md §"Editable window"): one row per rendered
// line — a checkbox that includes or excludes that line, and a single-line EDIT
// holding the line itself — plus a "Copy" button. Nothing is ever written back
// to the image file. The window auto-copies to the clipboard on open with every
// line checked, so click-away/Esc is enough for the default output; the edit
// boxes are for optional tweaks, the checkboxes drop lines you do not want
// (unchecking Copyright, say), and "Copy" re-copies the current selection.
//
// Toggling a checkbox re-copies immediately, on the same reasoning as the
// auto-copy on open: unchecking a line is a deliberate statement about what the
// clipboard should hold, and a user who unchecks Copyright then presses Esc must
// not paste the copyright anyway. Typing does not re-copy — an edit in progress
// is not a decision yet, so edits need the Copy button.
//
// The app shows exactly one window then exits, on a single OS-locked thread, so
// the control handles and initial text live in package state read by the window
// procedure.
var (
	hInstance     windows.Handle
	mainHwnd      windows.HWND
	copyHwnd      windows.HWND
	settingsHwnd  windows.HWND
	verHwnd       windows.HWND
	guiFont       uintptr
	windowBrush   uintptr      // COLOR_WINDOW brush, answered to WM_CTLCOLORSTATIC
	rows          []row        // one per rendered line, in render order
	onSettings    func() error // opens the settings file; nil hides the button
	initialLines  []string     // line text, set before window creation
	titleTextPtr  *uint16      // "<file> · ContextEXIF" caption, set before window creation
	footerTextPtr *uint16      // "ContextEXIF <version>" label, set before window creation

	classNamePtr  = mustUTF16Ptr("contextexifWindow")
	editClassPtr  = mustUTF16Ptr("EDIT")
	buttonClass   = mustUTF16Ptr("BUTTON")
	staticClass   = mustUTF16Ptr("STATIC")
	copyLabelPtr  = mustUTF16Ptr("Copy")
	settingsLabel = mustUTF16Ptr("Settings")
	verbOpenPtr   = mustUTF16Ptr("open")
	emptyTextPtr  = mustUTF16Ptr("")
	wndProcCallbk = windows.NewCallback(wndProc)
)

// row is one rendered line: the include checkbox and the edit holding the text.
type row struct {
	check windows.HWND
	edit  windows.HWND
}

// appName is the display spelling of the product, used in the window caption,
// the version label, and the MessageBox captions.
const appName = "ContextEXIF"

// Window geometry. The rows stack from the top; the version label and the two
// buttons share the bottom bar. layoutChildren is the single owner of these, so
// the Copy button's centre is always (W-margin-btnW/2, H-margin-btnH/2) in
// client coordinates and Settings sits one button-width plus btnGap to its left
// — wine-check.sh derives both clicks from that.
const (
	margin   = 8  // window edge padding, also the gap above the bottom bar
	rowH     = 24 // height of one checkbox+edit row
	rowGap   = 4  // vertical space between rows
	checkW   = 20 // checkbox column width (glyph only, no label)
	checkGap = 4  // space between the checkbox and its edit
	btnW     = 90
	btnH     = 28
	btnGap   = 8   // between the two bottom-bar buttons
	verW     = 260 // version label width in the bottom bar
	winW     = 560 // default (and minimum) window width
)

// Present shows the editable window, one row per line of text, and copies text
// to the clipboard on open. fileName titles the window ("<file> · ContextEXIF")
// and version labels the footer. settings, when non-nil, backs a "Settings"
// button in the bottom bar: the caller decides what settings *are* (this
// package knows nothing about the config), and an error it returns is shown to
// the user, since a settings action that quietly does nothing is worse than one
// that explains itself. It returns after the window is closed (Esc or the close
// box); an error means the window could not be created, in which case the
// caller surfaces it via ShowError.
func Present(fileName, version, text string, settings func() error) error {
	runtime.LockOSThread() // Win32 UI is thread-affine: keep the loop on one thread.
	defer runtime.UnlockOSThread()

	initialLines = splitLines(text)
	onSettings = settings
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
	// fallback if the clipboard is momentarily held by another app). Every row
	// starts checked, so this is the full block.
	_ = clipboardSetText(outputText())

	procShowWindow.Call(uintptr(mainHwnd), swShow)
	procUpdateWindow.Call(uintptr(mainHwnd))
	if len(rows) > 0 {
		procSetFocus.Call(uintptr(rows[0].edit)) // land the caret in the first line
	}
	runMessageLoop()
	return nil
}

// splitLines cuts the rendered block into the lines the window shows one row
// each, tolerating either line ending and ignoring a trailing newline (which
// would otherwise become an empty final row).
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.Trim(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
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

// createMainWindow creates the centred top-level window, sized to hold every
// row. Its WM_CREATE handler builds the child controls, so on return mainHwnd
// and rows are populated.
func createMainWindow() error {
	w, h := windowSize()
	x, y := centredOrigin(w, h)
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classNamePtr)),
		uintptr(unsafe.Pointer(titleTextPtr)),
		wsOverlappedWindow,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, uintptr(hInstance), 0,
	)
	if hwnd == 0 {
		return errors.New("ui: CreateWindowEx failed")
	}
	mainHwnd = windows.HWND(hwnd)
	return nil
}

// clientHeight returns the client height needed for n rows plus the bottom bar.
func clientHeight(n int) int32 {
	return margin + int32(n)*(rowH+rowGap) + margin + btnH + margin
}

// windowSize returns the outer window size holding every row: the client size
// grown by the caption and borders via AdjustWindowRect, so the rows are never
// clipped by the frame. It is also the minimum size (see wmGetMinMaxInfo) —
// there is no scrolling, so the window must not shrink below its content.
func windowSize() (int32, int32) {
	rc := rect{right: winW, bottom: clientHeight(len(initialLines))}
	if r, _, _ := procAdjustWindowRect.Call(
		uintptr(unsafe.Pointer(&rc)), wsOverlappedWindow, 0,
	); r == 0 {
		return winW, rc.bottom // frame metrics unavailable: close enough
	}
	return rc.right - rc.left, rc.bottom - rc.top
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
	case wmGetMinMaxInfo:
		clampMinSize(lParam)
		return 0
	case wmCtlColorStatic:
		return ctlColorStatic(wParam)
	case wmCommand:
		switch id := loWord(wParam); {
		case id == idCopy:
			_ = clipboardSetText(outputText())
		case id == idSettings:
			openSettings()
		case isRowCheckID(id):
			// A toggle changes what the block *is*, so the clipboard follows
			// it immediately — see the package-level note above.
			_ = clipboardSetText(outputText())
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return ret
}

// onCreate builds one checkbox+edit row per rendered line plus the Copy button
// and version label, applies the GUI font, and lays them out.
func onCreate(hwnd windows.HWND) {
	font, _, _ := procGetStockObject.Call(defaultGUIFont)
	guiFont = font

	rows = make([]row, 0, len(initialLines))
	for i, line := range initialLines {
		rows = append(rows, createRow(hwnd, i, line))
	}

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

	// Settings, beside Copy — only when the caller supplied an action for it.
	if onSettings != nil {
		set, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(buttonClass)),
			uintptr(unsafe.Pointer(settingsLabel)),
			wsChild|wsVisible|wsTabStop,
			0, 0, 0, 0,
			uintptr(hwnd), idSettings, uintptr(hInstance), 0,
		)
		settingsHwnd = windows.HWND(set)
		procSendMessageW.Call(set, wmSetFont, guiFont, 1)
	}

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

// createRow builds the i-th line's checkbox (label-less, checked: every line is
// included until the user says otherwise) and its single-line edit.
func createRow(hwnd windows.HWND, i int, line string) row {
	check, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(buttonClass)),
		uintptr(unsafe.Pointer(emptyTextPtr)),
		wsChild|wsVisible|wsTabStop|bsAutoCheckbox,
		0, 0, 0, 0,
		uintptr(hwnd), uintptr(idCheckBase+i), uintptr(hInstance), 0,
	)
	procSendMessageW.Call(check, bmSetCheck, bstChecked, 0)
	procSendMessageW.Call(check, wmSetFont, guiFont, 1)

	edit, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(editClassPtr)),
		uintptr(unsafe.Pointer(mustUTF16Ptr(line))),
		wsChild|wsVisible|wsTabStop|wsBorder|esAutoHScroll,
		0, 0, 0, 0,
		uintptr(hwnd), uintptr(idEditBase+i), uintptr(hInstance), 0,
	)
	procSendMessageW.Call(edit, wmSetFont, guiFont, 1)

	return row{check: windows.HWND(check), edit: windows.HWND(edit)}
}

// openSettings runs the caller's settings action and reports a failure where
// the user can see it. Under -H=windowsgui a dialog is the only channel there
// is, and the caller's error text is written to be read by a person (it names
// the file it could not open).
func openSettings() {
	if onSettings == nil {
		return
	}
	if err := onSettings(); err != nil {
		ShowError(err.Error())
	}
}

// isRowCheckID reports whether a WM_COMMAND id belongs to a row checkbox.
func isRowCheckID(id uint16) bool {
	return id >= idCheckBase && int(id) < idCheckBase+len(rows)
}

// layoutChildren stacks the rows from the top and puts the version label and
// Copy button in the bottom bar. Re-run on every WM_SIZE so the window stays
// usable when resized; the rows keep their height and only the edits stretch.
func layoutChildren(hwnd windows.HWND) {
	var rc rect
	procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	w, h := rc.right, rc.bottom

	editX := int32(margin + checkW + checkGap)
	editW := w - editX - margin
	if editW < 40 {
		editW = 40
	}
	for i, r := range rows {
		y := margin + int32(i)*(rowH+rowGap)
		moveWindow(r.check, margin, y, checkW, rowH)
		moveWindow(r.edit, editX, y, editW, rowH)
	}
	moveWindow(verHwnd, margin, h-margin-btnH, verW, btnH)
	moveWindow(copyHwnd, w-margin-btnW, h-margin-btnH, btnW, btnH)
	moveWindow(settingsHwnd, w-margin-2*btnW-btnGap, h-margin-btnH, btnW, btnH)
}

// clampMinSize answers WM_GETMINMAXINFO with the size that shows every row, so
// the window cannot be dragged smaller than its contents (there is no
// scrolling; a shrunk window would simply hide rows behind the bottom bar).
// lParam points at a MINMAXINFO; it is read and written through RtlMoveMemory
// rather than a uintptr→unsafe.Pointer cast, which vet rightly flags.
func clampMinSize(lParam uintptr) {
	var mmi minMaxInfo
	size := unsafe.Sizeof(mmi)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&mmi)), lParam, size)
	mmi.ptMinTrackSize.x, mmi.ptMinTrackSize.y = windowSize()
	procRtlMoveMemory.Call(lParam, uintptr(unsafe.Pointer(&mmi)), size)
	runtime.KeepAlive(mmi)
}

// ctlColorStatic answers WM_CTLCOLORSTATIC for the version label and the row
// checkboxes, which ask their parent how to paint their background. Left to
// DefWindowProc they get COLOR_BTNFACE — the dialog face — and show as light
// grey patches on this window, whose class brush is COLOR_WINDOW (white on the
// default theme). Painting them in the window colours instead makes the window
// one flat surface. hdc is WM_CTLCOLORSTATIC's wParam; the returned brush is
// GetSysColorBrush's system-owned one, which must not be deleted.
func ctlColorStatic(hdc uintptr) uintptr {
	if windowBrush == 0 {
		windowBrush, _, _ = procGetSysColorBrush.Call(colorWindow)
	}
	bg, _, _ := procGetSysColor.Call(colorWindow)
	fg, _, _ := procGetSysColor.Call(colorWindowText)
	procSetBkColor.Call(hdc, bg)
	procSetTextColor.Call(hdc, fg)
	return windowBrush
}

// moveWindow repositions a child control.
func moveWindow(h windows.HWND, x, y, w, ht int32) {
	if h == 0 {
		return
	}
	procMoveWindow.Call(uintptr(h), uintptr(x), uintptr(y), uintptr(w), uintptr(ht), 1)
}

// outputText builds the text to copy: the current (possibly edited) contents of
// every checked row, in window order, joined by newlines. An unchecked row is
// dropped whole — no blank line left behind, the same missing-value rule the
// renderer applies to empty sections.
func outputText() string {
	var out []string
	for _, r := range rows {
		if !isChecked(r.check) {
			continue
		}
		out = append(out, controlText(r.edit))
	}
	return strings.Join(out, "\n")
}

// isChecked reports whether a checkbox is ticked.
func isChecked(h windows.HWND) bool {
	state, _, _ := procSendMessageW.Call(uintptr(h), bmGetCheck, 0, 0)
	return state == bstChecked
}

// controlText reads the current (possibly edited) contents of a control.
func controlText(h windows.HWND) string {
	n, _, _ := procGetWindowTextLengthW.Call(uintptr(h))
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), n+1)
	runtime.KeepAlive(buf)
	return windows.UTF16ToString(buf)
}

// runMessageLoop pumps messages until WM_QUIT. Esc closes the window even while
// an edit has focus (the control would otherwise swallow the key), and is
// checked before IsDialogMessage, which would also consume it. IsDialogMessage
// gives the rows keyboard navigation — Tab between controls, Space to toggle a
// checkbox — without which the new checkboxes would be mouse-only.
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
		if handled, _, _ := procIsDialogMessageW.Call(
			uintptr(mainHwnd), uintptr(unsafe.Pointer(&m)),
		); handled != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
