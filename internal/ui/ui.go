// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package ui presents the formatted metadata block to the user and copies it to
// the clipboard. On Windows (the v1 target) this is the editable window that
// auto-copies on open; on other platforms the scaffold prints to stdout so the
// cross-platform parse/format core can be exercised during development.
//
// The window contract (Windows), per docs/DESIGN.md:
//   - A single window: one row per rendered line — an include checkbox and an
//     editable textbox holding that line — plus "Show unset", "Settings" and
//     "Copy" buttons. No menu bar.
//   - The block is copied to the clipboard immediately on open (unless
//     CopyOnOpen is off), so click-away or Esc is enough when the default
//     output is wanted.
//   - Unchecking a line drops it from the copy (the Copyright line, say) and
//     re-copies straight away — but only once something has been copied at
//     all, so a window opened with CopyOnOpen off stays off the clipboard
//     until the user asks.
//   - Lines the photograph left empty are offered behind "Show unset", so a
//     lab or a place name nothing recorded can be typed in before copying.
//   - Every row carries a tooltip naming its section in plain words. The emoji
//     labels are the output's whole point and are not going to be replaced by
//     text, but a column of ten of them only reads to whoever chose them — and
//     an unset row is an emoji and an empty box.
//   - "Copy" re-copies the current selection and edits, never the original
//     parse. Nothing is written back to the image file.
package ui

import "strings"

// Line is one row of the window: the text of a rendered line, whether its
// include checkbox starts ticked, and whether it is an "unset" line — a section
// the photograph had nothing for, hidden until the user asks to see it and
// dropped from the copy unless something is typed into it.
type Line struct {
	Text    string
	Checked bool
	Unset   bool

	// Tooltip names the section this line came from in plain words, shown on
	// hover. The emoji labels are compact by design and unreadable by anyone
	// who did not choose them; an unset row, which is an emoji and an empty
	// box, gives even less away. Empty means no tooltip for this row.
	Tooltip string

	// Choices, when there are any, are the lenses or bodies this line could be: the
	// photograph narrowed it to these and could not choose. Each becomes a
	// radio button under the row, none selected — the row keeps the file's own
	// text, or nothing, until one is clicked. A row with choices is shown even
	// when Unset, since the question is the point of it.
	Choices []Choice
}

// Choice is one answer to a row's question.
type Choice struct {
	Label string // the radio button: the lens's or body's name
	Text  string // the whole row once this is picked ("🔭: Sony DT 18–70mm F3.5–5.6")
	Key   string // handed to Request.Picked: opaque here, the caller's handle on what to remember
}

// Account backs the iso3200.net button and its dialog. Every func may block
// (Login and Sync go online), so the dialog calls them off its own thread.
type Account struct {
	State  func() AccountState
	Login  func(key string) (string, error) // the message to show on success
	Sync   func() (string, error)
	Logout func() (string, error)

	// Reload reads the photograph again, after the collection changed; nil
	// lines mean "keep what is on screen".
	Reload func() []Line
}

// AccountState is what the dialog shows.
type AccountState struct {
	LoggedIn  bool
	Text      string // the dialog's body: who, how many lenses, since when
	TokensURL string // the "Open the key page" button
}

// Request is everything Present needs. It is a struct rather than a parameter
// list because the window has grown several independent switches and a
// positional call of six arguments says nothing about which is which at the
// call site.
type Request struct {
	FileName   string // titles the window: "<file> · ContextEXIF"
	Version    string // the bottom-left label
	Lines      []Line // one row each, in render order
	CopyOnOpen bool   // copy the checked lines the moment the window appears

	// Settings, when non-nil, backs a "Settings" button. The caller decides
	// what settings *are* — this package knows nothing about the config — and
	// an error it returns is shown to the user, since a settings action that
	// quietly does nothing is worse than one that explains itself.
	Settings func() error

	// Picked, when non-nil, is told the Key of every choice the user clicks, so
	// the caller can remember the answer (the lens as owned, what a written
	// name means) and the next photograph asking the same question is settled
	// without asking. An error is shown; the pick itself stands either way.
	Picked func(key string) error

	// Account, when non-nil, backs an "iso3200.net…" button.
	Account *Account
}

// Text is the block as the request would first copy it: the checked lines, in
// order, joined by newlines. It is what the non-Windows fallback prints and
// what the Windows window starts from.
func (r Request) Text() string { return joinChecked(r.Lines) }

func joinChecked(lines []Line) string {
	var out []string
	for _, l := range lines {
		if l.Checked && !l.Unset {
			out = append(out, l.Text)
		}
	}
	return strings.Join(out, "\n")
}

// Present shows the request to the user and copies to the clipboard per the
// window contract above. ShowError reports a fatal problem (e.g. wrong
// selection) in a way appropriate to the platform.
