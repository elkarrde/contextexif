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
	"time"
	"unicode"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/catalogue"
	"codeberg.org/elkarrde/exifscalpel/exif"
	"codeberg.org/elkarrde/exifscalpel/jpeg"
)

// Standard EXIF fallback tags (layer 2 of the parse contract). IFD0 tags are
// read via exif.ReadValue; Exif sub-IFD tags via exif.Data.Find.
const (
	tagMake      uint16 = 0x010F // IFD0 Make             -> Camera (brand prefix), MakerNote dispatch
	tagModel     uint16 = 0x0110 // IFD0 Model            -> Camera
	tagArtist    uint16 = 0x013B // IFD0 Artist           -> Artist
	tagCopyright uint16 = 0x8298 // IFD0 Copyright        -> Copyright
	tagLensModel uint16 = 0xA434 // Exif sub-IFD LensModel -> Lens

	tagMakerNote uint16 = 0x927C // Exif sub-IFD, per-maker blob -> Lens (makernote.go)

	// The © line's year (attribution, independent of enable_exif_fallback).
	tagDateTimeOriginal uint16 = 0x9003 // Exif sub-IFD, "YYYY:MM:DD HH:MM:SS"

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
// the config's attribution fallbacks and the © line's year — see
// resolveAttribution.
//
// A file with no EXIF segment is not an error: it yields only the attribution
// fallbacks. Absent fields are simply left out — the renderer drops empty lines.
func Resolve(data []byte, cfg contextexif.Config) (map[string]string, error) {
	res, err := Analyse(data, cfg, catalogue.Known{})
	if err != nil {
		return nil, err
	}
	return res.Fields, nil
}

// Result is a photograph read in full: the field map Resolve returns, and the
// notices beside it — a camera or lens a person wrote that the photographer's
// collection doesn't have, keyed by field name ("Camera", "Lens"). A notice is
// for the window to show, never to copy, and changes no field.
type Result struct {
	Fields  map[string]string
	Notices map[string]catalogue.Notice
}

// Analyse is Resolve, plus what identify_gear adds: the lens behind an A-mount
// lens ID, when the photograph's own evidence leaves one (catalogue.IdentifyByID),
// and, given a collection in known, a notice for a camera or lens a person wrote
// that the collection doesn't have (catalogue.CheckCamera, CheckLens).
//
// Nothing here decides between readings of a photograph, or corrects one: a
// lens ID that fits several lenses stays as the camera wrote it, and a name
// that doesn't match the collection stays as written, with the notice beside
// it. Assigning metadata is Roll Data Manager's job (decided 2026-12-01).
func Analyse(data []byte, cfg contextexif.Config, known catalogue.Known) (*Result, error) {
	fields := map[string]string{}
	result := &Result{Fields: fields}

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
	// cleans value artifacts; Metadata Standard keys pass through unchanged.
	if d != nil {
		for k, v := range normalizeComments(ParseCommentsBlock(commentsText(d))) {
			setIfEmpty(fields, k, v)
		}
	}

	// Layer 2: standard EXIF tags for anything still empty. What it puts in
	// Lens, if anything, is the camera's own string — kept aside for the lens
	// ID below, which may replace it but never a lens a person wrote.
	humanLens := fields["Lens"] != ""
	// The camera, likewise, is a person's when a tagging tool wrote it into
	// the XMP or the Comments block — or when the photograph is a film frame,
	// since the Make and Model on a scan were set by hand (ExifNotes writes
	// the body there and nowhere else). A digital camera's own Make and Model
	// are the maker's record of itself: a body you don't own is no mistake in
	// the file, so it gets no notice.
	film := filmFrame(fields)
	humanCamera := fields["Camera"] != "" || film
	if cfg.General.EnableExifFallback && d != nil {
		resolveExifFallback(fields, d, payload)
	}
	cameraLens := ""
	if !humanLens {
		cameraLens = fields["Lens"]
	}

	// The lens and camera as the photograph has them, before any respelling:
	// the checks read what was written, not the catalogue's version of it.
	rawLens, rawCamera := fields["Lens"], fields["Camera"]

	// Off by default: the catalogue's spelling, for names landing on one record.
	if cfg.General.CanonicalNames {
		catalogue.Canonicalise(fields)
	}

	// On by default: the lens behind a lens ID, and the collection notices.
	if cfg.General.IdentifiesGear() {
		if !humanLens && cfg.General.EnableExifFallback {
			if e, ok := lensEvidence(d, payload); ok {
				if id := catalogue.IdentifyByID(e, cameraLens); id.Settled() {
					fields["Lens"] = id.Name
				}
			}
		}
		if humanCamera {
			medium := ""
			if film {
				medium = "film"
			}
			if n, ok := catalogue.CheckCamera(rawCamera, medium, known); ok {
				result.notice("Camera", n)
			}
		}
		if humanLens {
			if n, ok := catalogue.CheckLens(rawLens, rawCamera, known); ok {
				result.notice("Lens", n)
			}
		}
	}

	// The 🌐 line from GPS, only when no one wrote a place name.
	setIfEmpty(fields, "Location", gpsLocation(d, cfg.General.GPSMode()))

	// Attribution: standard IFD0 tags, with configured fallbacks and the year.
	resolveAttribution(fields, d, payload, cfg.Attribution)

	return result, nil
}

// notice records a notice about field.
func (r *Result) notice(field string, n catalogue.Notice) {
	if r.Notices == nil {
		r.Notices = map[string]catalogue.Notice{}
	}
	r.Notices[field] = n
}

// filmFields are the fields only a film frame has: no digital camera writes a
// film stock, a developer or a scanner. Not the scanner *software*: a raw
// developer lands there too (testdata/digital-exif-filter.jpg, a K-5 frame,
// names Ansel), and a digital frame is not a film one for having been edited.
var filmFields = []string{"Film", "Developer", "Developed by", "Scanner"}

// filmFrame reports whether fields, as the XMP and the Comments block left
// them, describe a film frame.
func filmFrame(fields map[string]string) bool {
	for _, f := range filmFields {
		if fields[f] != "" {
			return true
		}
	}
	return false
}

// resolveAttribution fills Artist and Copyright for the © line. Both come from
// the JPEG's own IFD0 tags with the configured values filling what the file
// lacks, or the other way round when override_exif is set; the year (config
// `year`) is folded into Artist rather than joined as a field of its own, so the
// line reads "© 2016 Name · rights" and not "© 2016 · Name · rights".
//
// This runs whatever enable_exif_fallback says: that toggle governs layer 2 of
// the parse contract (filling film fields from standard EXIF), while
// attribution is its own source ("exif_standard") and always reads these tags.
func resolveAttribution(fields map[string]string, d *exif.Data, payload []byte, a contextexif.Attribution) {
	fileArtist := readIFD0(payload, tagArtist)
	fileCopyright := readIFD0(payload, tagCopyright)

	artist, copyright := fileArtist, fileCopyright
	if appliesTo(a, fileArtist) {
		artist = preferred(fileArtist, a.DefaultArtist, a.OverrideExif)
		copyright = preferred(fileCopyright, a.DefaultCopyright, a.OverrideExif)
	}

	fields["Artist"] = withYear(attributionYear(d, a), artist)
	fields["Copyright"] = copyright
}

// appliesTo reports whether the configured attribution belongs on this
// photograph. With `owner` set, a file that names somebody else as its Artist
// keeps its own attribution and nothing else: filling a stranger's photo with
// your copyright notice is a false claim, not a fallback, and that outranks
// override_exif. With `owner` unset the question cannot be answered, so every
// field falls back independently as it always did.
func appliesTo(a contextexif.Attribution, fileArtist string) bool {
	if a.Owner == "" || fileArtist == "" {
		return true
	}
	return samePerson(fileArtist, a.Owner)
}

// samePerson compares two attribution strings by their name, ignoring case and
// any "<email>" trailer — the same human writes "Neven Falica", "neven falica"
// and "Neven Falica <nfalica@gmail.com>" across a library tagged over years by
// different tools.
func samePerson(a, b string) bool {
	return personName(a) == personName(b) && personName(a) != ""
}

// personName reduces an attribution string to its comparable name part.
func personName(s string) string {
	if i := strings.IndexByte(s, '<'); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// preferred picks between the file's tag and the configured value. override
// flips which one wins, but an empty winner always yields to the other — so
// turning override_exif on can never blank a line that had a value.
func preferred(exifVal, cfgVal string, override bool) string {
	if override {
		return firstNonEmpty(cfgVal, exifVal)
	}
	return firstNonEmpty(exifVal, cfgVal)
}

// attributionYear returns the year for the © line: the capture year from EXIF
// DateTimeOriginal (the default), the current year, or none. A missing or
// unreadable DateTimeOriginal yields no year rather than today's — a wrong year
// on a copyright line is worse than no year at all.
func attributionYear(d *exif.Data, a contextexif.Attribution) string {
	switch a.YearMode() {
	case contextexif.YearNone:
		return ""
	case contextexif.YearCurrent:
		return strconv.Itoa(time.Now().Year())
	default:
		return captureYear(d)
	}
}

// captureYear reads the year out of EXIF DateTimeOriginal, tolerating a JPEG
// with no EXIF at all.
func captureYear(d *exif.Data) string {
	if d == nil {
		return ""
	}
	return yearFromDateTime(asciiEntry(d, exif.ExifIFD, tagDateTimeOriginal))
}

// yearFromDateTime takes the year out of an EXIF date-time string ("YYYY:MM:DD
// HH:MM:SS"). Only the four leading characters are used, and only if all four
// are digits and not "0000": a camera with a dead clock writes "0000:00:00
// 00:00:00", which is no more a year than an absent tag is.
func yearFromDateTime(v string) string {
	v = strings.TrimSpace(v)
	if len(v) < 4 {
		return ""
	}
	year := v[:4]
	if year == "0000" {
		return ""
	}
	for i := 0; i < len(year); i++ {
		if year[i] < '0' || year[i] > '9' {
			return ""
		}
	}
	return year
}

// withYear prefixes the year to the artist ("2016 Neven Falica"), keeping
// whichever half is present when the other is empty.
func withYear(year, artist string) string {
	switch {
	case year == "":
		return artist
	case artist == "":
		return year
	}
	return year + " " + artist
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
	// Last: the makers that write the lens name as text in MakerNote. The
	// standard LensModel tag wins where both exist (makernote.go explains why
	// the numeric-ID makers are not read here; lensid.go reads the A-mount's
	// for the catalogue, under canonical_names).
	setIfEmpty(fields, "Lens", makerNoteLens(d, payload))

	if num, den, ok := rationalOf(d, exif.ExifIFD, tagExposureTime); ok {
		setIfEmpty(fields, "Exposure", formatShutter(num, den))
	}
	if num, den, ok := rationalOf(d, exif.ExifIFD, tagFNumber); ok {
		setIfEmpty(fields, "Aperture", formatAperture(num, den))
	}
	if iso, ok := integerOf(d, exif.ExifIFD, tagISOSpeed); ok && iso != 0 {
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
	mk = brandName(mk)
	model = strings.TrimSpace(model)
	if model == "" {
		return mk
	}
	if mk == "" {
		return model
	}
	// The prefix test is on the first word only: "PENTAX K20D" already names
	// "PENTAX", and "NIKON D600" already names "NIKON CORPORATION"'s brand.
	if strings.HasPrefix(strings.ToLower(model), strings.ToLower(strings.Fields(mk)[0])) {
		return model
	}
	return mk + " " + model
}

// brandName trims an EXIF Make down to the brand as a person would say it,
// dropping the corporate-form words cameras append. Two-word makers are the
// reason this is not simply the first word: "KONICA MINOLTA" + "DYNAX 7D" is a
// Konica Minolta Dynax 7D, and "Zenza Bronica" + "GS-1" a Zenza Bronica GS-1 —
// taking the first word alone produced "KONICA DYNAX 7D" and "Zenza GS-1",
// naming a maker that never made the camera.
//
// Words are split on commas as well as spaces, because some makers glue the
// corporate words together: an Olympus Optical-era body (the E-1) writes
// "OLYMPUS OPTICAL CO.,LTD", whose "CO.,LTD" is one space-separated word and
// otherwise survived into the 📷 line as "OLYMPUS CO.,LTD E-1".
func brandName(mk string) string {
	var kept []string
	for _, w := range strings.FieldsFunc(mk, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		switch strings.ToUpper(strings.Trim(w, ".,")) {
		// TECHWIN: Samsung Techwin was Samsung's camera division, and its
		// bodies write "SAMSUNG TECHWIN CO.,LTD" — a corporate name nobody
		// says, so the camera is a Samsung EX1, as people know it.
		case "CORPORATION", "CORP", "CO", "COMPANY", "LTD", "INC", "GMBH", "IMAGING", "OPTICAL", "TECHWIN":
			continue
		}
		kept = append(kept, w)
	}
	return strings.Join(kept, " ")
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
