// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package contextexif

import "testing"

// TestDefaultParses guards that the embedded config.default.toml stays
// decodable and carries the sections the renderer depends on.
func TestDefaultParses(t *testing.T) {
	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default() error: %v", err)
	}
	if !cfg.General.ShowAuthorCopyright {
		t.Error("expected show_author_copyright = true in default config")
	}
	if !cfg.General.EnableExifFallback {
		t.Error("expected enable_exif_fallback = true in default config")
	}
	if len(cfg.Sections) == 0 {
		t.Fatal("default config has no [[section]] entries")
	}
	if cfg.Attribution.DefaultArtist == "" {
		t.Error("expected a default_artist fallback in [attribution]")
	}
}

// TestOrderedSectionsSorted verifies OrderedSections is monotonic by Order and
// that the attribution section carries the exif_standard source.
func TestOrderedSectionsSorted(t *testing.T) {
	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default() error: %v", err)
	}
	secs := cfg.OrderedSections()
	for i := 1; i < len(secs); i++ {
		if secs[i].Order < secs[i-1].Order {
			t.Fatalf("sections not ordered: %d before %d", secs[i-1].Order, secs[i].Order)
		}
	}
	var found bool
	for _, s := range secs {
		if s.Key == "attribution" {
			found = true
			if s.Source != SourceExifStandard {
				t.Errorf("attribution source = %q, want %q", s.Source, SourceExifStandard)
			}
		}
	}
	if !found {
		t.Error("no attribution section in default config")
	}
}

// TestJoinerOrDefault covers the middle-dot fallback and an explicit override.
func TestJoinerOrDefault(t *testing.T) {
	if got := (Section{}).JoinerOrDefault(); got != DefaultJoiner {
		t.Errorf("empty joiner = %q, want %q", got, DefaultJoiner)
	}
	if got := (Section{Joiner: " + "}).JoinerOrDefault(); got != " + " {
		t.Errorf("explicit joiner = %q, want %q", got, " + ")
	}
}
