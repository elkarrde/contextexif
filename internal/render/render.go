// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package render turns a resolved field map into the emoji-labelled text block,
// driven entirely by the section configuration. It holds no field vocabulary of
// its own: which fields a line uses, its emoji, order, and joiner all come from
// contextexif.Config, so the output layout changes without touching this code.
package render

import (
	"strings"

	"codeberg.org/elkarrde/contextexif"
)

// EmojiSep separates a labelled section's emoji from its value(s): a colon and a
// space, matching real usage in docs/examples.txt (e.g. "📷: Pentax MX"). This
// resolves the earlier space-vs-colon question in favour of the colon;
// docs/DESIGN.md's section table listed the emoji in its own column and never
// meant them adjacent.
const EmojiSep = ": "

// symbolSep is used instead of EmojiSep for the attribution line, whose "©" is a
// copyright symbol prefix, not an emoji label: docs/DESIGN.md fixes that line as
// "© Artist · Copyright" (symbol style), so it takes a plain space, not a colon.
const symbolSep = " "

// sepFor returns the emoji/value separator for a section: the symbol-style space
// for the standard-EXIF attribution line, the colon for every labelled section.
func sepFor(s contextexif.Section) string {
	if s.Source == contextexif.SourceExifStandard {
		return symbolSep
	}
	return EmojiSep
}

// Line is one section's output, with what the window needs to know about it:
// which section it came from, whether anything filled it, and whether its
// include checkbox starts ticked.
//
// An Unset line is a section the missing-value rule dropped — nothing in the
// photograph filled it. Block never prints one; the window offers them behind
// its "Show unset" button, so a lab or a location the metadata never carried
// can still be typed in by hand at copy time. Its Text is the bare label
// ("🧪: "), which is both the prompt and the prefix of whatever gets typed.
type Line struct {
	Key     string // the section's config key
	Label   string // the section's name in plain words, for the window's tooltip
	Text    string // the rendered line, or the bare label when Unset
	Unset   bool   // no field had a value; not part of Block's output
	Checked bool   // the section's checked_by_default (never true when Unset)
}

// Lines renders every configured section, present or not, in order. It is what
// the window is built from; Block is the same result as text, and the two share
// this one traversal so the window can never disagree with the block.
//
// The attribution section is skipped entirely (not returned as unset) when
// show_author_copyright is off: that switch says the © line is not wanted, and
// offering it under "Show unset" would put it back.
func Lines(cfg contextexif.Config, fields map[string]string) []Line {
	var out []Line
	for _, s := range cfg.OrderedSections() {
		if s.Key == "attribution" && !cfg.General.ShowAuthorCopyright {
			continue
		}
		if text, ok := renderSection(s, fields); ok {
			out = append(out, Line{
				Key: s.Key, Label: s.LabelOrDefault(),
				Text: text, Checked: s.CheckedByDefault(),
			})
			continue
		}
		out = append(out, Line{
			Key: s.Key, Label: s.LabelOrDefault(),
			Text: s.Emoji + sepFor(s), Unset: true,
		})
	}
	return out
}

// Block renders the full formatted output for the given fields. Sections whose
// every field is empty are dropped (no blank lines, no dangling joiners); the
// attribution section is skipped entirely when show_author_copyright is off.
func Block(cfg contextexif.Config, fields map[string]string) string {
	var lines []string
	for _, l := range Lines(cfg, fields) {
		if l.Unset {
			continue
		}
		lines = append(lines, l.Text)
	}
	return strings.Join(lines, "\n")
}

// renderSection builds one line, returning ok=false when no field has a value.
func renderSection(s contextexif.Section, fields map[string]string) (string, bool) {
	var parts []string
	for _, name := range s.Fields {
		v := strings.TrimSpace(fields[name])
		if v == "" {
			continue // skip absent fields; no dangling joiner
		}
		if prefix, has := s.LabelPrefix[name]; has {
			v = prefix + v
		}
		parts = append(parts, v)
	}
	if len(parts) == 0 {
		return "", false
	}
	return s.Emoji + sepFor(s) + strings.Join(parts, s.JoinerOrDefault()), true
}
