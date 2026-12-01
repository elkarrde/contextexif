// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package catalogue

import (
	"strings"
	"testing"
)

// bodies is a collection: slug -> medium ("" when the collection doesn't say).
func bodies(owned map[string]string) func(slug, medium string) bool {
	return func(slug, medium string) bool {
		m, ok := owned[slug]
		return ok && (medium == "" || m == "" || m == medium)
	}
}

func choiceSlugs(id Identified) string {
	var s []string
	for _, c := range id.Choices {
		s = append(s, c.Slug)
	}
	return strings.Join(s, ",")
}

func TestIdentifyCamera(t *testing.T) {
	for _, c := range []struct {
		why, raw, medium string
		owned            map[string]string
		want             string // choice slugs; "" for no question
	}{
		{"the handoff's case: an MV1 owner's frame says MV", "Pentax MV", "film",
			map[string]string{"pentax-mv1": "film"}, "pentax-mv1"},
		{"and the reverse, which is the owner's own collection", "Pentax MV1", "film",
			map[string]string{"pentax-mv": "film"}, "pentax-mv"},
		{"the body they own: nothing to say", "Pentax MV", "film",
			map[string]string{"pentax-mv": "film", "pentax-mv1": "film"}, ""},
		{"a different model, not a neighbour", "Pentax MX", "film",
			map[string]string{"pentax-mv": "film"}, ""},
		{"K-x is digital, so a scan naming it asks about the KX", "Pentax K-x", "film",
			map[string]string{"pentax-kx": "film", "pentax-k-x": "digital"}, "pentax-kx"},
		{"the same file read with no medium: the K-x is owned", "Pentax K-x", "",
			map[string]string{"pentax-kx": "film", "pentax-k-x": "digital"}, ""},
		{"a medium the collection doesn't record counts", "Pentax MV", "film",
			map[string]string{"pentax-mv1": ""}, "pentax-mv1"},
		{"a digital neighbour is not offered for a scan", "Canon EOS 5", "film",
			map[string]string{"canon-eos-5ds": "digital"}, ""},
		{"another maker's body never is", "Pentax MV1", "film",
			map[string]string{"minolta-xd-7": "film"}, ""},
		{"a number does not run on into another", "Canon EOS 3", "film",
			map[string]string{"canon-eos-30": "film"}, ""},
		{"a name the catalogue lacks: owned close spellings", "Minolta 7000i", "film",
			map[string]string{"minolta-dynax-7000i": "film"}, "minolta-dynax-7000i"},
		{"a name the catalogue lacks, another owned close spelling", "Minolta 7000", "film",
			map[string]string{"minolta-7000-af": "film"}, "minolta-7000-af"},
		{"nothing owned, nothing asked", "Pentax MV1", "film", map[string]string{}, ""},
		{"one maker, but no shared mount (K against M42)", "Pentax KX", "",
			map[string]string{"asahi-pentax-k": ""}, ""},
		{"a shared mount, but another maker", "Minolta Dynax 7", "",
			map[string]string{"konica-minolta-dynax-7d": ""}, ""},
	} {
		id := IdentifyCamera(c.raw, c.medium, Known{OwnsCamera: bodies(c.owned)})
		if got := choiceSlugs(id); got != c.want || id.Settled() {
			t.Errorf("%s: %q -> %q (settled %v), want %q", c.why, c.raw, got, id.Settled(), c.want)
		}
		if c.want != "" && id.Key != CameraSpellingKey(c.raw) {
			t.Errorf("%s: key %q, want %q", c.why, id.Key, CameraSpellingKey(c.raw))
		}
	}

	// No collection at all: nothing.
	if id := IdentifyCamera("Pentax MV1", "film", Known{}); id.Settled() || len(id.Choices) > 0 {
		t.Errorf("with no collection: %+v", id)
	}
}

// An answer given before settles the name, collection or not, and Keep as
// written keeps it.
func TestIdentifyCameraSpelling(t *testing.T) {
	said := map[string]string{
		CameraSpellingKey("Pentax MV1"):        "pentax-mv",
		CameraSpellingKey("Pentax K-x"):        "",
		CameraSpellingKey("Pentax Gone"):       "pentax-no-such-body",
		SpellingKey("Pentax MV1", "Pentax MV"): "should-not-be-read",
	}
	known := Known{
		Spelling:   func(k string) (string, bool) { s, ok := said[k]; return s, ok },
		OwnsCamera: bodies(map[string]string{"pentax-kx": "film"}),
	}
	if id := IdentifyCamera("PENTAX MV-1", "film", known); id.Name != "Pentax MV" || id.Slug != "pentax-mv" {
		t.Errorf("the answer for this text: %+v", id)
	}
	if id := IdentifyCamera("Pentax K-x", "film", known); id.Settled() || len(id.Choices) > 0 {
		t.Errorf("kept as written, but: %+v", id)
	}
	if id := IdentifyCamera("Pentax Gone", "film", known); id.Settled() {
		t.Errorf("a slug the catalogue no longer has settled: %+v", id)
	}
	if !strings.HasPrefix(CameraSpellingKey("Pentax MV1"), "camera:") || CameraSpellingKey("x") == SpellingKey("x", "") {
		t.Error("a camera's spelling key could meet a lens's")
	}
}

func TestSuffixApart(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"mv", "mv1", true}, {"kx", "kx", true}, {"ftb", "ftbn", true}, {"rts", "rtsii", true},
		{"7000", "7000i", true}, {"7000", "7000af", true},
		{"3", "30", false}, {"z1", "z10", false}, {"5", "500", false},
		{"5d", "5dmarkii", false}, {"mv", "mx", false}, {"", "mv", false},
	} {
		if got := suffixApart(c.a, c.b); got != c.want {
			t.Errorf("suffixApart(%q, %q) = %v", c.a, c.b, got)
		}
		if got := suffixApart(c.b, c.a); got != c.want {
			t.Errorf("suffixApart(%q, %q) = %v (reversed)", c.b, c.a, got)
		}
	}
}
