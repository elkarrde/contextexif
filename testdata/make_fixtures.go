// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build ignore

// make_fixtures.go regenerates the committed testdata JPEGs from the real
// photos in the sibling masterdata repo. It is not part of any build (the
// ignore tag, and the go tool skips testdata/ entirely) — run it by hand:
//
//	go run testdata/make_fixtures.go [-src ../masterdata/testdata]
//
// Why fixtures are generated rather than copied: the originals are 1-25 MB of
// image data for metadata that occupies a few kilobytes. Each fixture keeps the
// real metadata and throws the photograph away:
//
//   - the XMP APP1 segment verbatim — this is the AnalogExif source the parse
//     contract prefers, and the subtlest thing the reader does, so it must be
//     real bytes and not a hand-written approximation;
//   - the EXIF APP1 segment rebuilt through exif.Parse -> Build, which keeps
//     IFD0 and the Exif sub-IFD (Make/Model/Artist/Copyright, UserComment,
//     LensModel and the numeric exposure tags) while dropping IFD1 — exif.Data
//     has no IFD1 field, so the embedded thumbnail, an actual downsized copy of
//     the photo, cannot survive the round trip. GPS and MakerNote are removed
//     explicitly: the parse contract never reads them, and neither belongs in a
//     committed fixture;
//   - everything else (Photoshop APP13, ICC APP2) dropped;
//   - an 8x8 grey JPEG supplying the image data the format requires.
//
// Every fixture is verified before it is written: the block rendered from the
// fixture must equal the block rendered from the original photo. If the two
// differ the fixture is rejected, because a fixture that renders differently
// from the file it came from tests nothing.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	imgjpeg "image/jpeg"
	"os"
	"path/filepath"
	"strings"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/meta"
	"codeberg.org/elkarrde/contextexif/internal/render"
	"codeberg.org/elkarrde/exifscalpel/exif"
	"codeberg.org/elkarrde/exifscalpel/jpeg"
)

// Tags the generator manipulates: MakerNote (a large, opaque, camera-specific
// blob the parse contract never reads) and the two Comments-block stores, which
// some fixtures drop to force the reader down a lower layer.
const (
	tagMakerNote   uint16 = 0x927C // Exif sub-IFD
	tagUserComment uint16 = 0x9286 // Exif sub-IFD, the primary Comments block
)

