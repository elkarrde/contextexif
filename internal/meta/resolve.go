// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import (
	"bytes"
	"strconv"
	"strings"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/exifscalpel/exif"
	"codeberg.org/elkarrde/exifscalpel/jpeg"
)

// Standard EXIF fallback tags (layer 2 of the parse contract). IFD0 tags are
// read via exif.ReadValue; Exif sub-IFD tags via exif.Data.Find.
const (
	tagMake      uint16 = 0x010F // IFD0 Make             -> Camera (brand prefix)
	tagModel     uint16 = 0x0110 // IFD0 Model            -> Camera
	tagArtist    uint16 = 0x013B // IFD0 Artist           -> Artist
	tagCopyright uint16 = 0x8298 // IFD0 Copyright        -> Copyright
	tagLensModel uint16 = 0xA434 // Exif sub-IFD LensModel -> Lens

	// Numeric fallbacks: decoded from RATIONAL/SHORT in exifnum.go and applied
	// (fill-only) by resolveExifFallback.
	tagExposureTime uint16 = 0x829A // RATIONAL  -> Exposure
	tagFNumber      uint16 = 0x829D // RATIONAL  -> Aperture
	tagISOSpeed     uint16 = 0x8827 // SHORT     -> EI
	tagFocalLength  uint16 = 0x920A // RATIONAL  -> FocalLength
)

// Resolve applies the parse contract to a JPEG's bytes and returns the field
// map the renderer consumes. Precedence per field, first hit wins: XMP
// AnalogExif, then the EXIF Comments block, then standard EXIF (when enabled).
// Artist/Copyright are read from IFD0 directly (the exif_standard source), with
// the config's attribution fallbacks.
//
// A file with no EXIF segment is not an error: it yields only the attribution
// fallbacks. Absent fields are simply left out — the renderer drops empty lines.
func Resolve(data []byte, cfg contextexif.Config) (map[string]string, error) {
	fields := map[string]string{}

	d, payload, err := parseEXIF(data)
	if err != nil {
		return nil, err
	}

	// Layer 1a: XMP AnalogExif — the preferred structured source. Cleaner and
	// richer than the EXIF Comments block, and on scans the lens and scanner
	// software often live only here. Written first so it wins per field.
	for k, v := range xmpFields(data) {
		fields[k] = v
	}

	// Layer 1b: the EXIF Comments block, filling only fields XMP did not supply.
	// normalizeComments maps the ExifNotes vocabulary onto canonical keys and
	// cleans value artifacts; roll-CLI-standard keys pass through unchanged.
	if d != nil {
		for k, v := range normalizeComments(ParseCommentsBlock(commentsText(d))) {
			setIfEmpty(fields, k, v)
		}
	}

	// Layer 2: standard EXIF tags for anything still empty.
	if cfg.General.EnableExifFallback && d != nil {
		resolveExifFallback(fields, d, payload)
	}

	// Attribution: standard IFD0 tags, with configured fallbacks.
	fields["Artist"] = firstNonEmpty(readIFD0(payload, tagArtist), cfg.Attribution.DefaultArtist)
	fields["Copyright"] = firstNonEmpty(readIFD0(payload, tagCopyright), cfg.Attribution.DefaultCopyright)

	return fields, nil
}

// resolveExifFallback fills empty fields from standard EXIF tags. String tags
// (Camera, Lens) and the numeric exposure tags are decoded here; every set is
// fill-only (setIfEmpty), so XMP and the Comments block always win. The numeric
// tags are RATIONAL (ExposureTime/FNumber/FocalLength) or SHORT/LONG (ISO),
// formatted per the docs/examples.txt exposure line (exifnum.go); an absent or
// malformed tag simply leaves its field empty.
func resolveExifFallback(fields map[string]string, d *exif.Data, payload []byte) {
	setIfEmpty(fields, "Camera", cameraName(payload))
	setIfEmpty(fields, "Lens", asciiEntry(d, exif.ExifIFD, tagLensModel))

	if num, den, ok := rationalOf(d, exif.ExifIFD, tagExposureTime); ok {
		setIfEmpty(fields, "Exposure", formatShutter(num, den))
	}
	if num, den, ok := rationalOf(d, exif.ExifIFD, tagFNumber); ok {
		setIfEmpty(fields, "Aperture", formatAperture(num, den))
	}
	if iso, ok := integerOf(d, exif.ExifIFD, tagISOSpeed); ok {
		setIfEmpty(fields, "EI", strconv.FormatUint(uint64(iso), 10))
	}
	if num, den, ok := rationalOf(d, exif.ExifIFD, tagFocalLength); ok {
		setIfEmpty(fields, "FocalLength", formatFocal(num, den))
	}
}

// parseEXIF returns the parsed EXIF Data and the raw APP1 payload (needed for
// exif.ReadValue on IFD0 tags). Both are nil when the JPEG carries no EXIF.
func parseEXIF(data []byte) (*exif.Data, []byte, error) {
	segs, _, err := jpeg.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	for _, s := range segs {
		if jpeg.IsEXIF(s) {
			d, err := exif.Parse(s.Data)
			if err != nil {
				return nil, nil, err
			}
			return d, s.Data, nil
		}
	}
	return nil, nil, nil
}

// cameraName builds the Camera value from IFD0 Make + Model, so a bare model
// like Horizon's "202" gains its brand ("Horizon 202").
func cameraName(payload []byte) string {
	return combineMakeModel(readIFD0(payload, tagMake), readIFD0(payload, tagModel))
}

// combineMakeModel joins an EXIF Make and Model, prefixing the maker's first
// word only when the model does not already name it: "Horizon"+"202" ->
// "Horizon 202", but "PENTAX"+"PENTAX K-5" and "NIKON CORPORATION"+"NIKON D800"
// stay as the model alone (no "PENTAX PENTAX K-5"). Either being empty is fine.
func combineMakeModel(mk, model string) string {
	mk = strings.TrimSpace(mk)
	model = strings.TrimSpace(model)
	if model == "" {
		return mk
	}
	if mk == "" {
		return model
	}
	brand := strings.Fields(mk)[0]
	if strings.HasPrefix(strings.ToLower(model), strings.ToLower(brand)) {
		return model
	}
	return brand + " " + model
}

// readIFD0 reads a string-valued IFD0 tag, tolerating a nil payload.
func readIFD0(payload []byte, tag uint16) string {
	if payload == nil {
		return ""
	}
	return exif.ReadValue(payload, tag)
}

// asciiEntry reads an ASCII-typed sub-IFD tag (e.g. LensModel) via Find, since
// exif.ReadValue only serves IFD0.
func asciiEntry(d *exif.Data, ifd exif.IFDID, tag uint16) string {
	e, ok := d.Find(ifd, tag)
	if !ok {
		return ""
	}
	return string(trimTrailingNUL(e.Value))
}

func setIfEmpty(m map[string]string, key, val string) {
	if val == "" {
		return
	}
	if _, ok := m[key]; !ok || m[key] == "" {
		m[key] = val
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
