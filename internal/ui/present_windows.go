// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build windows

package ui

import "errors"

// errNotImplemented marks the Windows UI as scaffolded but not yet built.
var errNotImplemented = errors.New("ui: Windows editable window not yet implemented")

// Present shows the editable window and copies text to the clipboard on open.
//
// SCAFFOLD STUB — not yet implemented. Build a native Win32 window with only the
// standard library + golang.org/x/sys/windows (no cgo, so the binary stays one
// self-contained file, linked with -H=windowsgui — no console flash):
//   - Register a window class and CreateWindowEx a small dialog-style window.
//   - Child controls: a multiline, vertical-scroll EDIT ("EDIT" class,
//     ES_MULTILINE|ES_AUTOVSCROLL|WS_VSCROLL) pre-filled with text, and a
//     "Copy" BUTTON.
//   - Copy text to the clipboard immediately on open: OpenClipboard,
//     EmptyClipboard, SetClipboardData(CF_UNICODETEXT, GlobalAlloc'd UTF-16),
//     CloseClipboard. Convert with syscall.UTF16FromString.
//   - "Copy" re-reads the EDIT via WM_GETTEXT and re-copies that (the edits).
//   - Esc / close exits; nothing is written back to the file.
func Present(text string) error {
	_ = text
	return errNotImplemented
}

// ShowError displays a modal message box (MessageBoxW, MB_ICONERROR).
//
// SCAFFOLD STUB — not yet implemented.
func ShowError(msg string) {
	_ = msg
}
