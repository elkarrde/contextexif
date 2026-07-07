// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package shellmenu registers and removes the file-manager context-menu entry
// that launches contextexif on a single JPEG. The mechanism is per-OS, so the
// exported Install/Uninstall are thin platform dispatchers (see the _windows.go
// and _other.go files); this file holds only what is platform-independent.
//
// Windows (the v1 target): per-user registry keys under
// HKCU\Software\Classes\SystemFileAssociations\<ext>\shell\<Verb>, with
// MultiSelectModel=Document so Explorer invokes the exe once with all selected
// paths as argv. Registering only under .jpg/.jpeg is what makes the verb
// absent on every other file type.
//
// Linux/macOS have no single system API; see PlatformNote for the equivalents
// (KDE ServiceMenus, Thunar/Nemo actions, macOS Services / Quick Actions).
package shellmenu

import "errors"

// Verb is the registry verb / action id and the menu label shown to the user.
const (
	Verb  = "contextexif"
	Label = "Copy film metadata"
)

// Extensions is the set of file extensions the action is scoped to.
var Extensions = []string{".jpg", ".jpeg"}

// ErrUnsupported is returned by Install/Uninstall on platforms without an
// implemented registration mechanism (everything except Windows in v1).
var ErrUnsupported = errors.New("context-menu registration is only implemented on Windows in v1")

// errNotImplemented marks the Windows registration as scaffolded but not yet
// wired to the registry.
var errNotImplemented = errors.New("shellmenu: Windows registration not yet implemented")

// PlatformNote returns a short, platform-appropriate explanation of how (or
// whether) the context-menu entry can be registered — shown when Install is
// called on a platform where it is not automated.
func PlatformNote() string { return platformNote }
