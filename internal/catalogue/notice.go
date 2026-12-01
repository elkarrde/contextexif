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

// maxHave is the most owned bodies a notice names. More than that and the list
// says nothing a person could act on.
const maxHave = 3

// Notice is what ContextEXIF says when a photograph names gear the
// photographer's iso3200.net collection doesn't have: the record the name
// resolves to, as the catalogue shows it ("" when it resolves to none), and the
// owned bodies near it. It is information only. The window shows it under the
// row and never copies it, and nothing changes the photograph's text: fixing a
// file that names the wrong camera is Roll Data Manager's job, not this
// reader's (decided 2026-12-01).
type Notice struct {
	Name string
	Have []string
}

// CheckCamera checks a camera name a person wrote against the bodies they own,
// and returns a notice when the file names a body that isn't one of them: a
// frame tagged "Pentax MV" by someone who has only ever had an MV1, or "Pentax
// K-x" (digital) on a scan from a KX (film). The notice names the owned
// near neighbours, if there are any.
//
// The caller decides whose name it is: a camera's own Make and Model is the
// maker's spelling, and naming a body you don't own is no mistake in the file,
// so it is never checked.
//
// medium is the photograph's ("film" for a scan), and only bodies owned in it
// count (or ones whose medium the collection doesn't say): a scan naming the
// Pentax K-x, a digital body, gets a notice even for someone who owns one, when
// they also own the film KX. "" counts every body.
//
// What counts as a neighbour (neighbours): the same maker, a shared mount (or
// none on record for either), and model names that agree once the maker's name
// is set aside, or where one runs on past the other by at most maxSuffix
// characters. A name the catalogue does not resolve gets a notice only when some
// of its close spellings are owned bodies. Nothing owned, no notice: an empty
// collection is not evidence against anything.
func CheckCamera(raw, medium string, known Known) (Notice, bool) {
	ix, err := index()
	if err != nil || strings.TrimSpace(raw) == "" || known.OwnsCamera == nil {
		return Notice{}, false
	}
	owns := func(slug string) bool { return known.OwnsCamera(slug, medium) }
	f, err := catalogueFile()
	if err != nil {
		return Notice{}, false
	}
	var owned []*names.Record
	for _, r := range f.cameras {
		if owns(r.Slug) {
			owned = append(owned, r)
		}
	}
	if len(owned) == 0 {
		return Notice{}, false
	}
	res, err := ix.Resolve(names.Camera, raw, nil)
	if err != nil {
		return Notice{}, false
	}
	var n Notice
	var near []*names.Record
	switch {
	case res.Resolved():
		if owns(res.Match.Slug) {
			return Notice{}, false // theirs: nothing to say
		}
		n.Name = display(res.Match.Name)
		for _, y := range owned {
			if f.neighbours(res.Match, y) {
				near = append(near, y)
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
				near = append(near, c)
			}
		}
		if len(near) == 0 {
			return Notice{}, false // a name we can't place, and nothing of theirs near it
		}
	}
	if near = uniqueRecords(near); len(near) <= maxHave {
		for _, r := range near {
			n.Have = append(n.Have, display(r.Name))
		}
	}
	return n, true
}

// CheckLens checks a lens name a person wrote against the lenses they own, and
// returns a notice when it names one lens the catalogue knows and the
// collection doesn't have. camera, as the file names it, picks between lenses
// sold in several mounts, the way Canonicalise does. A name that fits several
// lenses, or none, says too little to notice anything about, and a collection
// with no lenses in it is not evidence against anything.
//
// The same rule about whose name it is applies as for CheckCamera: a lens the
// camera reported (EXIF LensModel, a lens ID) is never checked.
func CheckLens(raw, camera string, known Known) (Notice, bool) {
	ix, err := index()
	if err != nil || strings.TrimSpace(raw) == "" || known.Owns == nil {
		return Notice{}, false
	}
	var hint *names.Hint
	if res, err := ix.Resolve(names.Camera, camera, nil); err == nil {
		hint = names.CameraHint(res.Match)
	}
	res, err := ix.Resolve(names.Lens, raw, hint)
	if err != nil || !res.Resolved() || known.owns(res.Match.Slug) {
		return Notice{}, false
	}
	return Notice{Name: display(res.Match.Name)}, true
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
