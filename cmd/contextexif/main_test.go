// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"runtime"
	"testing"
)

// TestCanonicalFlag confirms every accepted flag style — GNU "--", short "-",
// and Windows "/" — normalises to the same internal form on any platform.
func TestCanonicalFlag(t *testing.T) {
	cases := map[string]string{
		"--install":  "-install",
		"-install":   "-install",
		"/install":   "-install",
		"--Version":  "-version",
		"/uninstall": "-uninstall",
		"--help":     "-help",
	}
	for in, want := range cases {
		if got := canonicalFlag(in); got != want {
			t.Errorf("canonicalFlag(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestLooksLikeFlag guards that flags are detected while real POSIX paths
// (multiple slashes) are treated as file arguments, not flags.
func TestLooksLikeFlag(t *testing.T) {
	flags := []string{"--install", "-version", "/install"}
	for _, s := range flags {
		if !looksLikeFlag(s) {
			t.Errorf("looksLikeFlag(%q) = false, want true", s)
		}
	}
	paths := []string{"photo.jpg", "/home/x/a.jpg", "./a.jpg", "C:\\x\\a.jpg"}
	for _, s := range paths {
		if looksLikeFlag(s) {
			t.Errorf("looksLikeFlag(%q) = true, want false", s)
		}
	}
}

// TestFlagPrefix checks the help style is native to the host platform ("--" off
// Windows, "/" on Windows) even though acceptance is universal.
func TestFlagPrefix(t *testing.T) {
	want := "--"
	if runtime.GOOS == "windows" {
		want = "/"
	}
	if got := flagPrefix(); got != want {
		t.Errorf("flagPrefix() on %s = %q, want %q", runtime.GOOS, got, want)
	}
}
