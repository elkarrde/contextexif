// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"math"
	"strconv"
	"strings"

	"codeberg.org/elkarrde/exifscalpel/exif"
)

// TIFF field types decoded for the numeric standard-EXIF fallbacks. Only the
// three the fallback tags actually use are named; anything else is treated as
// "unreadable" and the field is simply left empty.
// secondsMark is the photographic notation for a whole-second exposure: 6" is
// six seconds, as written on a shutter dial and in exposure tables.
const secondsMark = "\""

const (
	typeShort    uint16 = 3 // uint16
	typeLong     uint16 = 4 // uint32 (ISO is occasionally stored as LONG)
	typeRational uint16 = 5 // two uint32: numerator / denominator
)

// rationalOf reads the first RATIONAL value of a sub-IFD tag as num/den. ok is
// false when the tag is absent, is not a RATIONAL, or its bytes are truncated —
// in every such case the caller leaves the field empty rather than guessing.
func rationalOf(d *exif.Data, ifd exif.IFDID, tag uint16) (num, den uint32, ok bool) {
	e, found := d.Find(ifd, tag)
	if !found || e.Type != typeRational || len(e.Value) < 8 {
		return 0, 0, false
	}
	return d.ByteOrder.Uint32(e.Value[0:4]), d.ByteOrder.Uint32(e.Value[4:8]), true
}

// integerOf reads the first SHORT/LONG value of a sub-IFD tag (used for ISO).
func integerOf(d *exif.Data, ifd exif.IFDID, tag uint16) (uint32, bool) {
	e, found := d.Find(ifd, tag)
	if !found {
		return 0, false
	}
	switch e.Type {
	case typeShort:
		if len(e.Value) < 2 {
			return 0, false
		}
		return uint32(d.ByteOrder.Uint16(e.Value[0:2])), true
	case typeLong:
		if len(e.Value) < 4 {
			return 0, false
		}
		return d.ByteOrder.Uint32(e.Value[0:4]), true
	default:
		return 0, false
	}
}

// formatShutter renders an ExposureTime RATIONAL the way it is written by hand
// (docs/examples.txt): sub-second exposures as the reciprocal "1/125" (so
// 1/125 and the equivalent 10/1250 both print "1/125"), one second and over in
// the photographic seconds notation ("6\"", "1.5\"") — a bare "6" sitting
// between a focal length and an aperture reads as nothing at all. Returns "" for
// a degenerate 0 numerator/denominator.
func formatShutter(num, den uint32) string {
	if num == 0 || den == 0 {
		return ""
	}
	if num >= den { // >= 1 second
		return trimFloat(float64(num)/float64(den), 1) + secondsMark
	}
	return "1/" + strconv.Itoa(int(math.Round(float64(den)/float64(num))))
}

// formatAperture renders an FNumber RATIONAL as "ƒ/7.1" (the canonical form in
// the first examples batch), one decimal, trailing zero dropped ("ƒ/8"). A zero
// numerator means the body had no aperture to record — every K-mount body
// writes FNumber = 0 for a fully manual lens with no electrical contacts — and
// yields no value at all rather than the nonsense "ƒ/0".
func formatAperture(num, den uint32) string {
	if num == 0 || den == 0 {
		return ""
	}
	return "ƒ/" + trimFloat(float64(num)/float64(den), 1)
}

// formatFocal renders a FocalLength RATIONAL as "180mm" (whole where possible,
// one decimal otherwise: "10.5mm"). A zero numerator is treated like an absent
// tag, for the same reason as formatAperture: "0mm" is not a focal length.
func formatFocal(num, den uint32) string {
	if num == 0 || den == 0 {
		return ""
	}
	return trimFloat(float64(num)/float64(den), 1) + "mm"
}

// trimFloat formats v at prec decimals, then strips a trailing zero fraction so
// whole numbers print without a ".0" ("8", not "8.0") while genuine fractions
// keep their digit ("7.1"). Rounding to prec first absorbs the float noise from
// values like 28/10.
func trimFloat(v float64, prec int) string {
	s := strconv.FormatFloat(v, 'f', prec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}
