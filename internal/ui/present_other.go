// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build !windows

package ui

import (
	"fmt"
	"os"
	"os/exec"
)

// Present prints the formatted block to stdout, headed by the "<file> ·
// ContextEXIF" title the Windows window shows in its caption. This is the
// development/CLI fallback for non-Windows platforms — the native window (with
// its per-line include checkboxes and edit boxes) and the clipboard integration
// are Windows-only in v1, so every line is printed. Returns nil always.
//
// settings is accepted and ignored: there is no window here to put a button on,
// and printing a block is not an interaction the user can act on. The parameter
// exists so the two builds share one call in cmd.
func Present(fileName, version, text string, settings func() error) error {
	fmt.Fprintf(os.Stdout, "%s · ContextEXIF (%s)\n\n%s\n", fileName, version, text)
	return nil
}

// OpenInEditor opens a file with the desktop's handler, the non-Windows
// counterpart of ShellExecute. xdg-open is the portable spelling on the Linux
// desktops this would run on; anything else is reported rather than guessed at.
func OpenInEditor(path string) error {
	cmd := exec.Command("xdg-open", path)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not open %s: %w", path, err)
	}
	return cmd.Process.Release()
}

// ShowError prints msg to stderr.
func ShowError(msg string) {
	fmt.Fprintln(os.Stderr, "contextexif: "+msg)
}

// Info prints msg to stdout — the development/CLI counterpart of the Windows
// informational MessageBox (install/uninstall confirmation).
func Info(msg string) {
	fmt.Fprintln(os.Stdout, "contextexif: "+msg)
}
