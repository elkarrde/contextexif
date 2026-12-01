// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/elkarrde/contextexif/internal/account"
	"github.com/elkarrde/geardb-names/myapi"
)

// forgetKey asks only when there is a key, keeps it on yes, and otherwise — No,
// or a quiet uninstall that cannot ask — removes the key and the collection
// while 0.10.0's answer files, the photographer's own, stay.
func TestForgetKey(t *testing.T) {
	signedIn := func(t *testing.T) *account.Account {
		a := &account.Account{Dir: t.TempDir()}
		if err := myapi.SaveKey(filepath.Join(a.Dir, "iso3200.key"), "i3k_"+strings.Repeat("k", 43)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.Dir, "collection.json"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.Dir, "lenses.json"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return a
	}
	for _, c := range []struct {
		name      string
		quiet     bool
		answer    bool
		wantAsked bool
		wantKept  bool
	}{
		{"reinstalling", false, true, true, true},
		{"for good", false, false, true, false},
		{"quiet", true, true, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := signedIn(t)
			asked := false
			note, err := forgetKey(a, c.quiet, func(q string) bool {
				asked = true
				if !strings.Contains(q, "installing ContextEXIF again") {
					t.Errorf("the question: %q", q)
				}
				return c.answer
			})
			if err != nil {
				t.Fatal(err)
			}
			if asked != c.wantAsked {
				t.Errorf("asked = %v, want %v", asked, c.wantAsked)
			}
			if a.LoggedIn() != c.wantKept {
				t.Errorf("key kept = %v, want %v", a.LoggedIn(), c.wantKept)
			}
			_, err = os.Stat(filepath.Join(a.Dir, "collection.json"))
			if (err == nil) != c.wantKept {
				t.Errorf("collection kept = %v, want %v", err == nil, c.wantKept)
			}
			if _, err := os.Stat(filepath.Join(a.Dir, "lenses.json")); err != nil {
				t.Errorf("the uninstall removed 0.10.0's answers: %v", err)
			}
			if word := map[bool]string{true: "kept", false: "removed"}[c.wantKept]; !strings.Contains(note, word) {
				t.Errorf("note %q does not say the key was %s", note, word)
			}
		})
	}

	// Never logged in: nothing to ask, nothing to say.
	a := &account.Account{Dir: t.TempDir()}
	note, err := forgetKey(a, false, func(string) bool { t.Error("asked with no key saved"); return false })
	if note != "" || err != nil {
		t.Errorf("no key: %q, %v", note, err)
	}
	if note, err := forgetKey(nil, false, nil); note != "" || err != nil {
		t.Errorf("no account folder: %q, %v", note, err)
	}
}
