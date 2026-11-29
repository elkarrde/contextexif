// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"strings"
	"testing"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/catalogue"
	"codeberg.org/elkarrde/contextexif/internal/meta"
)

// presentable puts a question on the row of the section that shows its field,
// and renders each choice as that whole row — through the section's own emoji
// and joiner — so the window only ever swaps text.
func TestPresentableChoices(t *testing.T) {
	cfg, err := contextexif.Default()
	if err != nil {
		t.Fatal(err)
	}
	res := &meta.Result{
		Fields: map[string]string{"Camera": "KONICA MINOLTA DYNAX 7D", "FocalLength": "35mm"},
		Questions: map[string][]catalogue.Choice{"Lens": {
			{Name: "Sony DT 18–55mm F3.5–5.6 SAM", Slug: "sam"},
			{Name: "Sony DT 18–55mm F3.5–5.6 SAM II", Slug: "sam-ii"},
		}},
	}
	lines := presentable(cfg, res)
	var asking []int
	for i, l := range lines {
		if len(l.Choices) > 0 {
			asking = append(asking, i)
		}
	}
	if len(asking) != 1 {
		t.Fatalf("%d rows ask, want 1", len(asking))
	}
	l := lines[asking[0]]
	if !strings.HasPrefix(l.Text, "🔭") || !l.Unset {
		t.Errorf("the question sits on %q (unset %v), want the empty 🔭 row", l.Text, l.Unset)
	}
	want := []struct{ label, text, key string }{
		{"Sony DT 18–55mm F3.5–5.6 SAM", "🔭: Sony DT 18–55mm F3.5–5.6 SAM", "sam"},
		{"Sony DT 18–55mm F3.5–5.6 SAM II", "🔭: Sony DT 18–55mm F3.5–5.6 SAM II", "sam-ii"},
	}
	for j, c := range l.Choices {
		if c.Label != want[j].label || c.Text != want[j].text || c.Key != want[j].key {
			t.Errorf("choice %d = %+v, want %+v", j, c, want[j])
		}
	}

	// A field no section shows asks nothing.
	res.Questions = map[string][]catalogue.Choice{"Nowhere": {{Name: "x", Slug: "x"}}}
	for _, l := range presentable(cfg, res) {
		if len(l.Choices) > 0 {
			t.Errorf("a question for an unrendered field landed on %q", l.Text)
		}
	}
}
