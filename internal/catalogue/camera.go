// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package catalogue

import (
	"strings"

	names "github.com/elkarrde/geardb-names"
)

// maxSuffix is the most a model name may run on past a neighbour's and still be
// its neighbour: MV and MV1, 7000 and 7000i, FTb and FTbn, RTS and RTS II. A
// longer tail is a different model line (5D and 5D Mark II), not a slip of the
// pen.
const maxSuffix = 2

// CameraSpellingKey is what an answer about a written camera name is kept
// under: the name as the catalogue compares names, marked as a camera's so it
// never meets a lens's key (SpellingKey) in the same file.
func CameraSpellingKey(raw string) string { return "camera:" + names.Normalise(raw) }

// IdentifyCamera checks a camera name a person wrote against the bodies they
// own, and asks when the file names a body they don't but a near neighbour of
// one they do: a frame tagged "Pentax MV" by someone who has only ever had an
// MV1, or "Pentax K-x" (digital) on a scan from a KX (film). It never settles on
// its own — a wrong camera on a photograph is worse than the one the file says
// — so the result is a question, with Keep as written beside the choices, or
// nothing. The one exception is the photographer's own earlier answer for this
// text (known.Spelling): a body, or keep it as written.
//
// The caller decides whose name it is: a camera's own Make and Model is the
// maker's spelling and is never checked.
//
// medium is the photograph's — "film" for a scan — and only bodies owned in it
// count (or ones whose medium the collection doesn't say): a scan naming the
// Pentax K-x, a digital body, is asked about even by someone who owns one, when
// they also own the film KX. "" counts every body.
//
// What counts as a neighbour (neighbours): the same maker, a shared mount (or
// none on record for either), and model names that agree once the maker's name
// is set aside, or where one runs on past the other by at most maxSuffix
// characters. A name the catalogue does not know at all gets its close
// spellings among the bodies owned. Nothing owned, nothing asked.
func IdentifyCamera(raw, medium string, known Known) Identified {
	ix, err := index()
	if err != nil || strings.TrimSpace(raw) == "" {
		return Identified{}
	}
	key := CameraSpellingKey(raw)
	if known.Spelling != nil {
		if slug, ok := known.Spelling(key); ok {
			if slug == "" {
				return Identified{} // kept as written, by the photographer's say-so
			}
			if r, ok := ix.Record(names.Camera, slug); ok {
				return Identified{Name: display(r.Name), Slug: r.Slug}
			}
			// A slug the catalogue no longer has: ask again, if there is a question.
		}
	}
	if known.OwnsCamera == nil {
		return Identified{}
	}
	owns := func(slug string) bool { return known.OwnsCamera(slug, medium) }
	f, err := catalogueFile()
	if err != nil {
		return Identified{}
	}
	var owned []*names.Record
	for _, r := range f.cameras {
		if owns(r.Slug) {
			owned = append(owned, r)
		}
	}
	if len(owned) == 0 {
		return Identified{}
	}
	res, err := ix.Resolve(names.Camera, raw, nil)
	if err != nil {
		return Identified{}
	}
	var recs []*names.Record
	switch {
	case res.Resolved():
		if owns(res.Match.Slug) {
			return Identified{} // theirs: nothing to say
		}
		for _, y := range owned {
			if f.neighbours(res.Match, y) {
				recs = append(recs, y)
			}
		}
	default:
		// Ambiguous: the tied bodies they own. Unknown: the close spellings
		// they own. (A suffix rule on the bare text, as neighbours has for
		// records, was tried: over every body in the catalogue it found
		// nothing the close spellings missed but truncated text — "Canon EOS
		// ", "Olympus OM-".)
		for _, c := range res.Candidates {
			if owns(c.Slug) {
				recs = append(recs, c)
			}
		}
	}
	recs = uniqueRecords(recs)
	if len(recs) == 0 || len(recs) > maxChoices {
		return Identified{}
	}
	out := Identified{Choices: make([]Choice, len(recs)), Key: key}
	for i, r := range recs {
		out.Choices[i] = Choice{Name: display(r.Name), Slug: r.Slug}
	}
	return out
}

// neighbours reports whether bodies x and y are near enough that a file naming
// x was likely taken with y: one maker, a shared mount, model names a suffix
// apart.
func (f *indexFile) neighbours(x, y *names.Record) bool {
	if x.ManufacturerID == nil || y.ManufacturerID == nil {
		return false
	}
	if f.root(*x.ManufacturerID) != f.root(*y.ManufacturerID) || !shareMount(x.MountIDs, y.MountIDs) {
		return false
	}
	return suffixApart(f.model(x), f.model(y))
}

// model is a body's name with its maker's set aside, normalised: "Pentax MV1"
// is "mv1", "Asahi Pentax Spotmatic F" is "spotmaticf".
func (f *indexFile) model(r *names.Record) string {
	n := names.Normalise(r.Name)
	if r.ManufacturerID == nil {
		return n
	}
	if rest, ok := f.stripMaker(n, *r.ManufacturerID); ok {
		return rest
	}
	return n
}

// stripMaker takes the name of maker id, or of a maker it belongs to, off the
// front of a normalised name; ok is false when none is there.
func (f *indexFile) stripMaker(n string, id int) (string, bool) {
	for seen := map[int]bool{}; id != 0 && !seen[id]; id = f.makers[id].parent {
		seen[id] = true
		if m := names.Normalise(f.makers[id].name); m != "" && strings.HasPrefix(n, m) {
			return n[len(m):], true
		}
	}
	return n, false
}

// root is the maker at the top of id's parents.
func (f *indexFile) root(id int) int {
	for seen := map[int]bool{}; !seen[id]; {
		seen[id] = true
		p := f.makers[id].parent
		if p == 0 {
			break
		}
		id = p
	}
	return id
}

// shareMount reports whether two bodies take a common mount; two with none on
// record (fixed-lens, or not yet recorded) count as sharing.
func shareMount(a, b []int) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// suffixApart reports whether two model names are the same, or one is the
// other run on by at most maxSuffix characters — but never a number run on into
// a bigger one: EOS 3 and EOS 30, Z-1 and Z-10, R5 and R50 are different
// cameras, where MV and MV1 are one name and its successor.
func suffixApart(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	if !strings.HasPrefix(b, a) || len(b)-len(a) > maxSuffix {
		return false
	}
	return len(b) == len(a) || !isDigit(a[len(a)-1]) || !isDigit(b[len(a)])
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
