// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import "testing"

// realExifNotesBlock is the UserComment from masterdata/testdata's
// Scan-260309-0008, verbatim (leading tabs, trailing periods, header line).
const realExifNotesBlock = "Photo information: \n" +
	"\tFilm type: 135. \n" +
	"\tFilm manufacturer: KosmoFoto. \n" +
	"\tFilm name: Mono. \n" +
	"\tAlias: Foma Fomapan. \n" +
	"\tDeveloper: Adonal. \n" +
	"\tProcess: B&W. \n" +
	"\tDeveloper maker: Adox. \n" +
	"\tDeveloper dilution: 1+50. \n" +
	"\tDeveloping time: 19 min. \n" +
	"\tExposure number: 8. \n" +
	"\tScanner manufacturer: Plustek. \n" +
	"\tScanner model: OpticFilm 8100.\n"

// TestNormalizeExifNotesBlock is the end-to-end check: the raw ExifNotes block
// maps onto canonical fields, composed and period-cleaned.
func TestNormalizeExifNotesBlock(t *testing.T) {
	got := normalizeComments(ParseCommentsBlock(realExifNotesBlock))

	want := map[string]string{
		"Film":      "KosmoFoto Mono (Foma Fomapan)",
		"Developer": "Adonal 1+50",
		"Time":      "19 min",
		"Scanner":   "Plustek OpticFilm 8100",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	// ExifNotes-only labels must not leak through as canonical fields.
	for _, leak := range []string{"Film name", "Developer dilution", "Scanner model", "Process"} {
		if _, ok := got[leak]; ok {
			t.Errorf("non-canonical key %q leaked into output", leak)
		}
	}
}

// TestCleanValue covers the trailing-period strip and internal-period keep.
func TestCleanValue(t *testing.T) {
	cases := map[string]string{
		"Adonal.":              "Adonal",
		"OpticFilm 8100.":      "OpticFilm 8100",
		"  Black mist 0.25x. ": "Black mist 0.25x",
		"f/1.4":                "f/1.4",
		"":                     "",
	}
	for in, want := range cases {
		if got := cleanValue(in); got != want {
			t.Errorf("cleanValue(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFilterAndFilmName covers a single-field film (no manufacturer) and the
// "Filter(s) used" alias seen in K5__8197.
func TestFilterAndFilmName(t *testing.T) {
	got := normalizeComments(map[string]string{
		"Film name":      "HP5 Plus",
		"Filter(s) used": "Black mist 0.25x.",
	})
	if got["Film"] != "HP5 Plus" {
		t.Errorf("Film = %q, want %q", got["Film"], "HP5 Plus")
	}
	if got["Filter"] != "Black mist 0.25x" {
		t.Errorf("Filter = %q, want %q", got["Filter"], "Black mist 0.25x")
	}
}

// TestStandardPassthrough confirms exact-standard keys win over the ExifNotes
// mapping and are left untouched.
func TestStandardPassthrough(t *testing.T) {
	got := normalizeComments(map[string]string{
		"Film":      "Kodak T-Max P3200",
		"Developer": "Rodinal 1+50",
		"Scanner":   "Plustek OpticFilm 8100",
	})
	for k, want := range map[string]string{
		"Film":      "Kodak T-Max P3200",
		"Developer": "Rodinal 1+50",
		"Scanner":   "Plustek OpticFilm 8100",
	} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
}

// TestPushPullPassesThrough guards the pairing a config section alone cannot
// provide: a [[section]] asking for a field renders nothing unless that key is
// also in canonicalFields, which is what kept Push/Pull off the block before
// 0.5.0. The keys with no section of their own stay dropped.
func TestPushPullPassesThrough(t *testing.T) {
	got := normalizeComments(map[string]string{
		"Push/Pull":   "+2",
		"Film":        "Ilford HP5 Plus",
		"Orientation": "Portrait", // in the standard's vocabulary, no section
	})
	if got["Push/Pull"] != "+2" {
		t.Errorf("Push/Pull = %q, want %q", got["Push/Pull"], "+2")
	}
	if _, ok := got["Orientation"]; ok {
		t.Errorf("Orientation passed through with no section to render it: %q", got["Orientation"])
	}
}

// TestCombineMakeModel covers the Horizon 202 case, brand de-duplication,
// two-word makers, and empty inputs.
func TestCombineMakeModel(t *testing.T) {
	cases := []struct{ mk, model, want string }{
		{"Horizon", "202", "Horizon 202"},
		{"PENTAX", "PENTAX K-5", "PENTAX K-5"},
		{"NIKON CORPORATION", "NIKON D800", "NIKON D800"},
		{"MINOLTA", "XD-7", "MINOLTA XD-7"},
		{"OLYMPUS IMAGING CORP.", "C-5000Z", "OLYMPUS C-5000Z"},
		// Corporate words glued together by a comma, as the E-1 writes them.
		{"OLYMPUS OPTICAL CO.,LTD", "E-1", "OLYMPUS E-1"},
		{"Minolta Co., Ltd.", "DiMAGE 7", "Minolta DiMAGE 7"},
		// A division's name is corporate too: the brand is Samsung.
		{"SAMSUNG TECHWIN CO.,LTD", "EX1", "SAMSUNG EX1"},
		// Two-word makers: the whole brand is kept, not just its first word.
		{"KONICA MINOLTA", "DYNAX 7D", "KONICA MINOLTA DYNAX 7D"},
		{"Zenza Bronica", "GS-1", "Zenza Bronica GS-1"},
		{"SONY", "SLT-A55V", "SONY SLT-A55V"},
		{"Panasonic", "DMC-L1", "Panasonic DMC-L1"},
		{"", "202", "202"},
		{"Horizon", "", "Horizon"},
	}
	for _, c := range cases {
		if got := combineMakeModel(c.mk, c.model); got != c.want {
			t.Errorf("combineMakeModel(%q, %q) = %q, want %q", c.mk, c.model, got, c.want)
		}
	}
}
