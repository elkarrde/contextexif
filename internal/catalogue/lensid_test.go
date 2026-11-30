// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package catalogue

import (
	"strings"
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
	const (
		beercan  = "Minolta AF Zoom 70\u2013210mm F4"
		sam      = "Sony DT 18\u201355mm F3.5\u20135.6 SAM"
		samII    = "Sony DT 18\u201355mm F3.5\u20135.6 SAM II"
		samSlug  = "sony-dt-18-55mm-f35-56-sam"
		sigma752 = "Sigma 75\u2013200mm F2.8\u20133.5"
	)
	ownsSlugs := func(slugs ...string) func(string) bool {
		return func(s string) bool {
			for _, x := range slugs {
				if x == s {
					return true
				}
			}
			return false
		}
	}
	slugOf := func(t *testing.T, id int, name string) string {
		t.Helper()
		ix, _ := index()
		for _, r := range ix.LensesByID(names.MinoltaA, id) {
			if display(r.Lens.Name) == name {
				return r.Lens.Slug
			}
		}
		t.Fatalf("no record %q for ID %d", name, id)
		return ""
	}
	samIISlug := slugOf(t, 55, samII)
	sigmaSlug := slugOf(t, 25551, sigma752)

	tests := []struct {
		name    string
		e       LensEvidence
		written string
		owns    func(string) bool
		want    string   // the settled name, or ""
		choices []string // the names offered, in order, when not settled
	}{
		// 25551 is a Minolta 70-210mm F4 and three Sigmas (70-200 F2.8 twice,
		// 75-200 F2.8-3.5). At 180mm all four are in range.
		{name: "range alone leaves four: ask, the default first",
			e:       LensEvidence{ID: 25551, Camera: dynax, Focal: 180},
			choices: []string{beercan, "Sigma 70\u2013200mm F2.8 EX APO IF", "Sigma 70\u2013200mm F2.8 EX DG APO", sigma752}},
		{name: "the collection settles what the frame could not",
			e: LensEvidence{ID: 25551, Camera: dynax, Focal: 180}, owns: ownsSlugs(sigmaSlug), want: sigma752},
		{name: "max aperture f/4 leaves the Minolta",
			e: LensEvidence{ID: 25551, Camera: dynax, Focal: 180, MaxAperture: 4}, want: beercan},
		{name: "max aperture f/2.8 leaves two Sigmas",
			e:       LensEvidence{ID: 25551, Camera: dynax, Focal: 180, MaxAperture: 2.8},
			choices: []string{"Sigma 70\u2013200mm F2.8 EX APO IF", "Sigma 70\u2013200mm F2.8 EX DG APO"}},
		{name: "LensInfo settles what the frame cannot",
			e: LensEvidence{ID: 25551, Camera: slt, Focal: 180, LensInfo: [4]float64{70, 210, 4, 4}}, want: beercan},
		{name: "past every Sigma's long end",
			e: LensEvidence{ID: 25551, Camera: dynax, Focal: 210}, want: beercan},

		// 55 is the SAM and the SAM II: same spec, so the evidence can't choose.
		{name: "generations, nothing owned: ask",
			e: LensEvidence{ID: 55, Camera: dynax, Focal: 35}, choices: []string{sam, samII}},
		{name: "generations, one owned: that one",
			e: LensEvidence{ID: 55, Camera: dynax, Focal: 35}, owns: ownsSlugs(samIISlug), want: samII},
		{name: "generations, both owned: ask between them",
			e: LensEvidence{ID: 55, Camera: dynax, Focal: 35}, owns: ownsSlugs(samSlug, samIISlug), choices: []string{sam, samII}},
		{name: "owning an unrelated lens settles nothing",
			e: LensEvidence{ID: 55, Camera: dynax, Focal: 35}, owns: ownsSlugs(sigmaSlug), choices: []string{sam, samII}},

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
			got := IdentifyByID(tt.e, tt.written, tt.owns)
			if got.Name != tt.want {
				t.Errorf("Name = %q, want %q", got.Name, tt.want)
			}
			var offered []string
			for _, c := range got.Choices {
				offered = append(offered, c.Name)
				if c.Slug == "" {
					t.Errorf("choice %q has no slug to remember it by", c.Name)
				}
			}
			if strings.Join(offered, " | ") != strings.Join(tt.choices, " | ") {
				t.Errorf("Choices = %q, want %q", offered, tt.choices)
			}
		})
	}
}

