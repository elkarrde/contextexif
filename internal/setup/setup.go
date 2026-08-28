// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package setup makes contextexif an app the machine knows about rather than a
// loose .exe: it copies the binary to a stable per-user location, registers an
// entry in Settings → Apps ("Add or remove programs"), and drops a Start-menu
// folder holding the app and its uninstaller. Everything is per-user — HKCU and
// %LOCALAPPDATA%/%APPDATA% — so there is still no installer and no admin.
//
// It exists because of what an uninstall entry implies. shellmenu registers the
// context-menu verb at whatever path the exe happens to sit at, which is fine
// while that path is the user's own choice; the moment Windows offers an
// "Uninstall" button for the app, that path has to survive the user deleting
// the folder they unzipped into. So Install copies the running exe to
//
//	%LOCALAPPDATA%\Programs\ContextEXIF\contextexif.exe
//
// and hands that path back for shellmenu (and the shortcuts, and the uninstall
// command) to point at. The downloaded zip becomes disposable, which is what a
// person who never opens a terminal expects it to be.
//
// The mechanism is Windows-only, so as in shellmenu the exported entry points
// are thin dispatchers over the _windows.go / _other.go pair; this file holds
// what is platform-independent, which is the naming and the registry-value
// construction — pure strings, unit-tested on every platform.
package setup

import (
	"errors"
	"strconv"
)

// The app's public identity: the name Settings → Apps shows, the Start-menu
// folder, and the file the binary is installed as. AppName is deliberately the
// same string ui uses to caption its dialogs — one app, one name.
const (
	AppName   = "ContextEXIF"
	Publisher = "iso3200.net"
	ExeName   = "contextexif.exe"
)

// uninstallRoot is the per-user "Add or remove programs" list, below HKCU. The
// machine-wide twin under HKLM is what needs admin; this one does not, and
// Settings → Apps reads both.
const uninstallRoot = `Software\Microsoft\Windows\CurrentVersion\Uninstall`

// arpKeyPath is our entry in that list. The subkey name is the app's own name
// rather than a GUID: a GUID is what an MSI needs to correlate an install with
// its product code, and there is no MSI here — a readable key is worth more
// than a convention we get no benefit from.
func arpKeyPath() string { return uninstallRoot + `\` + AppName }

// programsSubdir is the path below %LOCALAPPDATA% that Install copies into.
// "Programs" is where per-user installs go by convention (VS Code and every
// Squirrel-packaged app land there), which means an experienced user already
// knows where to look and a backup tool already knows to skip it.
var programsSubdir = []string{"Programs", AppName}

// startMenuSubdir is the path below the user's Start-menu Programs folder that
// holds our shortcuts. A folder rather than two loose shortcuts, so removing
// the app removes one directory and leaves no orphans.
var startMenuSubdir = []string{AppName}

// The two shortcuts in that folder. The app shortcut opens the file picker
// (contextexif with no arguments); the uninstaller runs the same verb the
// Settings → Apps button does, for anyone who looks in the Start menu first.
func appShortcutName() string       { return AppName + ".lnk" }
func uninstallShortcutName() string { return "Uninstall " + AppName + ".lnk" }

// uninstallCommand and quietUninstallCommand are the two forms Windows asks
// for. UninstallString is what the Settings → Apps button runs and may talk to
// the user; QuietUninstallString promises to do the same work silently, which
// is why it is a separate verb rather than the same one with a flag — the flag
// dispatch in main takes a single token.
func uninstallCommand(exe string) string      { return `"` + exe + `" -uninstall` }
func quietUninstallCommand(exe string) string { return `"` + exe + `" -uninstall-quiet` }

// displayIcon is the DisplayIcon value: the exe's first icon resource, the same
// form (and the same eventual icon) as the context menu's Icon value.
func displayIcon(exe string) string { return exe + ",0" }

// arpValues builds the string values of the uninstall entry. Only DisplayName
// and UninstallString are strictly required for the entry to appear and work;
// the rest is what separates a line that reads like an app from one that reads
// like a leftover. NoModify/NoRepair suppress the two buttons we have nothing
// to put behind.
func arpValues(exe, dir, version, installDate string) map[string]string {
	return map[string]string{
		"DisplayName":          AppName,
		"DisplayVersion":       version,
		"Publisher":            Publisher,
		"DisplayIcon":          displayIcon(exe),
		"InstallLocation":      dir,
		"UninstallString":      uninstallCommand(exe),
		"QuietUninstallString": quietUninstallCommand(exe),
		"InstallDate":          installDate,
		"URLInfoAbout":         "https://codeberg.org/elkarrde/contextexif",
	}
}

// arpDWords are the numeric values of the same entry. EstimatedSize is in KB —
// Settings shows it as the app's size — and is the one value that has to be
// computed rather than declared, so it is passed in.
func arpDWords(sizeKB uint32) map[string]uint32 {
	return map[string]uint32{
		"EstimatedSize": sizeKB,
		"NoModify":      1,
		"NoRepair":      1,
	}
}

// sizeKB converts a byte count to the KB EstimatedSize wants, rounding up so a
// real app never reports 0 KB.
func sizeKB(bytes int64) uint32 {
	if bytes <= 0 {
		return 0
	}
	return uint32((bytes + 1023) / 1024)
}

// installDate is the YYYYMMDD string the registry value of that name expects —
// not a timestamp, and not localised.
func installDate(year int, month, day int) string {
	return strconv.Itoa(year) + pad2(month) + pad2(day)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// ErrUnsupported is returned off Windows, where there is no equivalent of the
// "Add or remove programs" list to write to. See shellmenu.PlatformNote for
// what the other desktops offer instead.
var ErrUnsupported = errors.New("app registration (uninstall entry, Start menu) is only implemented on Windows in v1")

// PlatformNote returns a short, platform-appropriate explanation of how (or
// whether) the app can register itself with the OS — shown when Install is
// called somewhere it is not automated.
func PlatformNote() string { return platformNote }
