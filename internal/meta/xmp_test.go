// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"testing"

	"codeberg.org/elkarrde/exifscalpel/xmp"
)

// props builds a read-result map keyed the way fieldsFromXMP expects, from
// (namespace, name, value) triples.
func props(triples ...[3]string) map[xmp.Property]string {
	m := map[xmp.Property]string{}
	for _, t := range triples {
		m[xmp.Property{Namespace: t[0], Name: t[1]}] = t[2]
	}
	return m
}

// A full AnalogExif set (from Scan-260309-0008) maps and composes exactly like
// the ExifNotes UserComment path, but without the trailing-period cleanup, and
// the aux lens surfaces where the EXIF LensModel is stale/absent.
func TestFieldsFromXMP_Full(t *testing.T) {
	got := fieldsFromXMP(props(
		[3]string{nsAnalogExif, "FilmMaker", "KosmoFoto"},
		[3]string{nsAnalogExif, "Film", "Mono"},
		[3]string{nsAnalogExif, "FilmAlias", "Foma Fomapan"},
		[3]string{nsAnalogExif, "Developer", "Adonal"},
		[3]string{nsAnalogExif, "DeveloperDilution", "1+50"},
		[3]string{nsAnalogExif, "DeveloperTemperature", "22.25"},
		[3]string{nsAnalogExif, "DevelopTime", "19 min"},
		[3]string{nsAnalogExif, "ScannerMaker", "Plustek"},
		[3]string{nsAnalogExif, "Scanner", "OpticFilm 8100"},
		[3]string{nsAnalogExif, "ScannerSoftware", "VueScan x64 9.5.60"},
		[3]string{nsAux, "Lens", "Tokina SZ-X 80-200mm F4.5-5.6"},
	))
	want := map[string]string{
		"Film":             "KosmoFoto Mono (Foma Fomapan)",
		"Developer":        "Adonal 1+50",
		"Temperature":      "22.25°C",
		"Time":             "19 min",
		"Scanner":          "Plustek OpticFilm 8100",
		"Scanner software": "VueScan x64 9.5.60",
		"Lens":             "Tokina SZ-X 80-200mm F4.5-5.6",
	}
	assertFields(t, got, want)
}

// aux:Lens is preferred; MicrosoftPhoto:LensModel is used only when aux is
// absent (both carry the same value on real files, but aux is the primary).
func TestFieldsFromXMP_LensPrecedence(t *testing.T) {
	auxWins := fieldsFromXMP(props(
		[3]string{nsAux, "Lens", "aux lens"},
		[3]string{nsMSPhoto, "LensModel", "ms lens"},
	))
	if auxWins["Lens"] != "aux lens" {
		t.Errorf("aux:Lens should win: got %q", auxWins["Lens"])
	}
	msFallback := fieldsFromXMP(props(
		[3]string{nsMSPhoto, "LensModel", "ms lens"},
	))
	if msFallback["Lens"] != "ms lens" {
		t.Errorf("MicrosoftPhoto:LensModel should fill when aux absent: got %q", msFallback["Lens"])
	}
}

// A scanner-software-only frame (K5__8197: no AnalogExif Scanner model) yields a
// Scanner-software field with no Scanner — the renderer's missing-value rule then
// prints the software alone. A lone Filter surfaces too.
func TestFieldsFromXMP_Partial(t *testing.T) {
	got := fieldsFromXMP(props(
		[3]string{nsAnalogExif, "ScannerSoftware", "ansel 0.0.0+355~gfa791ceeb"},
		[3]string{nsAnalogExif, "Filter", "Black mist 0.25x"},
		[3]string{nsAux, "Lens", "Photoline AF Wide II 24mm F2.8"},
	))
	want := map[string]string{
		"Scanner software": "ansel 0.0.0+355~gfa791ceeb",
		"Filter":           "Black mist 0.25x",
		"Lens":             "Photoline AF Wide II 24mm F2.8",
	}
	assertFields(t, got, want)
	if _, ok := got["Scanner"]; ok {
		t.Errorf("Scanner should be absent with no ScannerMaker/Scanner model, got %q", got["Scanner"])
	}
}

// No properties -> no fields (and no panic): a file with an XMP packet carrying
// none of our keys contributes nothing.
func TestFieldsFromXMP_Empty(t *testing.T) {
	if got := fieldsFromXMP(props()); len(got) != 0 {
		t.Errorf("empty props should yield no fields, got %v", got)
	}
}

// assertFields checks got has exactly the wanted keys/values (no extras).
func assertFields(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("field %q = %q, want %q", k, got[k], v)
		}
	}
	for k, v := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected field %q = %q", k, v)
		}
	}
}
