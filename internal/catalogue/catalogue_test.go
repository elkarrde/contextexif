// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package catalogue

import "testing"

// If this fails, Canonicalise silently does nothing: never ship that.
func TestEmbeddedIndexParses(t *testing.T) {
	ix, err := index()
	if err != nil {
		t.Fatal(err)
	}
	if ix.Fingerprint() == "" {
		t.Error("the embedded index has no fingerprint")
	}
}

func TestCanonicalise(t *testing.T) {
	for _, c := range []struct {
		name         string
		fields, want map[string]string
	}{
		{
			name:   "one record: the catalogue's spelling",
			fields: map[string]string{"Camera": "NIKON D800", "Film": "agfaphoto apx 400"},
			want:   map[string]string{"Camera": "Nikon D800", "Film": "AgfaPhoto APX 400"},
		},
		{
			name:   "unknown: as written",
			fields: map[string]string{"Camera": "HTC One X", "Lens": "A Series Lens"},
			want:   map[string]string{"Camera": "HTC One X", "Lens": "A Series Lens"},
		},
		{
			// Close to Leica DG Summilux records, and a suggestion is not a match.
			name:   "a near miss: as written",
			fields: map[string]string{"Lens": "LEICA DG SUMMILUX 25/F1.4"},
			want:   map[string]string{"Lens": "LEICA DG SUMMILUX 25/F1.4"},
		},
		{
			name:   "composed values name no single record",
			fields: map[string]string{"Film": "KosmoFoto Mono (Foma Fomapan)", "Developer": "Adonal 1+50"},
			want:   map[string]string{"Film": "KosmoFoto Mono (Foma Fomapan)", "Developer": "Adonal 1+50"},
		},
		{
			// Sold in several mounts, and nothing says which.
			name:   "ambiguous lens, no camera: as written",
			fields: map[string]string{"Lens": "BRIGHTIN STAR 16MM F2.8"},
			want:   map[string]string{"Lens": "BRIGHTIN STAR 16MM F2.8"},
		},
		{
			name:   "fields that name no product are left alone",
			fields: map[string]string{"Location": "Nikon D800", "Exposure": "1/125"},
			want:   map[string]string{"Location": "Nikon D800", "Exposure": "1/125"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			Canonicalise(c.fields)
			for k, want := range c.want {
				if got := c.fields[k]; got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
			if len(c.fields) != len(c.want) {
				t.Errorf("fields changed shape: %v", c.fields)
			}
		})
	}
}

// The camera breaks the tie the test above leaves open. This lens has one name in
// every mount, so it's the capitals that show the tie was broken. Repeated because
// map order varies: the hint must not depend on which field is reached first.
func TestCameraPicksTheMount(t *testing.T) {
	for i := 0; i < 20; i++ {
		fields := map[string]string{"Camera": "CANON EOS R5 MARK II", "Lens": "BRIGHTIN STAR 16MM F2.8"}
		Canonicalise(fields)
		if fields["Lens"] != "Brightin Star 16mm F2.8" || fields["Camera"] != "Canon EOS R5 Mark II" {
			t.Fatalf("got %v", fields)
		}
	}
}

func TestEmptyFields(t *testing.T) {
	fields := map[string]string{}
	Canonicalise(fields)
	if len(fields) != 0 {
		t.Errorf("created fields: %v", fields)
	}
}
