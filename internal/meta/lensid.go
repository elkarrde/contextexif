// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"

	"codeberg.org/elkarrde/contextexif/internal/catalogue"
	names "github.com/elkarrde/geardb-names"

	"codeberg.org/elkarrde/exifscalpel/exif"
)

// The lens ID out of MakerNote, for the catalogue to name (internal/catalogue,
// LensByID). makernote.go reads the makers that write a lens *name*; this reads
// the number the Minolta and Sony A-mount bodies write instead. The table that
// turns it into a name is not here — that is the rule makernote.go states — but
// in the iso3200.net catalogue, whose records carry the numbers their lenses
// report. Only the A-mount for now: it is the one system the catalogue has.
const (
	tagMinoltaLensType uint16 = 0x010C // Minolta / Konica Minolta MakerNote, LONG
	tagSonyLensType    uint16 = 0xB027 // Sony MakerNote, LONG; Minolta's numbering

	tagMaxApertureValue uint16 = 0x9205 // Exif sub-IFD, APEX RATIONAL
	tagLensInfo         uint16 = 0xA432 // Exif sub-IFD, 4 RATIONAL
)

// sonyHeaders prefix the IFD in a Sony MakerNote; a Minolta one starts with it.
var sonyHeaders = [][]byte{[]byte("SONY DSC \x00\x00\x00"), []byte("SONY CAM \x00\x00\x00")}

// lensEvidence gathers what LensByID needs. ok is false when the file carries
// no A-mount lens ID, which is every file not from a Minolta or Sony body.
func lensEvidence(d *exif.Data, payload []byte) (catalogue.LensEvidence, bool) {
	if d == nil {
		return catalogue.LensEvidence{}, false
	}
	id, ok := aMountLensType(d, readIFD0(payload, tagMake))
	if !ok {
		return catalogue.LensEvidence{}, false
	}
	e := catalogue.LensEvidence{System: names.MinoltaA, ID: id, Camera: cameraName(payload)}
	if num, den, ok := rationalOf(d, exif.ExifIFD, tagFocalLength); ok && den != 0 {
		e.Focal = float64(num) / float64(den)
	}
	if num, den, ok := rationalOf(d, exif.ExifIFD, tagMaxApertureValue); ok && den != 0 && num != 0 {
		e.MaxAperture = math.Pow(2, float64(num)/float64(den)/2) // APEX Av = 2·log2(N)
	}
	e.LensInfo = lensInfo(d)
	return e, true
}

// aMountLensType finds the LensType in a Minolta or Sony MakerNote. The maker is
// recognised by its Make, as makernote.go does, before any byte of the note is
// trusted. A Sony note may or may not carry a header (an SLT-A55V's JPEG has
// one, its ARW none), so the Make, not the header, says which tag comes first.
//
// The value sits inline in its IFD entry, so unlike a lens *name* it cannot be
// orphaned by a tool that rebuilt the EXIF and moved the note.
func aMountLensType(d *exif.Data, mk string) (int, bool) {
	brand := strings.ToUpper(mk)
	var wanted []uint16
	switch {
	case strings.HasPrefix(brand, "SONY"):
		wanted = []uint16{tagSonyLensType, tagMinoltaLensType}
	case strings.HasPrefix(brand, "KONICA MINOLTA"), strings.HasPrefix(brand, "MINOLTA"):
		wanted = []uint16{tagMinoltaLensType}
	default:
		return 0, false
	}
	blob, found := d.Find(exif.ExifIFD, tagMakerNote)
	if !found {
		return 0, false
	}
	ifd := blob.Value
	for _, h := range sonyHeaders {
		if bytes.HasPrefix(ifd, h) {
			ifd, wanted = ifd[len(h):], []uint16{tagSonyLensType, tagMinoltaLensType}
			break
		}
	}
	entries, ok := inlineIFD(ifd, d.ByteOrder)
	if !ok {
		return 0, false
	}
	for _, tag := range wanted {
		if v, ok := entries[tag]; ok {
			return v, true
		}
	}
	return 0, false
}

// inlineIFD reads an IFD's single SHORT and LONG entries, the ones stored inline,
// keyed by tag. ok is false when the bytes don't look like an IFD.
func inlineIFD(b []byte, bo binary.ByteOrder) (map[uint16]int, bool) {
	if len(b) < 2 {
		return nil, false
	}
	n := int(bo.Uint16(b))
	if n == 0 || n > 512 || 2+12*n > len(b) {
		return nil, false
	}
	out := make(map[uint16]int, n)
	for i := 0; i < n; i++ {
		e := b[2+12*i:]
		tag, typ, cnt := bo.Uint16(e), bo.Uint16(e[2:]), bo.Uint32(e[4:])
		if cnt != 1 {
			continue
		}
		switch typ {
		case typeShort:
			out[tag] = int(bo.Uint16(e[8:]))
		case typeLong:
			out[tag] = int(bo.Uint32(e[8:]))
		}
	}
	return out, true
}

// lensInfo reads EXIF LensInfo's four RATIONALs; all-zero when absent, short or
// holding a zero denominator (which bodies write for "unknown").
func lensInfo(d *exif.Data) [4]float64 {
	var out [4]float64
	e, found := d.Find(exif.ExifIFD, tagLensInfo)
	if !found || e.Type != typeRational || len(e.Value) < 32 {
		return out
	}
	for i := range out {
		num, den := d.ByteOrder.Uint32(e.Value[8*i:]), d.ByteOrder.Uint32(e.Value[8*i+4:])
		if den == 0 {
			return [4]float64{}
		}
		out[i] = float64(num) / float64(den)
	}
	return out
}
