// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build !windows

package shellmenu

// platformNote explains the per-file-manager equivalents on Linux/macOS, where
// there is no single system-wide context-menu API to write to. The metadata
// parse and formatting core is fully cross-platform; only this delivery step is
// Windows-only in v1.
const platformNote = `contextexif's --install registers a Windows Explorer context menu only.
Equivalents to add by hand (all scope to image/jpeg and run "contextexif <file>"):
  - KDE (Dolphin): a .desktop ServiceMenu in ~/.local/share/kio/servicemenus/
  - XFCE (Thunar): a Custom Action (~/.config/Thunar/uca.xml), MIME image/jpeg
  - GNOME (Nautilus)/Nemo: an executable script in the file manager's scripts dir
  - macOS: a Quick Action / Service (Automator) in ~/Library/Services, or a
    Finder Sync extension, scoped to public.jpeg — both need an .app bundle,
    not a bare binary.`

// Install is unsupported off Windows; callers print PlatformNote for guidance.
func Install() error { return ErrUnsupported }

// Uninstall is unsupported off Windows.
func Uninstall() error { return ErrUnsupported }
