// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// End-to-end fixture tests: real JPEG bytes in, rendered block out, over the
// whole pipeline cmd/contextexif runs — jpeg -> XMP AnalogExif -> EXIF Comments
// block -> standard EXIF -> section renderer. Every other test in this
// repository feeds a parser a string or a synthetic property set; these are the
// only ones that start from a file, which is what makes them the regression net
// for the parse contract as a whole.
//
// The fixtures in testdata/ carry the real metadata of real photographs with
// the image data thrown away. They are generated, not hand-written — see
// testdata/make_fixtures.go for how, and re-run it if a fixture needs to change.
//
// Update the .golden files with:
//
//	go test . -update
//
// A golden file records the whole block, so it catches any drift. It also makes
// drift easy to accept by accident, so each fixture additionally asserts the
// specific contract it was chosen to cover — those assertions are the part
// -update cannot silently rewrite.
package contextexif_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/catalogue"
	"codeberg.org/elkarrde/contextexif/internal/meta"
	"codeberg.org/elkarrde/contextexif/internal/render"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden from the current output")

// The attribution identity these tests configure. The shipped config carries no
// name — cmd fills default_artist from the OS account when it is empty (see
// nameTheOwner) — and an OS account name is different on every machine, which
// would make the golden files unreproducible. So the tests name the photographer
// themselves, exactly as a configured config.toml does, and the goldens stay
// about the parse and the render rather than about who ran the suite.
const (
	testArtist    = "Default User <default_user@example.com>"
	testCopyright = "All rights reserved. Do not use without permission."
	testOwner     = "Default User"
)

// fixtureArtist is the photographer some fixture photographs name in their own
// IFD0 Artist tag — real metadata, left as the camera or tagging tool wrote it.
// Tests about "the owner's own photograph" set it as the owner; with testOwner
// those frames are somebody else's, which the goldens show.
const fixtureArtist = "Neven Falica"

// testConfig is the embedded default plus that identity. Deliberately not
// contextexif.Load(): Load would pick up a developer's own %APPDATA%/~/.config
// override and make these tests depend on the machine they run on.
func testConfig(t *testing.T) contextexif.Config {
	t.Helper()
	cfg, err := contextexif.Default()
	if err != nil {
		t.Fatalf("embedded default config: %v", err)
	}
	cfg.Attribution.DefaultArtist = testArtist
	cfg.Attribution.DefaultCopyright = testCopyright
	cfg.Attribution.Owner = testOwner
	return cfg
}

