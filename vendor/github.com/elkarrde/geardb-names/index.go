// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package names resolves a photographic product name, as some source spells it,
// onto a record of the iso3200.net catalogue, with no network.
//
// It reads the name index iso3200.net publishes (format: NAME-INDEX.md in the
// iso3200-geardb repo) and answers exactly as the server's /v1/resolve/ does. It
// holds no index of its own: a program embeds one, or fetches one, and hands it
// to Parse.
//
//	ix, err := names.Parse(data)
//	res, err := ix.Resolve(names.Lens, "Asahi Super-Takumar 1:1.4/50", nil)
//	if res.Resolved() { fmt.Println(res.Match.Name) }
//
// A wrong film stock or lens on a photograph is worse than none, so nothing here
// is fuzzy. A name several records could carry is Ambiguous, never a pick, and
// the Candidates of an Unknown are for a person to choose from: never apply them
// automatically.
package names

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
)

const (
	formatName = "iso3200.name-index"
	version    = 1
)

// The kinds of name an index knows. An index may hold more than these; a kind
// this reader doesn't know is still resolved, without the brand tier.
const (
	Camera       = "camera"
	Lens         = "lens"
	Film         = "film"
	Filter       = "filter"
	Scanner      = "scanner"
	Developer    = "developer"
	Manufacturer = "manufacturer"
	Battery      = "battery"
)

func branded(kind string) bool {
	switch kind {
	case Camera, Lens, Film, Filter, Scanner, Developer:
		return true
	}
	return false
}

// Ref names a mount or a lens design. Save the Slug, not the ID: ids are internal
// to one index.
type Ref struct {
	ID   int    `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Spec is a lens's optical spec, for narrowing candidates by what a photo's EXIF
// says. The resolver doesn't use it. Any field may be nil.
type Spec struct {
	FocalMin        *float64 `json:"focal_min"`
	FocalMax        *float64 `json:"focal_max"`         // nil for a prime
	ApertureMax     *float64 `json:"aperture_max"`      // widest f-number
	ApertureMaxLong *float64 `json:"aperture_max_long"` // at the long end; nil if constant
	Zoom            *bool    `json:"zoom"`
}

// Record is one catalogue entry.
type Record struct {
	ID             int    `json:"id"`
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	ManufacturerID *int   `json:"manufacturer"`
	MountID        *int   `json:"mount"`  // lens only
	DesignID       *int   `json:"design"` // lens only
	Spec           *Spec  `json:"spec"`   // lens only
	MountIDs       []int  `json:"mounts"` // camera only
	BrandIDs       []int  `json:"brands"` // branded kinds only
	// LensTypes are the lens-ID numbers bodies write for this lens; see LensesByID.
	LensTypes []LensType `json:"lens_types"` // lens only
}

type manufacturer struct {
	ID       int    `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Parent   *int   `json:"parent"`
	Catchall bool   `json:"catchall"`
}

type hit struct {
	id  int
	via string
}

type kindIndex struct {
	records map[int]*Record
	bySlug  map[string]*Record
	exact   map[string][]hit
	normal  map[string][]hit
	brand   map[string][]hit
}

type aliasTarget struct {
	id     int
	source string
}

// Index is a loaded name index. It is safe for concurrent use.
type Index struct {
	fingerprint   string
	generatedAt   string
	limit         int
	cutoff        float64
	manufacturers map[int]*manufacturer
	phrases       map[string]int
	mountsBySlug  map[string]*Ref
	mounts        map[int]*Ref
	designs       map[int]*Ref
	aliases       map[string]map[string]aliasTarget
	kinds         map[string]*kindIndex
	lensTypes     map[lensTypeKey][]LensID
}

// Fingerprint identifies the index's content: two exports of an unchanged
// catalogue have the same one. Compare it to decide whether a refresh is needed.
func (ix *Index) Fingerprint() string { return ix.fingerprint }

// GeneratedAt is when the index was exported, blank if it doesn't say (the copy
// inside the reference download doesn't, so that its ETag stays stable).
func (ix *Index) GeneratedAt() string { return ix.generatedAt }

// Mount returns the mount with this slug.
func (ix *Index) Mount(slug string) (*Ref, bool) {
	m, ok := ix.mountsBySlug[slug]
	return m, ok
}

// MountByID returns the mount a Record's MountID or MountIDs points at.
func (ix *Index) MountByID(id int) (*Ref, bool) {
	m, ok := ix.mounts[id]
	return m, ok
}

// Design returns the design a Record's DesignID points at.
func (ix *Index) Design(id int) (*Ref, bool) {
	d, ok := ix.designs[id]
	return d, ok
}

// Record returns the record of this kind with this slug: a saved choice read back.
func (ix *Index) Record(kind, slug string) (*Record, bool) {
	k, ok := ix.kinds[kind]
	if !ok {
		return nil, false
	}
	r, ok := k.bySlug[slug]
	return r, ok
}

