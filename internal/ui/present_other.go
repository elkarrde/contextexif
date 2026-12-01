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
	"strings"
)

// Present prints the formatted block to stdout, headed by the "<file> ·
// ContextEXIF" title the Windows window shows in its caption. This is the
// development/CLI fallback for non-Windows platforms — the native window (with
// its per-line include checkboxes and edit boxes) and the clipboard integration
// are Windows-only in v1.
//
// Only the checked lines go to stdout: they are what the window would put on
// the clipboard, and wine-check.sh diffs this output against the Windows
// build's clipboard, so the two must mean the same thing — which is also why
// the sections the photograph left unset (the ones the window offers behind
// "Show unset") are listed on *stderr* instead. They are useful to see while
// developing; they are not part of the block. CopyOnOpen is irrelevant with no
// clipboard to protect, and req.Settings has no button here to sit on.
func Present(req Request) error {
	fmt.Fprintf(os.Stdout, "%s · ContextEXIF (%s)\n\n%s\n", req.FileName, req.Version, req.Text())

	var unset []string
	for _, l := range req.Lines {
		if l.Unset {
			// The label without its separator: "🔭", not "🔭: ".
			unset = append(unset, strings.TrimRight(strings.TrimSpace(l.Text), ":"))
		}
	}
	if len(unset) > 0 {
		fmt.Fprintf(os.Stderr, "unset: %s\n", strings.Join(unset, " "))
	}
	// The window's questions, on stderr for the same reason: the block on
	// stdout is what a Windows window copies before anyone picks.
	for _, l := range req.Lines {
		if len(l.Choices) == 0 {
			continue
		}
		var labels []string
		for _, c := range l.Choices {
			labels = append(labels, c.Label)
		}
		label := strings.TrimSpace(strings.SplitN(l.Text, ":", 2)[0])
		fmt.Fprintf(os.Stderr, "asks %s: %s\n", label, strings.Join(labels, " | "))
	}
	return nil
}

// OpenInEditor opens a file in the configured editor, or with the desktop's
// handler — the non-Windows counterpart of ShellExecute. xdg-open is the
// portable spelling on the Linux desktops this would run on; anything else is
// reported rather than guessed at.
func OpenInEditor(path, editor string) error {
	if editor == "" {
		editor = "xdg-open"
	}
	cmd := exec.Command(editor, path)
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

// Confirm prints the question and answers no. There is no dialog here and no
// convention for prompting from a -H=windowsgui-shaped entry point, and the one
// caller is the Windows first-run install offer — which off Windows has nothing
// to install anyway. Declining is the answer that leaves the machine alone.
func Confirm(msg string) bool {
	fmt.Fprintln(os.Stderr, "contextexif: "+msg+" [no]")
	return false
}

// ConfirmNo is Confirm with no as the default, which off Windows is every answer.
func ConfirmNo(msg string) bool { return Confirm(msg) }

// PickFile has no counterpart outside Windows: the file chooser is a Win32
// dialog, and the development fallback is a command that already takes a path.
func PickFile() (string, error) {
	return "", fmt.Errorf("no file chooser on this platform — pass a JPEG path")
}