// IdentifyName on the case that asked for it: "18-70" on an A55, which names no
// catalogue record but fits two A-mount lenses by spec.
func TestIdentifyName(t *testing.T) {
	const a55 = "SONY SLT-A55V"
	got := IdentifyName("18-70", a55, true, Known{})
	want := "Konica Minolta AF DT 18\u201370mm F3.5\u20135.6 D | Sony DT 18\u201370mm F3.5\u20135.6"
	var offered []string
	for _, c := range got.Choices {
		offered = append(offered, c.Name)
	}
	if got.Settled() || strings.Join(offered, " | ") != want {
		t.Fatalf("18-70 on an A55 = %+v, want %s", got, want)
	}
	sony := got.Choices[1]
	owned := IdentifyName("18-70", "SONY SLT-A55V", true, Known{Owns: func(s string) bool { return s == sony.Slug }})
	if owned.Name != sony.Name {
		t.Errorf("owning the Sony: %+v", owned)
	}
	for _, tt := range []struct{ raw, camera string }{
		{"EF50mm f/1.4 USM", "Canon EOS 5D Mark II"}, // resolves: Canonicalise's business
		{"Nothing like a lens", a55},
		{"", a55},
		{"Photoline AF Wide II 24mm F2.8", "PENTAX K-5"}, // named, just not in the catalogue: never a spec search
		{"50mm F1.7 Helios", a55},                        // a spec, then a name: not a bare spec either
		{"18-70mm kit lens", a55},                        // the same where two lenses share the range: only the guard stops it
		{"50", a55},                                      // a bare number is not a focal length
		{"44-2", a55},                                    // nor is a model number shaped like a range
		{"18-70", "?"},                                   // no camera, no mount to search
		{"18-70", ""},
	} {
		if got := IdentifyName(tt.raw, tt.camera, true, Known{}); got.Settled() || got.Choices != nil {
			t.Errorf("%q on %q: want nothing, got %+v", tt.raw, tt.camera, got)
		}
	}

	// The aperture, when written, narrows the spec search too.
	for _, raw := range []string{"18-70mm F3.5-5.6", "18-70mm f/3.5-5.6"} {
		if got := IdentifyName(raw, a55, true, Known{}); len(got.Choices) != 2 {
			t.Errorf("%q: %+v, want the same two", raw, got)
		}
	}
	if got := IdentifyName("18-70mm F4", a55, true, Known{}); got.Settled() || got.Choices != nil {
		t.Errorf("no A-mount 18-70mm F4 exists: %+v", got)
	}
	// A written f-number is exact: F1.7 is not an F1.8 lens.
	for _, c := range IdentifyName("50mm F1.7", a55, true, Known{}).Choices {
		if strings.Contains(c.Name, "F1.8") {
			t.Errorf("50mm F1.7 offered %q", c.Name)
		}
	}
}

// A spec search that finds one lens asks about it rather than naming it — unless
// the photographer owns it.
func TestIdentifyNameOneMatch(t *testing.T) {
	const a55 = "SONY SLT-A55V"
	got := IdentifyName("70-210mm F4", a55, true, Known{})
	if got.Settled() || len(got.Choices) != 1 {
		t.Fatalf("70-210mm F4 on an A55 = %+v, want one choice", got)
	}
	slug := got.Choices[0].Slug
	if owned := IdentifyName("70-210mm F4", a55, true, Known{Owns: func(s string) bool { return s == slug }}); !owned.Settled() {
		t.Errorf("owning it should settle it: %+v", owned)
	}
}

// settle's rules on records written by hand, so each is driven without leaning
// on what the catalogue happens to hold.
func TestSettle(t *testing.T) {
	rec := func(slug string) *names.Record { return &names.Record{Slug: slug, Name: strings.ToUpper(slug)} }
	a, b, c := rec("a"), rec("b"), rec("c")
	owns := func(slugs ...string) func(string) bool {
		return func(s string) bool { return strings.Contains(strings.Join(slugs, ","), s) }
	}
	many := make([]*names.Record, maxChoices+1)
	for i := range many {
		many[i] = rec(string(rune('d' + i)))
	}
	tests := []struct {
		name    string
		recs    []*names.Record
		owns    func(string) bool
		want    string
		choices string
	}{
		{"one", []*names.Record{a}, nil, "A", ""},
		{"one, repeated", []*names.Record{a, a}, nil, "A", ""},
		{"none owned", []*names.Record{a, b, c}, nil, "", "A,B,C"},
		{"one owned", []*names.Record{a, b, c}, owns("b"), "B", ""},
		{"two owned", []*names.Record{a, b, c}, owns("a", "c"), "", "A,C"},
		{"too many to ask", many, nil, "", ""},
		{"none", nil, nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := settle(tt.recs, tt.owns, true)
			var offered []string
			for _, ch := range got.Choices {
				offered = append(offered, ch.Name)
			}
			if got.Name != tt.want || strings.Join(offered, ",") != tt.choices {
				t.Errorf("settle = %q / %q, want %q / %q", got.Name, offered, tt.want, tt.choices)
			}
		})
	}
}