func TestFixtures(t *testing.T) {
	tests := []struct {
		file string
		// what this fixture exists to prove, asserted independently of the
		// golden file
		want   []string
		absent []string
	}{
		{
			file: "scan-xmp-full.jpg",
			want: []string{
				"22.25°C",                          // XMP-only developing temperature
				"Plustek OpticFilm 8100 + VueScan", // Scanner + ScannerSoftware composed
				"smc Pentax-M 28mm F2.8",           // lens from XMP, not EXIF LensModel
				"AgfaPhoto APX 400",                // FilmMaker + Film composed
				"Adonal 1+50",                      // Developer + DeveloperDilution composed
				"ƒ/13",                             // numeric EXIF fallback formatting
				"ISO 400",
			},
		},
		{
			file: "scan-xmp-lens-only.jpg",
			want: []string{
				"Zenza Bronica Zenzanon-PG 1:3.5 80mm",      // XMP lens with nothing else
				"© 2023 Neven Falica · All rights reserved", // IFD0 attribution, not the config default
			},
			absent: []string{
				"🎞️",                       // no film line
				"🧪",                        // no developer line
				"🔬",                        // no scanner line
				"default_user@example.com", // the config default artist must not win over IFD0
			},
		},
		{
			file: "digital-exif-filter.jpg",
			want: []string{
				"🔴: Black mist 0.25x", // the filter section
				"PENTAX K-5",          // Make+Model not double-prefixed
				"1/50",                // ExposureTime as a reciprocal
				"ƒ/2.8",
				"ISO 2500",
				"24mm",
			},
		},
		{
			file: "film-alias.jpg",
			want: []string{
				// FilmMaker + Film + FilmAlias, the parenthetical form
				"🎞️: KosmoFoto Mono (Foma Fomapan)",
			},
		},
		{
			file: "camera-bare-model.jpg",
			want: []string{
				"📷: Horizon 202", // Make "Horizon" + bare numeric Model "202"
				"© 2019 ",        // the year of DateTimeOriginal, not of CreateDate (2019 either way here)
			},
			absent: []string{
				// This frame is a panorama stitched from several Horizon 202
				// scans, so its UserComment is Kolor Autopano's output and its
				// ImageDescription is "Stitched Panorama". Neither is a
				// Comments block, and neither may leak into the rendered
				// output — the stitcher's text is not metadata.
				"Kolor",
				"Projection",
				"RMS",
				"Stitched Panorama",
			},
		},
		{
			file: "exif-big-endian.jpg",
			want: []string{
				"PENTAX K-5", // big-endian (MM) IFD0 strings
				"1/60",       // and big-endian RATIONAL/SHORT decoding
				"ƒ/5",
				"ISO 1250",
				"24mm",
				"neven@falica.net", // a second real IFD0 Artist
			},
			absent: []string{"default_user@example.com"}, // somebody else's frame, with testOwner
		},
		{
			// The ExifNotes Comments block as the only source: scan-xmp-full
			// with its XMP segment removed. Without this fixture the whole
			// layer is shadowed by XMP and could be deleted with every test
			// still passing.
			file: "comments-only.jpg",
			want: []string{
				"AgfaPhoto APX 400",      // Film manufacturer + Film name
				"Adonal 1+50",            // Developer + dilution
				"Plustek OpticFilm 8100", // Scanner manufacturer + model
			},
			absent: []string{
				"22.25°C",                // developing temperature: XMP only
				"VueScan",                // scanner software: XMP only
				"smc Pentax-M 28mm F2.8", // the lens: XMP only
				"🔭",                      // so the lens line drops entirely
			},
		},
		{
			// Same again with UserComment also removed, leaving only the
			// Windows XPComment mirror (IFD0, UTF-16LE) to decode.
			file: "xpcomment-only.jpg",
			want: []string{
				"AgfaPhoto APX 400",
				"Adonal 1+50",
				"Plustek OpticFilm 8100",
			},
			absent: []string{"22.25°C", "VueScan", "🔭"},
		},
		{
			// The two paths that had never seen a real file until 2026-08-27.
			file: "gps-long-exposure.jpg",
			want: []string{
				"🌐: 45.7746°N, 15.9943°E", // the location line, from GPS
				"6\"",                     // >= 1 second, in seconds notation
				"🔭: 50mm F1.7",            // ExifIFD LensModel
				"SONY SLT-A55V",
			},
		},
		{
			// Somebody else's photograph: IFD0 Artist names another
			// photographer, so none of the configured attribution applies.
			file: "other-owner.jpg",
			want: []string{"© 2015 Vedran Falica"},
			absent: []string{
				"default_user@example.com", // the config artist must not appear
				"All rights reserved",      // nor the config copyright
			},
		},
		{
			// A manual lens with no electrical contacts: the body records
			// FNumber = 0, which is not an aperture.
			file: "manual-lens.jpg",
			want: []string{"📷: PENTAX K20D", "1/100", "ISO 100"},
			absent: []string{
				"ƒ/", // no aperture at all, and certainly not "ƒ/0"
				"🔭",  // the lens is in MakerNote, which is not read
			},
		},
		{
			file: "two-word-maker.jpg",
			want: []string{
				"📷: KONICA MINOLTA DYNAX 7D", // the whole brand, not "KONICA"
				"1\"",                        // exactly 1 second: the branch boundary
			},
		},
		{
			// The other stitcher: Microsoft ICE leaves no report in
			// UserComment (unlike Kolor Autopano, see camera-bare-model), and
			// its XMP carries the lens.
			file: "stitch-ice.jpg",
			want: []string{
				"📷: Zenza Bronica GS-1",
				"🔭: Zenza Bronica Zenzanon-PG 65mm F4",
			},
			absent: []string{"Microsoft ICE"}, // the XMP CreatorTool is not metadata
		},
		{
			// A lens name written as text in MakerNote (Panasonic 0x0051).
			file: "lens-makernote-string.jpg",
			want: []string{
				"📷: Panasonic DMC-L1",
				"🔭: OLYMPUS DIGITAL 12-60mm Lens",
			},
		},
		{
			// The same, one maker and one MakerNote layout over (Canon 0x0095,
			// an IFD with no header). Its XMP was removed, so aux:Lens cannot
			// be what supplies this — the MakerNote is the only source left.
			file: "lens-makernote-canon.jpg",
			want: []string{
				"📷: Canon EOS 5D Mark II",
				"🔭: EF50mm f/1.4 USM",
			},
		},
		{
			// The deliberate blank. This Pentax MakerNote names its lens by
			// numeric ID, which means nothing without a lookup table — and the
			// tables misidentify third-party glass, so there is none here and
			// the 🔭 line does not render. Identification belongs to the
			// iso3200.net camera/lens database, not to this reader.
			file:   "lens-makernote-numeric.jpg",
			want:   []string{"📷: PENTAX K20D"},
			absent: []string{"🔭", "PENTAX-FA", "28-70"},
		},
		{
			// A-mount lens IDs, with identify_gear at its default (on).
			// TestIdentifyGear covers the rest.
			file: "lens-id-frame.jpg",
			want: []string{"🔭: Minolta AF Zoom 70–210mm F4"}, // 210mm is past every Sigma's range
		},
		{
			// LensType 55: the SAM or the SAM II, which no evidence separates,
			// so no lens line: ContextEXIF does not guess.
			file:   "lens-id-generations.jpg",
			want:   []string{"📷: KONICA MINOLTA DYNAX 7D"},
			absent: []string{"🔭"},
		},
		{
			file: "lens-id-sony.jpg",
			want: []string{"🔭: Minolta AF 50mm F1.7"}, // replaces the camera's "50mm F1.7"
		},
		{
			file: "lens-camera-string.jpg",
			want: []string{"🔭: LEICA DG SUMMILUX 25/F1.4"}, // from MakerNote, as the camera wrote it
		},
		{
			// A typo a person wrote: shown as written. Correcting it is Roll
			// Data Manager's job.
			file: "lens-typo.jpg",
			want: []string{"🔭: smc Pentx-M 28mm F2.8"},
		},
		{
			// A camera a person wrote, a near neighbour of the body the frame
			// came from: shown as written, collection or not.
			// TestCollectionNotices covers the notice.
			file: "camera-neighbour.jpg",
			want: []string{"📷: Pentax MV1"},
		},
		{
			file: "lens-id-human.jpg",
			want: []string{"🔭: Minolta 70-210 F4 \"Beercan\""}, // from the Comments block
		},
		{
			// The Metadata Standard vocabulary — the designed primary
			// source, hand-authored because the tool that will write it does
			// not exist yet. Four of these fields no camera records and no
			// photograph in the library carries.
			file: "roll-standard-vocabulary.jpg",
			want: []string{
				"📷: Pentax MX",       // the block's Camera beats EXIF Make/Model
				"🔴: Yellow K2 + ND8", // a stacked filter
				"🧪: Fotoklub Zagreb · Ilfotec DD-X 1+4 · 20°C · 11 min", // `Developed by` first
				"🌐: Verona, Italy", // a place name, not coordinates
				"🔬: Plustek OpticFilm 8100 + VueScan x64 9.5.60",
				"↕️: +2", // the push/pull line
			},
			absent: []string{
				"Push/Pull:", // the key is a label; only its value renders
			},
		},
		{
			// The missing-value rule against a hand-authored block: three keys
			// in three different sections.
			file: "comments-sparse.jpg",
			want: []string{
				"🎞️: Kodak Tri-X 400",
				"🧪: Fotolab Zagreb", // the lab line's first field, alone
				"🌐: Verona, Italy",
			},
			absent: []string{
				"Fotolab Zagreb ·", // ... with no dangling joiner after it
				"🔭",                // and no line for a section with nothing in it
				"🔬",
				"🔴",
			},
		},
		{
			// No EXIF segment at all: not an error, and not an empty block —
			// the attribution defaults from the embedded config still render.
			// No EXIF also means no DateTimeOriginal, so the © line carries no
			// year even though year = "capture" is the default.
			file: "no-exif.jpg",
			want: []string{"© Default User"},
			absent: []string{
				"📷", // nothing else has anything to say
				"🎬",
			},
		},
	}

	cfg := testConfig(t)

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}

			fields, err := meta.Resolve(data, cfg)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			got := render.Block(cfg, fields)

			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("block is missing %q\n--- got\n%s", want, got)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(got, absent) {
					t.Errorf("block unexpectedly contains %q\n--- got\n%s", absent, got)
				}
			}

			golden := filepath.Join("testdata", strings.TrimSuffix(tt.file, ".jpg")+".golden")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatalf("write golden: %v", err)
				}
				return
			}
			wantBytes, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("read golden (run: go test . -update): %v", err)
			}
			if got != string(wantBytes) {
				t.Errorf("rendered block differs from %s\n--- want\n%s\n--- got\n%s", golden, wantBytes, got)
			}
		})
	}
}

