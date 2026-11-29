// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package catalogue

import (
	"testing"

	names "github.com/elkarrde/geardb-names"
)

// LensByID against the embedded catalogue, with evidence written by hand so each
// narrowing step is driven on its own. The fixtures in testdata/ cover the same
// function end to end from real files; these reach the branches no photograph in
// the library happens to take. They lean on catalogue rows (LensType 25551 and
// 55), so a catalogue release that changes those rows will say so here.
func TestLensByID(t *testing.T) {
	const dynax, slt = "KONICA MINOLTA DYNAX 7D", "SONY SLT-A55V"
	beercan := "Minolta AF Zoom 70–210mm F4"
	sam := "Sony DT 18–55mm F3.5–5.6 SAM"
	tests := []struct {
		name    string
		e       LensEvidence
		written string
		want    string // "" means no name
	}{
		// 25551 is a Minolta 70-210mm F4 and three Sigmas (70-200 F2.8 twice,
		// 75-200 F2.8-3.5). At 180mm all four are in range.
		{"range alone leaves four", LensEvidence{ID: 25551, Camera: dynax, Focal: 180}, "", ""},
		{"max aperture f/4 leaves the Minolta", LensEvidence{ID: 25551, Camera: dynax, Focal: 180, MaxAperture: 4}, "", beercan},
		{"max aperture f/2.8 leaves two Sigmas, no default", LensEvidence{ID: 25551, Camera: dynax, Focal: 180, MaxAperture: 2.8}, "", ""},
		{"LensInfo settles what the frame cannot", LensEvidence{ID: 25551, Camera: slt, Focal: 180, LensInfo: [4]float64{70, 210, 4, 4}}, "", beercan},
		{"past every Sigma's long end", LensEvidence{ID: 25551, Camera: dynax, Focal: 210}, "", beercan},

		// 55 is the SAM and the SAM II: same spec, both needs_review, SAM the default.
		{"generations: the default", LensEvidence{ID: 55, Camera: dynax, Focal: 35}, "", sam},

		// The written name replaces only when it agrees.
		{"agrees with the short form", LensEvidence{ID: 25551, Camera: slt, Focal: 210}, "70-210mm F4", beercan},
		{"disagrees on focal length", LensEvidence{ID: 25551, Camera: slt, Focal: 210}, "75-200mm F2.8-3.5", ""},
		{"no spec to compare", LensEvidence{ID: 25551, Camera: slt, Focal: 210}, "Sigma Lens", ""},

		// Guards.
		{"no AF lens", LensEvidence{ID: 65535, Camera: dynax}, "", ""},
		{"a body the catalogue doesn't know", LensEvidence{ID: 55, Camera: "Sony D6503"}, "", ""},
		{"a body of another mount", LensEvidence{ID: 55, Camera: "NIKON D800"}, "", ""},
		{"a number no record reports", LensEvidence{ID: 12345, Camera: dynax}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.e.System = names.MinoltaA
			got, ok := LensByID(tt.e, tt.written)
			if ok != (tt.want != "") || got != tt.want {
				t.Errorf("LensByID = %q, %v; want %q", got, ok, tt.want)
			}
		})
	}
}

// choose's second rule, on rows written by hand: no catalogue row today pairs a
// default with a same-spec lens *not* flagged needs_review, but that is exactly
// the case the rule exists to refuse — two different lenses that happen to
// share a spec, with nothing to say one is a generation of the other.
func TestChoose(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	spec := &names.Spec{FocalMin: f(50), ApertureMax: f(1.7)}
	other := &names.Spec{FocalMin: f(50), ApertureMax: f(1.4)}
	row := func(name string, s *names.Spec, def, review bool) names.LensID {
		return names.LensID{Lens: &names.Record{Name: name, Spec: s},
			LensType: names.LensType{IsDefault: def, NeedsReview: review}}
	}
	tests := []struct {
		name string
		rows []names.LensID
		want string
	}{
		{"one row", []names.LensID{row("A", spec, false, false)}, "A"},
		{"a flagged generation", []names.LensID{row("A", spec, true, true), row("A II", spec, false, true)}, "A"},
		{"same spec, not flagged", []names.LensID{row("A", spec, true, false), row("B", spec, false, false)}, ""},
		{"flagged, other spec", []names.LensID{row("A", spec, true, true), row("B", other, false, true)}, ""},
		{"no default", []names.LensID{row("A", spec, false, true), row("A II", spec, false, true)}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := choose(tt.rows)
			name := ""
			if ok {
				name = got.Lens.Name
			}
			if name != tt.want {
				t.Errorf("choose = %q, want %q", name, tt.want)
			}
		})
	}
}
