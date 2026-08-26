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

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/meta"
	"codeberg.org/elkarrde/contextexif/internal/render"
	"codeberg.org/elkarrde/exifscalpel/exif"
	"codeberg.org/elkarrde/exifscalpel/jpeg"
)

// tagMakerNote is the Exif sub-IFD MakerNote (0x927C): a large, opaque,
// camera-specific blob the parse contract never reads.
const tagMakerNote uint16 = 0x927C

// fixtures maps the source photo in the masterdata repo to the fixture written
// here, with the reason each one is in the set. Between them they cover every
// layer of the parse contract and both halves of the missing-value rule.
var fixtures = []struct{ src, dst, why string }{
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
}

func main() {
	src := flag.String("src", filepath.Join("..", "masterdata", "testdata"),
		"directory holding the original photos")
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
		in, err := os.ReadFile(filepath.Join(*src, f.src))
		if err != nil {
			fatal("%s: %v (pass -src if the masterdata repo is elsewhere)", f.src, err)
		}
		out, err := strip(in)
		if err != nil {
			fatal("%s: %v", f.src, err)
		}
		if err := verify(in, out, cfg); err != nil {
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
func strip(in []byte) ([]byte, error) {
	segs, _, err := jpeg.Parse(bytes.NewReader(in))
	if err != nil {
		return nil, err
	}

	var keep []jpeg.Segment
	for _, s := range segs {
		switch {
		case jpeg.IsEXIF(s):
			payload, err := rebuildEXIF(s.Data)
			if err != nil {
				return nil, fmt.Errorf("rebuild EXIF: %w", err)
			}
			keep = append(keep, jpeg.Segment{Marker: s.Marker, Data: payload})
		case jpeg.IsXMP(s):
			keep = append(keep, s)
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
// GPS sub-IFD only, so the thumbnail is gone by construction. GPS and MakerNote
// are dropped explicitly.
func rebuildEXIF(payload []byte) ([]byte, error) {
	d, err := exif.Parse(payload)
	if err != nil {
		return nil, err
	}
	d.RemoveIFD(exif.GPSIFD)
	d.Remove(exif.ExifIFD, tagMakerNote)
	return d.Build()
}

// verify renders both the original photo and the stripped fixture and requires
// the two blocks to match exactly.
func verify(original, fixture []byte, cfg contextexif.Config) error {
	want, err := block(original, cfg)
	if err != nil {
		return fmt.Errorf("render original: %w", err)
	}
	got, err := block(fixture, cfg)
	if err != nil {
		return fmt.Errorf("render fixture: %w", err)
	}
	if got != want {
		return fmt.Errorf("fixture renders differently from the original:\n--- original\n%s\n--- fixture\n%s", want, got)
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
