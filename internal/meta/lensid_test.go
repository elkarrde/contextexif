// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The evidence lensEvidence reads from the committed A-mount fixtures, compared
// against what kmd-exif reads from the same originals. TestLensFromID shows the
// names that come out; this pins the numbers going in, which a lens that is the
// only record for its ID would never notice going wrong.
func TestLensEvidence(t *testing.T) {
	tests := []struct {
		file     string
		id       int
		camera   string
		focal    float64
		maxAp    float64
		lensInfo [4]float64
	}{
		{"lens-id-sony.jpg", 25501, "SONY SLT-A55V", 50, 1.7, [4]float64{50, 50, 1.7, 1.7}},
		{"lens-id-frame.jpg", 25551, "KONICA MINOLTA DYNAX 7D", 210, 4, [4]float64{}},
		{"lens-id-generations.jpg", 55, "KONICA MINOLTA DYNAX 7D", 35, 4.5, [4]float64{}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			d, payload, err := parseEXIF(data)
			if err != nil {
				t.Fatal(err)
			}
			e, ok := lensEvidence(d, payload)
			if !ok {
				t.Fatal("no lens ID read")
			}
			if e.ID != tt.id || e.Camera != tt.camera || e.Focal != tt.focal || e.LensInfo != tt.lensInfo {
				t.Errorf("evidence = %+v", e)
			}
			// MaxApertureValue is APEX (Av = 2·log2 N) in hundredths: 1.53 is
			// f/1.699, 4.34 is f/4.500. Close enough to tell from an unconverted
			// Av, which at f/4 happens to be 4 either way.
			if math.Abs(e.MaxAperture-tt.maxAp) > 0.01 {
				t.Errorf("max aperture f/%.3f, want about f/%g", e.MaxAperture, tt.maxAp)
			}
		})
	}

	// Not from a Minolta or Sony: the Pentax's numeric ID is not read at all.
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "lens-makernote-numeric.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	d, payload, _ := parseEXIF(data)
	if e, ok := lensEvidence(d, payload); ok {
		t.Errorf("a Pentax MakerNote read as an A-mount lens ID: %+v", e)
	}
}
