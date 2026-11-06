// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package names

import (
	"regexp"
	"strings"
	"unicode"
)

// The reference is app/catalog/brands.py in iso3200-geardb.

const maxPhrase = 4 // words: "Carl Zeiss Jena", "Film Photography Project"

var (
	// Where a name's leading part ends: the first word that is a focal length or
	// an aperture.
	specWord = regexp.MustCompile(`(?i)^(?:\d+(?:[.,]\d+)?(?:[-–~]\d+(?:[.,]\d+)?)?mm|f/?\d|1:\d|t\d|\d+(?:[.,]\d+)?/\d+)`)
	// Inside a leading word, these separate a brand from what's around it:
	// "Pentax-M", "Zoom-Nikkor", "Nikkor-Q·C", "X-Fujinon.Macro".
	subWord   = regexp.MustCompile(`[-/.·–]+`)
	specToken = regexp.MustCompile(`(?i)\d+(?:[.,]\d+)?(?:-\d+(?:[.,]\d+)?)?mm|[ft]/?\d+(?:[.,]\d+)?|1:\d+(?:[.,]\d+)?|\d+`)
)

type word struct {
	text  string
	index int // which whitespace-separated word it came from
}

type span struct {
	manufacturer, start, end int
}

func splitWords(name string) []string {
	return strings.FieldsFunc(name, isPySpace)
}

// leadingWords returns the sub-words of the name's words before the optical spec.
func leadingWords(name string) []word {
	var out []word
	for i, w := range splitWords(name) {
		if specWord.MatchString(w) {
			break
		}
		for _, part := range subWord.Split(w, -1) {
			if part != "" {
				out = append(out, word{part, i})
			}
		}
	}
	return out
}

func (ix *Index) spans(words []word) []span {
	var out []span
	for i := 0; i < len(words); {
		found := false
		length := maxPhrase
		if len(words)-i < length {
			length = len(words) - i
		}
		for ; length > 0; length-- {
			parts := make([]string, length)
			for j := range parts {
				parts[j] = words[i+j].text
			}
			if id, ok := ix.phrases[Normalise(strings.Join(parts, " "))]; ok {
				out = append(out, span{id, i, i + length})
				i += length
				found = true
				break
			}
		}
		if !found {
			i++
		}
	}
	return out
}

// brandIDs returns the manufacturers named in a name's leading words.
func (ix *Index) brandIDs(name string) map[int]bool {
	out := map[int]bool{}
	for _, s := range ix.spans(leadingWords(name)) {
		out[s.manufacturer] = true
	}
	return out
}

// stripBrands returns the name with its brand words set aside, normalised. It
// returns "" when nothing but spec is left: matching "Nikon 50mm F1.8" or "400"
// on that alone would be a guess. A number before the optical spec is a model
// code and does count ("Helios 44-2 2/58mm"), but only when a spec follows.
func (ix *Index) stripBrands(name string) string {
	all := splitWords(name)
	words := leadingWords(name)
	branded := map[int]bool{}
	for _, s := range ix.spans(words) {
		for i := s.start; i < s.end; i++ {
			branded[i] = true
		}
	}
	leading := 0
	if len(words) > 0 {
		leading = words[len(words)-1].index + 1
	}
	var kept []string
	for i, w := range words {
		if !branded[i] {
			kept = append(kept, w.text)
		}
	}
	rest := strings.Join(append(append([]string{}, kept...), all[leading:]...), " ")

	hasLetters := strings.ContainsFunc(specToken.ReplaceAllString(strings.ToLower(rest), " "), func(r rune) bool {
		return r >= 'a' && r <= 'z'
	})
	hasModelCode := false
	if leading < len(all) {
		for _, w := range kept {
			if strings.ContainsFunc(w, unicode.IsDigit) {
				hasModelCode = true
				break
			}
		}
	}
	if !hasLetters && !hasModelCode {
		return ""
	}
	return Normalise(rest)
}

// lineage returns a manufacturer and every parent above it, innermost first.
func (ix *Index) lineage(id int) []int {
	var chain []int
	for {
		m, ok := ix.manufacturers[id]
		if !ok {
			return chain
		}
		for _, seen := range chain {
			if seen == id {
				return chain
			}
		}
		chain = append(chain, id)
		if m.Parent == nil {
			return chain
		}
		id = *m.Parent
	}
}

// agrees says whether the brands a query names fit a record's. A query may omit
// a brand or name a broader one ("Pentax Super-Takumar" for "Asahi Super-Takumar"),
// never a narrower one the record lacks. The exception is a record known only by
// catch-alls ("Mir-26B", filed under FSU): any maker beneath them agrees, because
// the record doesn't say which factory it was.
func (ix *Index) agrees(query map[int]bool, record []int) bool {
	covered := map[int]bool{}
	for _, id := range record {
		for _, a := range ix.lineage(id) {
			covered[a] = true
		}
	}
	all := true
	for q := range query {
		if !covered[q] {
			all = false
			break
		}
	}
	if all {
		return true
	}
	if len(record) == 0 {
		return false
	}
	scopes := map[int]bool{}
	for _, id := range record {
		m, ok := ix.manufacturers[id]
		if !ok || !m.Catchall {
			return false
		}
		// The outermost catch-all at or above it.
		outer := id
		for _, a := range ix.lineage(id) {
			if ix.manufacturers[a].Catchall {
				outer = a
			}
		}
		scopes[outer] = true
	}
	for q := range query {
		if covered[q] {
			continue
		}
		inScope := false
		for _, a := range ix.lineage(q) {
			if scopes[a] {
				inScope = true
				break
			}
		}
		if !inScope {
			return false
		}
	}
	return true
}
