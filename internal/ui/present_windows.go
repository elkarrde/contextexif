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
// holding the line itself — plus "Show unset", "Settings" and "Copy" buttons.
// Nothing is ever written back to the image file. The window auto-copies to the
// clipboard on open, so click-away/Esc is enough for the default output; the
// edit boxes are for optional tweaks, the checkboxes drop lines you do not want
// (unchecking Copyright, say), and "Copy" re-copies the current selection.
//
// Toggling a checkbox re-copies immediately, on the same reasoning as the
// auto-copy on open: unchecking a line is a deliberate statement about what the
// clipboard should hold, and a user who unchecks Copyright then presses Esc must
// not paste the copyright anyway. Typing does not re-copy — an edit in progress
// is not a decision yet, so edits need the Copy button.
//
// With copy_on_open off, nothing reaches the clipboard until the user asks:
// a toggle only *re-*copies (copied says whether there is anything to keep in
// step), so the window can be used to read a photograph's metadata without
// disturbing a clipboard that was holding something else.
//
// Unset lines — sections the photograph had nothing for — are built as rows like
// any other but start hidden and unchecked, holding just their label ("🧪: ").
// "Show unset" reveals them so a lab, a place name or a filter that was never
// recorded can be typed in at copy time. Two rules keep them honest, and both
// come down to the window copying what it shows: one left holding nothing but
// its label is dropped even if ticked (the renderer's missing-value rule), and
// hiding them again drops them whatever was typed. So "Hide unset" is a real
// undo rather than a way to leave something invisible on the clipboard.
//
// The app shows exactly one window then exits, on a single OS-locked thread, so
// the control handles and the request live in package state read by the window
// procedure.
var (
	hInstance    windows.Handle
	mainHwnd     windows.HWND
	copyHwnd     windows.HWND
	settingsHwnd windows.HWND
	unsetHwnd    windows.HWND
	acctBtnHwnd  windows.HWND // "iso3200.net…", when the caller supplied an Account
	verHwnd      windows.HWND
	hintHwnd     windows.HWND
	tipHwnd      windows.HWND // the one tooltip control every row registers with
	guiFont      uintptr
	windowBrush  uintptr // COLOR_WINDOW brush, answered to WM_CTLCOLOR*
	rows         []row   // one per line of the request, in render order
	req          Request // the presentation request, set before window creation
	showUnset    bool    // are the unset rows revealed?
	copied       bool    // has anything been put on the clipboard yet?

	titleTextPtr  *uint16 // "<file> · ContextEXIF" caption, set before window creation
	footerTextPtr *uint16 // "ContextEXIF <version>" label, set before window creation

	classNamePtr    = mustUTF16Ptr("contextexifWindow")
	editClassPtr    = mustUTF16Ptr("EDIT")
	buttonClass     = mustUTF16Ptr("BUTTON")
	staticClass     = mustUTF16Ptr("STATIC")
	tooltipClassPtr = mustUTF16Ptr("tooltips_class32")
	copyLabelPtr    = mustUTF16Ptr("Copy")
	settingsLabel   = mustUTF16Ptr("Settings")
	showUnsetPtr    = mustUTF16Ptr("Show unset")
	hideUnsetPtr    = mustUTF16Ptr("Hide unset")
	accountLabelPtr = mustUTF16Ptr("iso3200.net…")
	radioTipPtr     = mustUTF16Ptr("Pick the one this photograph was taken with. Your pick is kept as yours, so the next one asks less.")
	hintTextPtr     = mustUTF16Ptr(hintText)
	verbOpenPtr     = mustUTF16Ptr("open")
	notepadPtr      = mustUTF16Ptr("notepad.exe")
	emptyTextPtr    = mustUTF16Ptr("")
	wndProcCallbk   = windows.NewCallback(wndProc)
)

