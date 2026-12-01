// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import "strings"

// ExifNotes (the Android film-logging app) writes a "Photo information:" block
// to UserComment/XPComment using its own field labels, which differ from the
// Metadata Standard this tool renders against — and it appends a
// trailing period to every value. Since Roll Data Manager (the standard-writer) does not
// exist yet, ExifNotes is how the existing library is actually tagged, so the
// reader normalises its vocabulary onto the canonical keys.
//
// Precedence: exact Metadata Standard keys win. normalizeComments passes those
// through unchanged and only uses the ExifNotes mapping to fill canonical fields
// left empty, so a future JPEG tagged by Roll Data Manager is unaffected.

// canonicalFields are the Metadata Standard keys the renderer consumes.
// A value under any of these passes through normalizeComments verbatim.
// A key absent from this list is dropped even if a [[section]] asks for it —
// which is what kept "Push/Pull" off the block until 0.5.0 gave it a line.
// Standard keys with no section to render them (Process, Frame, Roll,
// Orientation, Notes) are deliberately still absent: adding one here without a
// section changes nothing.
var canonicalFields = []string{
	"Camera", "Lens", "Film", "Filter", "Push/Pull",
	"Developed by", "Developer", "Temperature", "Time",
	"Scanner", "Scanner software", "Location",
	"FocalLength", "Exposure", "Aperture", "EI",
}

// exifNotesAlias maps a 1:1 ExifNotes label to a canonical field. Fields that
// ExifNotes splits across several labels (Film, Developer, Scanner) are composed
// separately below, not here.
var exifNotesAlias = map[string]string{
	"Developing time": "Time",
	"Filter(s) used":  "Filter",
	"Lens":            "Lens",
	"Camera":          "Camera",
	"Location":        "Location",
	"Focal length":    "FocalLength",
	"Aperture":        "Aperture",
	"Shutter":         "Exposure",
	"Shutter speed":   "Exposure",
	"ISO":             "EI",
}

// normalizeComments maps a raw parsed Comments block onto canonical field names,
// cleaning ExifNotes' trailing-period artifacts. Metadata Standard keys take
// precedence; ExifNotes aliases and composed fields only fill the gaps.
func normalizeComments(raw map[string]string) map[string]string {
	// Clean every value once (trailing period, surrounding space).
	c := make(map[string]string, len(raw))
	for k, v := range raw {
		c[k] = cleanValue(v)
	}

	out := map[string]string{}

	// 1. Pass through canonical Metadata Standard keys verbatim.
	for _, k := range canonicalFields {
		if v := c[k]; v != "" {
			out[k] = v
		}
	}
	// 2. Simple ExifNotes aliases fill any canonical gap.
	for src, dst := range exifNotesAlias {
		if out[dst] == "" && c[src] != "" {
			out[dst] = c[src]
		}
	}
	// 3. Composed fields ExifNotes splits across several labels.
	if out["Film"] == "" {
		out["Film"] = composeFilm(c)
	}
	if dev := composeDeveloper(c); dev != "" {
		out["Developer"] = dev
	}
	if out["Scanner"] == "" {
		out["Scanner"] = composeScanner(c)
	}

	// Drop any empties so the renderer's missing-value rule still fires.
	for k, v := range out {
		if v == "" {
			delete(out, k)
		}
	}
	return out
}

// cleanValue trims whitespace and a single trailing period (ExifNotes writes
// "Adonal.", "OpticFilm 8100."), leaving internal periods (e.g. "0.25x",
// "f/1.4") intact.
func cleanValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimSuffix(v, ".")
	return strings.TrimSpace(v)
}

// composeFilm builds the Film value from ExifNotes' split labels:
// "<manufacturer> <name>", plus " (<alias>)" when the stock is a rebrand of a
// differently named film (e.g. "KosmoFoto Mono (Foma Fomapan)").
func composeFilm(c map[string]string) string {
	film := strings.TrimSpace(c["Film manufacturer"] + " " + c["Film name"])
	if film == "" {
		return ""
	}
	if a := c["Alias"]; a != "" && !strings.EqualFold(a, c["Film name"]) && !strings.EqualFold(a, film) {
		film += " (" + a + ")"
	}
	return film
}

// composeDeveloper appends ExifNotes' "Developer dilution" to the developer name
// ("Adonal" + "1+50" -> "Adonal 1+50"), without duplicating a dilution the
// developer value already carries. Works for the Metadata Standard too (no dilution key ->
// developer unchanged).
func composeDeveloper(c map[string]string) string {
	dev := c["Developer"]
	if dev == "" {
		return ""
	}
	if dil := c["Developer dilution"]; dil != "" && !strings.Contains(dev, dil) {
		dev += " " + dil
	}
	return dev
}

// composeScanner joins ExifNotes' "Scanner manufacturer" and "Scanner model"
// ("Plustek" + "OpticFilm 8100"), de-duplicating when the model already names
// the maker. A plain Metadata Standard "Scanner" value wins.
func composeScanner(c map[string]string) string {
	if s := c["Scanner"]; s != "" {
		return s
	}
	return combineMakeModel(c["Scanner manufacturer"], c["Scanner model"])
}