// TestAttributionSettings covers the two [attribution] switches against real
// files, since neither has a fixture of its own: the year source, and
// override_exif. The defaults are covered by every fixture above — these are
// the non-default paths.
func TestAttributionSettings(t *testing.T) {
	block := func(t *testing.T, file string, tweak func(*contextexif.Attribution)) string {
		t.Helper()
		cfg := testConfig(t)
		tweak(&cfg.Attribution)

		data, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		fields, err := meta.Resolve(data, cfg)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		return render.Block(cfg, fields)
	}

	t.Run("year none is the pre-0.2.0 line", func(t *testing.T) {
		got := block(t, "scan-xmp-full.jpg", func(a *contextexif.Attribution) {
			a.Year = contextexif.YearNone
		})
		if !strings.Contains(got, "© Neven Falica <nfalica@gmail.com>") {
			t.Errorf("attribution line lost its artist\n--- got\n%s", got)
		}
		if strings.Contains(got, "© 2024") {
			t.Errorf("year rendered despite year = %q\n--- got\n%s", contextexif.YearNone, got)
		}
	})

	t.Run("year current uses the clock, not the capture date", func(t *testing.T) {
		got := block(t, "scan-xmp-full.jpg", func(a *contextexif.Attribution) {
			a.Year = contextexif.YearCurrent
		})
		want := fmt.Sprintf("© %d Neven Falica", time.Now().Year())
		if !strings.Contains(got, want) {
			t.Errorf("block is missing %q\n--- got\n%s", want, got)
		}
	})

	t.Run("an unrecognised year value falls back to capture", func(t *testing.T) {
		got := block(t, "scan-xmp-full.jpg", func(a *contextexif.Attribution) {
			a.Year = "captrue" // a typo in a hand-edited config.toml
		})
		if !strings.Contains(got, "© 2024 Neven Falica") {
			t.Errorf("typo did not fall back to the capture year\n--- got\n%s", got)
		}
	})

	t.Run("override_exif lets the config win over IFD0", func(t *testing.T) {
		got := block(t, "exif-big-endian.jpg", func(a *contextexif.Attribution) {
			a.Owner = fixtureArtist // the file's own photographer: override_exif applies
			a.OverrideExif = true
			a.DefaultArtist = "Someone Else"
			a.DefaultCopyright = "CC BY-SA 4.0"
		})
		for _, want := range []string{"© 2026 Someone Else · CC BY-SA 4.0"} {
			if !strings.Contains(got, want) {
				t.Errorf("block is missing %q\n--- got\n%s", want, got)
			}
		}
		if strings.Contains(got, "neven@falica.net") {
			t.Errorf("the file's own Artist survived override_exif\n--- got\n%s", got)
		}
	})

	t.Run("override_exif with empty defaults keeps the file's values", func(t *testing.T) {
		got := block(t, "exif-big-endian.jpg", func(a *contextexif.Attribution) {
			a.OverrideExif = true
			a.DefaultArtist = ""
			a.DefaultCopyright = ""
		})
		if !strings.Contains(got, "neven@falica.net") {
			t.Errorf("override_exif with an empty default blanked the artist\n--- got\n%s", got)
		}
	})
}

