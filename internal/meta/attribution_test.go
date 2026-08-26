// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import "testing"

// The © line's three pure helpers. The layers around them (which EXIF tags are
// read, and how the result renders) are covered end-to-end by the fixtures in
// fixture_test.go; these cover the branches no real photograph has, notably the
// dead-camera-clock date.
func TestYearFromDateTime(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"exif date-time", "2016:07:21 18:04:11", "2016"},
		{"trailing NUL padding trimmed", "1998:01:02 03:04:05 ", "1998"},
		{"date only", "2024:12:19", "2024"},
		{"dead camera clock", "0000:00:00 00:00:00", ""},
		{"not a date", "unknown", ""},
		{"partly numeric", "20x4:01:01 00:00:00", ""},
		{"too short", "202", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := yearFromDateTime(tt.in); got != tt.want {
				t.Errorf("yearFromDateTime(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestWithYear(t *testing.T) {
	tests := []struct {
		year, artist, want string
	}{
		{"2016", "Neven Falica", "2016 Neven Falica"},
		{"", "Neven Falica", "Neven Falica"}, // year = "none", or no date tag
		{"2016", "", "2016"},                 // no artist anywhere: the year still reads as "© 2016"
		{"", "", ""},                         // nothing to say; the renderer drops the line
	}
	for _, tt := range tests {
		if got := withYear(tt.year, tt.artist); got != tt.want {
			t.Errorf("withYear(%q, %q) = %q, want %q", tt.year, tt.artist, got, tt.want)
		}
	}
}

// preferred is what override_exif switches. The empty-winner cases are the
// point: flipping the switch must never blank a value that was there.
func TestPreferred(t *testing.T) {
	tests := []struct {
		name            string
		exifVal, cfgVal string
		override        bool
		want            string
	}{
		{"exif wins by default", "From EXIF", "From config", false, "From EXIF"},
		{"config fills what the file lacks", "", "From config", false, "From config"},
		{"config wins when overriding", "From EXIF", "From config", true, "From config"},
		{"empty config still yields to EXIF", "From EXIF", "", true, "From EXIF"},
		{"nothing either side", "", "", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := preferred(tt.exifVal, tt.cfgVal, tt.override); got != tt.want {
				t.Errorf("preferred(%q, %q, %v) = %q, want %q", tt.exifVal, tt.cfgVal, tt.override, got, tt.want)
			}
		})
	}
}
