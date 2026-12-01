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
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")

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
	procGetWindowRect        = user32.NewProc("GetWindowRect")
	procSetWindowPos         = user32.NewProc("SetWindowPos")
	procSetWindowTextW       = user32.NewProc("SetWindowTextW")
	procInvalidateRect       = user32.NewProc("InvalidateRect")
	procSetFocus             = user32.NewProc("SetFocus")
	procIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	procAdjustWindowRect     = user32.NewProc("AdjustWindowRect")
	procAdjustWindowRectEx   = user32.NewProc("AdjustWindowRectEx")
	procLoadCursorW          = user32.NewProc("LoadCursorW")
	procGetSysColor          = user32.NewProc("GetSysColor")
	procGetSysColorBrush     = user32.NewProc("GetSysColorBrush")
	procGetDC                = user32.NewProc("GetDC")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procOpenClipboard        = user32.NewProc("OpenClipboard")
	procEmptyClipboard       = user32.NewProc("EmptyClipboard")
	procSetClipboardData     = user32.NewProc("SetClipboardData")
	procCloseClipboard       = user32.NewProc("CloseClipboard")
	procEnableWindow         = user32.NewProc("EnableWindow")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")

	procGetStockObject        = gdi32.NewProc("GetStockObject")
	procSelectObject          = gdi32.NewProc("SelectObject")
	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")

	// The tooltip control lives in comctl32, the one common control this
	// window uses. InitCommonControls only has to load and register the
	// classes — the tooltip is created like any other window afterwards.
	procInitCommonControls = comctl32.NewProc("InitCommonControls")

	procShellExecuteW = shell32.NewProc("ShellExecuteW")

	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procSetBkColor       = gdi32.NewProc("SetBkColor")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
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

	// The same question from an EDIT control, which is where an unchecked
	// line's text is greyed out.
	wmCtlColorEdit = 0x0133

	// Tooltip control (comctl32). TTS_ALWAYSTIP shows the tip even when the
	// window is not the active one — a hover is a question about the line
	// whether or not the window has focus. TTS_NOPREFIX stops an "&" in a
	// configured label being eaten as an accelerator marker.
	ttsAlwaysTip = 0x01
	ttsNoPrefix  = 0x02

	// TTF_IDISHWND identifies a tool by its window handle rather than by an id
	// of our own; TTF_SUBCLASS has the tooltip subclass that window and pick up
	// its mouse messages itself, which is what saves the message loop from
	// relaying every mouse move (TTM_RELAYEVENT) by hand.
	ttfIDIsHwnd = 0x0001
	ttfSubclass = 0x0010

	ttmAddToolW = 0x0432 // WM_USER + 50

	wsPopup      = 0x80000000
	cwUseDefault = 0x80000000 // read back as the int32 CW_USEDEFAULT

	swHide       = 0
	swShowNormal = 1
	swShow       = 5
	swShowNA     = 8 // show without activating: revealing the unset rows must
	//                  not pull focus out of the row being edited

	// SetWindowPos flags: change the size only, leaving position and Z order.
	swpNoZOrder = 0x0004
	swpNoMove   = 0x0002

	// ShellExecute reports success as a value *above* 32; anything at or below
	// is an error code (SE_ERR_NOASSOC = 31 when nothing is registered to open
	// the file type, which is the likely outcome for a .toml).
	shellExecOK     = 32
	vkEscape        = 0x1B
	cfUnicodeText   = 13
	gmemMoveable    = 0x0002
	colorWindow     = 5
	colorWindowText = 8
	colorGrayText   = 17
	idcArrow        = 32512
	defaultGUIFont  = 17
	smCxScreen      = 0
	smCyScreen      = 1

	mbOK           = 0x0000
	mbIconError    = 0x0010
	mbIconQuestion = 0x0020
	mbIconInfo     = 0x0040
	mbYesNo        = 0x0004
	mbDefButton1   = 0x0000
	mbDefButton2   = 0x0100
	idYes          = 6

	// GetOpenFileName flags. FILEMUSTEXIST/PATHMUSTEXIST keep the dialog from
	// returning something we would only fail to open; EXPLORER asks for the
	// modern dialog rather than the Windows 3.1 one; HIDEREADONLY drops a
	// checkbox that means nothing here; NOCHANGEDIR stops the dialog moving
	// the process working directory, which would otherwise be a surprise for
	// anything relative that runs afterwards.
	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnExplorer      = 0x00080000
	ofnHideReadOnly  = 0x00000004
	ofnNoChangeDir   = 0x00000008

	// Child-control identifiers, delivered in WM_COMMAND's low word. The row
	// controls take a block each, indexed by line: idCheckBase+i is the i-th
	// line's include checkbox, idEditBase+i its edit.
	idCopy      = 1002
	idVer       = 1003
	idSettings  = 1004
	idShowUnset = 1005
	idHint      = 1006
	idAccount   = 1007
	idCheckBase = 2000
	idEditBase  = 3000

	// idRadioBase+i*radioStride+j is the i-th line's j-th choice.
	idRadioBase = 4000
	radioStride = 16

	// The iso3200.net dialog's controls. idOK and idCancel are the ids
	// IsDialogMessage sends for Enter and Esc, which is what makes the dialog
	// answer them without a dialog template.
	idOK         = 1
	idCancel     = 2
	idAcctText   = 5001
	idAcctKeyLbl = 5002
	idAcctKey    = 5003
	idAcctPage   = 5004
	idAcctStatus = 5005
	idAcctSync   = 5006
	idAcctLogout = 5007

	// The rest of what the dialog needs.
	wsCaption         = 0x00C00000
	wsSysMenu         = 0x00080000
	wsExDlgModalFrame = 0x00000001
	wsExClientEdge    = 0x00000200
	esPassword        = 0x0020
	ssNoPrefix        = 0x0080
	bsRadioButton     = 0x0004 // a radio the window checks itself (see onPick)
	bstUnchecked      = 0
	wmClose           = 0x0010
	wmAccount         = 0x8001 // WM_APP+1: a dialog call finished off-thread
	colorBtnFace      = 15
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