// canonical_names reaches the rendered block; TestFixtures has it off, which is
// what proves the setting's default changes nothing. Only the names change, and a
// composed film line stays as written.
func TestCanonicalNames(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "film-alias.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t)
	fields, err := meta.Resolve(data, cfg)
	if err != nil {
		t.Fatal(err)
	}
	off := render.Block(cfg, fields)

	cfg.General.CanonicalNames = true
	fields, err = meta.Resolve(data, cfg)
	if err != nil {
		t.Fatal(err)
	}
	on := render.Block(cfg, fields)

	want := strings.NewReplacer(
		"📷: MINOLTA XD-7", "📷: Minolta XD-7",
		"🔭: Tokina SZ-X 80-200mm F4.5-5.6", "🔭: Tokina SZ-X 80\u2013200mm F4.5\u20135.6",
	).Replace(off)
	if want == off {
		t.Fatalf("the fixture no longer holds these names:\n%s", off)
	}
	if on != want {
		t.Errorf("with canonical_names:\n%s\nwant:\n%s", on, want)
	}
}

// TestIdentifyGear covers identify_gear's lens IDs end to end, through Analyse:
// a number the frame's own evidence settles is named, one it doesn't is left
// alone, a person's lens always wins, and nothing the photographer owns changes
// any of it — ContextEXIF reads a photograph and never decides what it means
// (2026-12-01). And the switches that turn it off.
func TestIdentifyGear(t *testing.T) {
	everything := func(string) bool { return true }
	tests := []struct {
		name, file string
		lens       string // the Lens field afterwards ("" for none)
	}{
		{name: "the frame settles a lens ID", file: "lens-id-frame.jpg", lens: "Minolta AF Zoom 70–210mm F4"},
		{name: "generations: the frame can't choose, so no lens line", file: "lens-id-generations.jpg"},
		{name: "a Sony's short form replaced", file: "lens-id-sony.jpg", lens: "Minolta AF 50mm F1.7"},
		{name: "a person's lens wins over the number", file: "lens-id-human.jpg", lens: `Minolta 70-210 F4 "Beercan"`},
		{name: "a bare spec stays as the camera wrote it", file: "gps-long-exposure.jpg", lens: "50mm F1.7"},
		{name: "a Pentax number is not read", file: "lens-makernote-numeric.jpg"},
		{name: "a camera's own spelling stays", file: "lens-camera-string.jpg", lens: "LEICA DG SUMMILUX 25/F1.4"},
		{name: "a typo stays as written", file: "lens-typo.jpg", lens: "smc Pentx-M 28mm F2.8"},
		{name: "a named lens the catalogue lacks is left alone", file: "digital-exif-filter.jpg",
			lens: "Photoline AF Wide II 24mm F2.8"},
	}
	cfg := testConfig(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			for _, known := range []catalogue.Known{{}, {Owns: everything}} {
				res, err := meta.Analyse(data, cfg, known)
				if err != nil {
					t.Fatal(err)
				}
				if got := res.Fields["Lens"]; got != tt.lens {
					t.Errorf("Lens = %q, want %q (owning everything: %v)", got, tt.lens, known.Owns != nil)
				}
			}
		})
	}

	// Both switches keep the catalogue out. identify_gear = false is the app as
	// it was before; enable_exif_fallback = false keeps the number out, since
	// MakerNote is standard EXIF, as it keeps out LensModel.
	off := false
	for name, cfg := range map[string]contextexif.Config{
		"identify_gear off":        func() contextexif.Config { c := testConfig(t); c.General.IdentifyGear = &off; return c }(),
		"enable_exif_fallback off": func() contextexif.Config { c := testConfig(t); c.General.EnableExifFallback = false; return c }(),
	} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "lens-id-frame.jpg"))
			if err != nil {
				t.Fatal(err)
			}
			res, err := meta.Analyse(data, cfg, catalogue.Known{})
			if err != nil {
				t.Fatal(err)
			}
			if res.Fields["Lens"] != "" {
				t.Errorf("lens %q", res.Fields["Lens"])
			}
		})
	}
}

