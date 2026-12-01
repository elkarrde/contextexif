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

// IdentifyByID against the embedded catalogue, with evidence written by hand so
// each narrowing step is driven on its own. The fixtures in testdata/ cover the
// same function end to end from real files; these reach the branches no
// photograph in the library happens to take. They lean on catalogue rows
// (LensType 25551 and 55), so a catalogue release that changes those rows will
// say so here.
func TestIdentifyByID(t *testing.T) {
	const dynax, slt = "KONICA MINOLTA DYNAX 7D", "SONY SLT-A55V"
	const beercan = "Minolta AF Zoom 70\u2013210mm F4"
	tests := []struct {
		name    string
		e       LensEvidence
		written string
		want    string // the lens named, or "" when the photograph leaves it open
	}{
		// 25551 is a Minolta 70-210mm F4 and three Sigmas (70-200 F2.8 twice,
		// 75-200 F2.8-3.5). At 180mm all four are in range.
		{name: "range alone leaves four: the number stays a number",
			e: LensEvidence{ID: 25551, Camera: dynax, Focal: 180}},
		{name: "max aperture f/4 leaves the Minolta",
			e: LensEvidence{ID: 25551, Camera: dynax, Focal: 180, MaxAperture: 4}, want: beercan},
		{name: "max aperture f/2.8 leaves two Sigmas: still open",
			e: LensEvidence{ID: 25551, Camera: dynax, Focal: 180, MaxAperture: 2.8}},
		{name: "LensInfo settles what the frame cannot",
			e: LensEvidence{ID: 25551, Camera: slt, Focal: 180, LensInfo: [4]float64{70, 210, 4, 4}}, want: beercan},
		{name: "past every Sigma's long end",
			e: LensEvidence{ID: 25551, Camera: dynax, Focal: 210}, want: beercan},

		// 55 is the SAM and the SAM II: same spec, so the evidence can't choose.
		{name: "generations: the evidence can't choose, so nothing is named",
			e: LensEvidence{ID: 55, Camera: dynax, Focal: 35}},

		// The written name narrows, and only what agrees with it is named.
		{name: "agrees with the short form",
			e: LensEvidence{ID: 25551, Camera: slt, Focal: 180}, written: "70-210mm F4", want: beercan},
		{name: "disagrees with every record", e: LensEvidence{ID: 25551, Camera: slt, Focal: 210}, written: "50mm F1.7"},
		{name: "no spec to compare", e: LensEvidence{ID: 25551, Camera: slt, Focal: 210}, written: "Sigma Lens"},

		// Guards.
		{name: "no AF lens", e: LensEvidence{ID: 65535, Camera: dynax}},
		{name: "a body the catalogue doesn't know", e: LensEvidence{ID: 55, Camera: "Sony D6503"}},
		{name: "a body of another mount", e: LensEvidence{ID: 55, Camera: "NIKON D800"}},
		{name: "a number no record reports", e: LensEvidence{ID: 12345, Camera: dynax}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.e.System = names.MinoltaA
			got := IdentifyByID(tt.e, tt.written)
			if got.Name != tt.want {
				t.Errorf("Name = %q, want %q", got.Name, tt.want)
			}
			if (got.Name == "") != (got.Slug == "") {
				t.Errorf("Name %q with slug %q", got.Name, got.Slug)
			}
		})
	}
}