// row is one line: the include checkbox, the edit holding the text, and — for a
// line no field filled — the label it starts with, which is how outputText
// tells an untouched unset row from one the user typed into.
type row struct {
	check       windows.HWND
	edit        windows.HWND
	unset       bool
	placeholder string

	// tip is the row's tooltip text, held here because the tooltip control
	// keeps the pointer it is handed rather than a copy of the string: the
	// buffer has to outlive the TTM_ADDTOOL call, and the row is what does.
	tip *uint16

	// choices are the lenses or bodies this row could be, one radio button each under
	// it (radios[j] is choices[j]). A row with choices is always shown.
	choices []Choice
	radios  []windows.HWND
}

// shown reports whether a row is on screen: every filled row, every row with a
// question, and the unset ones once they are revealed.
func (r row) shown() bool { return !r.unset || showUnset || len(r.choices) > 0 }

// appName is the display spelling of the product, used in the window caption,
// the version label, and the MessageBox captions.
const appName = "ContextEXIF"

// hintText is the bottom-left note beside the version. It leads with the middle
// dot rather than sitting in a column of its own, so the bottom-left reads as
// one sentence — "ContextEXIF 0.7.1 · Press Esc to exit." — separated the same
// way the caption separates the file name from the app name.
const hintText = "· Press Esc to exit."

// Window geometry. The rows stack from the top; the version label, the Esc
// hint and the buttons share the bottom bar. layoutChildren is the single owner
// of these, so the Copy button's centre is always (W-margin-btnW/2,
// H-margin-btnH/2) in client coordinates, with Settings and Show unset each one
// button-width plus btnGap further left, and iso3200.net… one more — wine-check.sh
// derives its clicks from that. A row with choices is followed by its radio
// buttons, radioH+radioGap each, which push the rows below it down.
const (
	margin    = 8  // window edge padding, also the gap above the bottom bar
	rowH      = 24 // height of one checkbox+edit row
	rowGap    = 4  // vertical space between rows
	checkW    = 20 // checkbox column width (glyph only, no label)
	checkGap  = 4  // space between the checkbox and its edit
	btnW      = 90
	btnH      = 28
	btnGap    = 8   // between the bottom-bar buttons
	footerGap = 4   // between the version label and the hint beside it
	winW      = 700 // default (and minimum) window width: four buttons and the footer
	radioH    = 20  // one choice's radio button
	radioGap  = 2   // between radio buttons, and after the last

	// Fallback widths for the two bottom-bar labels, used only when the text
	// cannot be measured (see footerWidths). Generous rather than exact: an
	// over-wide static clips nothing, it just spaces the hint further out.
	defaultVerW  = 130
	defaultHintW = 130
)

// Measured widths of the two bottom-bar labels, filled once in onCreate. They
// are measured rather than fixed because the pair reads as a single sentence:
// a column wide enough for the longest version string anyone might reach would
// leave a gap in the middle of it.
var verW, hintW int32 = defaultVerW, defaultHintW

// Present shows the editable window, one row per line, and copies the checked
// lines to the clipboard on open when req.CopyOnOpen is set. It returns after
// the window is closed (Esc or the close box); an error means the window could
// not be created, in which case the caller surfaces it via ShowError.
func Present(r Request) error {
	runtime.LockOSThread() // Win32 UI is thread-affine: keep the loop on one thread.
	defer runtime.UnlockOSThread()

	req = r
	showUnset = false
	copied = false
	titleTextPtr = mustUTF16Ptr(req.FileName + " · " + appName)
	footerTextPtr = mustUTF16Ptr(appName + " " + req.Version)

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
	if req.CopyOnOpen {
		copyOut()
	}

	procShowWindow.Call(uintptr(mainHwnd), swShow)
	procUpdateWindow.Call(uintptr(mainHwnd))
	if h := firstVisibleEdit(); h != 0 {
		procSetFocus.Call(uintptr(h)) // land the caret in the first line
	}
	runMessageLoop()
	return nil
}

// firstVisibleEdit returns the edit of the first row on screen, or 0 when the
// photograph yielded nothing at all and every row is unset and hidden.
func firstVisibleEdit() windows.HWND {
	for _, r := range rows {
		if r.shown() {
			return r.edit
		}
	}
	return 0
}

