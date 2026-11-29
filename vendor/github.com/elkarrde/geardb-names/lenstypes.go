// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package names

import "sort"

// Lens-ID systems an index may carry. A system this reader doesn't know is still
// read and looked up.
const (
	// MinoltaA is the Minolta/Sony A-mount MakerNote LensType, the number an
	// A-mount body writes in place of a lens name (ExifTool's %minoltaLensTypes).
	MinoltaA = "minolta_a"
)

// LensType is a lens-ID number a camera system writes into its files for a lens:
// one of a Record's LensTypes (records[].lens_types).
//
// One number stands for several lenses (third-party makers reused Minolta's), and
// one lens can report several, so it reads "this record reports this number",
// never as a key on its own.
type LensType struct {
	System string `json:"system"`
	Value  int    `json:"value"`
	// ExifToolName is what ExifTool calls this lens under this number, as its
	// PrintLensID splits an entry; blank if none.
	ExifToolName string `json:"exiftool_name"`
	// IsDefault marks the record to name when nothing else decides: at most one
	// per system and number.
	IsDefault bool `json:"is_default"`
	// NeedsReview: the number doesn't tell this lens's generations apart
	// (original, New, RS, II); the default is the simplest one, an assumption.
	NeedsReview bool `json:"needs_review"`
	// Verified: seen in a real file from a known copy of this lens.
	Verified bool `json:"verified"`
}

// LensID is one record that reports a lens-ID number, with what the index says
// about that pairing.
type LensID struct {
	Lens *Record
	LensType
}

type lensTypeKey struct {
	system string
	value  int
}

// indexLensTypes files every lens record under the numbers it reports, the
// default first, then by name, so a caller's first pick is the index's.
func (ix *Index) indexLensTypes() {
	k, ok := ix.kinds[Lens]
	if !ok {
		return
	}
	table := make(map[lensTypeKey][]LensID)
	for _, r := range k.records {
		for _, t := range r.LensTypes {
			key := lensTypeKey{t.System, t.Value}
			table[key] = append(table[key], LensID{Lens: r, LensType: t})
		}
	}
	for _, ids := range table {
		sort.SliceStable(ids, func(i, j int) bool {
			if ids[i].IsDefault != ids[j].IsDefault {
				return ids[i].IsDefault
			}
			if ids[i].Lens.Name != ids[j].Lens.Name {
				return ids[i].Lens.Name < ids[j].Lens.Name
			}
			return ids[i].Lens.Slug < ids[j].Lens.Slug
		})
	}
	ix.lensTypes = table
}

// LensesByID returns the lens records that report this number in this system,
// the default (if any) first, then by name; nil when the index has none.
//
// Picking one is the caller's (NAME-INDEX.md): the record in the photographer's
// own gear, if exactly one of these is there; else the one with IsDefault, saying
// it is an assumption when NeedsReview is set; else none. There is no default when
// ExifTool's own first name for the number is a catch-all ("Tamron Lens (255)").
func (ix *Index) LensesByID(system string, value int) []LensID {
	ids := ix.lensTypes[lensTypeKey{system, value}]
	if len(ids) == 0 {
		return nil
	}
	out := make([]LensID, len(ids))
	copy(out, ids)
	return out
}