// TestCollectionNotices is the collection check end to end: whose name it is (a
// person's, or a film frame's hand-set Make and Model, but never a digital
// camera's own), what the collection makes of it — and that a notice never
// changes the field it is about.
func TestCollectionNotices(t *testing.T) {
	bodies := func(owned map[string]string) func(string, string) bool {
		return func(slug, medium string) bool {
			m, ok := owned[slug]
			return ok && (medium == "" || m == "" || m == medium)
		}
	}
	lenses := func(slugs ...string) func(string) bool {
		return func(s string) bool {
			for _, x := range slugs {
				if x == s {
					return true
				}
			}
			return false
		}
	}
	tests := []struct {
		name, file string
		known      catalogue.Known
		camera     string // the notice under 📷: "name / have", "" for none
		lens       string // the notice under 🔭: its name, "" for none
	}{
		{name: "a person's camera, a neighbour owned", file: "camera-neighbour.jpg",
			known: catalogue.Known{OwnsCamera: bodies(map[string]string{"pentax-mv": "film"})}, camera: "Pentax MV1 / Pentax MV"},
		{name: "a person's camera, owned: nothing to say", file: "camera-neighbour.jpg",
			known: catalogue.Known{OwnsCamera: bodies(map[string]string{"pentax-mv1": "film"})}},
		{name: "no collection: nothing", file: "camera-neighbour.jpg"},
		{name: "a scan's Make and Model are a person's", file: "scan-xmp-full.jpg",
			known: catalogue.Known{OwnsCamera: bodies(map[string]string{"pentax-mv1": "film"})}, camera: "Pentax MV / Pentax MV1"},
		{name: "a scan counts film bodies only", file: "scan-xmp-full.jpg",
			known: catalogue.Known{OwnsCamera: bodies(map[string]string{"pentax-mv": "digital", "pentax-mx": "film"})}, camera: "Pentax MV / "},
		{name: "a digital camera's own Make and Model are never checked", file: "digital-exif-filter.jpg",
			known: catalogue.Known{OwnsCamera: bodies(map[string]string{"pentax-k-5-ii": ""})}},
		{name: "a person's lens, not owned", file: "scan-xmp-full.jpg",
			known: catalogue.Known{Owns: lenses("minolta-af-50mm-f17")}, lens: "smc Pentax-M 28mm F2.8"},
		{name: "a person's lens, owned", file: "scan-xmp-full.jpg",
			known: catalogue.Known{Owns: lenses("smc-pentax-m-28mm-f28")}},
		{name: "a typo names no one lens: nothing", file: "lens-typo.jpg",
			known: catalogue.Known{Owns: lenses("minolta-af-50mm-f17")}},
		{name: "a camera's lens is never checked", file: "lens-makernote-canon.jpg",
			known: catalogue.Known{Owns: lenses("sony-dt-18-70mm-f35-56")}},
		{name: "nor is one named from its lens ID", file: "lens-id-sony.jpg",
			known: catalogue.Known{Owns: lenses("sony-dt-18-70mm-f35-56")}},
	}
	cfg := testConfig(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			plain, err := meta.Analyse(data, cfg, catalogue.Known{})
			if err != nil {
				t.Fatal(err)
			}
			res, err := meta.Analyse(data, cfg, tt.known)
			if err != nil {
				t.Fatal(err)
			}
			cam := ""
			if n, ok := res.Notices["Camera"]; ok {
				cam = n.Name + " / " + strings.Join(n.Have, ", ")
			}
			if cam != tt.camera {
				t.Errorf("camera notice %q, want %q", cam, tt.camera)
			}
			if n := res.Notices["Lens"]; n.Name != tt.lens {
				t.Errorf("lens notice %q, want %q", n.Name, tt.lens)
			}
			for k, v := range plain.Fields {
				if res.Fields[k] != v {
					t.Errorf("%s = %q with a collection, %q without: a notice changed the photograph", k, res.Fields[k], v)
				}
			}
		})
	}

	// identify_gear off: nothing is checked.
	off := false
	cfgOff := testConfig(t)
	cfgOff.General.IdentifyGear = &off
	data, err := os.ReadFile(filepath.Join("testdata", "camera-neighbour.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	k := catalogue.Known{OwnsCamera: bodies(map[string]string{"pentax-mv": "film"})}
	if res, _ := meta.Analyse(data, cfgOff, k); res.Notices != nil {
		t.Errorf("identify_gear off still notices: %v", res.Notices)
	}
}

// TestGPSLocation covers the location_from_gps modes against the one fixture
// that carries coordinates. The default (plain coordinates) is covered by the
// fixture above; these are the alternatives and the off switch.
func TestGPSLocation(t *testing.T) {
	tests := []struct {
		mode   string
		want   string
		absent string
	}{
		{contextexif.GPSOpenStreetMap, "🌐: https://www.openstreetmap.org/?mlat=45.774623&mlon=15.994265", ""},
		{contextexif.GPSGoogleMaps, "🌐: https://maps.google.com/?q=45.774623,15.994265", ""},
		{contextexif.GPSOff, "", "🌐"},
		{"nonsense", "🌐: 45.7746°N, 15.9943°E", ""}, // unrecognised falls back to the default
	}

	data, err := os.ReadFile(filepath.Join("testdata", "gps-long-exposure.jpg"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.General.LocationFromGPS = tt.mode

			fields, err := meta.Resolve(data, cfg)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			got := render.Block(cfg, fields)

			if tt.want != "" && !strings.Contains(got, tt.want) {
				t.Errorf("block is missing %q\n--- got\n%s", tt.want, got)
			}
			if tt.absent != "" && strings.Contains(got, tt.absent) {
				t.Errorf("block unexpectedly contains %q\n--- got\n%s", tt.absent, got)
			}
		})
	}
}