// ShowError displays a modal error MessageBox. Used both for the invocation
// contract ("Select exactly one JPEG.") and for read/parse failures — under
// -H=windowsgui there is no console, so a dialog is the only visible channel.
func ShowError(msg string) { messageBox(msg, appName, mbIconError|mbOK) }

// Info displays a modal informational MessageBox (install/uninstall confirmation
// — again, the only visible channel under -H=windowsgui).
func Info(msg string) { messageBox(msg, appName, mbIconInfo|mbOK) }

// Confirm asks a yes/no question and reports whether the answer was yes. It
// backs the one question the app asks unprompted — the offer, on a bare
// double-click of an unregistered exe, to add itself to the right-click menu —
// so the default is deliberately the safe one: anything other than a deliberate
// Yes (including a box that could not be shown at all) is No.
func Confirm(msg string) bool {
	return messageBoxResult(msg, appName, mbIconQuestion|mbYesNo|mbDefButton1) == idYes
}

// ConfirmNo asks a yes/no question whose default button is No: Enter, or a box
// that could not be shown, leaves the answer at no. It is for a question where
// yes keeps something that would be better gone if nobody decided — the
// uninstaller's "keep your iso3200.net key?".
func ConfirmNo(msg string) bool {
	return messageBoxResult(msg, appName, mbIconQuestion|mbYesNo|mbDefButton2) == idYes
}

// PickFile shows the standard Open dialog scoped to JPEGs and returns the chosen
// path. An empty path with a nil error means the user cancelled, which is a
// normal way to leave the dialog and not a failure to report.
//
// This is what a double-click on the exe leads to. Launched from Explorer's
// context menu the app is handed a path and never comes here; launched on its
// own it has to ask, and asking with the OS file chooser is both the least
// surprising thing and the only one that reaches files the app has no other way
// of knowing about.
func PickFile() (string, error) { return pickFile("Choose a JPEG — " + appName), nil }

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
// visible row. Its WM_CREATE handler builds the child controls, so on return
// mainHwnd and rows are populated.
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

// contentHeight is the height the rows on screen take: every line the renderer
// filled, every line with a question and its radio buttons, plus the unset ones
// once they are revealed. It reads the request rather than rows, so it answers
// correctly before WM_CREATE has built them — which is when the window's
// initial size is computed. A row whose question was answered keeps its radios,
// so its height does not change with the answer.
func contentHeight() int32 {
	var h int32
	for _, l := range req.Lines {
		if !l.Unset || showUnset || len(l.Choices) > 0 {
			h += rowH + rowGap + int32(len(l.Choices))*(radioH+radioGap)
		}
	}
	return h
}

// hasUnset reports whether any line was left unset, i.e. whether the "Show
// unset" button has anything to reveal. No button when there is nothing behind
// it — every section of this photograph rendered.
func hasUnset() bool {
	for _, l := range req.Lines {
		if l.Unset {
			return true
		}
	}
	return false
}

// clientHeight returns the client height needed for the rows plus the bottom bar.
func clientHeight() int32 {
	return margin + contentHeight() + margin + btnH + margin
}