// toolInfoW mirrors Win32 TTTOOLINFOW *without* its trailing lpReserved field.
// That is deliberate: the shorter form is the documented-compatible
// TTTOOLINFO_V2_SIZE, accepted by every comctl32 from 4.70 on, whereas the full
// v6 size is rejected by the v5 comctl32 a binary without an application
// manifest — this one — actually gets.
type toolInfoW struct {
	cbSize   uint32
	uFlags   uint32
	hwnd     windows.HWND
	uID      uintptr
	rect     rect
	hinst    windows.Handle
	lpszText *uint16
	lParam   uintptr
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
	_ = messageBoxResult(text, caption, flags)
}

// messageBoxResult is messageBox for the boxes with more than one button: it
// returns the ID of the one pressed (idYes and friends), or 0 if the box could
// not be shown — which callers must read as "the user did not say yes", since
// a dialog nobody saw cannot have been agreed to.
func messageBoxResult(text, caption string, flags uint32) int32 {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}
	c := mustUTF16Ptr(caption)
	id, err := windows.MessageBox(0, t, c, flags)
	if err != nil {
		return 0
	}
	return id
}

// openFileNameW is OPENFILENAMEW. The field order and types are the struct's
// binary layout — Win32 reads it by offset — and the padding C inserts between
// a DWORD and the pointer after it is exactly what Go inserts too, which is why
// lStructSize can be unsafe.Sizeof and not a hand-counted number.
type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         windows.HWND
	hInstance         windows.Handle
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// filterList builds the NUL-separated, double-NUL-terminated string
// GetOpenFileName wants for its file-type dropdown: label, pattern, label,
// pattern, .... It cannot be a Go string converted in the usual way, because
// UTF16PtrFromString rejects the interior NULs that are the format's whole
// structure.
func filterList(parts ...string) []uint16 {
	var out []uint16
	for _, part := range parts {
		encoded, err := windows.UTF16FromString(part)
		if err != nil {
			continue
		}
		out = append(out, encoded...) // UTF16FromString already NUL-terminates
	}
	return append(out, 0)
}

