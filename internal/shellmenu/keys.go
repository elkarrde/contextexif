// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package shellmenu

// Registry-path and value construction for the Windows context-menu entry.
// These are pure string builders with no Windows dependency, so they compile
// and unit-test on every platform; register_windows.go layers the actual
// registry syscalls on top. The keys live under HKCU (the caller supplies that
// root), so no admin rights are needed and registering only under .jpg/.jpeg is
// what makes the verb absent on every other file type.

// classesRoot is the per-user file-association shell path, below HKCU. Scoping
// the verb here (rather than under a ProgID) is what keeps it out of every other
// file type's menu.
const classesRoot = `Software\Classes\SystemFileAssociations`

// shellKeyPath is the verb key for an extension, e.g.
// `Software\Classes\SystemFileAssociations\.jpg\shell\contextexif`.
func shellKeyPath(ext string) string {
	return classesRoot + `\` + ext + `\shell\` + Verb
}

// commandKeyPath is the command subkey under the verb key.
func commandKeyPath(ext string) string {
	return shellKeyPath(ext) + `\command`
}

// commandValue is the launch command written to the command key's default
// value: the quoted exe followed by the quoted single-file placeholder. Explorer
// substitutes %1 with the clicked path. A multi-select still launches the exe
// once per file, each with one path (MultiSelectModel=Document does not batch
// them; see docs/DESIGN.md), so main.go's one-path check guards only the CLI.
func commandValue(exe string) string {
	return `"` + exe + `" "%1"`
}

// iconValue is the verb's Icon value: the exe's first icon resource. The exe
// carries no icon resource yet, so Explorer falls back to a default; embedding
// one later makes it appear with no registry change. The path is left unquoted —
// Windows reads the icon index from the last comma, so spaces in the path are
// fine without quotes.
func iconValue(exe string) string {
	return exe + ",0"
}
