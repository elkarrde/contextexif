// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package catalogue

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	names "github.com/elkarrde/geardb-names"
)

// Lens-ID systems this reader looks up, and the mount whose bodies write each.
// The mount is a guard, not a hint: a number is only read as a lens ID when the
// catalogue knows the camera as a body of that mount, so a Sony compact or phone
// writing the same MakerNote tag is never handed somebody's A-mount lens.
var systemMount = map[string]string{
	names.MinoltaA: "minolta-sony-a",
}

// LensEvidence is what one photograph says about its lens beside the number:
// the evidence the catalogue's candidates are narrowed by. Zero means absent.
type LensEvidence struct {
	System string  // a lens-ID system, names.MinoltaA
	ID     int     // the number the body wrote
	Camera string  // the body, as the file names it (Make + Model)
	Focal  float64 // mm, this frame
	// MaxAperture is the widest f-number at this frame's focal length, which a
	// body reports from the lens (EXIF MaxApertureValue).
	MaxAperture float64
	// LensInfo is EXIF 0xA432 — focal min, max, f-number at min, at max — which
	// the lens reports to the body. Sony SLT bodies write it; it separates
	// lenses the frame alone cannot.
	LensInfo [4]float64
}

// noLens is the A-mount value for "no AF lens identified itself": an adapter, a
// T-mount, a manual lens.
const noLens = 65535

// Tolerances, ExifTool's (Exif.pm, PrintLensID) as kmd-exif ports them, so the
// two readers draw the same lines: 0.5 mm, and 0.15 in f-number units.
const (
	focalTol    = 0.5
	apertureTol = 0.15
)

// writtenApertureTol is for an f-number someone wrote down rather than one a
// body measured: ExifTool's 0.15 exists to absorb the rounding of an APEX value,
// and applied to text it makes "F1.7" match an F1.8 lens. Written numbers are
// what the maker printed, so only float noise is allowed.
const writtenApertureTol = 0.01

// Choice is one lens the window can offer when the photograph leaves several
// open: the catalogue's name, as shown, and its slug, which is how an answer is
// remembered.
type Choice struct{ Name, Slug string }

// Identified is what the catalogue makes of a lens. Name set: the lens is
// settled, and Name replaces what the file wrote. Choices set: it is not, and
// the window asks, the file's own value standing until someone picks. Neither:
// the catalogue has nothing to say, and the file's value stands.
type Identified struct {
	Name, Slug string
	Choices    []Choice

	// Key, on a question about a written name, is the spelling key an answer
	// is remembered under (see SpellingKey), and says the window may offer
	// "Keep as written": the name is the photographer's text, and leaving it
	// alone is a real answer. Empty on a question about a lens ID, where there
	// is no text to keep and the same number can be a different lens next time.
	Key string
}

// Known is what this computer knows about the photographer: the lenses and the
// cameras they have had, and what they told the window a written name means.
// Any func may be nil.
type Known struct {
	Owns func(slug string) bool
	// OwnsCamera is Owns for bodies, by camera slug, counting only bodies of
	// medium ("film", "digital") or of no recorded medium; "" counts all.
	OwnsCamera func(slug, medium string) bool
	// Spelling says what a written name means, by spelling key: a lens's slug,
	// or "" for "it means what it says". ok is false when nobody has said.
	Spelling func(key string) (slug string, ok bool)
}

func (k Known) owns(slug string) bool { return k.Owns != nil && k.Owns(slug) }

// SpellingKey is what an answer about a written lens name is remembered under:
// the name as the catalogue compares names (names.Normalise — case, dashes and
// dots folded, nothing fuzzy), and the camera's mounts, because "50mm F1.7" is
// one lens on a Minolta and another on a Pentax. A camera the catalogue doesn't
// know contributes no mount, so its answers hold for that text alone.
func SpellingKey(raw, camera string) string {
	ix, err := index()
	if err != nil {
		return names.Normalise(raw)
	}
	return spellingKey(ix, raw, cameraMounts(ix, camera))
}

func spellingKey(ix *names.Index, raw string, mounts []int) string {
	var slugs []string
	for _, id := range mounts {
		if m, ok := ix.MountByID(id); ok {
			slugs = append(slugs, m.Slug)
		}
	}
	sort.Strings(slugs)
	return names.Normalise(raw) + "@" + strings.Join(slugs, "+")
}

// Settled reports whether the catalogue named the lens.
func (id Identified) Settled() bool { return id.Name != "" }

