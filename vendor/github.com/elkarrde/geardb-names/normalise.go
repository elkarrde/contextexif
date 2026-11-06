// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package names

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The reference is app/catalog/naming.py in iso3200-geardb.

const num = `\d+(?:\.\d+)?(?:-\d+(?:\.\d+)?)?`

var (
	apertureFirst    = regexp.MustCompile(`(?i)\b1:(` + num + `)\s*(?:/|f\s*=)\s*(` + num + `)\s*(?:mm)?\b`)
	apertureFEq      = regexp.MustCompile(`(?i)\b1:(` + num + `)\s+f\s*=\s*(` + num + `)\s*(?:mm)?\b`)
	apertureSpace    = regexp.MustCompile(`(?i)\b1:(` + num + `)\s+(` + num + `)\s*mm\b`)
	sovietOrder      = regexp.MustCompile(`(?i)(` + num + `)\s*/\s*(` + num + `)(?:\s*mm)?\b`)
	apertureNotation = regexp.MustCompile(`\b1:(\d)`)
)

// Normalise folds a product name to its comparison key: what never tells two
// products apart goes (case, accents, dashes, dots, the order the optical spec
// is written in), what always does stays (digits, letters, '+'). Ilford FP4 and
// FP4+ keep different keys. It is deliberately not fuzzy.
func Normalise(name string) string {
	if name == "" {
		return ""
	}
	name = foldOptics(name)
	name = substitute(apertureNotation, name, func(s string, m []int) string {
		return "f" + s[m[2]:m[3]]
	})
	name = strings.NewReplacer("α", "a", "Α", "A").Replace(name)

	var b strings.Builder
	b.Grow(len(name))
	for _, r := range norm.NFKD.String(name) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		r = unicode.ToLower(r)
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '+' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func foldOptics(name string) string {
	name = foldDecimalComma(name)
	name = foldRangeSeparators(name)
	name = substitute(apertureFirst, name, specOrder)
	name = substitute(apertureFEq, name, specOrder)
	name = substitute(apertureSpace, name, gatedSpecOrder)
	return substituteSoviet(name)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// foldDecimalComma is (?<=\d),(?=\d) -> "." (RE2 has no lookaround).
func foldDecimalComma(s string) string {
	if !strings.Contains(s, ",") {
		return s
	}
	b := []byte(s)
	for i := 1; i+1 < len(b); i++ {
		if b[i] == ',' && isDigit(s[i-1]) && isDigit(s[i+1]) {
			b[i] = '.'
		}
	}
	return string(b)
}

func isRangeSeparator(r rune) bool {
	switch r {
	case '~', '‐', '‑', '‒', '–', '—', '―', '−':
		return true
	}
	return false
}

func skipSpaces(s string, i int) int {
	for i < len(s) {
		r, width := utf8.DecodeRuneInString(s[i:])
		if !isPySpace(r) {
			break
		}
		i += width
	}
	return i
}

// foldRangeSeparators is (?<=\d)\s*[~‐‑‒–—―−]\s*(?=\d) -> "-": "35~70mm".
func foldRangeSeparators(s string) string {
	var b strings.Builder
	last := 0
	for i := 1; i < len(s); i++ {
		if !isDigit(s[i-1]) {
			continue
		}
		sep := skipSpaces(s, i)
		r, width := utf8.DecodeRuneInString(s[sep:])
		if width == 0 || !isRangeSeparator(r) {
			continue
		}
		next := skipSpaces(s, sep+width)
		if next >= len(s) || !isDigit(s[next]) {
			continue
		}
		b.WriteString(s[last:i])
		b.WriteByte('-')
		last = next
		i = next
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// isPySpace is Python's str.isspace, which is what \s and str.split use there:
// Go's unicode.IsSpace plus the four separators U+001C..U+001F.
func isPySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// shadow returns a same-length, ASCII-only copy of s for the regexes to run on.
// RE2's \b and \s are ASCII-only where Python's are Unicode-aware, so without it
// "1:4/50é" would match here and not in the reference. Each byte of a non-ASCII
// word rune becomes a word byte, of a space a space, of anything else a byte
// that is neither. Offsets are unchanged, so a match indexes the real string.
//
// A non-ASCII digit counts as a letter here, where Python's \d would take it as
// a digit. No name in the catalogue has one.
func shadow(s string) string {
	plain := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 0x80 || c == '\v' || (c >= 0x1c && c <= 0x1f) {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	b := []byte(s)
	for i := 0; i < len(s); {
		r, width := utf8.DecodeRuneInString(s[i:])
		var c byte
		switch {
		case isPySpace(r):
			c = ' '
		case r < utf8.RuneSelf:
			c = s[i]
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			c = 'x'
		default:
			c = 0x01
		}
		for j := i; j < i+width; j++ {
			b[j] = c
		}
		i += width
	}
	return string(b)
}

// substitute replaces every match of re, found on the shadow, with what repl
// builds from the real string. m is the submatch index slice.
func substitute(re *regexp.Regexp, s string, repl func(s string, m []int) string) string {
	matches := re.FindAllStringSubmatchIndex(shadow(s), -1)
	if matches == nil {
		return s
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		b.WriteString(s[last:m[0]])
		b.WriteString(repl(s, m))
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

func specOrder(s string, m []int) string {
	return s[m[4]:m[5]] + "mm F" + s[m[2]:m[3]]
}

// gatedSpecOrder rewrites "A/B" only when it can only be an aperture over a
// focal length: otherwise "Lomography Micro 4/3" would read as a 3mm f/4.
func gatedSpecOrder(s string, m []int) string {
	if !looksLikeSpec(s[m[2]:m[3]], s[m[4]:m[5]]) {
		return s[m[0]:m[1]]
	}
	return specOrder(s, m)
}

func firstNumber(s string) (float64, bool) {
	if i := strings.IndexByte(s, '-'); i >= 0 {
		s = s[:i]
	}
	v, err := strconv.ParseFloat(s, 64)
	// A range error is a number too long to be any aperture or focal length; it
	// comes back as an infinity, which the range checks refuse.
	if err != nil && !strings.Contains(err.Error(), "range") {
		return 0, false
	}
	return v, true
}

func looksLikeSpec(aperture, focal string) bool {
	a, ok := firstNumber(aperture)
	if !ok {
		return false
	}
	f, ok := firstNumber(focal)
	if !ok {
		return false
	}
	return a >= 0.7 && a <= 45 && f >= 6 && f <= 2000 && f == float64(int64(f))
}

// substituteSoviet is the gated rewrite for (?<![\d.:/])NUM\s*/\s*NUM(?:\s*mm)?\b,
// "Flektogon 4/50". A start the lookbehind refuses is retried one byte on, as a
// backtracking engine would, rather than skipped to the end of the match.
func substituteSoviet(s string) string {
	sh := shadow(s)
	var b strings.Builder
	last, pos := 0, 0
	for pos < len(sh) {
		m := sovietOrder.FindStringSubmatchIndex(sh[pos:])
		if m == nil {
			break
		}
		for i := range m {
			if m[i] >= 0 {
				m[i] += pos
			}
		}
		if start := m[0]; start > 0 {
			if c := sh[start-1]; isDigit(c) || c == '.' || c == ':' || c == '/' {
				pos = start + 1
				continue
			}
		}
		b.WriteString(s[last:m[0]])
		b.WriteString(gatedSpecOrder(s, m))
		last = m[1]
		pos = m[1]
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}
