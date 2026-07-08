// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package shellmenu

import (
	"strings"
	"testing"
)

func TestShellKeyPath(t *testing.T) {
	want := `Software\Classes\SystemFileAssociations\.jpg\shell\contextexif`
	if got := shellKeyPath(".jpg"); got != want {
		t.Errorf("shellKeyPath(.jpg) = %q, want %q", got, want)
	}
	// The command key is the verb key plus a \command leaf.
	want = `Software\Classes\SystemFileAssociations\.jpeg\shell\contextexif\command`
	if got := commandKeyPath(".jpeg"); got != want {
		t.Errorf("commandKeyPath(.jpeg) = %q, want %q", got, want)
	}
}

func TestCommandValueQuoting(t *testing.T) {
	// Exe and %1 are each quoted, so a path with spaces survives argv splitting.
	exe := `C:\Program Files\contextexif\contextexif.exe`
	want := `"C:\Program Files\contextexif\contextexif.exe" "%1"`
	if got := commandValue(exe); got != want {
		t.Errorf("commandValue = %q, want %q", got, want)
	}
}

func TestIconValueUnquoted(t *testing.T) {
	// Icon path is unquoted; the ,0 index is read from the last comma, so spaces
	// in the path are fine without quotes.
	exe := `C:\Program Files\contextexif\contextexif.exe`
	if got := iconValue(exe); got != exe+",0" {
		t.Errorf("iconValue = %q, want %q", got, exe+",0")
	}
}

// Every registered extension must yield a distinct verb key scoped under that
// extension (the scoping is what keeps the menu off other file types).
func TestExtensionsScoped(t *testing.T) {
	seen := map[string]bool{}
	for _, ext := range Extensions {
		p := shellKeyPath(ext)
		if seen[p] {
			t.Errorf("duplicate key path for %q", ext)
		}
		seen[p] = true
		if want := classesRoot + `\` + ext + `\`; !strings.Contains(p, want) {
			t.Errorf("key path %q not scoped under %q", p, want)
		}
	}
}
