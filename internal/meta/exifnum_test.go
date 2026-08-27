// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"encoding/binary"
	"testing"

	"codeberg.org/elkarrde/exifscalpel/exif"
)

func TestFormatShutter(t *testing.T) {
	cases := []struct {
		num, den uint32
		want     string
	}{
		{1, 125, "1/125"},
		{10, 1250, "1/125"}, // unreduced form of 1/125
		{1, 8000, "1/8000"},
		{1, 1, "1\""},   // 1 second, in the photographic seconds notation
		{2, 1, "2\""},   // 2 seconds
		{3, 2, "1.5\""}, // 1.5 seconds
		{0, 125, ""},    // degenerate
		{1, 0, ""},      // degenerate
	}
	for _, c := range cases {
		if got := formatShutter(c.num, c.den); got != c.want {
			t.Errorf("formatShutter(%d/%d) = %q, want %q", c.num, c.den, got, c.want)
		}
	}
}

func TestFormatApertureFocal(t *testing.T) {
	if got := formatAperture(71, 10); got != "ƒ/7.1" {
		t.Errorf("formatAperture(71/10) = %q, want ƒ/7.1", got)
	}
	if got := formatAperture(8, 1); got != "ƒ/8" { // no trailing .0
		t.Errorf("formatAperture(8/1) = %q, want ƒ/8", got)
	}
	if got := formatAperture(28, 10); got != "ƒ/2.8" { // float noise absorbed
		t.Errorf("formatAperture(28/10) = %q, want ƒ/2.8", got)
	}
	if got := formatAperture(4, 0); got != "" {
		t.Errorf("formatAperture(4/0) = %q, want empty", got)
	}
	// A manual lens with no electrical contacts: the body writes FNumber = 0,
	// which is an absence, not an aperture of zero.
	if got := formatAperture(0, 10); got != "" {
		t.Errorf("formatAperture(0/10) = %q, want empty", got)
	}
	if got := formatFocal(0, 1); got != "" {
		t.Errorf("formatFocal(0/1) = %q, want empty", got)
	}
	if got := formatFocal(180, 1); got != "180mm" {
		t.Errorf("formatFocal(180/1) = %q, want 180mm", got)
	}
	if got := formatFocal(105, 2); got != "52.5mm" {
		t.Errorf("formatFocal(105/2) = %q, want 52.5mm", got)
	}
}

// ratBytes and shortBytes build TIFF entry payloads in a given byte order.
func ratBytes(bo binary.ByteOrder, num, den uint32) []byte {
	b := make([]byte, 8)
	bo.PutUint32(b[0:4], num)
	bo.PutUint32(b[4:8], den)
	return b
}

func shortBytes(bo binary.ByteOrder, v uint16) []byte {
	b := make([]byte, 2)
	bo.PutUint16(b, v)
	return b
}

// resolveExifFallback decodes all four numeric tags from the Exif sub-IFD, in
// either byte order, and only fills fields still empty.
func TestResolveExifFallback_Numeric(t *testing.T) {
	for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		d := &exif.Data{
			ByteOrder: bo,
			ExifSub: []exif.Entry{
				{Tag: tagExposureTime, Type: typeRational, Count: 1, Value: ratBytes(bo, 1, 125)},
				{Tag: tagFNumber, Type: typeRational, Count: 1, Value: ratBytes(bo, 71, 10)},
				{Tag: tagISOSpeed, Type: typeShort, Count: 1, Value: shortBytes(bo, 1600)},
				{Tag: tagFocalLength, Type: typeRational, Count: 1, Value: ratBytes(bo, 180, 1)},
			},
		}
		fields := map[string]string{"Aperture": "ƒ/2.8"} // pre-set: must be preserved
		resolveExifFallback(fields, d, nil)

		want := map[string]string{
			"Exposure":    "1/125",
			"Aperture":    "ƒ/2.8", // XMP/Comments value not overwritten
			"EI":          "1600",
			"FocalLength": "180mm",
		}
		for k, v := range want {
			if fields[k] != v {
				t.Errorf("[%v] field %q = %q, want %q", bo, k, fields[k], v)
			}
		}
	}
}

// A malformed or wrong-typed entry leaves its field empty rather than emitting
// garbage; ISO stored as LONG is still read.
func TestResolveExifFallback_Robustness(t *testing.T) {
	bo := binary.LittleEndian
	d := &exif.Data{
		ByteOrder: bo,
		ExifSub: []exif.Entry{
			{Tag: tagExposureTime, Type: typeRational, Count: 1, Value: []byte{0x01, 0x02}}, // truncated
			{Tag: tagFNumber, Type: typeShort, Count: 1, Value: shortBytes(bo, 8)},          // wrong type for RATIONAL
			{Tag: tagISOSpeed, Type: typeLong, Count: 1, Value: func() []byte {
				b := make([]byte, 4)
				bo.PutUint32(b, 3200)
				return b
			}()},
		},
	}
	fields := map[string]string{}
	resolveExifFallback(fields, d, nil)

	if _, ok := fields["Exposure"]; ok {
		t.Errorf("truncated ExposureTime should yield no Exposure, got %q", fields["Exposure"])
	}
	if _, ok := fields["Aperture"]; ok {
		t.Errorf("wrong-typed FNumber should yield no Aperture, got %q", fields["Aperture"])
	}
	if fields["EI"] != "3200" {
		t.Errorf("LONG ISO = %q, want 3200", fields["EI"])
	}
}
