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

	// Locks the resolved emoji/value separator: "emoji: value", not "emoji value".
	if !strings.Contains(out, "📷: Pentax MX") {
		t.Errorf("camera line missing or wrong separator (want %q):\n%s", "📷: Pentax MX", out)
	}
	if strings.Contains(out, "\n\n") {
		t.Errorf("blank line leaked into output:\n%q", out)
	}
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

// TestAttributionToggle confirms show_author_copyright suppresses the © line,
// and that when shown it uses the symbol style ("© Artist · ...") — no colon —
// per docs/DESIGN.md, unlike the colon-labelled sections.
func TestAttributionToggle(t *testing.T) {
	fields := map[string]string{
		"Camera":    "Pentax MX",
		"Artist":    "Someone",
		"Copyright": "All rights reserved.",
	}

	on := mustDefault(t)
	out := render.Block(on, fields)
	if !strings.Contains(out, "© Someone · All rights reserved.") {
		t.Errorf("attribution should render symbol style \"© Someone · ...\":\n%s", out)
	}
	if strings.Contains(out, "©:") {
		t.Errorf("attribution must not use the colon separator:\n%s", out)
	}

	off := mustDefault(t)
	off.General.ShowAuthorCopyright = false
	if out := render.Block(off, fields); strings.Contains(out, "©") {
		t.Errorf("attribution rendered despite toggle off:\n%s", out)
	}
}
