// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package render_test

import (
	"strings"
	"testing"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/render"
)

func mustDefault(t *testing.T) contextexif.Config {
	t.Helper()
	cfg, err := contextexif.Default()
	if err != nil {
		t.Fatalf("Default(): %v", err)
	}
	return cfg
}

// TestBlockDropsEmptySections checks the missing-value rule: a section with no
// populated field produces no line at all.
func TestBlockDropsEmptySections(t *testing.T) {
	cfg := mustDefault(t)
	fields := map[string]string{
		"Camera": "Pentax MX",
		"Film":   "Kodak T-Max P3200",
		// no Lens, no Filter, no Scanner, no Location, no Lab, no Exposure
	}
	out := render.Block(cfg, fields)

	if !strings.Contains(out, "Pentax MX") {
		t.Errorf("camera line missing:\n%s", out)
	}
	if strings.Contains(out, "\n\n") {
		t.Errorf("blank line leaked into output:\n%q", out)
	}
	// Attribution defaults are always present in the default config.
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			t.Errorf("empty line in output:\n%q", out)
		}
	}
}

// TestBlockJoinerAndPrefix verifies per-section joiners, the EI label prefix,
// and that an absent middle field leaves no dangling separator.
func TestBlockJoinerAndPrefix(t *testing.T) {
	cfg := mustDefault(t)
	fields := map[string]string{
		"Exposure": "1/125",
		"Aperture": "ƒ/7.1",
		"EI":       "1600",
		// FocalLength absent -> must not produce a leading " · "
	}
	out := render.Block(cfg, fields)

	want := "1/125 · ƒ/7.1 · ISO 1600"
	if !strings.Contains(out, want) {
		t.Errorf("exposure line = %q, want it to contain %q", out, want)
	}
	if strings.Contains(out, " ·  ·") || strings.Contains(out, "·  1/125") {
		t.Errorf("dangling joiner in output: %q", out)
	}
}

// TestAttributionToggle confirms show_author_copyright suppresses the © line.
func TestAttributionToggle(t *testing.T) {
	cfg := mustDefault(t)
	cfg.General.ShowAuthorCopyright = false
	fields := map[string]string{
		"Camera":    "Pentax MX",
		"Artist":    "Someone",
		"Copyright": "All rights reserved.",
	}
	if out := render.Block(cfg, fields); strings.Contains(out, "©") {
		t.Errorf("attribution rendered despite toggle off:\n%s", out)
	}
}
