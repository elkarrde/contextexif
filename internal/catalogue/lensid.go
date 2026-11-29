// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package catalogue

import (
	"math"
	"regexp"
	"strconv"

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

// LensByID names the lens behind a lens-ID number, or reports that it can't.
//
// The catalogue's records for the number are narrowed by the photograph's own
// evidence (LensInfo, then this frame's focal length and max aperture, each
// step applied only when it leaves something). Then a name is given in two
// cases only:
//
//   - one record is left; or
//   - several are left, one is the catalogue's default for the number, and
//     every other is flagged needs_review with the default's spec — the
//     generations of one lens (SAM and SAM II, original and RS) that no number
//     tells apart, where the catalogue's owner chose the simplest as the name.
//
// Anything else — a Minolta against a Sigma the frame cannot rule out — names
// nothing: a wrong lens in a caption is worse than none.
//
// written is the lens name the camera itself wrote (EXIF LensModel), or "". A
// Sony body writes the short form ("50mm F1.7"), and the catalogue's name
// replaces it only when the two agree on focal length and aperture; a written
// name with no spec to compare is kept.
func LensByID(e LensEvidence, written string) (string, bool) {
	if e.ID == noLens {
		return "", false
	}
	ix, err := index()
	if err != nil || !bodyOf(ix, e.Camera, systemMount[e.System]) {
		return "", false
	}
	cands := ix.LensesByID(e.System, e.ID)
	if len(cands) == 0 {
		return "", false
	}

	cur := cands
	narrow := func(next []names.LensID) {
		if len(next) > 0 && len(next) < len(cur) {
			cur = next
		}
	}
	if e.LensInfo[0] > 0 && e.LensInfo[2] > 0 {
		narrow(byLensInfo(cur, e.LensInfo))
	}
	narrow(byFrame(cur, e.Focal, e.MaxAperture))

	pick, ok := choose(cur)
	if !ok {
		return "", false
	}
	if written != "" && !agrees(written, pick.Lens.Spec) {
		return "", false
	}
	return display(pick.Lens.Name), true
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

// choose applies the two naming rules in LensByID's comment to what the
// evidence left.
func choose(cur []names.LensID) (names.LensID, bool) {
	if len(cur) == 1 {
		return cur[0], true
	}
	var def *names.LensID
	for i := range cur {
		if cur[i].IsDefault {
			def = &cur[i]
			break
		}
	}
	if def == nil {
		return names.LensID{}, false
	}
	ds, ok := specOf(def.Lens.Spec)
	if !ok {
		return names.LensID{}, false
	}
	for _, c := range cur {
		if c.Lens == def.Lens {
			continue
		}
		cs, ok := specOf(c.Lens.Spec)
		if !c.NeedsReview || !ok || cs != ds {
			return names.LensID{}, false
		}
	}
	return *def, true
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
		math.Abs(w.apShort-s.apShort) <= apertureTol && math.Abs(w.apLong-s.apLong) <= apertureTol
}
