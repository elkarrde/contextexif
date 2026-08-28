// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build !windows

package setup

// platformNote explains why there is nothing to do here. Unlike the context
// menu — which every desktop has some equivalent of, listed in
// shellmenu.PlatformNote — a per-user "installed applications" list with an
// Uninstall button is a Windows idea. The Linux and macOS plans (docs/LINUX.md,
// docs/MACOS.md) both deliver a CLI or a Quick Action from wherever the binary
// already lives, with no copy step and nothing to register.
const platformNote = `contextexif installs itself (uninstall entry, Start-menu folder) on Windows only.
Elsewhere the binary runs from wherever you put it; see docs/LINUX.md and
docs/MACOS.md for the planned per-desktop delivery.`

// InstallDir is unsupported off Windows.
func InstallDir() (string, error) { return "", ErrUnsupported }

// InstalledExe reports that nothing is registered, since nothing can be.
func InstalledExe() (string, bool) { return "", false }

// Install is unsupported off Windows; callers print PlatformNote for guidance.
func Install(string) (string, error) { return "", ErrUnsupported }

// Uninstall is unsupported off Windows.
func Uninstall() error { return ErrUnsupported }

// RemoveSelf has nothing to remove off Windows, and says so by doing nothing:
// callers run it unconditionally on their way out.
func RemoveSelf() error { return nil }
