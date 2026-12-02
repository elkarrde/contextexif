// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package contextexif

import "testing"

// TestUsableName covers the filter that decides whether an OS account names a
// person. The generic ones are the whole point: "© 2016 Administrator" is a
// worse copyright line than an obvious placeholder, and plenty of Windows
// installs are logged in as exactly that.
func TestUsableName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Ana Horvat", "Ana Horvat"},
		{"  Ana   Horvat ", "Ana Horvat"}, // spacing normalised
		{"ahorvat", "ahorvat"},            // a login name is still a name
		{"Default User", ""},              // the placeholder's own name is generic
		{"", ""},
		{"   ", ""},
		{"User", ""},
		{"user", ""},
		{"Default User", ""}, // normalised to "defaultuser"
		{"default_user", ""}, // ... and so is this
		{"Administrator", ""},
		{"Owner", ""},
		{"WINDOWS USER", ""},
		{"Guest", ""},
		{"Userland Jones", "Userland Jones"}, // a name that merely starts like one
	}
	for _, tt := range tests {
		if got := usableName(tt.in); got != tt.want {
			t.Errorf("usableName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestLoginName covers the domain/machine qualifier Windows puts on a username.
func TestLoginName(t *testing.T) {
	tests := map[string]string{
		`LAPTOP\ahorvat`: "ahorvat",
		`CORP\ahorvat`:   "ahorvat",
		"ahorvat":        "ahorvat",
		"":               "",
	}
	for in, want := range tests {
		if got := loginName(in); got != want {
			t.Errorf("loginName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestAccountArtistAlwaysNamesSomeone guards the one promise this makes to the
// © line: it never comes back empty, whatever the machine is called. The value
// itself is the developer's own account name, so it cannot be asserted.
func TestAccountArtistAlwaysNamesSomeone(t *testing.T) {
	if AccountArtist() == "" {
		t.Error("AccountArtist() returned nothing; the © line would render a bare year")
	}
}
