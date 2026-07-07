// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package meta implements the read side of the parse contract described in
// docs/DESIGN.md: it resolves each display field from the Comments block first, then
// standard EXIF tags, using the JPEG/EXIF primitives from exifscalpel. It reads
// only; nothing is ever written back to the file.
package meta

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"

	"codeberg.org/elkarrde/exifscalpel/exif"
)

// Comments-block source tags. UserComment is the primary store; XPComment is
// the Windows mirror used when UserComment is absent or unreadable.
const (
	tagUserComment uint16 = 0x9286 // Exif sub-IFD, has an 8-byte charset header
	tagXPComment   uint16 = 0x9C9C // IFD0, UTF-16LE (Windows)
)

// ParseCommentsBlock parses a "Key: Value" one-per-line block into a map. Blank
// lines and the trailing tool signature (e.g. "iso3200.net roll v1") are
// ignored; a line without a colon is skipped. Keys and values are trimmed.
func ParseCommentsBlock(block string) map[string]string {
	out := map[string]string{}
	for _, raw := range strings.Split(block, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" {
			continue
		}
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue // trailer / free text, not a Key: Value pair
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if key == "" || val == "" {
			continue
		}
		out[key] = val
	}
	return out
}

// commentsText returns the raw Comments block for a parsed EXIF Data, taking
// UserComment first and falling back to XPComment.
func commentsText(d *exif.Data) string {
	if s := userComment(d); s != "" {
		return s
	}
	return xpComment(d)
}

// userComment decodes the Exif UserComment tag, honouring its 8-byte character
// code header ("ASCII\0\0\0", "UNICODE\0", ...). Undefined/zero headers are
// treated as UTF-8 best effort. UNICODE payloads use the TIFF byte order.
func userComment(d *exif.Data) string {
	e, ok := d.Find(exif.ExifIFD, tagUserComment)
	if !ok || len(e.Value) <= 8 {
		return ""
	}
	head, body := e.Value[:8], e.Value[8:]
	switch {
	case bytes.HasPrefix(head, []byte("UNICODE")):
		return decodeUTF16(body, d.ByteOrder)
	case bytes.HasPrefix(head, []byte("JIS")):
		return "" // JIS X 0208 not decoded; UserComment is expected as UTF-8/UNICODE
	default: // "ASCII\0\0\0" or undefined/zero header
		return string(trimTrailingNUL(body))
	}
}

// xpComment decodes the Windows XPComment tag (IFD0, UTF-16LE). exif.ReadValue
// is unusable here — it truncates at the first NUL, which for UTF-16LE is the
// high byte of the first character — so the raw entry is decoded directly.
func xpComment(d *exif.Data) string {
	e, ok := d.Find(exif.IFD0, tagXPComment)
	if !ok || len(e.Value) == 0 {
		return ""
	}
	return decodeUTF16(e.Value, binary.LittleEndian)
}

// decodeUTF16 decodes a UTF-16 byte slice with the given byte order and trims a
// trailing NUL terminator.
func decodeUTF16(b []byte, bo binary.ByteOrder) string {
	n := len(b) / 2
	u := make([]uint16, n)
	for i := 0; i < n; i++ {
		u[i] = bo.Uint16(b[2*i:])
	}
	return strings.TrimRight(string(utf16.Decode(u)), "\x00")
}

// trimTrailingNUL drops a NUL terminator and any trailing padding NULs.
func trimTrailingNUL(b []byte) []byte {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return bytes.TrimSpace(b[:i])
	}
	return bytes.TrimSpace(b)
}