// windowSize returns the outer window size holding every visible row: the
// client size grown by the caption and borders via AdjustWindowRect, so the
// rows are never clipped by the frame. It is also the minimum size (see
// clampMinSize) — there is no scrolling, so the window must not shrink below
// its content.
func windowSize() (int32, int32) {
	rc := rect{right: winW, bottom: clientHeight()}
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
		return ctlColorStatic(wParam, lParam)
	case wmCtlColorEdit:
		return ctlColorEdit(wParam, lParam)
	case wmCommand:
		switch id := loWord(wParam); {
		case id == idCopy:
			copyOut()
		case id == idSettings:
			openSettings()
		case id == idShowUnset:
			toggleUnset(windows.HWND(hwnd))
		case id == idAccount:
			accountDialog()
		case isRowCheckID(id):
			onRowToggled(int(id) - idCheckBase)
		case id >= idRadioBase:
			i, j := int(id-idRadioBase)/radioStride, int(id-idRadioBase)%radioStride
			onPick(i, j)
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return ret
}

// onCreate builds one checkbox+edit row per line plus the bottom bar — the
// version label, the Esc hint, and the Copy / Settings / Show unset buttons —
// applies the GUI font, and lays them out.
func onCreate(hwnd windows.HWND) {
	font, _, _ := procGetStockObject.Call(defaultGUIFont)
	guiFont = font

	// Before the rows: each registers its tooltip as it is built.
	tipHwnd = createTooltip(hwnd)

	buildRows(hwnd)

	copyHwnd = createButton(hwnd, copyLabelPtr, idCopy, bsDefPushButton)

	// Settings, beside Copy — only when the caller supplied an action for it.
	if req.Settings != nil {
		settingsHwnd = createButton(hwnd, settingsLabel, idSettings, 0)
	}
	// Show unset, left of those — only when some line was left unset.
	if hasUnset() {
		unsetHwnd = createButton(hwnd, showUnsetPtr, idShowUnset, 0)
	}
	// iso3200.net…, leftmost — only when the caller can sign in at all.
	if req.Account != nil {
		acctBtnHwnd = createButton(hwnd, accountLabelPtr, idAccount, 0)
	}

	// Version label in the bottom-left with the Esc hint beside it, both
	// vertically centred (SS_CENTERIMAGE) so they line up with the buttons
	// opposite them.
	verHwnd = createStatic(hwnd, footerTextPtr, idVer)
	hintHwnd = createStatic(hwnd, hintTextPtr, idHint)
	measureFooter(hwnd)

	layoutChildren(hwnd)
}

// buildRows creates every line's controls, in order.
func buildRows(hwnd windows.HWND) {
	rows = make([]row, 0, len(req.Lines))
	for i, line := range req.Lines {
		rows = append(rows, createRow(hwnd, i, line))
	}
}

// rebuild replaces the rows with lines — the photograph read again after the
// iso3200.net dialog changed the collection, so that a lens it now settles
// stops being asked about. Text typed into the old rows is lost, which is the
// price of re-reading; the dialog is not something one opens mid-edit.
func rebuild(lines []Line) {
	for _, r := range rows {
		for _, h := range append([]windows.HWND{r.check, r.edit}, r.radios...) {
			procDestroyWindow.Call(uintptr(h))
		}
	}
	// The tooltip control holds a tool per destroyed control; a fresh one is
	// simpler than deleting each.
	procDestroyWindow.Call(uintptr(tipHwnd))
	tipHwnd = createTooltip(mainHwnd)

	req.Lines = lines
	buildRows(mainHwnd)
	if hasUnset() && unsetHwnd == 0 {
		unsetHwnd = createButton(mainHwnd, showUnsetPtr, idShowUnset, 0)
	}
	resizeToContent(mainHwnd)
	if copied {
		copyOut()
	}
}

// createButton makes a bottom-bar push button; style adds to the common set.
func createButton(hwnd windows.HWND, label *uint16, id uintptr, style uintptr) windows.HWND {
	h, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(buttonClass)),
		uintptr(unsafe.Pointer(label)),
		wsChild|wsVisible|wsTabStop|style,
		0, 0, 0, 0,
		uintptr(hwnd), id, uintptr(hInstance), 0,
	)
	procSendMessageW.Call(h, wmSetFont, guiFont, 1)
	return windows.HWND(h)
}

// createStatic makes a bottom-bar text label.
func createStatic(hwnd windows.HWND, text *uint16, id uintptr) windows.HWND {
	h, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(staticClass)),
		uintptr(unsafe.Pointer(text)),
		wsChild|wsVisible|ssLeft|ssCenterImage,
		0, 0, 0, 0,
		uintptr(hwnd), id, uintptr(hInstance), 0,
	)
	procSendMessageW.Call(h, wmSetFont, guiFont, 1)
	return windows.HWND(h)
}

