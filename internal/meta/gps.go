// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"strconv"
	"strings"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/exifscalpel/exif"
)

// The 🌐 Location line's EXIF source. A textual location (XMP, or a Comments
// block "Location" key) always wins; these coordinates fill the line only when
// no one wrote a place name, because "Verona, Italy" is what the line is for and
// a pair of numbers is the consolation prize.
//
// There is no reverse geocoding here and there will not be: naming the place
// needs a network service and a copy of somebody's gazetteer, and this app is
// one offline binary with no run-time dependencies.
const (
	tagGPSLatitudeRef  uint16 = 0x0001 // ASCII "N" / "S"
	tagGPSLatitude     uint16 = 0x0002 // 3 RATIONALs: degrees, minutes, seconds
	tagGPSLongitudeRef uint16 = 0x0003 // ASCII "E" / "W"
	tagGPSLongitude    uint16 = 0x0004 // 3 RATIONALs
)

// Decimal places for each rendering. Four is ~11 m at this latitude, which is
// the useful precision for a caption; the link forms carry six because a map
// URL is machine-read and costs nothing to make exact.
const (
	coordPrecision = 4
	linkPrecision  = 6
)

// gpsLocation renders the JPEG's GPS coordinates in the configured form, or ""
// when the mode is off, the file carries no GPS, or the coordinates are
// unreadable. Never an error: a missing location is a dropped line, not a
// failure.
func gpsLocation(d *exif.Data, mode string) string {
	if d == nil || mode == contextexif.GPSOff {
		return ""
	}
	lat, okLat := gpsCoordinate(d, tagGPSLatitude, tagGPSLatitudeRef, "S")
	lon, okLon := gpsCoordinate(d, tagGPSLongitude, tagGPSLongitudeRef, "W")
	if !okLat || !okLon {
		return "" // half a fix is no fix
	}

	switch mode {
	case contextexif.GPSOpenStreetMap:
		return "https://www.openstreetmap.org/?mlat=" + decimal(lat, linkPrecision) +
			"&mlon=" + decimal(lon, linkPrecision)
	case contextexif.GPSGoogleMaps:
		return "https://maps.google.com/?q=" + decimal(lat, linkPrecision) +
			"," + decimal(lon, linkPrecision)
	default:
		return hemisphere(lat, "N", "S") + ", " + hemisphere(lon, "E", "W")
	}
}

// gpsCoordinate reads one degrees/minutes/seconds triple and its hemisphere
// reference, returning signed decimal degrees. negRef is the reference letter
// that makes the value negative ("S" for latitude, "W" for longitude).
func gpsCoordinate(d *exif.Data, tag, refTag uint16, negRef string) (float64, bool) {
	e, found := d.Find(exif.GPSIFD, tag)
	if !found || e.Type != typeRational || len(e.Value) < 24 {
		return 0, false
	}

	var deg float64
	for i, weight := range []float64{1, 60, 3600} {
		num := d.ByteOrder.Uint32(e.Value[i*8 : i*8+4])
		den := d.ByteOrder.Uint32(e.Value[i*8+4 : i*8+8])
		if den == 0 {
			return 0, false
		}
		deg += float64(num) / float64(den) / weight
	}

	ref := strings.ToUpper(strings.TrimSpace(string(trimTrailingNUL(refValue(d, refTag)))))
	if ref == negRef {
		deg = -deg
	}
	return deg, true
}

// refValue reads a GPS reference tag's raw bytes, tolerating its absence — a
// file with coordinates but no hemisphere letter is read as the positive
// hemisphere rather than discarded.
func refValue(d *exif.Data, tag uint16) []byte {
	e, found := d.Find(exif.GPSIFD, tag)
	if !found {
		return nil
	}
	return e.Value
}

// hemisphere renders a signed coordinate the way a caption writes it:
// "45.7746°N" rather than a minus sign.
func hemisphere(v float64, pos, neg string) string {
	letter := pos
	if v < 0 {
		v, letter = -v, neg
	}
	return decimal(v, coordPrecision) + "°" + letter
}

// decimal formats a coordinate at prec decimals, keeping the trailing zeros a
// coordinate is conventionally written with.
func decimal(v float64, prec int) string {
	return strconv.FormatFloat(v, 'f', prec, 64)
}
