// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import "testing"

// makerNoteLayout is what decides whether a MakerNote is read at all. The
// makers that write a numeric lens ID must fall through: reading their blob
// with the wrong layout would produce arbitrary bytes, and the whole point of
// the tag-free approach is that no lens name is invented.
func TestMakerNoteLayout(t *testing.T) {
	panasonic := append([]byte("Panasonic\x00\x00\x00"), 0x01, 0x00)
	tests := []struct {
		name  string
		make  string
		blob  []byte
		start int
		tag   uint16
		ok    bool
	}{
		{"panasonic", "Panasonic", panasonic, 12, tagPanasonicLens, true},
		{"canon starts at byte 0", "Canon", []byte{0x01, 0x00}, 0, tagCanonLens, true},
		{"panasonic without its header", "Panasonic", []byte{0x01, 0x00}, 0, 0, false},
		{"pentax writes a numeric id", "PENTAX", []byte{0x01, 0x00}, 0, 0, false},
		{"konica minolta writes a numeric id", "KONICA MINOLTA", []byte{0x01, 0x00}, 0, 0, false},
		{"nikon", "NIKON CORPORATION", []byte{0x01, 0x00}, 0, 0, false},
		{"no make at all", "", []byte{0x01, 0x00}, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, tag, ok := makerNoteLayout(tt.make, tt.blob)
			if ok != tt.ok || start != tt.start || tag != tt.tag {
				t.Errorf("makerNoteLayout(%q) = (%d, %#04x, %v), want (%d, %#04x, %v)",
					tt.make, start, tag, ok, tt.start, tt.tag, tt.ok)
			}
		})
	}
}

// printableText is the guard against a stale offset. A MakerNote whose EXIF was
// rebuilt without fixing its offsets points at arbitrary bytes, and those bytes
// must never reach the lens line.
func TestPrintableText(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want string
	}{
		{"a lens name", []byte("EF50mm f/1.4 USM\x00"), "EF50mm f/1.4 USM"},
		{"padded", []byte("OLYMPUS DIGITAL 12-60mm Lens\x00\x00\x00 "), "OLYMPUS DIGITAL 12-60mm Lens"},
		{"binary rubbish from a stale offset", []byte{0x00, 0xFF, 0x10, 0x80, 0x03, 0x7F}, ""},
		{"one high byte is enough to reject", []byte("EF50mm\xE9 USM"), ""},
		{"too short to be a lens", []byte("EF"), ""},
		{"empty", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := printableText(tt.in); got != tt.want {
				t.Errorf("printableText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