// measureFooter sizes the two bottom-bar labels to their own text, so the hint
// sits directly after the version rather than at a fixed column — the two are
// one sentence, and a gap in the middle of it was what "Esc to close" looked
// like through 0.7.0. An unmeasurable string keeps the fallback width.
func measureFooter(hwnd windows.HWND) {
	verW, hintW = defaultVerW, defaultHintW
	if w := textWidth(hwnd, appName+" "+req.Version); w > 0 {
		verW = w
	}
	if w := textWidth(hwnd, hintText); w > 0 {
		hintW = w
	}
}

// createRow builds the i-th line's include checkbox and its single-line edit.
// An unset line's controls are created hidden — "Show unset" reveals them — and
// its checkbox starts clear whatever the section's checked_by_default says:
// there is nothing in the line to include yet.
func createRow(hwnd windows.HWND, i int, line Line) row {
	visible := uintptr(0)
	if !line.Unset || showUnset || len(line.Choices) > 0 {
		visible = wsVisible
	}

	check, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(buttonClass)),
		uintptr(unsafe.Pointer(emptyTextPtr)),
		wsChild|visible|wsTabStop|bsAutoCheckbox,
		0, 0, 0, 0,
		uintptr(hwnd), uintptr(idCheckBase+i), uintptr(hInstance), 0,
	)
	if line.Checked && !line.Unset {
		procSendMessageW.Call(check, bmSetCheck, bstChecked, 0)
	}
	procSendMessageW.Call(check, wmSetFont, guiFont, 1)

	edit, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(editClassPtr)),
		uintptr(unsafe.Pointer(mustUTF16Ptr(line.Text))),
		wsChild|visible|wsTabStop|wsBorder|esAutoHScroll,
		0, 0, 0, 0,
		uintptr(hwnd), uintptr(idEditBase+i), uintptr(hInstance), 0,
	)
	procSendMessageW.Call(edit, wmSetFont, guiFont, 1)

	r := row{check: windows.HWND(check), edit: windows.HWND(edit), unset: line.Unset, choices: line.Choices}
	if line.Unset {
		r.placeholder = line.Text
	}

	// The question, if there is one: a radio button per choice, none selected.
	// Plain BS_RADIOBUTTON rather than the auto kind, so onPick alone decides
	// what is selected and no group boundary has to be right for it.
	for j, c := range line.Choices {
		if j >= radioStride {
			break
		}
		h, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(buttonClass)),
			uintptr(unsafe.Pointer(mustUTF16Ptr(c.Label))),
			wsChild|visible|wsTabStop|bsRadioButton,
			0, 0, 0, 0,
			uintptr(hwnd), uintptr(idRadioBase+i*radioStride+j), uintptr(hInstance), 0,
		)
		procSendMessageW.Call(h, wmSetFont, guiFont, 1)
		addTooltip(tipHwnd, hwnd, windows.HWND(h), radioTipPtr)
		r.radios = append(r.radios, windows.HWND(h))
	}

	// The section's name in plain words, on both halves of the row, so hovering
	// anywhere along it answers "what is 🔬?" — and, on a revealed unset row,
	// "what is this empty box for?", which is the harder question of the two.
	if line.Tooltip != "" {
		if tip, err := windows.UTF16PtrFromString(line.Tooltip); err == nil {
			r.tip = tip
			addTooltip(tipHwnd, hwnd, r.check, tip)
			addTooltip(tipHwnd, hwnd, r.edit, tip)
		}
	}
	return r
}

// openSettings runs the caller's settings action and reports a failure where
// the user can see it. Under -H=windowsgui a dialog is the only channel there
// is, and the caller's error text is written to be read by a person (it names
// the file it could not open).
func openSettings() {
	if req.Settings == nil {
		return
	}
	if err := req.Settings(); err != nil {
		ShowError(err.Error())
	}
}