// fixtures maps the source photo in the masterdata repo to the fixture written
// here, with the reason each one is in the set. Between them they cover every
// layer of the parse contract and both halves of the missing-value rule.
var fixtures = []struct {
	src, dst, why string

	// dropXMP removes the XMP APP1 segment, forcing the reader down onto the
	// EXIF Comments block; dropUserComment additionally removes UserComment,
	// leaving only the Windows XPComment mirror.
	dropXMP, dropUserComment bool

	// keepGPS retains the GPS sub-IFD, which is otherwise dropped. Set it only
	// for a fixture whose point is the 🌐 line: coordinates are the one piece
	// of a photograph's metadata that says where its photographer stood.
	keepGPS bool

	// keepMakerNote retains the per-maker blob, which is otherwise dropped.
	// Only for the fixtures that are about the lens name inside it — including
	// the one proving a numeric-ID maker still renders no lens.
	keepMakerNote bool

	// setComments replaces the Exif UserComment with a hand-authored Comments
	// block. Some fields of the format are never written by a camera and only
	// by a tagging tool — a lab's name, a place name, a filter stack, the
	// roll-CLI key vocabulary itself, which no tool writes yet because roll CLI
	// does not exist. Waiting for a photograph to carry them means never
	// testing them, so those fixtures carry a block written by hand. The
	// photograph underneath is still real, and so is every other tag on it.
	setComments string

	// local reads the source from the staging directory (-local) rather than
	// the masterdata repo — for a photo that has not been filed there yet.
	local bool

	// faithful fixtures must render exactly as the photo they came from.
	// Derived ones (the drop* flags above) must NOT: if the block still
	// matches, the transform silently did nothing and the fixture is useless.
	derived bool
}{
	{
		src: "Scan-241229-0039 (M28) es.jpg",
		dst: "scan-xmp-full.jpg",
		why: "the full film path: XMP AnalogExif film/developer/scanner, the " +
			"developing temperature that lives only in XMP, the XMP lens, and " +
			"numeric EXIF fallbacks for aperture/EI/focal length",
	},
	{
		src: "Scan-230816-0008 e.jpg",
		dst: "scan-xmp-lens-only.jpg",
		why: "the sparse film path: an XMP lens with no film, developer or " +
			"scanner, so whole sections drop out (the missing-value rule), and " +
			"IFD0 attribution that differs from the config defaults",
	},
	{
		src: "K5__8197 em.jpg",
		dst: "digital-exif-filter.jpg",
		why: "the digital path: a filter line, scanner software, and a full " +
			"set of numeric EXIF tags (shutter, aperture, EI, focal length)",
	},
	{
		src: "Scan-260309-0008 (Tokina80-200) e.jpg",
		dst: "film-alias.jpg",
		why: "FilmMaker + Film + FilmAlias composed into the parenthetical " +
			"form, \"KosmoFoto Mono (Foma Fomapan)\" — the alias branch no " +
			"other fixture reaches",
	},
	{
		src: "[Group 03]-Scan-190522-0011_Scan-190522-0012-2 images.jpg",
		dst: "camera-bare-model.jpg",
		why: "combineMakeModel's prefix branch: Make \"Horizon\" + a bare " +
			"numeric Model \"202\" -> \"Horizon 202\". Its UserComment is " +
			"Kolor Autopano stitching output (these panoramas are stitched " +
			"from multiple Horizon 202 scans, in Autopano or Microsoft ICE), " +
			"which is not a Comments block and must not render as one",
	},
	{
		src: "K5__8169.JPG",
		dst: "exif-big-endian.jpg",
		why: "big-endian (MM) EXIF — every other fixture is little-endian, " +
			"and the numeric decoders claim both orders. Also carries a " +
			"second real Artist value, so attribution is not one string",
	},
	{
		src:     "Scan-241229-0039 (M28) es.jpg",
		dst:     "comments-only.jpg",
		dropXMP: true,
		derived: true,
		why: "the ExifNotes Comments block as the SOLE source: same photo as " +
			"scan-xmp-full with the XMP segment removed, which is what a " +
			"pipeline that keeps EXIF but drops XMP leaves behind. Film, " +
			"developer and scanner must survive; the XMP-only values " +
			"(developing temperature, scanner software, lens) must not",
	},
	{
		src:     "DSC01588_AF50_1.7_long-exp_GPS.JPG",
		dst:     "gps-long-exposure.jpg",
		local:   true,
		keepGPS: true,
		why: "the 🌐 line from GPS (the section had never rendered from any " +
			"file) and formatShutter's >= 1 second branch, a 6-second frame — " +
			"two paths that waited on a photograph nobody had shot yet. Also " +
			"a lens from the ExifIFD LensModel tag, which only the Sony " +
			"bodies in the library write",
	},
	{
		src:   "DSC_8553_other-owner.JPG",
		dst:   "other-owner.jpg",
		local: true,
		why: "a photograph by somebody else: IFD0 Artist names a different " +
			"photographer and there is no Copyright tag, so the configured " +
			"attribution must not be applied to it at all (the `owner` rule)",
	},
	{
		src:   "K20D6117_M50_1.7.JPG",
		dst:   "manual-lens.jpg",
		local: true,
		why: "a fully manual lens on a digital body: no electrical contacts, " +
			"so the camera writes FNumber = 0, which must render as no " +
			"aperture at all rather than \"ƒ/0\". The lens name itself lives " +
			"only in MakerNote, which the reader does not read — so there is " +
			"no 🔭 line either",
	},
	{
		src:   "PICT0846_SAL-1855.JPG",
		dst:   "two-word-maker.jpg",
		local: true,
		why: "a two-word EXIF Make: \"KONICA MINOLTA\" + \"DYNAX 7D\" must " +
			"keep the whole brand (taking the first word alone named a maker " +
			"that never made the camera). Also a 1-second exposure, the " +
			"boundary of formatShutter's two branches",
	},
	{
		src:   "Scan-260817-0002_stitch esm.jpg",
		dst:   "stitch-ice.jpg",
		local: true,
		why: "a panorama stitched in Microsoft ICE rather than Kolor " +
			"Autopano: no stitcher report in UserComment this time, the lens " +
			"in XMP, and a two-word maker (\"Zenza Bronica\" + \"GS-1\")",
	},
	{
		src:           "P1090618_L1_ZD12-60.JPG",
		dst:           "lens-makernote-string.jpg",
		local:         true,
		keepMakerNote: true,
		why: "a lens name written as plain text in MakerNote (Panasonic tag " +
			"0x0051, \"OLYMPUS DIGITAL 12-60mm Lens\") — the only kind of " +
			"MakerNote lens this reader takes",
	},
	{
		src:           "IMG_6953.JPG",
		dst:           "lens-makernote-canon.jpg",
		keepMakerNote: true,
		dropXMP:       true,
		why: "the other maker that writes the lens as text (Canon tag 0x0095, " +
			"\"EF50mm f/1.4 USM\"), and a second MakerNote layout: Canon's " +
			"IFD starts at byte 0 where Panasonic's follows a 12-byte header. " +
			"XMP is removed on purpose and the fixture is NOT derived: aux:Lens " +
			"carries the same lens name, so with XMP gone the MakerNote must " +
			"reproduce it exactly — an identical block is the assertion here, " +
			"and a missing 🔭 line is how this fixture fails",
	},
	{
		src:           "K20D6118_FA28-70_F4.JPG",
		dst:           "lens-makernote-numeric.jpg",
		local:         true,
		keepMakerNote: true,
		why: "the deliberate blank: a Pentax MakerNote naming its lens by " +
			"numeric ID only (0x003F). The reader has no lookup table and " +
			"must render no lens line at all rather than guess — this fixture " +
			"fails the day somebody adds one",
	},
	{
		src:           "PICT0836_Beercan.JPG",
		dst:           "lens-id-frame.jpg",
		local:         true,
		keepMakerNote: true,
		why: "an A-mount lens ID the frame has to settle: a Dynax 7D writes " +
			"LensType 25551, which the catalogue gives to a Minolta 70-210mm " +
			"F4 and three Sigmas, and no LensInfo or LensModel. Only this " +
			"frame's focal length, 210mm, past the Sigmas' 200mm long end, " +
			"leaves the Minolta — with canonical_names on. Off, no lens line",
	},
	{
		src:           "PICT0846_SAL-1855.JPG",
		dst:           "lens-id-generations.jpg",
		local:         true,
		keepMakerNote: true,
		why: "an A-mount lens ID no evidence can settle: LensType 55 is the " +
			"Sony DT 18-55mm SAM and the SAM II, same spec, which the " +
			"catalogue flags needs_review with the SAM as its default — the " +
			"one ambiguity the reader names rather than leaving blank",
	},
	{
		src:           "PICT0836_Beercan.JPG",
		dst:           "lens-id-human.jpg",
		local:         true,
		keepMakerNote: true,
		derived:       true,
		setComments:   "Lens: Minolta 70-210 F4 \"Beercan\"\n",
		why: "the same Beercan frame as lens-id-frame, with a lens a person " +
			"wrote in a hand-authored Comments block. The lens ID would name " +
			"it too, and must not: a number never overrides what somebody " +
			"wrote, only what a camera did",
	},
	{
		src:           "DSC01588_AF50_1.7_long-exp_GPS.JPG",
		dst:           "lens-id-sony.jpg",
		local:         true,
		keepMakerNote: true,
		keepGPS:       true, // the same coordinates gps-long-exposure.jpg already carries
		why: "a Sony SLT body: LensType 25501 behind a \"SONY DSC\" MakerNote " +
			"header, LensInfo, and the short LensModel Sony writes for Minolta " +
			"glass (\"50mm F1.7\"), which the catalogue's name replaces because " +
			"the two agree on focal length and aperture",
	},
	{
		src:     "Scan-241229-0039 (M28) es.jpg",
		dst:     "roll-standard-vocabulary.jpg",
		dropXMP: true,
		derived: true,
		setComments: "Camera: Pentax MX\n" +
			"Lens: smc Pentax-M 28mm F2.8\n" +
			"Film: Ilford HP5 Plus\n" +
			"Push/Pull: +2\n" +
			"Filter: Yellow K2 + ND8\n" +
			"Developed by: Fotoklub Zagreb\n" +
			"Developer: Ilfotec DD-X 1+4\n" +
			"Temperature: 20°C\n" +
			"Time: 11 min\n" +
			"Scanner: Plustek OpticFilm 8100\n" +
			"Scanner software: VueScan x64 9.5.60\n" +
			"Location: Verona, Italy\n" +
			"Exposure: 1/60\n" +
			"Aperture: ƒ/5.6\n" +
			"EI: 1600\n",
		why: "the roll CLI Metadata Standard vocabulary, written by hand " +
			"because nothing writes it yet — roll CLI is the tool that will, " +
			"and until it exists this is the only way the *designed primary* " +
			"source is exercised at all. Carries the four fields no camera " +
			"records and no photograph in the library has: `Developed by` " +
			"(the 🧪 line's first field), a textual `Location`, a stacked " +
			"`Filter`, and `Push/Pull`",
	},
	{
		src:           "P1080364.JPG",
		dst:           "lens-camera-string.jpg",
		keepMakerNote: true,
		why: "a lens name a camera wrote in its own spelling (a G3's Panasonic " +
			"MakerNote: \"LEICA DG SUMMILUX 25/F1.4\"), which the catalogue " +
			"does not know as written but can suggest four close spellings " +
			"for. It is the maker's name, not a typo, so nothing is asked: " +
			"suggestions are for names a person wrote",
	},
	{
		src:         "Scan-241229-0039 (M28) es.jpg",
		dst:         "lens-typo.jpg",
		dropXMP:     true,
		derived:     true,
		setComments: "Lens: smc Pentx-M 28mm F2.8\n",
		why: "a typo in a lens name a person wrote, the way one reaches a file " +
			"through a tagging tool: \"Pentx\". The catalogue knows no such " +
			"lens but suggests the right one first, so the window asks, with " +
			"Keep as written beside it — and remembers the answer for the text",
	},
	{
		src:         "Scan-241229-0039 (M28) es.jpg",
		dst:         "camera-neighbour.jpg",
		dropXMP:     true,
		derived:     true,
		setComments: "Camera: Pentax MV1\nLens: 28mm F2.8\n",
		why: "a camera a person wrote (the Comments block), naming a body " +
			"the photographer doesn't own but a near neighbour of one they " +
			"do: this frame is from the Pentax MV, and the MV1 is the MV's " +
			"successor. With the MV in the collection the window asks which " +
			"it was; without a collection, nothing changes. The lens is a " +
			"bare spec, which is a different set of lenses on every mount: " +
			"what proves the lens is read on the body the camera answer names",
	},
	{
		src:     "Scan-241229-0039 (M28) es.jpg",
		dst:     "comments-sparse.jpg",
		dropXMP: true,
		derived: true,
		setComments: "Film: Kodak Tri-X 400\n" +
			"Developed by: Fotolab Zagreb\n" +
			"Location: Verona, Italy\n",
		why: "the missing-value rule against a hand-authored block: three " +
			"keys spread across three sections, so the 🧪 line renders its " +
			"first field alone with no dangling joiner and every unfilled " +
			"section drops out",
	},
	{
		src:             "Scan-241229-0039 (M28) es.jpg",
		dst:             "xpcomment-only.jpg",
		dropXMP:         true,
		dropUserComment: true,
		derived:         true,
		why: "the Windows XPComment mirror as the sole source (UTF-16LE, " +
			"IFD0) — the commentsText fallback when UserComment is absent",
	},
}

