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
	"codeberg.org/elkarrde/contextexif/internal/ui"
)

// presentable puts a notice under the row of the section that shows its field,
// leaves the row's own text alone, and keeps the note out of the copy.
func TestPresentableNotes(t *testing.T) {
	cfg, err := contextexif.Default()
	if err != nil {
		t.Fatal(err)
	}
	res := &meta.Result{
		Fields: map[string]string{"Camera": "Pentax MV1", "Lens": "smc Pentax-M 28mm F2.8"},
		Notices: map[string]catalogue.Notice{
			"Camera": {Name: "Pentax MV1", Have: []string{"Pentax MV"}},
			"Lens":   {Name: "smc Pentax-M 28mm F2.8"},
		},
	}
	lines := presentable(cfg, res)
	notes := map[string][]ui.Note{}
	for _, l := range lines {
		if len(l.Notes) > 0 {
			notes[l.Text] = l.Notes
		}
	}
	cam, lens := notes["📷: Pentax MV1"], notes["🔭: smc Pentax-M 28mm F2.8"]
	if len(notes) != 2 || len(cam) != 1 || len(lens) != 1 {
		t.Fatalf("notes landed on %v, want one under 📷 and one under 🔭", notes)
	}
	if want := "⚠ This camera isn't in your iso3200.net collection (closest there: Pentax MV). " +
		"Roll Data Manager can correct the file."; cam[0].Text != want {
		t.Errorf("camera note %q,\nwant %q", cam[0].Text, want)
	}
	if want := "⚠ This lens isn't in your iso3200.net collection. Roll Data Manager can correct the file."; lens[0].Text != want {
		t.Errorf("lens note %q,\nwant %q", lens[0].Text, want)
	}
	if !strings.Contains(cam[0].Tooltip, "Roll Data Manager") {
		t.Errorf("the tooltip should say where to correct the file: %q", cam[0].Tooltip)
	}
	text := (ui.Request{Lines: lines}).Text()
	if strings.Contains(text, "⚠") || !strings.Contains(text, "📷: Pentax MV1") {
		t.Errorf("the copy should be the rows alone, as the file has them:\n%s", text)
	}

	// A config showing camera and lens on one row: both notes there, the
	// camera's first, however the map iterates.
	cfg.Sections[0].Fields = []string{"Camera", "Lens"}
	for range 20 {
		for _, l := range presentable(cfg, res) {
			if len(l.Notes) == 0 {
				continue
			}
			if len(l.Notes) != 2 || !strings.Contains(l.Notes[0].Text, "This camera") {
				t.Fatalf("the shared row's notes: %+v", l.Notes)
			}
		}
	}

	// A field no section shows has nowhere to put a note.
	res.Notices = map[string]catalogue.Notice{"Nowhere": {Name: "x"}}
	for _, l := range presentable(cfg, res) {
		if len(l.Notes) > 0 {
			t.Errorf("a notice for an unrendered field landed on %q", l.Text)
		}
	}
}