// toggleUnset shows or hides the rows for sections the photograph left empty,
// re-labels the button, and grows or shrinks the window to match. Only the
// height changes: a window the user widened stays as wide as they made it.
func toggleUnset(hwnd windows.HWND) {
	showUnset = !showUnset
	cmd := uintptr(swHide)
	label := showUnsetPtr
	if showUnset {
		cmd = swShowNA // reveal without stealing focus from the row being edited
		label = hideUnsetPtr
	}
	for _, r := range rows {
		if !r.unset || len(r.choices) > 0 {
			continue // filled rows, and rows asking a question, stay put
		}
		procShowWindow.Call(uintptr(r.check), cmd)
		procShowWindow.Call(uintptr(r.edit), cmd)
	}
	procSetWindowTextW.Call(uintptr(unsetHwnd), uintptr(unsafe.Pointer(label)))
	resizeToContent(hwnd)
	if copied {
		copyOut() // hidden rows are not copied, so the clipboard follows the view
	}
}

// resizeToContent grows or shrinks the window to the height its visible rows
// need, leaving its width and position alone (the user's, not ours).
func resizeToContent(hwnd windows.HWND) {
	var rc rect
	if r, _, _ := procGetWindowRect.Call(
		uintptr(hwnd), uintptr(unsafe.Pointer(&rc)),
	); r == 0 {
		return
	}
	_, h := windowSize()
	procSetWindowPos.Call(
		uintptr(hwnd), 0, 0, 0,
		uintptr(rc.right-rc.left), uintptr(h),
		swpNoMove|swpNoZOrder,
	)
	layoutChildren(hwnd) // WM_SIZE covers the usual case; this covers "no change"
}

// onRowToggled reacts to an include checkbox: repaint the row (an unchecked
// line's text goes grey) and keep the clipboard in step, but only if something
// has been copied already — with copy_on_open off, a toggle is still part of
// deciding what to copy, not the decision to copy.
func onRowToggled(i int) {
	if i >= 0 && i < len(rows) {
		procInvalidateRect.Call(uintptr(rows[i].edit), 0, 1)
	}
	if copied {
		copyOut()
	}
}

// onPick answers a row's question: select the radio, put the chosen choice's row
// text in the edit, include the row, and tell the caller, who remembers the
// lens or body as one the photographer owns. A pick is a decision about the clipboard
// as much as a tick is, so it re-copies on the same terms as onRowToggled.
// The radios stay, so a wrong click is one more click to undo.
func onPick(i, j int) {
	if i < 0 || i >= len(rows) || j < 0 || j >= len(rows[i].choices) {
		return
	}
	r := &rows[i]
	for k, h := range r.radios {
		state := uintptr(bstUnchecked)
		if k == j {
			state = bstChecked
		}
		procSendMessageW.Call(uintptr(h), bmSetCheck, state, 0)
	}
	c := r.choices[j]
	setText(r.edit, c.Text)
	r.unset = false // it holds an answer now, not just its label
	procSendMessageW.Call(uintptr(r.check), bmSetCheck, bstChecked, 0)
	procInvalidateRect.Call(uintptr(r.edit), 0, 1)
	if req.Picked != nil {
		if err := req.Picked(c.Key); err != nil {
			ShowError("Your pick couldn't be remembered for next time:\n" + err.Error())
		}
	}
	if copied {
		copyOut()
	}
}

// copyOut puts the current selection on the clipboard and remembers that
// something is there. Best-effort: a clipboard momentarily held by another app
// leaves the window untouched and the Copy button to try again.
func copyOut() {
	if err := clipboardSetText(outputText()); err == nil {
		copied = true
	}
}

// isRowCheckID reports whether a WM_COMMAND id belongs to a row checkbox.
func isRowCheckID(id uint16) bool {
	return id >= idCheckBase && int(id) < idCheckBase+len(rows)
}