type document struct {
	Format      string `json:"format"`
	Version     int    `json:"version"`
	Fingerprint string `json:"fingerprint"`
	GeneratedAt string `json:"generated_at"`
	Suggestions struct {
		Limit  int     `json:"limit"`
		Cutoff float64 `json:"cutoff"`
	} `json:"suggestions"`
	Manufacturers []*manufacturer  `json:"manufacturers"`
	BrandPhrases  map[string]int   `json:"brand_phrases"`
	Mounts        []*Ref           `json:"mounts"`
	Designs       []*Ref           `json:"designs"`
	Aliases       map[string][]row `json:"aliases"`
	Kinds         map[string]struct {
		Records []*Record `json:"records"`
		Names   []row     `json:"names"`
	} `json:"kinds"`
}

// row is one JSON array of mixed strings and numbers.
type row []any

func (r row) text(i int) (string, bool) {
	if i >= len(r) {
		return "", false
	}
	s, ok := r[i].(string)
	return s, ok
}

func (r row) id(i int) (int, bool) {
	if i >= len(r) {
		return 0, false
	}
	n, ok := r[i].(float64)
	return int(n), ok
}

// Parse reads a name index, plain JSON or gzipped. It refuses a document that
// isn't a name index, or is of a version this reader doesn't know.
func Parse(data []byte) (*Index, error) {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("name index: %w", err)
		}
		if data, err = io.ReadAll(zr); err != nil {
			return nil, fmt.Errorf("name index: %w", err)
		}
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("name index: %w", err)
	}
	if doc.Format != formatName {
		return nil, fmt.Errorf("not a name index: format %q", doc.Format)
	}
	if doc.Version != version {
		return nil, fmt.Errorf("name index version %d, this reader knows %d", doc.Version, version)
	}

	ix := &Index{
		fingerprint:   doc.Fingerprint,
		generatedAt:   doc.GeneratedAt,
		limit:         doc.Suggestions.Limit,
		cutoff:        doc.Suggestions.Cutoff,
		manufacturers: make(map[int]*manufacturer, len(doc.Manufacturers)),
		phrases:       doc.BrandPhrases,
		mountsBySlug:  make(map[string]*Ref, len(doc.Mounts)),
		mounts:        make(map[int]*Ref, len(doc.Mounts)),
		designs:       make(map[int]*Ref, len(doc.Designs)),
		aliases:       make(map[string]map[string]aliasTarget, len(doc.Aliases)),
		kinds:         make(map[string]*kindIndex, len(doc.Kinds)),
	}
	for _, m := range doc.Manufacturers {
		ix.manufacturers[m.ID] = m
	}
	for _, m := range doc.Mounts {
		ix.mountsBySlug[m.Slug] = m
		ix.mounts[m.ID] = m
	}
	for _, d := range doc.Designs {
		ix.designs[d.ID] = d
	}
	for kind, rows := range doc.Aliases {
		table := make(map[string]aliasTarget, len(rows))
		for _, r := range rows {
			key, ok1 := r.text(0)
			id, ok2 := r.id(1)
			source, ok3 := r.text(2)
			if !ok1 || !ok2 || !ok3 {
				return nil, fmt.Errorf("name index: bad %s alias row %v", kind, r)
			}
			table[key] = aliasTarget{id, source}
		}
		ix.aliases[kind] = table
	}
	for kind, data := range doc.Kinds {
		k := &kindIndex{
			records: make(map[int]*Record, len(data.Records)),
			bySlug:  make(map[string]*Record, len(data.Records)),
			exact:   make(map[string][]hit, len(data.Names)),
			normal:  make(map[string][]hit, len(data.Names)),
			brand:   make(map[string][]hit, len(data.Names)),
		}
		for _, r := range data.Records {
			k.records[r.ID] = r
			k.bySlug[r.Slug] = r
		}
		for _, r := range data.Names {
			id, ok := r.id(0)
			via, ok2 := r.text(2)
			exact, ok3 := r.text(3)
			normal, ok4 := r.text(4)
			brand, ok5 := r.text(5)
			if !ok || !ok2 || !ok3 || !ok4 || !ok5 {
				return nil, fmt.Errorf("name index: bad %s name row %v", kind, r)
			}
			addKey(k.exact, exact, id, via)
			addKey(k.normal, normal, id, via)
			addKey(k.brand, brand, id, via)
		}
		ix.kinds[kind] = k
	}
	ix.indexLensTypes()
	return ix, nil
}

// addKey files a record under a key: first row wins per (key, record), and a
// blank key is never filed, so nothing can match on it.
func addKey(table map[string][]hit, key string, id int, via string) {
	if key == "" {
		return
	}
	for _, h := range table[key] {
		if h.id == id {
			return
		}
	}
	table[key] = append(table[key], hit{id, via})
}