// A typo the catalogue can suggest spellings for is asked about — and only
// asked: the suggestions are fuzzy, so owning one of them reorders the list but
// settles nothing.
func TestIdentifyNameTypo(t *testing.T) {
	const a55 = "SONY SLT-A55V"
	got := IdentifyName("Minolat AF 50mm F1.7", a55, true, Known{})
	if got.Settled() || len(got.Choices) < 2 || got.Choices[0].Name != "Minolta AF 50mm F1.7" {
		t.Fatalf("a typo: %+v, want a question led by the Minolta AF 50mm F1.7", got)
	}
	if got.Key == "" {
		t.Error("a question about a written name has no key to remember the answer under")
	}
	var f14 string
	for _, c := range got.Choices {
		if c.Name == "Minolta AF 50mm F1.4" {
			f14 = c.Slug
		}
	}
	if f14 == "" {
		t.Fatalf("the F1.4 is not among the suggestions: %+v", got.Choices)
	}
	owned := IdentifyName("Minolat AF 50mm F1.7", a55, true, Known{Owns: func(s string) bool { return s == f14 }})
	if owned.Settled() || len(owned.Choices) == 0 || owned.Choices[0].Slug != f14 {
		t.Errorf("owning the F1.4 should put it first and settle nothing: %+v", owned)
	}

	// A lens-ID question has no text to keep, so no key.
	if id := IdentifyByID(LensEvidence{System: names.MinoltaA, ID: 55, Camera: "KONICA MINOLTA DYNAX 7D"}, "", nil); id.Key != "" || len(id.Choices) == 0 {
		t.Errorf("a lens-ID question: %+v, want choices and no key", id)
	}
}

// An answer the photographer gave about a written name settles it next time:
// a lens, or "keep it as written". It is found by spelling key, so it holds for
// the same text however it is cased or dashed, but not on another mount.
func TestIdentifyNameSpelling(t *testing.T) {
	const a55, k5 = "SONY SLT-A55V", "PENTAX K-5"
	q := IdentifyName("Minolat AF 50mm F1.7", a55, true, Known{})
	if q.Key == "" || len(q.Choices) == 0 {
		t.Fatalf("no question to answer: %+v", q)
	}
	pick := q.Choices[0]
	said := map[string]string{q.Key: pick.Slug}
	known := Known{Spelling: func(k string) (string, bool) { s, ok := said[k]; return s, ok }}

	if got := IdentifyName("Minolat AF 50mm F1.7", a55, true, known); got.Name != pick.Name {
		t.Errorf("answered: %+v, want %q", got, pick.Name)
	}
	if got := IdentifyName("MINOLAT af 50mm f1.7", a55, true, known); got.Name != pick.Name {
		t.Errorf("the same text, cased differently: %+v", got)
	}

	said[q.Key] = "" // keep as written
	if got := IdentifyName("Minolat AF 50mm F1.7", a55, true, known); got.Settled() || got.Choices != nil {
		t.Errorf("kept as written: %+v, want nothing", got)
	}

	said[q.Key] = "a-slug-the-catalogue-dropped"
	if got := IdentifyName("Minolat AF 50mm F1.7", a55, true, known); len(got.Choices) == 0 {
		t.Errorf("an answer naming a lost record should ask again: %+v", got)
	}

	if SpellingKey("50mm F1.7", a55) == SpellingKey("50mm F1.7", k5) {
		t.Error("one spelling key for two mounts: an answer on a Minolta would rename a Pentax lens")
	}
	if !strings.HasSuffix(SpellingKey("50mm F1.7", a55), "@minolta-sony-a") {
		t.Errorf("key %q does not name the mount", SpellingKey("50mm F1.7", a55))
	}
}

// Suggestions are for a name a person wrote, and only those that fit the
// camera's mount — both learned from the library: a GF2 with the M.Zuiko 45mm
// F1.8 (both Micro Four Thirds, a pairing that works) writes "OLYMPUS M.45mm
// F1.8". The catalogue has the lens, as "Olympus M.Zuiko Digital 45mm F1.8",
// but not that spelling, and its one suggestion was an OM-mount AF 50mm F1.8.
func TestIdentifyNameTypoGuards(t *testing.T) {
	const a55 = "SONY SLT-A55V"
	if got := IdentifyName("Minolat AF 50mm F1.7", a55, false, Known{}); got.Settled() || got.Choices != nil {
		t.Errorf("a camera's own string got suggestions: %+v", got)
	}
	if got := IdentifyName("OLYMPUS M.45mm F1.8", "Panasonic DMC-GF2", true, Known{}); got.Choices != nil {
		t.Errorf("suggestions off the camera's mount: %+v", got)
	}
	// A camera's bare spec still asks: "50mm F1.7" does not say which lens.
	if got := IdentifyName("50mm F1.7", a55, false, Known{}); len(got.Choices) == 0 {
		t.Errorf("a camera's bare spec should still ask: %+v", got)
	}
}