// layoutChildren stacks the visible rows from the top and fills the bottom bar:
// the version label and the Esc hint on the left, the buttons on the right.
// Re-run on every WM_SIZE so the window stays usable when resized; the rows keep
// their height and only the edits stretch.
func layoutChildren(hwnd windows.HWND) {
	var rc rect
	procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	w, h := rc.right, rc.bottom

	editX := int32(margin + checkW + checkGap)
	editW := w - editX - margin
	if editW < 40 {
		editW = 40
	}
	y := int32(margin)
	for _, r := range rows {
		if !r.shown() {
			continue
		}
		moveWindow(r.check, margin, y, checkW, rowH)
		moveWindow(r.edit, editX, y, editW, rowH)
		y += rowH + rowGap
		for _, h := range r.radios {
			moveWindow(h, editX+4, y, editW-4, radioH)
			y += radioH + radioGap
		}
	}

	barY := h - margin - btnH
	moveWindow(verHwnd, margin, barY, verW, btnH)
	moveWindow(hintHwnd, margin+verW+footerGap, barY, hintW, btnH)
	moveWindow(copyHwnd, w-margin-btnW, barY, btnW, btnH)
	moveWindow(settingsHwnd, w-margin-2*btnW-btnGap, barY, btnW, btnH)
	moveWindow(unsetHwnd, w-margin-3*btnW-2*btnGap, barY, btnW, btnH)
	moveWindow(acctBtnHwnd, w-margin-4*btnW-3*btnGap, barY, btnW, btnH)
}

// clampMinSize answers WM_GETMINMAXINFO with the size that shows every visible
// row, so the window cannot be dragged smaller than its contents (there is no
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

// ctlColorStatic answers WM_CTLCOLORSTATIC for the two bottom-bar labels and the
// row checkboxes, which ask their parent how to paint their background. Left to
// DefWindowProc they get COLOR_BTNFACE — the dialog face — and show as light
// grey patches on this window, whose class brush is COLOR_WINDOW (white on the
// default theme). Painting them in the window colours instead makes the window
// one flat surface. The Esc hint is deliberately the exception: it is a note
// about the window rather than part of the metadata, so it is drawn in the
// system's grey text colour.
func ctlColorStatic(hdc, child uintptr) uintptr {
	if child == uintptr(hintHwnd) {
		return paintControl(hdc, colorGrayText)
	}
	return paintControl(hdc, colorWindowText)
}

// ctlColorEdit answers WM_CTLCOLOREDIT: an unchecked row's text is drawn in the
// system grey, so what is and is not going to the clipboard is visible at a
// glance rather than only in the checkbox column. An unset row is unchecked
// until the user ticks it, so its label greys out the same way.
func ctlColorEdit(hdc, child uintptr) uintptr {
	color := uintptr(colorWindowText)
	for _, r := range rows {
		if uintptr(r.edit) == child && !isChecked(r.check) {
			color = colorGrayText
			break
		}
	}
	return paintControl(hdc, color)
}

// paintControl sets a child control's text and background colours and returns
// the background brush the WM_CTLCOLOR* messages ask for. The brush is
// GetSysColorBrush's system-owned one, which must not be deleted.
func paintControl(hdc, textColor uintptr) uintptr {
	if windowBrush == 0 {
		windowBrush, _, _ = procGetSysColorBrush.Call(colorWindow)
	}
	bg, _, _ := procGetSysColor.Call(colorWindow)
	fg, _, _ := procGetSysColor.Call(textColor)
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
// renderer applies to empty sections. So is a ticked unset row still holding
// nothing but its label: a "🧪: " with no lab after it is the empty section the
// renderer would have dropped — and so is any unset row while it is hidden,
// because a line the window is not showing is not one the user is copying.
func outputText() string {
	var out []string
	for _, r := range rows {
		if !r.shown() {
			continue
		}
		if !isChecked(r.check) {
			continue
		}
		text := controlText(r.edit)
		if r.unset && strings.TrimSpace(text) == strings.TrimSpace(r.placeholder) {
			continue
		}
		out = append(out, text)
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
// checkbox — without which the checkboxes would be mouse-only.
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
