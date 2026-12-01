// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package catalogue spells product names the way the iso3200.net catalogue does,
// from a copy of its name index compiled into the binary: no network. The app
// may later fetch fresher slices of it, opt-in (docs/ROADMAP.md, "mount packs");
// this package reads only what is on disk. ./update-name-index.sh refreshes the
// embedded copy at development time. lensid.go names the lens behind a lens ID,
// when the photograph leaves one; notice.go notices a camera or lens a person
// wrote that the photographer's collection doesn't have.
//
// A wrong lens in a caption is worse than an oddly spelled one, so a name only
// changes when it lands on exactly one catalogue record. An ambiguous or unknown
// name stays as the photograph wrote it, and suggestions are never applied.
package catalogue

import (
	_ "embed"
	"regexp"
	"sync"

	names "github.com/elkarrde/geardb-names"
)

//go:embed name-index.json.gz
var embedded []byte

// index parses the embedded copy once, on first use: about 70 ms, which a run
// with the setting off should not pay. catalogue_test.go proves the copy parses.
var index = sync.OnceValues(func() (*names.Index, error) {
	return names.Parse(embedded)
})

// kinds maps the fields that name a product onto the catalogue's kinds.
var kinds = map[string]string{
	"Camera":    names.Camera,
	"Lens":      names.Lens,
	"Film":      names.Film,
	"Filter":    names.Filter,
	"Scanner":   names.Scanner,
	"Developer": names.Developer,
}

// The index carries ranges with a plain hyphen, for other programs. A caption is
// for people, so this app shows them with an en dash. Only a focal length or an
// aperture is a range: "Helios 44-2" is a model name.
var (
	focalRange    = regexp.MustCompile(`(\d)-(\d+(?:\.\d+)?\s*mm\b)`)
	apertureRange = regexp.MustCompile(`\b([FT]\d+(?:\.\d+)?)-(\d)`)
)

func display(name string) string {
	name = focalRange.ReplaceAllString(name, "$1\u2013$2")
	return apertureRange.ReplaceAllString(name, "$1\u2013$2")
}

// Canonicalise rewrites, in place, each product name that resolves to one record.
// The camera, as written, also picks between lenses sold in several mounts.
//
// A composed value ("KosmoFoto Mono (Foma Fomapan)", "Adonal 1+50") names no
// single record, so it stays as written.
func Canonicalise(fields map[string]string) {
	ix, err := index()
	if err != nil {
		return // a GUI app has nowhere to report this; the names stay as written
	}
	var hint *names.Hint
	if res, err := ix.Resolve(names.Camera, fields["Camera"], nil); err == nil {
		hint = names.CameraHint(res.Match)
	}
	for field, kind := range kinds {
		raw := fields[field]
		if raw == "" {
			continue
		}
		if res, err := ix.Resolve(kind, raw, hint); err == nil && res.Resolved() {
			fields[field] = display(res.Match.Name)
		}
	}
}
