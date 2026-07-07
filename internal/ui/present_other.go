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
)

// Present prints the formatted block to stdout. This is the development/CLI
// fallback for non-Windows platforms — the native editable window and clipboard
// integration are Windows-only in v1. Returns nil always.
func Present(text string) error {
	fmt.Fprintln(os.Stdout, text)
	return nil
}

// ShowError prints msg to stderr.
func ShowError(msg string) {
	fmt.Fprintln(os.Stderr, "contextexif: "+msg)
}
