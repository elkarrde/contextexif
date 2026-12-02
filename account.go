// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package contextexif

import (
	"os/user"
	"strings"
)

// Who the © line names when nobody has said.
//
// The shipped config.default.toml carries no person's name — it is embedded in
// every copy of the binary, and one photographer's name has no business in
// another photographer's default output. So `default_artist` ships empty and
// the name is resolved at run time from the OS account, which on a personal
// Windows box is the right answer without anyone configuring anything.
//
// Generic account names are the failure case: plenty of machines are logged in
// as "User", "Administrator" or "Owner", and "© 2016 User" is worse than an
// honest placeholder. Those are filtered out and PlaceholderArtist stands in,
// which reads as "change me" — which is the truth. Since 0.12.0 the iso3200.net
// display name, when the photographer is logged in and has set one, comes
// before the OS account (cmd's nameTheOwner), so this is the last resort.

// PlaceholderArtist is the © line's artist when neither the file, the config,
// the iso3200.net account nor a usable OS account name supplies one. Visibly a
// placeholder, email and all, at a reserved domain (RFC 2606) that reaches
// nobody.
const PlaceholderArtist = "Default User <default_user@example.com>"

// genericAccountNames are login names that name a machine's role, not a person.
// Compared after normalising (lowercase, non-letters removed), so "Default
// User", "default_user" and "DefaultUser" are all one entry.
var genericAccountNames = map[string]bool{
	"user":          true,
	"users":         true,
	"defaultuser":   true,
	"default":       true,
	"admin":         true,
	"administrator": true,
	"owner":         true,
	"guest":         true,
	"root":          true,
	"unknown":       true,
	"pc":            true,
	"windowsuser":   true,
}

// AccountArtist returns the name to attribute photographs to when the config
// leaves default_artist empty: the OS account's display name ("Ana Horvat"),
// falling back to its login name, falling back to PlaceholderArtist when the
// account is nameless or named after nobody in particular.
func AccountArtist() string {
	u, err := user.Current()
	if err != nil {
		return PlaceholderArtist
	}
	if name := usableName(u.Name); name != "" {
		return name
	}
	if name := usableName(loginName(u.Username)); name != "" {
		return name
	}
	return PlaceholderArtist
}

// loginName strips the domain or machine qualifier Windows puts on a username
// ("LAPTOP\ahorvat", "CORP\\ahorvat" -> "ahorvat"). Unix usernames pass through.
func loginName(username string) string {
	if i := strings.LastIndexAny(username, `\/`); i >= 0 {
		username = username[i+1:]
	}
	return username
}

// usableName returns the trimmed name if it names a person, or "" if it is
// empty or one of the generic account names.
func usableName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || genericAccountNames[normalizeAccountName(name)] {
		return ""
	}
	return name
}

// normalizeAccountName reduces a name to letters and digits, lowercased, so the
// generic-name comparison is not defeated by spacing or punctuation.
func normalizeAccountName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}
