// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package setup

import (
	"strings"
	"testing"
)

// The uninstall entry must live under HKCU, not HKLM: the whole install story
// is "no admin", and the machine-wide list is the one that needs it.
func TestArpKeyPathIsPerUser(t *testing.T) {
	got := arpKeyPath()
	const want = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ContextEXIF`
	if got != want {
		t.Errorf("arpKeyPath() = %q, want %q", got, want)
	}
	if strings.HasPrefix(got, `SOFTWARE\`) || strings.Contains(got, "HKEY_") {
		t.Errorf("arpKeyPath() = %q: must be a path below HKCU, with no root", got)
	}
}

// Windows shows the entry only if DisplayName and UninstallString are both
// present; everything else is presentation. Guard the two that are load-bearing
// along with the ones a user reads.
func TestArpValuesCarryWhatWindowsNeeds(t *testing.T) {
	const exe = `C:\Users\A B\AppData\Local\Programs\ContextEXIF\contextexif.exe`
	const dir = `C:\Users\A B\AppData\Local\Programs\ContextEXIF`
	v := arpValues(exe, dir, "0.8.0", "20260828")

	for _, name := range []string{"DisplayName", "UninstallString"} {
		if v[name] == "" {
			t.Errorf("arpValues: %s is empty; Windows would not list the app", name)
		}
	}
	if v["DisplayVersion"] != "0.8.0" {
		t.Errorf("DisplayVersion = %q, want 0.8.0", v["DisplayVersion"])
	}
	if v["InstallLocation"] != dir {
		t.Errorf("InstallLocation = %q, want %q", v["InstallLocation"], dir)
	}
	if v["DisplayIcon"] != exe+",0" {
		t.Errorf("DisplayIcon = %q, want the exe's first icon resource", v["DisplayIcon"])
	}
}

// The install path routinely contains a space ("C:\Users\Neven Falica\..."), so
// an unquoted UninstallString would reach cmd as two arguments and uninstall
// nothing. This is the same trap OpenInEditor hit with the settings path.
func TestUninstallCommandsQuoteThePath(t *testing.T) {
	const exe = `C:\Users\A B\AppData\Local\Programs\ContextEXIF\contextexif.exe`
	for name, got := range map[string]string{
		"UninstallString":      uninstallCommand(exe),
		"QuietUninstallString": quietUninstallCommand(exe),
	} {
		if !strings.HasPrefix(got, `"`+exe+`"`) {
			t.Errorf("%s = %q: the exe path must be quoted", name, got)
		}
	}
}

// The two uninstall verbs must differ: Windows may run either, and the quiet
// one promises to show nothing. Pointing both at the same verb would break that
// promise silently.
func TestQuietUninstallIsItsOwnVerb(t *testing.T) {
	const exe = `C:\x\contextexif.exe`
	if uninstallCommand(exe) == quietUninstallCommand(exe) {
		t.Fatal("UninstallString and QuietUninstallString are identical")
	}
	if !strings.HasSuffix(quietUninstallCommand(exe), " -uninstall-quiet") {
		t.Errorf("QuietUninstallString = %q, want it to end in -uninstall-quiet", quietUninstallCommand(exe))
	}
}

func TestArpDWords(t *testing.T) {
	d := arpDWords(3412)
	if d["NoModify"] != 1 || d["NoRepair"] != 1 {
		t.Errorf("NoModify/NoRepair = %d/%d, want 1/1 — there is nothing behind those buttons", d["NoModify"], d["NoRepair"])
	}
	if d["EstimatedSize"] != 3412 {
		t.Errorf("EstimatedSize = %d, want 3412", d["EstimatedSize"])
	}
}

// EstimatedSize is in KB and rounds up: a 3.4 MB exe reporting "0 KB" in
// Settings reads as a broken entry.
func TestSizeKB(t *testing.T) {
	for _, tc := range []struct {
		bytes int64
		want  uint32
	}{
		{0, 0},
		{-1, 0},
		{1, 1},
		{1024, 1},
		{1025, 2},
		{3494400, 3413},
	} {
		if got := sizeKB(tc.bytes); got != tc.want {
			t.Errorf("sizeKB(%d) = %d, want %d", tc.bytes, got, tc.want)
		}
	}
}

// InstallDate is a YYYYMMDD string, zero-padded — not a timestamp and not
// locale-dependent.
func TestInstallDate(t *testing.T) {
	if got := installDate(2026, 8, 28); got != "20260828" {
		t.Errorf("installDate(2026, 8, 28) = %q, want 20260828", got)
	}
	if got := installDate(2026, 12, 1); got != "20261201" {
		t.Errorf("installDate(2026, 12, 1) = %q, want 20261201", got)
	}
}

// The Start-menu folder holds two shortcuts whose names must differ, and the
// uninstaller's must be recognisable as one on sight — it sits in a menu next
// to the app it removes.
func TestShortcutNames(t *testing.T) {
	if appShortcutName() == uninstallShortcutName() {
		t.Fatal("both shortcuts have the same file name")
	}
	for _, name := range []string{appShortcutName(), uninstallShortcutName()} {
		if !strings.HasSuffix(name, ".lnk") {
			t.Errorf("%q is not a .lnk", name)
		}
	}
	if !strings.HasPrefix(uninstallShortcutName(), "Uninstall ") {
		t.Errorf("uninstall shortcut is named %q", uninstallShortcutName())
	}
}
