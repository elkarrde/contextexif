// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build windows

package shellmenu

// platformNote is empty on Windows: Install performs the registration directly.
const platformNote = ""

// Install writes the per-user context-menu keys for each extension in
// Extensions. No admin rights are required (HKCU only).
//
// SCAFFOLD STUB — not yet implemented. The registration must, for each ext:
//
//	key:   HKCU\Software\Classes\SystemFileAssociations\<ext>\shell\contextexif
//	  (default)      = Label ("Copy film metadata")
//	  MultiSelectModel = "Document"   // one launch with all paths as argv
//	  Icon             = "<exePath>,0" // optional
//	key:   ...\shell\contextexif\command
//	  (default)      = "\"<exePath>\" \"%1\""
//
// Implement with golang.org/x/sys/windows/registry (CreateKey/SetStringValue)
// or the raw advapi32 RegCreateKeyEx/RegSetValueEx syscalls to keep the binary
// dependency-free. os.Executable gives <exePath>.
func Install() error {
	return errNotImplemented
}

// Uninstall removes the keys Install created (registry.DeleteKey on
// ...\shell\contextexif\command then ...\shell\contextexif, per extension).
//
// SCAFFOLD STUB — not yet implemented.
func Uninstall() error {
	return errNotImplemented
}
