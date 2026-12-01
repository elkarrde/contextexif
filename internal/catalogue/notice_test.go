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

func TestCheckCamera(t *testing.T) {
	for _, c := range []struct {
		why, raw, medium string
		owned            map[string]string
		name, have       string // the notice; "-" for none
	}{
		{"the handoff's case: an MV1 owner's frame says MV", "Pentax MV", "film",
			map[string]string{"pentax-mv1": "film"}, "Pentax MV", "Pentax MV1"},
		{"and the reverse, which is the owner's own collection", "Pentax MV1", "film",
			map[string]string{"pentax-mv": "film"}, "Pentax MV1", "Pentax MV"},
		{"the body they own: nothing to say", "Pentax MV", "film",
			map[string]string{"pentax-mv": "film", "pentax-mv1": "film"}, "-", ""},
		{"a different model: not theirs, and nothing near it", "Pentax MX", "film",
			map[string]string{"pentax-mv": "film"}, "Pentax MX", ""},
		{"K-x is digital, so a scan naming it points at the KX", "Pentax K-x", "film",
			map[string]string{"pentax-kx": "film", "pentax-k-x": "digital"}, "Pentax K-x", "Pentax KX"},
		{"the same file read with no medium: the K-x is owned", "Pentax K-x", "",
			map[string]string{"pentax-kx": "film", "pentax-k-x": "digital"}, "-", ""},
		{"a medium the collection doesn't record counts", "Pentax MV", "film",
			map[string]string{"pentax-mv1": ""}, "Pentax MV", "Pentax MV1"},
		{"a digital neighbour is not named for a scan", "Canon EOS 5", "film",
			map[string]string{"canon-eos-5ds": "digital"}, "-", ""},
		{"another maker's body never is", "Pentax MV1", "film",
			map[string]string{"minolta-xd-7": "film"}, "Pentax MV1", ""},
		{"a number does not run on into another", "Canon EOS 3", "film",
			map[string]string{"canon-eos-30": "film"}, "Canon EOS 3", ""},
		{"a name the catalogue lacks: owned close spellings", "Minolta 7000i", "film",
			map[string]string{"minolta-dynax-7000i": "film"}, "", "Minolta Dynax 7000i"},
		{"a name the catalogue lacks, nothing owned near it", "Minolta 7000i", "film",
			map[string]string{"pentax-mv": "film"}, "-", ""},
		{"nothing owned, nothing said", "Pentax MV1", "film", map[string]string{}, "-", ""},
		{"one maker, but no shared mount (K against M42)", "Pentax KX", "",
			map[string]string{"asahi-pentax-k": ""}, "Pentax KX", ""},
		{"a shared mount, but another maker", "Minolta Dynax 7", "",
			map[string]string{"konica-minolta-dynax-7d": ""}, "Minolta Dynax 7", ""},
	} {
		n, ok := CheckCamera(c.raw, c.medium, Known{OwnsCamera: bodies(c.owned)})
		switch {
		case c.name == "-":
			if ok {
				t.Errorf("%s: %q -> %+v, want no notice", c.why, c.raw, n)
			}
		case !ok || n.Name != c.name || strings.Join(n.Have, ",") != c.have:
			t.Errorf("%s: %q -> %+v (%v), want %q, have %q", c.why, c.raw, n, ok, c.name, c.have)
		}
	}

	// No collection at all: nothing.
	if n, ok := CheckCamera("Pentax MV1", "film", Known{}); ok {
		t.Errorf("with no collection: %+v", n)
	}
}

// CheckLens notices one lens the catalogue knows and the collection lacks, and
// nothing else.
func TestCheckLens(t *testing.T) {
	ix, err := index()
	if err != nil {
		t.Fatal(err)
	}
	const a55 = "SONY SLT-A55V"
	res, err := ix.Resolve("lens", "Minolta AF 50mm F1.7", nil)
	if err != nil || !res.Resolved() {
		t.Fatalf("the catalogue no longer resolves the test lens: %+v %v", res, err)
	}
	theirs := func(s string) bool { return s == res.Match.Slug }
	other := func(s string) bool { return s == "no-such-lens" }

	if n, ok := CheckLens("Minolta AF 50mm F1.7", a55, Known{Owns: other}); !ok || n.Name != display(res.Match.Name) || n.Have != nil {
		t.Errorf("a lens they don't own: %+v (%v)", n, ok)
	}
	if n, ok := CheckLens("Minolta AF 50mm F1.7", a55, Known{Owns: theirs}); ok {
		t.Errorf("a lens they own: %+v", n)
	}
	for _, raw := range []string{"18-70", "Minolat AF 50mm F1.7", ""} {
		if n, ok := CheckLens(raw, a55, Known{Owns: other}); ok {
			t.Errorf("%q names no one lens, but: %+v", raw, n)
		}
	}
	if n, ok := CheckLens("Minolta AF 50mm F1.7", a55, Known{}); ok {
		t.Errorf("with no collection: %+v", n)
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
