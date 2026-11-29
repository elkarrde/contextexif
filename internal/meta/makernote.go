// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"bytes"
	"strings"

	"codeberg.org/elkarrde/exifscalpel/exif"
)

// The lens name out of MakerNote — but only where the camera wrote the name
// itself, never where it wrote a number that means a name.
//
// Two makers in this library write the lens as plain text: Panasonic (tag
// 0x0051, "OLYMPUS DIGITAL 12-60mm Lens") and Canon (tag 0x0095, "EF50mm f/1.4
// USM"). Those are read here. Pentax, Minolta/Sony and Nikon write a numeric
// lens ID that only means something against a per-maker lookup table, and this
// reader deliberately has none: the tables are large, they go stale with every
// new lens, and on this library's own files they are wrong — a Cosina 19-35
// decodes as "Sigma 30mm F1.4 DC HSM", a Sigma 50-200 as a 70-200. A lens line
// naming a lens you do not own is worse than no lens line, so those cameras
// render none here, and identification is left to the iso3200.net camera/lens
// database — which since 0.10.0 names the A-mount numbers (lensid.go).
const (
	tagPanasonicLens uint16 = 0x0051 // ASCII, e.g. "OLYMPUS DIGITAL 12-60mm Lens"
	tagCanonLens     uint16 = 0x0095 // ASCII, e.g. "EF50mm f/1.4 USM"
)

// panasonicHeader precedes the Panasonic MakerNote IFD ("Panasonic\0\0\0").
// Canon's MakerNote has no header at all — its IFD starts at byte 0.
var panasonicHeader = []byte("Panasonic\x00\x00\x00")

// makerNoteLens returns the lens name a camera wrote as text in its MakerNote,
// or "" for every camera that did not. payload is the whole EXIF APP1 (the
// "Exif\0\0" header included), which is needed because MakerNote values live at
// offsets into the TIFF block rather than inside the MakerNote blob.
func makerNoteLens(d *exif.Data, payload []byte) string {
	if d == nil || len(payload) < 8 {
		return ""
	}
	blob, found := d.Find(exif.ExifIFD, tagMakerNote)
	if !found || len(blob.Value) < 8 {
		return ""
	}

	ifdStart, tag, ok := makerNoteLayout(readIFD0(payload, tagMake), blob.Value)
	if !ok {
		return ""
	}
	return lensEntry(payload[6:], blob.Value, ifdStart, tag, d)
}

// makerNoteLayout reports where the MakerNote IFD starts inside the blob and
// which tag holds the lens name, for the makers that write one. Recognising the
// maker by its EXIF Make is deliberate: a MakerNote is only interpretable in
// the context of the camera that wrote it, and guessing at an unknown one reads
// arbitrary bytes as a lens name.
func makerNoteLayout(make string, blob []byte) (ifdStart int, tag uint16, ok bool) {
	switch brand := strings.ToUpper(brandName(make)); {
	case strings.HasPrefix(brand, "PANASONIC"):
		if !bytes.HasPrefix(blob, panasonicHeader) {
			return 0, 0, false
		}
		return len(panasonicHeader), tagPanasonicLens, true
	case strings.HasPrefix(brand, "CANON"):
		return 0, tagCanonLens, true
	default:
		return 0, 0, false
	}
}

// lensEntry walks the MakerNote IFD and returns the named tag's ASCII value.
//
// Value offsets in a MakerNote are written relative to the start of the TIFF
// block, like any other IFD, so they are resolved against the whole EXIF
// payload rather than against the blob. They are also stale in any file whose
// EXIF was rebuilt by a tool that moved the blob without fixing them up — which
// is why every value is checked for being printable text before it is used. A
// stale offset lands on arbitrary bytes, those bytes are not a lens name, and
// the line is simply not rendered. This reader does not try to guess its way
// back to the value; a wrong lens name is the one outcome worth avoiding.
func lensEntry(tiff, blob []byte, ifdStart int, tag uint16, d *exif.Data) string {
	if ifdStart+2 > len(blob) {
		return ""
	}
	bo := d.ByteOrder
	count := int(bo.Uint16(blob[ifdStart:]))
	base := ifdStart + 2

	for i := 0; i < count; i++ {
		pos := base + i*12
		if pos+12 > len(blob) {
			return ""
		}
		e := blob[pos : pos+12]
		if bo.Uint16(e[0:]) != tag {
			continue
		}
		if bo.Uint16(e[2:]) != typeASCII {
			return "" // the tag exists but is not the text form this reads
		}

		n := int(bo.Uint32(e[4:]))
		if n <= 4 { // short values sit inline in the entry
			return printableText(e[8 : 8+min(n, 4)])
		}
		return printableText(slice(tiff, int(bo.Uint32(e[8:])), n))
	}
	return ""
}

// typeASCII is the TIFF type of a NUL-terminated string.
const typeASCII uint16 = 2

// slice returns n bytes at off, or nil when that range is not inside b.
func slice(b []byte, off, n int) []byte {
	if off < 0 || n < 0 || off+n > len(b) {
		return nil
	}
	return b[off : off+n]
}

// printableText trims a NUL-terminated EXIF string and returns it only if it
// really is text: a lens name is printable ASCII, so anything else means the
// offset pointed at the wrong bytes.
func printableText(b []byte) string {
	s := strings.TrimSpace(string(trimTrailingNUL(b)))
	if len(s) < 3 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7E {
			return ""
		}
	}
	return s
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
