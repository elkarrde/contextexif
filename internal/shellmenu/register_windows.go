// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build windows

package shellmenu

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

// platformNote is empty on Windows: Install performs the registration directly.
const platformNote = ""

// Install writes the per-user context-menu keys for each extension in
// Extensions. No admin rights are required (HKCU only). For each ext it creates
//
//	HKCU\<shellKeyPath>           (default)=Label, MultiSelectModel=Document, Icon=<exe>,0
//	HKCU\<shellKeyPath>\command   (default)="<exe>" "%1"
//
// CreateKey creates intermediate keys as needed and opens an existing verb key
// in place, so re-running Install just refreshes the values (idempotent).
func Install() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("shellmenu: cannot locate executable: %w", err)
	}
	for _, ext := range Extensions {
		if err := installExt(ext, exe); err != nil {
			return err
		}
	}
	return nil
}

// installExt registers the verb and its command key for a single extension.
func installExt(ext, exe string) error {
	verb, _, err := registry.CreateKey(registry.CURRENT_USER, shellKeyPath(ext), registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("shellmenu: create %s: %w", shellKeyPath(ext), err)
	}
	defer verb.Close()
	for name, value := range map[string]string{
		"":                 Label,
		"MultiSelectModel": "Document",
		"Icon":             iconValue(exe),
	} {
		if err := verb.SetStringValue(name, value); err != nil {
			return fmt.Errorf("shellmenu: set %s\\%q: %w", shellKeyPath(ext), name, err)
		}
	}

	cmd, _, err := registry.CreateKey(registry.CURRENT_USER, commandKeyPath(ext), registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("shellmenu: create %s: %w", commandKeyPath(ext), err)
	}
	defer cmd.Close()
	if err := cmd.SetStringValue("", commandValue(exe)); err != nil {
		return fmt.Errorf("shellmenu: set %s command: %w", commandKeyPath(ext), err)
	}
	return nil
}

// Uninstall removes the keys Install created, per extension. The command subkey
// is deleted before its parent (registry.DeleteKey requires the key have no
// subkeys), and only our own verb keys are touched — the shared parents (shell,
// <ext>, SystemFileAssociations) are left for other apps. Already-absent keys
// are skipped so Uninstall is idempotent and never fails a clean machine.
func Uninstall() error {
	for _, ext := range Extensions {
		for _, path := range []string{commandKeyPath(ext), shellKeyPath(ext)} {
			if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("shellmenu: delete %s: %w", path, err)
			}
		}
	}
	return nil
}
