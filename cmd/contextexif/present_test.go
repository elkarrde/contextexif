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
	"codeberg.org/elkarrde/contextexif/internal/account"
	"codeberg.org/elkarrde/contextexif/internal/catalogue"
	"codeberg.org/elkarrde/contextexif/internal/meta"
	"codeberg.org/elkarrde/contextexif/internal/ui"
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
		Questions: map[string]meta.Question{"Lens": {Choices: []catalogue.Choice{
			{Name: "Sony DT 18–55mm F3.5–5.6 SAM", Slug: "sam"},
			{Name: "Sony DT 18–55mm F3.5–5.6 SAM II", Slug: "sam-ii"},
		}}},
	}
	lines, picks := presentable(cfg, res)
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
	want := []struct{ label, text, slug string }{
		{"Sony DT 18–55mm F3.5–5.6 SAM", "🔭: Sony DT 18–55mm F3.5–5.6 SAM", "sam"},
		{"Sony DT 18–55mm F3.5–5.6 SAM II", "🔭: Sony DT 18–55mm F3.5–5.6 SAM II", "sam-ii"},
	}
	if len(l.Choices) != len(want) {
		t.Fatalf("%d choices, want %d (no Keep as written: a lens ID has no text to keep)", len(l.Choices), len(want))
	}
	for j, c := range l.Choices {
		if c.Label != want[j].label || c.Text != want[j].text || picks[c.Key].slug != want[j].slug {
			t.Errorf("choice %d = %+v (pick %+v), want %+v", j, c, picks[c.Key], want[j])
		}
	}

	// A question about a written name adds "Keep as written", which keeps the
	// row as it is and remembers that, under the question's spelling key.
	res.Fields["Lens"] = "Minolat AF 50mm F1.7"
	res.Questions = map[string]meta.Question{"Lens": {Key: "minolat af 50mm f17@minolta-sony-a", Choices: []catalogue.Choice{
		{Name: "Minolta AF 50mm F1.7", Slug: "minolta-af-50mm-f17"},
	}}}
	lines, picks = presentable(cfg, res)
	for _, l := range lines {
		if len(l.Choices) == 0 {
			continue
		}
		if len(l.Choices) != 2 {
			t.Fatalf("choices %+v, want the lens and Keep as written", l.Choices)
		}
		keep := l.Choices[1]
		if keep.Label != "Keep as written: Minolat AF 50mm F1.7" || keep.Text != l.Text {
			t.Errorf("keep = %+v, row %q", keep, l.Text)
		}
		if p := picks[keep.Key]; !p.keep || p.spelling != "minolat af 50mm f17@minolta-sony-a" {
			t.Errorf("keep's pick = %+v", p)
		}
		if p := picks[l.Choices[0].Key]; p.slug != "minolta-af-50mm-f17" || p.spelling == "" {
			t.Errorf("the lens's pick = %+v, want the slug and the spelling key", p)
		}
	}

	// A field no section shows asks nothing.
	res.Questions = map[string]meta.Question{"Nowhere": {Choices: []catalogue.Choice{{Name: "x", Slug: "x"}}}}
	lines, _ = presentable(cfg, res)
	for _, l := range lines {
		if len(l.Choices) > 0 {
			t.Errorf("a question for an unrendered field landed on %q", l.Text)
		}
	}
}

// A pick remembers the lens as owned and, for a written name, what the name
// means; "keep as written" remembers only the latter, as "".
func TestPickRemember(t *testing.T) {
	a := &account.Account{Dir: t.TempDir()}
	if err := (pick{slug: "sam-ii"}).remember(a); err != nil {
		t.Fatal(err)
	}
	if err := (pick{slug: "minolta-af-50mm-f17", spelling: "minolat@a"}).remember(a); err != nil {
		t.Fatal(err)
	}
	if err := (pick{spelling: "photoline@k", keep: true}).remember(a); err != nil {
		t.Fatal(err)
	}
	if err := (pick{}).remember(a); err != nil {
		t.Fatal(err)
	}
	owns, spelled := a.Owns(), a.Spelling()
	if !owns("sam-ii") || !owns("minolta-af-50mm-f17") {
		t.Error("a picked lens is not remembered as owned")
	}
	if s, ok := spelled("minolat@a"); !ok || s != "minolta-af-50mm-f17" {
		t.Errorf("the typo's meaning: %q, %v", s, ok)
	}
	if s, ok := spelled("photoline@k"); !ok || s != "" {
		t.Errorf("keep as written: %q, %v", s, ok)
	}
	if st := a.State(); st.Answers != 2 || st.Spellings != 2 {
		t.Errorf("state %+v: a lens-ID pick has no spelling to remember", st)
	}
}

// A camera question goes on the 📷 row; picking the body remembers it as a
// camera owned, not a lens, beside what the written name means.
func TestPresentableCamera(t *testing.T) {
	cfg, err := contextexif.Default()
	if err != nil {
		t.Fatal(err)
	}
	res := &meta.Result{
		Fields: map[string]string{"Camera": "Pentax MV1", "Lens": "smc Pentax-M 28mm F2.8"},
		Questions: map[string]meta.Question{"Camera": {Key: "camera:pentaxmv1", Choices: []catalogue.Choice{
			{Name: "Pentax MV", Slug: "pentax-mv"},
		}}},
	}
	lines, picks := presentable(cfg, res)
	var row *ui.Line
	for i := range lines {
		if len(lines[i].Choices) > 0 {
			row = &lines[i]
		}
	}
	if row == nil || !strings.HasPrefix(row.Text, "📷") || len(row.Choices) != 2 {
		t.Fatalf("the camera question: %+v", row)
	}
	if row.Choices[0].Text != "📷: Pentax MV" || row.Choices[1].Label != "Keep as written: Pentax MV1" {
		t.Errorf("choices %+v", row.Choices)
	}
	a := &account.Account{Dir: t.TempDir()}
	if err := picks[row.Choices[0].Key].remember(a); err != nil {
		t.Fatal(err)
	}
	if !a.OwnsCamera()("pentax-mv", "film") || a.Owns()("pentax-mv") {
		t.Error("the picked body should be remembered as a camera, not a lens")
	}
	if s, ok := a.Spelling()("camera:pentaxmv1"); !ok || s != "pentax-mv" {
		t.Errorf("what the written camera means: %q, %v", s, ok)
	}

	// A config showing camera and lens on one row: one question there, the
	// camera's, however the map iterates.
	cfg.Sections[0].Fields = []string{"Camera", "Lens"}
	res.Questions["Lens"] = meta.Question{Key: "k@", Choices: []catalogue.Choice{{Name: "smc Pentax-M 28mm F3.5", Slug: "m28-35"}}}
	for range 20 {
		lines, _ := presentable(cfg, res)
		for _, l := range lines {
			if len(l.Choices) == 0 {
				continue
			}
			if len(l.Choices) != 2 || l.Choices[0].Label != "Pentax MV" {
				t.Fatalf("the shared row asks %+v, want the camera's question alone", l.Choices)
			}
		}
	}
}
