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
	"strconv"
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

// Identified is what the catalogue makes of a lens ID: Name set, the photograph's
// own evidence leaves one lens, and Name replaces what the file wrote. Empty,
// the catalogue has nothing certain to say, and the file's value stands.
type Identified struct {
	Name, Slug string
}

// Known is what this computer knows about the photographer: the lenses and the
// cameras they have had, from their iso3200.net collection. It is never used to
// decide what a photograph says, only to notice when the photograph names gear
// the collection doesn't have (CheckCamera, CheckLens). A nil func owns nothing.
type Known struct {
	Owns func(slug string) bool
	// OwnsCamera is Owns for bodies, by camera slug, counting only bodies of
	// medium ("film", "digital") or of no recorded medium; "" counts all.
	OwnsCamera func(slug, medium string) bool
}

func (k Known) owns(slug string) bool { return k.Owns != nil && k.Owns(slug) }

// Settled reports whether the catalogue named the lens.
func (id Identified) Settled() bool { return id.Name != "" }

// IdentifyByID names the lens behind a lens-ID number, when the photograph says
// enough to leave one.
//
// The catalogue's records for the number are narrowed by the photograph's own
// evidence — LensInfo, then this frame's focal length and max aperture, each
// step applied only when it leaves something — and by the lens name the camera
// itself wrote (EXIF LensModel), if it wrote one: a Sony body writes the short
// form ("50mm F1.7"), and only the records it agrees with on focal length and
// aperture stay. A written name that agrees with none of them, or has no spec to
// compare, means the number is not used at all.
//
// One lens left names it. Several mean the photograph doesn't say which, and
// the number is left alone: guessing — even by the lenses the photographer
// owns, as 0.10.0 did — is deciding what the photograph means, which belongs
// to the tool that writes metadata (Roll Data Manager), not to this one, which
// reads it (decided 2026-12-01).
func IdentifyByID(e LensEvidence, written string) Identified {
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
	if recs = uniqueRecords(recs); len(recs) != 1 {
		return Identified{}
	}
	return Identified{Name: display(recs[0].Name), Slug: recs[0].Slug}
}

// indexFile is the parts of the embedded index geardb-names resolves with but
// does not list: every camera record (the camera check walks them) and the
// makers, with their parents. Read
// out of the same copy — format version 1 only, the one geardb-names reads —
// and parsed on first use, like the index itself.
type indexFile struct {
	cameras []*names.Record
	makers  map[int]maker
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
			Camera kind `json:"camera"`
		} `json:"kinds"`
	}
	if err := json.NewDecoder(zr).Decode(&f); err != nil {
		return nil, err
	}
	if f.Version != 1 {
		return nil, fmt.Errorf("catalogue: name index version %d, want 1", f.Version)
	}
	out := &indexFile{cameras: f.Kinds.Camera.Records, makers: map[int]maker{}}
	for _, m := range f.Manufacturers {
		mk := maker{name: m.Name}
		if m.Parent != nil {
			mk.parent = *m.Parent
		}
		out.makers[m.ID] = mk
	}
	return out, nil
})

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
