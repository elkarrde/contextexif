// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"bytes"
	"strings"

	"codeberg.org/elkarrde/exifscalpel/jpeg"
	"codeberg.org/elkarrde/exifscalpel/xmp"
)

// The ExifNotes app writes a structured copy of the film-photography metadata
// into XMP alongside the EXIF UserComment text block, using the AnalogExif
// schema. That XMP copy is the *preferred* source: it is cleaner (no
// trailing-period artifacts to strip) and richer than the UserComment text, and
// on scans the lens and scanner software often live ONLY here. Resolve applies
// it ahead of the UserComment block; see docs/DESIGN.md §"Data source".
//
// ReadProperties matches by namespace URI + local name, independent of the
// prefix a file happens to bind, so only the URIs below are load-bearing.
const (
	nsAnalogExif = "http://analogexif.sourceforge.net/ns/" // AnalogExif film schema
	nsAux        = "http://ns.adobe.com/exif/1.0/aux/"     // aux:Lens
	nsMSPhoto    = "http://ns.microsoft.com/photo/1.0/"    // MicrosoftPhoto:LensModel
)

// xmpWant is the set of XMP scalars we read: the AnalogExif fields that map onto
// canonical display fields, plus the two lens carriers scans use when the EXIF
// LensModel tag is absent or stale.
var xmpWant = []xmp.Property{
	{Namespace: nsAnalogExif, Name: "FilmMaker"},
	{Namespace: nsAnalogExif, Name: "Film"},
	{Namespace: nsAnalogExif, Name: "FilmAlias"},
	{Namespace: nsAnalogExif, Name: "Developer"},
	{Namespace: nsAnalogExif, Name: "DeveloperDilution"},
	{Namespace: nsAnalogExif, Name: "DeveloperTemperature"},
	{Namespace: nsAnalogExif, Name: "DevelopTime"},
	{Namespace: nsAnalogExif, Name: "ScannerMaker"},
	{Namespace: nsAnalogExif, Name: "Scanner"},
	{Namespace: nsAnalogExif, Name: "ScannerSoftware"},
	{Namespace: nsAnalogExif, Name: "Filter"},
	{Namespace: nsAux, Name: "Lens"},
	{Namespace: nsMSPhoto, Name: "LensModel"},
}

// xmpFields reads the XMP AnalogExif metadata (plus the aux/MicrosoftPhoto lens)
// from a JPEG's XMP APP1 segment and returns canonical display fields. Composed
// fields (Film, Developer, Scanner) reuse the same helpers as the ExifNotes
// UserComment path, fed the AnalogExif values through their split-key
// vocabulary — the composition rules are identical, only the source names
// differ, and the XMP values need no trailing-period cleanup. Returns nil when
// the file carries no XMP (or no AnalogExif/lens fields), which is not an error.
func xmpFields(data []byte) map[string]string {
	payload := xmpSegment(data)
	if payload == nil {
		return nil
	}
	props, err := xmp.ReadProperties(payload, xmpWant)
	if err != nil || len(props) == 0 {
		return nil
	}
	return fieldsFromXMP(props)
}

// fieldsFromXMP maps read AnalogExif/lens XMP properties onto canonical display
// fields. Split out from xmpFields so the mapping and composition are
// unit-testable without a JPEG container (xmpFields only adds the segment
// extraction and ReadProperties call around it).
func fieldsFromXMP(props map[xmp.Property]string) map[string]string {
	get := func(ns, name string) string {
		return strings.TrimSpace(props[xmp.Property{Namespace: ns, Name: name}])
	}
	ae := func(name string) string { return get(nsAnalogExif, name) }

	out := map[string]string{}
	// Film: FilmMaker + Film (+ FilmAlias) -> "KosmoFoto Mono (Foma Fomapan)".
	setIfEmpty(out, "Film", composeFilm(map[string]string{
		"Film manufacturer": ae("FilmMaker"),
		"Film name":         ae("Film"),
		"Alias":             ae("FilmAlias"),
	}))
	// Developer: Developer (+ DeveloperDilution) -> "Adonal 1+50".
	setIfEmpty(out, "Developer", composeDeveloper(map[string]string{
		"Developer":          ae("Developer"),
		"Developer dilution": ae("DeveloperDilution"),
	}))
	// Scanner: ScannerMaker + Scanner(model) -> "Plustek OpticFilm 8100".
	setIfEmpty(out, "Scanner", composeScanner(map[string]string{
		"Scanner manufacturer": ae("ScannerMaker"),
		"Scanner model":        ae("Scanner"),
	}))
	setIfEmpty(out, "Scanner software", ae("ScannerSoftware"))
	setIfEmpty(out, "Temperature", analogExifTemperature(ae("DeveloperTemperature")))
	setIfEmpty(out, "Time", ae("DevelopTime"))
	setIfEmpty(out, "Filter", ae("Filter"))
	// Lens: aux:Lens is the primary carrier; MicrosoftPhoto:LensModel mirrors it.
	setIfEmpty(out, "Lens", firstNonEmpty(get(nsAux, "Lens"), get(nsMSPhoto, "LensModel")))
	return out
}

// analogExifTemperature formats AnalogExif's DeveloperTemperature for display.
// AnalogExif stores the developing temperature as a bare Celsius number
// ("22.25"), which is ambiguous once joined into the lab line, so the °C unit is
// appended here ("22.25°C"). This applies only to the XMP source; a Metadata Standard
// Comments-block "Temperature" passes through verbatim (its writer owns the
// unit). Empty in, empty out; a value already carrying a unit is left untouched.
func analogExifTemperature(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.ContainsAny(v, "°Cc") {
		return v
	}
	return v + "°C"
}

// xmpSegment returns the raw XMP APP1 payload (prefixed with the Adobe xap
// signature, exactly what xmp.ReadProperties expects), or nil when the JPEG has
// no XMP segment. A malformed JPEG yields nil rather than an error: parseEXIF is
// the one place Resolve surfaces a fatal parse failure, and an absent or broken
// XMP packet just means "no XMP fields", never a hard stop.
func xmpSegment(data []byte) []byte {
	segs, _, err := jpeg.Parse(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	for _, s := range segs {
		if jpeg.IsXMP(s) {
			return s.Data
		}
	}
	return nil
}
