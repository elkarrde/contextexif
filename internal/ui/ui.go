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
//     editable textbox holding that line — plus a "Copy" button and
//     Cancel/close. No menu bar, no in-app settings.
//   - The block is copied to the clipboard immediately on open with every line
//     checked, so click-away or Esc is enough when the default output is
//     wanted.
//   - Unchecking a line drops it from the copy (the Copyright line, say) and
//     re-copies straight away, so Esc after a toggle still pastes what the
//     window shows as selected.
//   - "Copy" re-copies the current selection and edits, never the original
//     parse. Nothing is written back to the image file.
package ui

// Present shows text to the user and copies it to the clipboard per the window
// contract above. ShowError reports a fatal problem (e.g. wrong selection) in a
// way appropriate to the platform.