// TestOwnerRule covers what `owner` decides: whether the configured attribution
// belongs on a given photograph at all.
func TestOwnerRule(t *testing.T) {
	block := func(t *testing.T, file string, tweak func(*contextexif.Attribution)) string {
		t.Helper()
		cfg := testConfig(t)
		tweak(&cfg.Attribution)

		data, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		fields, err := meta.Resolve(data, cfg)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		return render.Block(cfg, fields)
	}

	t.Run("an unset owner restores the old fallback-per-field behaviour", func(t *testing.T) {
		got := block(t, "other-owner.jpg", func(a *contextexif.Attribution) { a.Owner = "" })
		if !strings.Contains(got, "© 2015 Vedran Falica · All rights reserved") {
			t.Errorf("expected the config copyright to fill the empty tag\n--- got\n%s", got)
		}
	})

	t.Run("the owner's own photo still gets the configured copyright", func(t *testing.T) {
		// scan-xmp-lens-only's IFD0 Artist is fixtureArtist, made the owner
		// here, written without the <email> the config default carries.
		got := block(t, "scan-xmp-lens-only.jpg", func(a *contextexif.Attribution) {
			a.Owner = fixtureArtist
		})
		if !strings.Contains(got, "© 2023 Neven Falica · All rights reserved") {
			t.Errorf("the owner's own photo lost its configured attribution\n--- got\n%s", got)
		}
	})

	t.Run("override_exif does not reach somebody else's photo", func(t *testing.T) {
		got := block(t, "other-owner.jpg", func(a *contextexif.Attribution) {
			a.OverrideExif = true // would otherwise replace the artist outright
		})
		if !strings.Contains(got, "© 2015 Vedran Falica") || strings.Contains(got, "default_user@example.com") {
			t.Errorf("override_exif overwrote another photographer's attribution\n--- got\n%s", got)
		}
	})
}

// TestFixtureNoRewrite guards the one promise the tool makes about the files it
// reads: nothing is ever written back. Resolve takes a copy of the bytes, so
// this is cheap insurance against that changing.
func TestFixtureNoRewrite(t *testing.T) {
	path := filepath.Join("testdata", "scan-xmp-full.jpg")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	cfg := testConfig(t)
	data := append([]byte(nil), before...)
	if _, err := meta.Resolve(data, cfg); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("re-read fixture: %v", err)
	}
	if string(before) != string(after) {
		t.Error("Resolve modified the file on disk")
	}
}