// maxChoices is the most lenses the window will ask between. More than that and
// the photograph has said too little for a question to be worth reading: the
// file's value stands, as it did before the catalogue could name anything.
const maxChoices = 6

// IdentifyByID names the lens behind a lens-ID number, or says what it could be.
//
// The catalogue's records for the number are narrowed by the photograph's own
// evidence — LensInfo, then this frame's focal length and max aperture, each
// step applied only when it leaves something — and by the lens name the camera
// itself wrote (EXIF LensModel), if it wrote one: a Sony body writes the short
// form ("50mm F1.7"), and only the records it agrees with on focal length and
// aperture stay. A written name that agrees with none of them, or has no spec to
// compare, means the number is not used at all. What is left is settled as
// settle says.
//
// owns reports whether the photographer has had a lens, by slug; nil owns
// nothing.
func IdentifyByID(e LensEvidence, written string, owns func(slug string) bool) Identified {
	if e.ID == noLens {
		return Identified{}
	}
	ix, err := index()
	if err != nil || !bodyOf(ix, e.Camera, systemMount[e.System]) {
		return Identified{}
	}
	cur := ix.LensesByID(e.System, e.ID)
	if len(cur) == 0 {
		return Identified{}
	}
	narrow := func(next []names.LensID) {
		if len(next) > 0 && len(next) < len(cur) {
			cur = next
		}
	}
	if e.LensInfo[0] > 0 && e.LensInfo[2] > 0 {
		narrow(byLensInfo(cur, e.LensInfo))
	}
	narrow(byFrame(cur, e.Focal, e.MaxAperture))
	if written != "" {
		var agreeing []names.LensID
		for _, c := range cur {
			if agrees(written, c.Lens.Spec) {
				agreeing = append(agreeing, c)
			}
		}
		if len(agreeing) == 0 {
			return Identified{}
		}
		cur = agreeing
	}
	recs := make([]*names.Record, len(cur))
	for i, c := range cur {
		recs[i] = c.Lens
	}
	return settle(recs, owns, true)
}

// IdentifyName settles a lens name that fits several catalogue lenses — "18-70"
// on an A55 is a Minolta DT 18-70mm or a Sony — by the lenses the photographer
// owns, or offers them. The camera, as the file names it, narrows the lenses to
// its mount first. A name that lands on one record, or on none, is not this
// function's business: Canonicalise respells the first, and the second stays as
// written.
//
// A typo — a name the catalogue does not know but can suggest close spellings
// for ("Minolat AF 50mm F1.7") — is always asked about: the suggestions are
// fuzzy, so not even owning one of them settles it. Only for a name a person
// wrote (byPerson): a camera's own string is the maker's spelling, not a typo,
// and respelling it is canonical_names' business. And only suggestions that
// fit the camera's mount, when it has one: a GF2 with the M.Zuiko 45mm F1.8 —
// a native pairing, both Micro Four Thirds — writes "OLYMPUS M.45mm F1.8", and
// the one suggestion the catalogue had for that string was an OM-mount Olympus
// AF 50mm F1.8, offered alone.
//
// Before any of that, the photographer's own answer for this text on this
// mount, if they gave one (known.Spelling): a lens, or "keep it as written".
func IdentifyName(raw, camera string, byPerson bool, known Known) Identified {
	ix, err := index()
	if err != nil || raw == "" {
		return Identified{}
	}
	var hint *names.Hint
	var mounts []int
	if res, err := ix.Resolve(names.Camera, camera, nil); err == nil {
		hint = names.CameraHint(res.Match)
		if res.Resolved() {
			mounts = res.Match.MountIDs
		}
	}
	key := spellingKey(ix, raw, mounts)
	if known.Spelling != nil {
		if slug, ok := known.Spelling(key); ok {
			if slug == "" {
				return Identified{} // kept as written, by the photographer's say-so
			}
			if r, ok := ix.Record(names.Lens, slug); ok {
				return Identified{Name: display(r.Name), Slug: r.Slug}
			}
			// A slug the catalogue no longer has: ask again.
		}
	}
	res, err := ix.Resolve(names.Lens, raw, hint)
	if err != nil {
		return Identified{}
	}
	var id Identified
	switch {
	case res.Status == names.StatusAmbiguous && len(res.Candidates) >= 2:
		id = settle(res.Candidates, known.owns, true)
	case res.Status == names.StatusUnknown && res.Match == nil:
		// A bare spec ("18-70", "50mm F1.7") names no record, but the camera's
		// mount and the spec together may name a few. One such lens is still
		// asked about rather than named: a third-party lens the catalogue lacks
		// would look like the only match.
		if bareSpec.MatchString(raw) {
			id = settle(bySpec(raw, mounts), known.owns, false)
		} else if byPerson {
			id = offer(onMounts(res.Candidates, mounts), known.owns)
		}
	}
	if len(id.Choices) > 0 {
		id.Key = key
	}
	return id
}

