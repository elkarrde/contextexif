// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package names

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/text/cases"
)

// The reference is app/catalog/resolver.py in iso3200-geardb.

// The Status of a Resolution. The first four say which tier matched.
const (
	StatusExact      = "exact"      // the name as stored, ignoring case and outer whitespace
	StatusAlias      = "alias"      // a known other spelling
	StatusNormalised = "normalised" // equal under Normalise
	StatusBrand      = "brand"      // equal with brand words set aside, brands agreeing
	StatusAmbiguous  = "ambiguous"  // several records; see Candidates
	StatusUnknown    = "unknown"    // no record; Candidates holds close spellings
)

// Resolution is what a name resolved to, and how sure that is.
type Resolution struct {
	Kind   string
	Raw    string
	Status string
	Match  *Record // nil unless resolved

	// Candidates are for a person to choose from, ranked. For StatusAmbiguous,
	// the tied records, native fits to the hint first. For StatusUnknown, close
	// spellings: never apply one automatically.
	Candidates []*Record

	// Via says how the match was made: "name", "variant" (a lens's engraved
	// rebrand name), "alias:<source>", "brand", with "+hint" when the hint broke
	// a tie.
	Via string

	// Design is the optical design a lens answer belongs to. An ambiguous answer
	// has one too when every candidate shares it: one lens, mounting unknown.
	Design *Ref
}

// Resolved says whether the name landed on one record.
func (r Resolution) Resolved() bool { return r.Match != nil }

// Hint breaks a tie between lenses sold in several mounts: the candidate that
// mounts natively wins. Adapted fits don't count: that a lens can be adapted to
// a body doesn't make it the lens on that body.
type Hint struct {
	mounts map[int]bool
}

// CameraHint is the mounts of a camera record, usually one just resolved.
func CameraHint(camera *Record) *Hint {
	if camera == nil {
		return nil
	}
	h := &Hint{mounts: make(map[int]bool, len(camera.MountIDs))}
	for _, id := range camera.MountIDs {
		h.mounts[id] = true
	}
	return h
}

// MountHint is one mount.
func MountHint(mount *Ref) *Hint {
	if mount == nil {
		return nil
	}
	return &Hint{mounts: map[int]bool{mount.ID: true}}
}

func (h *Hint) has(mount *int) bool {
	return h != nil && mount != nil && h.mounts[*mount]
}

// Resolve resolves raw as a name of kind. The hint only affects lenses; pass nil
// when there is none. The only error is a kind the index doesn't hold.
//
// Tiers run in order, and the first with any hit decides: exact, alias,
// normalised, brand.
func (ix *Index) Resolve(kind, raw string, hint *Hint) (Resolution, error) {
	k, ok := ix.kinds[kind]
	if !ok {
		return Resolution{}, fmt.Errorf("unknown kind %q", kind)
	}
	res := Resolution{Kind: kind, Raw: raw, Status: StatusUnknown}
	normal := Normalise(raw)
	if normal == "" {
		return res, nil
	}
	if kind != Lens {
		hint = nil
	}
	exact := cases.Fold().String(strings.TrimFunc(raw, isPySpace))

	type tier struct {
		status string
		hits   []hit
		prefix string
	}
	tiers := []tier{{StatusExact, k.exact[exact], ""}}
	if a, ok := ix.aliases[kind][normal]; ok {
		if _, known := k.records[a.id]; known {
			tiers = append(tiers, tier{StatusAlias, []hit{{a.id, "alias"}}, "alias:" + a.source})
		}
	}
	tiers = append(tiers, tier{StatusNormalised, k.normal[normal], ""})
	if branded(kind) {
		tiers = append(tiers, tier{StatusBrand, ix.brandHits(k, raw), "brand"})
	}

	for _, t := range tiers {
		if len(t.hits) == 0 {
			continue
		}
		match, candidates, via := decide(k, t.hits, t.prefix, hint)
		if match != nil {
			res.Status, res.Match, res.Via = t.status, match, via
		} else {
			res.Status, res.Candidates = StatusAmbiguous, candidates
		}
		if kind == Lens {
			res.Design = ix.sharedDesign(match, candidates)
		}
		return res, nil
	}
	res.Candidates = ix.suggest(k, normal, hint)
	return res, nil
}

func (ix *Index) brandHits(k *kindIndex, raw string) []hit {
	hits := k.brand[ix.stripBrands(raw)]
	if len(hits) == 0 {
		return nil
	}
	wanted := ix.brandIDs(raw)
	var out []hit
	for _, h := range hits {
		if r, ok := k.records[h.id]; ok && ix.agrees(wanted, r.BrandIDs) {
			out = append(out, h)
		}
	}
	return out
}

// decide turns one tier's hits into a match, or the ranked candidates.
func decide(k *kindIndex, hits []hit, prefix string, hint *Hint) (*Record, []*Record, string) {
	records := make([]*Record, 0, len(hits))
	via := make(map[int]string, len(hits))
	for _, h := range hits {
		if r, ok := k.records[h.id]; ok {
			records = append(records, r)
			via[h.id] = h.via
		}
	}
	how := func(r *Record) string {
		if prefix != "" {
			return prefix
		}
		return via[r.ID]
	}
	if len(records) == 1 {
		return records[0], nil, how(records[0])
	}
	// Go strings compare by byte, which for UTF-8 is code-point order.
	sort.SliceStable(records, func(i, j int) bool { return records[i].Name < records[j].Name })
	if hint != nil {
		var native []*Record
		for _, r := range records {
			if hint.has(r.MountID) {
				native = append(native, r)
			}
		}
		if len(native) == 1 {
			return native[0], nil, how(native[0]) + "+hint"
		}
		nativeFirst(records, hint)
	}
	return nil, records, ""
}

func nativeFirst(records []*Record, hint *Hint) {
	sort.SliceStable(records, func(i, j int) bool {
		return hint.has(records[i].MountID) && !hint.has(records[j].MountID)
	})
}

func (ix *Index) sharedDesign(match *Record, candidates []*Record) *Ref {
	if match != nil {
		if match.DesignID == nil {
			return nil
		}
		return ix.designs[*match.DesignID]
	}
	if len(candidates) == 0 || candidates[0].DesignID == nil {
		return nil
	}
	first := *candidates[0].DesignID
	for _, c := range candidates[1:] {
		if c.DesignID == nil || *c.DesignID != first {
			return nil
		}
	}
	return ix.designs[first]
}

// suggest returns close spellings, most similar first, for a person to pick from.
func (ix *Index) suggest(k *kindIndex, normal string, hint *Hint) []*Record {
	var out []*Record
	seen := map[int]bool{}
	for _, key := range closeMatches(normal, k.normal, ix.limit, ix.cutoff) {
		for _, h := range k.normal[key] {
			if r, ok := k.records[h.id]; ok && !seen[h.id] {
				seen[h.id] = true
				out = append(out, r)
			}
		}
	}
	if hint != nil {
		nativeFirst(out, hint)
	}
	if len(out) > ix.limit {
		out = out[:ix.limit]
	}
	return out
}
