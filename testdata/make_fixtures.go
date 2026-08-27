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
		out, err := strip(in, f.dropXMP, f.dropUserComment, f.keepGPS)
		if err != nil {
			fatal("%s: %v", f.src, err)
		}
		if err := verify(in, out, cfg, f.derived); err != nil {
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
func strip(in []byte, dropXMP, dropUserComment, keepGPS bool) ([]byte, error) {
	segs, _, err := jpeg.Parse(bytes.NewReader(in))
	if err != nil {
		return nil, err
	}

	var keep []jpeg.Segment
	for _, s := range segs {
		switch {
		case jpeg.IsEXIF(s):
			payload, err := rebuildEXIF(s.Data, dropUserComment, keepGPS)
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
// dropped explicitly, and so is GPS unless the fixture is about the 🌐 line.
func rebuildEXIF(payload []byte, dropUserComment, keepGPS bool) ([]byte, error) {
	d, err := exif.Parse(payload)
	if err != nil {
		return nil, err
	}
	if !keepGPS {
		d.RemoveIFD(exif.GPSIFD)
	}
	d.Remove(exif.ExifIFD, tagMakerNote)
	if dropUserComment {
		d.Remove(exif.ExifIFD, tagUserComment)
	}
	return d.Build()
}

// verify renders both the original photo and the stripped fixture. A faithful
// fixture must render exactly as its source photo — otherwise it tests
// something other than the file it claims to come from. A derived fixture (one
// that had XMP or UserComment removed on purpose) must render *differently*, and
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