// onMounts keeps the records on one of mounts; all of them when mounts is empty
// (a camera the catalogue doesn't know says nothing about what fits it).
func onMounts(recs []*names.Record, mounts []int) []*names.Record {
	if len(mounts) == 0 {
		return recs
	}
	var out []*names.Record
	for _, r := range recs {
		for _, m := range mounts {
			if r.MountID != nil && *r.MountID == m {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// offer asks between close spellings, never settling: the lenses owned first,
// then in the catalogue's order of closeness.
func offer(recs []*names.Record, owns func(string) bool) Identified {
	recs = uniqueRecords(recs)
	if len(recs) == 0 || len(recs) > maxChoices {
		return Identified{}
	}
	sort.SliceStable(recs, func(i, j int) bool { return owns(recs[i].Slug) && !owns(recs[j].Slug) })
	out := Identified{Choices: make([]Choice, len(recs))}
	for i, r := range recs {
		out.Choices[i] = Choice{Name: display(r.Name), Slug: r.Slug}
	}
	return out
}

// cameraMounts is the mounts of the body camera resolves to; nil when it
// resolves to none, or to one with no mount on record.
func cameraMounts(ix *names.Index, camera string) []int {
	res, err := ix.Resolve(names.Camera, camera, nil)
	if err != nil || !res.Resolved() {
		return nil
	}
	return res.Match.MountIDs
}

// bareSpec is a lens name that is nothing but a spec — "18-70", "18-70mm",
// "50mm F1.7", "70-210mm f/4" — with no maker or model in it to resolve.
var bareSpec = regexp.MustCompile(`^(?i)\s*\d+(?:\.\d+)?(?:\s*-\s*\d+(?:\.\d+)?)?\s*(?:mm)?(?:\s*(?:f\s*/?|1:)\s*\d+(?:\.\d+)?(?:\s*-\s*\d+(?:\.\d+)?)?)?\s*$`)

var (
	specFocal = regexp.MustCompile(`^\s*(\d+(?:\.\d+)?)(?:\s*-\s*(\d+(?:\.\d+)?))?`)
	specFNum  = regexp.MustCompile(`(?i)(?:f\s*/?|1:)\s*(\d+(?:\.\d+)?)(?:\s*-\s*(\d+(?:\.\d+)?))?\s*$`)
)

// bySpec finds the lenses on mounts whose spec is the one raw spells out: the
// focal length or range, and the widest apertures when raw gives them. raw is a
// bare spec (IdentifyName checks), and only a range or a length marked "mm"
// counts as one — "50" alone could be anything.
func bySpec(raw string, mounts []int) []*names.Record {
	if len(mounts) == 0 {
		return nil
	}
	fm := specFocal.FindStringSubmatch(raw)
	if fm == nil || (fm[2] == "" && !strings.Contains(strings.ToLower(raw), "mm")) {
		return nil
	}
	num := func(v string) float64 { n, _ := strconv.ParseFloat(v, 64); return n }
	fMin, fMax := num(fm[1]), num(fm[1])
	if fm[2] != "" {
		fMax = num(fm[2]) // "44-2", backwards, matches no lens's range
	}
	var apShort, apLong float64
	if am := specFNum.FindStringSubmatch(raw); am != nil {
		apShort, apLong = num(am[1]), num(am[1])
		if am[2] != "" {
			apLong = num(am[2])
		}
	}
	recs, err := lensRecords()
	if err != nil {
		return nil
	}
	onMount := map[int]bool{}
	for _, m := range mounts {
		onMount[m] = true
	}
	var out []*names.Record
	for _, r := range recs {
		if r.MountID == nil || !onMount[*r.MountID] {
			continue
		}
		s, ok := specOf(r.Spec)
		if !ok || math.Abs(s.focalMin-fMin) > focalTol || math.Abs(s.focalMax-fMax) > focalTol {
			continue
		}
		if apShort > 0 && (math.Abs(s.apShort-apShort) > writtenApertureTol || math.Abs(s.apLong-apLong) > writtenApertureTol) {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// indexFile is the parts of the embedded index geardb-names resolves with but
// does not list: every lens record (a spec search needs the list), every camera
// record (so does the camera check) and the makers, with their parents. Read
// out of the same copy — format version 1 only, the one geardb-names reads —
// and parsed on first use, like the index itself.
type indexFile struct {
	lenses, cameras []*names.Record
	makers          map[int]maker
}

// maker is one manufacturer: its name, and the maker it belongs to (Asahi
// Pentax is Pentax's), 0 for none.
type maker struct {
	name   string
	parent int
}

var catalogueFile = sync.OnceValues(func() (*indexFile, error) {
	zr, err := gzip.NewReader(bytes.NewReader(embedded))
	if err != nil {
		return nil, err
	}
	type kind struct {
		Records []*names.Record `json:"records"`
	}
	var f struct {
		Version       int `json:"version"`
		Manufacturers []struct {
			ID     int    `json:"id"`
			Name   string `json:"name"`
			Parent *int   `json:"parent"`
		} `json:"manufacturers"`
		Kinds struct {
			Lens   kind `json:"lens"`
			Camera kind `json:"camera"`
		} `json:"kinds"`
	}
	if err := json.NewDecoder(zr).Decode(&f); err != nil {
		return nil, err
	}
	if f.Version != 1 {
		return nil, fmt.Errorf("catalogue: name index version %d, want 1", f.Version)
	}
	out := &indexFile{lenses: f.Kinds.Lens.Records, cameras: f.Kinds.Camera.Records, makers: map[int]maker{}}
	for _, m := range f.Manufacturers {
		mk := maker{name: m.Name}
		if m.Parent != nil {
			mk.parent = *m.Parent
		}
		out.makers[m.ID] = mk
	}
	return out, nil
})

// lensRecords is every lens record in the embedded index.
func lensRecords() ([]*names.Record, error) {
	f, err := catalogueFile()
	if err != nil {
		return nil, err
	}
	return f.lenses, nil
}

// settle decides what the window does with the lenses the evidence left, in the
// order the photographer asked for (2026-11-30):
//
//   - one lens left: that one, when trustOne — the evidence was a lens ID or a
//     resolved name. A spec search's single match is asked about instead;
//   - several, exactly one of them owned: that one — the collection, or an
//     answer given before, confirms it;
//   - several owned: ask between those;
//   - none owned: ask between them all.
//
// So the catalogue's default for a lens ID never names a lens on its own: it
// only leads the list.
func settle(recs []*names.Record, owns func(string) bool, trustOne bool) Identified {
	recs = uniqueRecords(recs)
	if len(recs) == 0 {
		return Identified{}
	}
	if len(recs) == 1 && trustOne {
		return Identified{Name: display(recs[0].Name), Slug: recs[0].Slug}
	}
	var mine []*names.Record
	if owns != nil {
		for _, r := range recs {
			if owns(r.Slug) {
				mine = append(mine, r)
			}
		}
	}
	switch {
	case len(mine) == 1:
		return Identified{Name: display(mine[0].Name), Slug: mine[0].Slug}
	case len(mine) > 1:
		recs = mine
	}
	if len(recs) > maxChoices {
		return Identified{}
	}
	out := Identified{Choices: make([]Choice, len(recs))}
	for i, r := range recs {
		out.Choices[i] = Choice{Name: display(r.Name), Slug: r.Slug}
	}
	return out
}

// uniqueRecords drops repeats, keeping the first: one lens can report a number
// under two ExifTool names, and LensesByID then lists its record twice.
func uniqueRecords(recs []*names.Record) []*names.Record {
	seen := map[string]bool{}
	var out []*names.Record
	for _, r := range recs {
		if r == nil || seen[r.Slug] {
			continue
		}
		seen[r.Slug] = true
		out = append(out, r)
	}
	return out
}

// bodyOf reports whether camera resolves to one catalogue body taking mount.
func bodyOf(ix *names.Index, camera, mount string) bool {
	m, ok := ix.Mount(mount)
	if !ok || camera == "" {
		return false
	}
	res, err := ix.Resolve(names.Camera, camera, nil)
	if err != nil || !res.Resolved() {
		return false
	}
	for _, id := range res.Match.MountIDs {
		if id == m.ID {
			return true
		}
	}
	return false
}

// spec is a record's spec flattened: focal range, and the widest f-number at
// the short and the long end. A prime's range is one focal length; a constant
// aperture's two ends are one number.
type spec struct{ focalMin, focalMax, apShort, apLong float64 }

func specOf(s *names.Spec) (spec, bool) {
	if s == nil || s.FocalMin == nil || s.ApertureMax == nil {
		return spec{}, false
	}
	out := spec{*s.FocalMin, *s.FocalMin, *s.ApertureMax, *s.ApertureMax}
	if s.FocalMax != nil {
		out.focalMax = *s.FocalMax
	}
	if s.ApertureMaxLong != nil {
		out.apLong = *s.ApertureMaxLong
	}
	return out, true
}

func byLensInfo(cands []names.LensID, li [4]float64) []names.LensID {
	var out []names.LensID
	for _, c := range cands {
		s, ok := specOf(c.Lens.Spec)
		if !ok {
			continue
		}
		if math.Abs(s.focalMin-li[0]) > focalTol || math.Abs(s.focalMax-li[1]) > focalTol ||
			math.Abs(s.apShort-li[2]) > apertureTol || math.Abs(s.apLong-li[3]) > apertureTol {
			continue
		}
		out = append(out, c)
	}
	return out
}

// byFrame is ExifTool's focal-length and max-aperture loop, as kmd-exif ports
// it: candidates whose range excludes this frame drop out, and among the rest
// those whose expected max aperture at this focal length is nearest the
// recorded one are kept. Returns those if any, else the range matches.
func byFrame(cands []names.LensID, focal, maxAp float64) []names.LensID {
	var matches, best []names.LensID
	diff, haveDiff := 0.0, false
	for _, c := range cands {
		s, ok := specOf(c.Lens.Spec)
		if !ok {
			continue
		}
		if focal > 0 && (focal < s.focalMin-focalTol || focal > s.focalMax+focalTol) {
			continue
		}
		if maxAp > 0 {
			if maxAp < s.apShort-apertureTol || maxAp > s.apLong+apertureTol {
				continue
			}
			d := math.Abs(maxAp - expectedAperture(s, focal))
			if haveDiff {
				if d > diff+apertureTol {
					continue
				}
				if d < diff-apertureTol {
					best = nil
				}
			}
			diff, haveDiff = d, true
			best = append(best, c)
		}
		matches = append(matches, c)
	}
	if len(best) > 0 {
		return best
	}
	return matches
}

// expectedAperture approximates a zoom's widest f-number at focal length f by
// interpolating between its two ends in log-log space.
func expectedAperture(s spec, f float64) float64 {
	switch {
	case s.focalMin == s.focalMax || s.apShort == s.apLong || f <= s.focalMin:
		return s.apShort
	case f >= s.focalMax:
		return s.apLong
	}
	return math.Exp(math.Log(s.apShort) +
		(math.Log(s.apLong)-math.Log(s.apShort))/(math.Log(s.focalMax)-math.Log(s.focalMin))*
			(math.Log(f)-math.Log(s.focalMin)))
}

var (
	writtenFocal = regexp.MustCompile(`(\d+(?:\.\d+)?)(?:-(\d+(?:\.\d+)?))?\s*mm`)
	writtenFNum  = regexp.MustCompile(`(?i)(?:F/?|1:)\s*(\d+(?:\.\d+)?)(?:-(\d+(?:\.\d+)?))?`)
)

// agrees reports whether a lens name the camera wrote describes a lens of spec
// s: the same focal range and the same widest f-numbers. A name with no focal
// length or no f-number in it can't be compared, and so doesn't agree.
func agrees(written string, rs *names.Spec) bool {
	s, ok := specOf(rs)
	if !ok {
		return false
	}
	fm := writtenFocal.FindStringSubmatch(written)
	am := writtenFNum.FindStringSubmatch(written)
	if fm == nil || am == nil {
		return false
	}
	num := func(v, or string) float64 {
		if v == "" {
			v = or
		}
		n, _ := strconv.ParseFloat(v, 64)
		return n
	}
	w := spec{num(fm[1], ""), num(fm[2], fm[1]), num(am[1], ""), num(am[2], am[1])}
	return math.Abs(w.focalMin-s.focalMin) <= focalTol && math.Abs(w.focalMax-s.focalMax) <= focalTol &&
		math.Abs(w.apShort-s.apShort) <= writtenApertureTol && math.Abs(w.apLong-s.apLong) <= writtenApertureTol
}