// pickFile shows the standard "Open" dialog scoped to JPEGs and returns the
// chosen path, or "" if the user cancelled. A cancelled dialog is not an error:
// it is the answer "never mind", and the caller exits quietly on it.
func pickFile(title string) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	filter := filterList("JPEG images", "*.jpg;*.jpeg", "All files", "*.*")

	ofn := openFileNameW{
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   mustUTF16Ptr(title),
		flags:        ofnFileMustExist | ofnPathMustExist | ofnExplorer | ofnHideReadOnly | ofnNoChangeDir,
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))

	ok, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filter)
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// OpenInEditor opens the settings file in editor, or in Notepad when editor is
// empty.
//
// Handing the .toml to the shell and letting the association decide — the
// obvious thing, and what this did through 0.6.0 — is wrong on a stock Windows
// box: nothing is registered for .toml, so instead of an editor the user gets
// "How do you want to open this file?" and a list of every app on the machine.
// A settings button that answers with a puzzle is worse than no button. Notepad
// opens any text file and is on every Windows install, so it is what the button
// runs; anyone who prefers a real TOML editor names it in the config
// (settings_editor), which is both the escape hatch and self-documenting, since
// the key sits in the very file the button opens.
//
// If the named editor will not start, Notepad is still tried — a typo in the
// setting must not lock the user out of the file that holds it. If even Notepad
// will not start, the caller is told, since knowing where the file is beats not
// opening it.
func OpenInEditor(path, editor string) error {
	// The path is quoted: it lands in %APPDATA%, which on a machine whose
	// account name has a space in it ("C:\Users\Neven Falica\...") would
	// otherwise reach the editor as two arguments and open neither.
	args, err := windows.UTF16PtrFromString(`"` + path + `"`)
	if err != nil {
		return err
	}
	defer runtime.KeepAlive(args)

	if editor != "" {
		exe, err := windows.UTF16PtrFromString(editor)
		if err != nil {
			return err
		}
		r, _, _ := procShellExecuteW.Call(
			0,
			uintptr(unsafe.Pointer(verbOpenPtr)),
			uintptr(unsafe.Pointer(exe)),
			uintptr(unsafe.Pointer(args)),
			0, swShowNormal,
		)
		runtime.KeepAlive(exe)
		if r > shellExecOK {
			return nil
		}
	}

	if r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbOpenPtr)),
		uintptr(unsafe.Pointer(notepadPtr)),
		uintptr(unsafe.Pointer(args)),
		0, swShowNormal,
	); r > shellExecOK {
		return nil
	}
	return errors.New("ui: Notepad would not open it")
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

// textWidth measures s in the window's GUI font, in pixels, so the bottom-bar
// labels can be placed next to each other rather than in columns wide enough
// for the longest string anyone might configure. Returns 0 when the device
// context or the measurement is unavailable; callers fall back to a constant.
func textWidth(hwnd windows.HWND, s string) int32 {
	if s == "" {
		return 0
	}
	hdc, _, _ := procGetDC.Call(uintptr(hwnd))
	if hdc == 0 {
		return 0
	}
	defer procReleaseDC.Call(uintptr(hwnd), hdc)

	if guiFont != 0 {
		prev, _, _ := procSelectObject.Call(hdc, guiFont)
		defer procSelectObject.Call(hdc, prev)
	}

	u16, err := windows.UTF16FromString(s)
	if err != nil {
		return 0
	}
	var size point // SIZE has the same shape as POINT: two LONGs.
	r, _, _ := procGetTextExtentPoint32W.Call(
		hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1), // the count excludes the terminating NUL
		uintptr(unsafe.Pointer(&size)),
	)
	runtime.KeepAlive(u16)
	if r == 0 {
		return 0
	}
	return size.x
}

// createTooltip makes the window's one tooltip control, the thing every row's
// tool is registered with. Returns 0 if comctl32 will not produce one, which
// costs the tooltips and nothing else.
func createTooltip(parent windows.HWND) windows.HWND {
	procInitCommonControls.Call()
	h, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(tooltipClassPtr)),
		0,
		wsPopup|ttsAlwaysTip|ttsNoPrefix,
		cwUseDefault, cwUseDefault, cwUseDefault, cwUseDefault,
		uintptr(parent), 0, uintptr(hInstance), 0,
	)
	return windows.HWND(h)
}

// addTooltip registers one control as a tool of the tooltip window. The text
// pointer is *not* copied by the control — TTM_ADDTOOL keeps the pointer — so
// the caller must keep the buffer alive for as long as the window is up; the
// row that owns the control holds it.
func addTooltip(tip, parent, control windows.HWND, text *uint16) {
	if tip == 0 || control == 0 || text == nil {
		return
	}
	ti := toolInfoW{
		uFlags:   ttfIDIsHwnd | ttfSubclass,
		hwnd:     parent,
		uID:      uintptr(control),
		lpszText: text,
	}
	ti.cbSize = uint32(unsafe.Sizeof(ti))
	procSendMessageW.Call(
		uintptr(tip), ttmAddToolW, 0, uintptr(unsafe.Pointer(&ti)),
	)
	runtime.KeepAlive(ti)
}
