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

// TestLinesOffersUnsetSections covers what the window's "Show unset" button is
// built on: every configured section comes back, the ones nothing filled marked
// Unset and carrying just their label, and Block still prints only the rest.
func TestLinesOffersUnsetSections(t *testing.T) {
	cfg := mustDefault(t)
	fields := map[string]string{"Camera": "Pentax MX"}

	lines := render.Lines(cfg, fields)
	if len(lines) != len(cfg.Sections) {
		t.Fatalf("Lines() returned %d lines for %d sections", len(lines), len(cfg.Sections))
	}

	byKey := map[string]render.Line{}
	for _, l := range lines {
		byKey[l.Key] = l
	}

	if got := byKey["camera"]; got.Unset || got.Text != "📷: Pentax MX" {
		t.Errorf("camera line = %+v, want the rendered line, not unset", got)
	}
	// The label alone, with the separator, ready to be typed into.
	if got := byKey["lab"]; !got.Unset || got.Text != "🧪"+render.EmojiSep {
		t.Errorf("lab line = %+v, want an unset line holding its label", got)
	}
	// An unset line is never pre-checked: there is nothing in it to include.
	if byKey["lab"].Checked {
		t.Error("an unset line must start unchecked")
	}
	// The attribution line keeps its symbol style even when unset.
	if got := byKey["attribution"]; !got.Unset || got.Text != "© " {
		t.Errorf("attribution line = %+v, want the symbol-style label", got)
	}

	if out := render.Block(cfg, fields); out != "📷: Pentax MX" {
		t.Errorf("Block printed an unset section:\n%s", out)
	}
}

// TestLinesCheckedByDefault covers the per-section checkbox state: on unless
// the section says otherwise, which is what puts the © line in the window but
// out of the first copy.
func TestLinesCheckedByDefault(t *testing.T) {
	cfg := mustDefault(t)
	off := false
	for i := range cfg.Sections {
		if cfg.Sections[i].Key == "attribution" {
			cfg.Sections[i].Checked = &off
		}
	}
	fields := map[string]string{"Camera": "Pentax MX", "Artist": "Neven Falica"}

	for _, l := range render.Lines(cfg, fields) {
		switch l.Key {
		case "camera":
			if !l.Checked {
				t.Error("camera line should start checked")
			}
		case "attribution":
			if l.Unset {
				t.Fatal("attribution should have rendered from the Artist field")
			}
			if l.Checked {
				t.Error("checked_by_default = false did not reach the line")
			}
		}
	}

	// Block is unaffected: what is copied is the window's business, and the
	// text block is still the whole rendered output.
	if !strings.Contains(render.Block(cfg, fields), "© Neven Falica") {
		t.Error("Block dropped a line that is merely unchecked")
	}
}

// TestLinesHidesAttributionEntirely checks that show_author_copyright = false
// removes the © line rather than offering it as unset — the switch says the
// line is not wanted, and "Show unset" must not hand it back.
func TestLinesHidesAttributionEntirely(t *testing.T) {
	cfg := mustDefault(t)
	cfg.General.ShowAuthorCopyright = false
	for _, l := range render.Lines(cfg, map[string]string{"Artist": "Neven Falica"}) {
		if l.Key == "attribution" {
			t.Errorf("attribution line survived show_author_copyright = false: %+v", l)
		}
	}
}

// TestLinesCarrySectionLabels checks that every line — rendered or unset —
// comes back naming its section in plain words. That name is the window's
// tooltip, and the unset lines are the ones that need it most: an unset row is
// an emoji and an empty box, with nothing else to say what belongs in it.
func TestLinesCarrySectionLabels(t *testing.T) {
	cfg := mustDefault(t)
	lines := render.Lines(cfg, map[string]string{"Camera": "Pentax MX"})

	labels := map[string]string{}
	for _, s := range cfg.Sections {
		labels[s.Key] = s.LabelOrDefault()
	}
	for _, l := range lines {
		if l.Label == "" {
			t.Errorf("line %q (unset=%v) carries no label", l.Key, l.Unset)
			continue
		}
		if want := labels[l.Key]; l.Label != want {
			t.Errorf("line %q label = %q, want %q", l.Key, l.Label, want)
		}
	}
}