func main() {
	src := flag.String("src", filepath.Join("..", "masterdata", "testdata"),
		"directory holding the original photos")
	local := flag.String("local", filepath.Join("testdata", "originals"),
		"staging directory for photos not yet filed in the masterdata repo")
	flag.Parse()

	outDir := "testdata"
	if _, err := os.Stat(outDir); err != nil {
		fatal("run this from the repository root: %v", err)
	}

	cfg, err := contextexif.Default()
	if err != nil {
		fatal("embedded config: %v", err)
	}

	for _, f := range fixtures {
		dir := *src
		if f.local {
			dir = *local
		}
		in, err := os.ReadFile(filepath.Join(dir, f.src))
		if err != nil {
			fatal("%s: %v (pass -src/-local if the photos are elsewhere)", f.src, err)
		}
		out, err := strip(in, f.dropXMP, f.dropUserComment, f.keepGPS, f.keepMakerNote, f.setComments)
		if err != nil {
			fatal("%s: %v", f.src, err)
		}
		// A dropped MakerNote takes any lens ID with it by design, so a
		// fixture without one is compared with identification off; one that
		// keeps it is compared with it on, which is what proves the note
		// survives the rebuild with its lens ID still readable.
		vcfg := cfg
		if !f.keepMakerNote {
			off := false
			vcfg.General.IdentifyGear = &off
		}
		if err := verify(in, out, vcfg, f.derived); err != nil {
			fatal("%s: %v", f.src, err)
		}
		path := filepath.Join(outDir, f.dst)
		if err := os.WriteFile(path, out, 0o644); err != nil {
			fatal("%s: %v", path, err)
		}
		fmt.Printf("%-26s %7d -> %5d bytes\n", f.dst, len(in), len(out))
	}

	// A JPEG with no metadata at all: Resolve must treat a missing EXIF segment
	// as "no fields", not as an error, leaving only the config's attribution
	// defaults. Generated rather than harvested — no real photo needed.
	bare, err := tinyJPEG()
	if err != nil {
		fatal("tiny JPEG: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "no-exif.jpg"), bare, 0o644); err != nil {
		fatal("no-exif.jpg: %v", err)
	}
	fmt.Printf("%-26s %7s -> %5d bytes\n", "no-exif.jpg", "-", len(bare))
}

// strip returns a JPEG holding only the metadata the parse contract reads: the
// XMP APP1 verbatim, a rebuilt EXIF APP1 without IFD1/GPS/MakerNote, and an 8x8
// grey image in place of the photograph.
func strip(in []byte, dropXMP, dropUserComment, keepGPS, keepMakerNote bool, setComments string) ([]byte, error) {
	segs, _, err := jpeg.Parse(bytes.NewReader(in))
	if err != nil {
		return nil, err
	}

	var keep []jpeg.Segment
	for _, s := range segs {
		switch {
		case jpeg.IsEXIF(s):
			payload, err := rebuildEXIF(s.Data, dropUserComment, keepGPS, keepMakerNote, setComments)
			if err != nil {
				return nil, fmt.Errorf("rebuild EXIF: %w", err)
			}
			keep = append(keep, jpeg.Segment{Marker: s.Marker, Data: payload})
		case jpeg.IsXMP(s):
			if !dropXMP {
				keep = append(keep, s)
			}
		}
	}
	if len(keep) == 0 {
		return nil, fmt.Errorf("no EXIF or XMP segment found")
	}

	tiny, err := tinyJPEG()
	if err != nil {
		return nil, err
	}
	imgSegs, tail, err := jpeg.Parse(bytes.NewReader(tiny))
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := jpeg.Write(&buf, append(keep, imgSegs...), tail); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// rebuildEXIF parses an EXIF APP1 payload and writes it back out. The round
// trip is what removes IFD1: exif.Data models IFD0, the Exif sub-IFD and the
// GPS sub-IFD only, so the thumbnail is gone by construction. MakerNote is
// dropped explicitly — unless the fixture is about the lens name inside it —
// and so is GPS unless the fixture is about the 🌐 line. Note that rebuilding
// moves the MakerNote blob, so the offsets inside it no longer point where they
// did; the reader's blob-relative fallback is what keeps such a fixture
// readable, and verify below is what proves it.
func rebuildEXIF(payload []byte, dropUserComment, keepGPS, keepMakerNote bool, setComments string) ([]byte, error) {
	d, err := exif.Parse(payload)
	if err != nil {
		return nil, err
	}
	if !keepGPS {
		d.RemoveIFD(exif.GPSIFD)
	}
	if !keepMakerNote {
		d.Remove(exif.ExifIFD, tagMakerNote)
	}
	if dropUserComment {
		d.Remove(exif.ExifIFD, tagUserComment)
	}
	if setComments != "" {
		// UserComment carries an 8-byte character-code header before its text;
		// "ASCII\0\0\0" is what a Latin-1 block uses, and what the reader
		// decodes by default. The block itself is UTF-8 (°, ƒ), which is what
		// every writer in practice puts there regardless of the header.
		d.Set(exif.ExifIFD, tagUserComment,
			append([]byte("ASCII\x00\x00\x00"), []byte(setComments)...))
	}
	out, err := d.Build()
	if err != nil || !keepMakerNote {
		return out, err
	}
	return repairMakerNote(payload, out, d)
}

// repairMakerNote fixes up a relocated MakerNote. A MakerNote is an IFD like
// any other: its values live at offsets counted from the start of the TIFF
// block, and rebuilding the EXIF moves the blob without touching the numbers
// inside it, so every one of those offsets then points at the wrong bytes. The
// Canon fixture is where this showed up — the lens name vanished from a fixture
// generated out of a photo that has one, which is exactly the mismatch verify
// exists to catch.
//
// The repair is a second pass: find where Build put the blob, shift every
// top-level value offset by that delta, and rebuild once more (the blob is the
// same size, so it lands in the same place). Offsets inside a maker's *nested*
// sub-directories are not followed — this reader only reads top-level string
// tags, so those are left as they are, and a fixture's MakerNote is only
// promised to be correct for what contextexif itself reads.
func repairMakerNote(original, rebuilt []byte, d *exif.Data) ([]byte, error) {
	blob, found := d.Find(exif.ExifIFD, tagMakerNote)
	if !found {
		return rebuilt, nil
	}
	was := bytes.Index(original[6:], blob.Value)
	now := bytes.Index(rebuilt[6:], blob.Value)
	if was < 0 || now < 0 || was == now {
		return rebuilt, nil // not found, or it happened to land where it was
	}

	patched := make([]byte, len(blob.Value))
	copy(patched, blob.Value)
	shiftOffsets(patched, int64(now-was), len(rebuilt)-6, d.ByteOrder)

	d.Set(exif.ExifIFD, tagMakerNote, patched)
	return d.Build()
}

// shiftOffsets walks a MakerNote's top-level IFD and adds delta to the value
// offset of every entry too large to sit inline. An entry whose shifted offset
// would fall outside the new TIFF block is left alone rather than pointed
// somewhere arbitrary.
func shiftOffsets(blob []byte, delta int64, tiffLen int, bo binary.ByteOrder) {
	start := 0
	if bytes.HasPrefix(blob, []byte("Panasonic\x00\x00\x00")) {
		start = 12
	}
	if start+2 > len(blob) {
		return
	}
	for i, n := 0, int(bo.Uint16(blob[start:])); i < n; i++ {
		pos := start + 2 + i*12
		if pos+12 > len(blob) {
			return
		}
		e := blob[pos : pos+12]
		size := int64(typeSize(bo.Uint16(e[2:]))) * int64(bo.Uint32(e[4:]))
		if size <= 4 {
			continue // the value is inline; there is no offset to shift
		}
		off := int64(bo.Uint32(e[8:])) + delta
		if off < 0 || off+size > int64(tiffLen) {
			continue
		}
		bo.PutUint32(e[8:], uint32(off))
	}
}

// typeSize is the byte width of a TIFF field type (the subset that appears in
// a MakerNote; anything unknown is treated as 1 byte, which only ever makes an
// entry look smaller and therefore inline).
func typeSize(t uint16) uint32 {
	sizes := [13]uint32{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8}
	if int(t) < len(sizes) {
		return sizes[t]
	}
	return 1
}

// verify renders both the original photo and the stripped fixture. A faithful
// fixture must render exactly as its source photo — otherwise it tests
// something other than the file it claims to come from, and that holds even
// when a segment was dropped: lens-makernote-canon loses its XMP precisely to
// prove the MakerNote reproduces what aux:Lens said. A derived fixture (one
// whose removal is meant to change the output) must render *differently*, and
// still render something: an identical block would mean the removal silently did
// nothing, and an empty one that the fixture has no metadata left to test.
func verify(original, fixture []byte, cfg contextexif.Config, derived bool) error {
	want, err := block(original, cfg)
	if err != nil {
		return fmt.Errorf("render original: %w", err)
	}
	got, err := block(fixture, cfg)
	if err != nil {
		return fmt.Errorf("render fixture: %w", err)
	}
	switch {
	case !derived && got != want:
		return fmt.Errorf("fixture renders differently from the original:\n--- original\n%s\n--- fixture\n%s", want, got)
	case derived && got == want:
		return fmt.Errorf("derived fixture renders identically to the original — the transform did nothing:\n%s", got)
	case derived && strings.TrimSpace(got) == "":
		return fmt.Errorf("derived fixture renders an empty block")
	}
	return nil
}

func block(data []byte, cfg contextexif.Config) (string, error) {
	fields, err := meta.Resolve(data, cfg)
	if err != nil {
		return "", err
	}
	return render.Block(cfg, fields), nil
}

// tinyJPEG encodes an 8x8 mid-grey image: the smallest thing that is still a
// structurally valid JPEG, standing in for the photograph.
func tinyJPEG() ([]byte, error) {
	img := image.NewGray(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	var buf bytes.Buffer
	if err := imgjpeg.Encode(&buf, img, &imgjpeg.Options{Quality: 1}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "make_fixtures: "+format+"\n", args...)
	os.Exit(1)
}
