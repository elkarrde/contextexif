// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package contextexif

import (
	"testing"

	"github.com/BurntSushi/toml"
)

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
	// The opposite of what this asserted through 0.6.0: nothing personal ships
	// in the embedded config, because it is embedded in every copy of the
	// binary. cmd fills the name from the OS account at run time instead.
	if cfg.Attribution.DefaultArtist != "" {
		t.Errorf("embedded config names a photographer: default_artist = %q", cfg.Attribution.DefaultArtist)
	}
	if cfg.Attribution.Owner != "" {
		t.Errorf("embedded config names an owner: owner = %q", cfg.Attribution.Owner)
	}
	if !cfg.General.CopiesOnOpen() {
		t.Error("expected copy_on_open = true in default config")
	}
	if got := cfg.Attribution.YearMode(); got != YearCapture {
		t.Errorf("default config year mode = %q, want %q", got, YearCapture)
	}
	if cfg.Attribution.OverrideExif {
		t.Error("expected override_exif = false in default config (the file's own tags win)")
	}
}

// TestYearMode covers the fallback: a config.toml written before the key
// existed leaves it empty, and a hand-edited one can carry a typo. Both must
// land on the default rather than on no year at all.
func TestYearMode(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{YearCapture, YearCapture},
		{YearCurrent, YearCurrent},
		{YearNone, YearNone},
		{"", YearCapture},        // an older config.toml, predating the key
		{"captrue", YearCapture}, // a typo
	}
	for _, tt := range tests {
		if got := (Attribution{Year: tt.in}).YearMode(); got != tt.want {
			t.Errorf("Attribution{Year: %q}.YearMode() = %q, want %q", tt.in, got, tt.want)
		}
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

// TestLabelOrDefault covers the tooltip name a section carries: the configured
// label when there is one, and otherwise the field names the line is made of —
// the fallback is what a config.toml written before 0.7.1 gets, and it has to
// say something useful rather than nothing.
func TestLabelOrDefault(t *testing.T) {
	explicit := Section{Key: "lab", Label: "Lab", Fields: []string{"Developer"}}
	if got := explicit.LabelOrDefault(); got != "Lab" {
		t.Errorf("explicit label = %q, want %q", got, "Lab")
	}

	fromFields := Section{Key: "lab", Fields: []string{"Developed by", "Developer"}}
	want := "Developed by" + DefaultJoiner + "Developer"
	if got := fromFields.LabelOrDefault(); got != want {
		t.Errorf("label from fields = %q, want %q", got, want)
	}

	if got := (Section{Key: "lab"}).LabelOrDefault(); got != "lab" {
		t.Errorf("label with no fields = %q, want the key %q", got, "lab")
	}
}

// TestDefaultSectionsAreLabelled checks the shipped config names every section
// outright rather than leaning on the field-name fallback: these are the
// tooltips the window actually shows, and "FocalLength · Exposure · Aperture ·
// EI" is a field list, not an explanation.
func TestDefaultSectionsAreLabelled(t *testing.T) {
	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default(): %v", err)
	}
	for _, s := range cfg.Sections {
		if s.Label == "" {
			t.Errorf("section %q ships without a label", s.Key)
		}
	}
}

// TestOptionalBoolDefaults covers the pointer-valued switches: a config.toml
// written before either key existed leaves it absent, and absent must mean the
// documented default rather than Go's zero value — otherwise upgrading the app
// would silently turn the auto-copy and the © line off.
func TestOptionalBoolDefaults(t *testing.T) {
	off := false
	on := true

	if !(General{}).CopiesOnOpen() {
		t.Error("an absent copy_on_open must mean the default, which is on")
	}
	if (General{CopyOnOpen: &off}).CopiesOnOpen() {
		t.Error("copy_on_open = false was not honoured")
	}
	if !(General{CopyOnOpen: &on}).CopiesOnOpen() {
		t.Error("copy_on_open = true was not honoured")
	}

	if !(General{}).IdentifiesGear() {
		t.Error("an absent identify_gear must mean the default, which is on")
	}
	if (General{IdentifyGear: &off}).IdentifiesGear() {
		t.Error("identify_gear = false was not honoured")
	}

	if !(Section{}).CheckedByDefault() {
		t.Error("an absent checked_by_default must mean the default, which is checked")
	}
	if (Section{Checked: &off}).CheckedByDefault() {
		t.Error("checked_by_default = false was not honoured")
	}
}

// TestOptionalBoolsDecode proves the pointers survive a real decode: a file
// that sets neither key leaves both nil (the default), and one that sets them
// to false says false rather than "unset".
func TestOptionalBoolsDecode(t *testing.T) {
	var silent Config
	if _, err := toml.Decode(`
[general]
show_author_copyright = true
[[section]]
key = "attribution"
`, &silent); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !silent.General.CopiesOnOpen() || !silent.Sections[0].CheckedByDefault() {
		t.Error("a config that mentions neither key must get both defaults")
	}

	var explicit Config
	if _, err := toml.Decode(`
[general]
copy_on_open = false
[[section]]
key = "attribution"
checked_by_default = false
`, &explicit); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if explicit.General.CopiesOnOpen() {
		t.Error("copy_on_open = false did not survive the decode")
	}
	if explicit.Sections[0].CheckedByDefault() {
		t.Error("checked_by_default = false did not survive the decode")
	}
}
