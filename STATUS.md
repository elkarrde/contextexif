# contextexif — status

**Stage:** scaffolded. Builds for host and `GOOS=windows` (with `-ldflags -H=windowsgui`); `go vet` clean; unit tests pass. The cross-platform parse/format core is implemented; the Windows-only delivery layer is stubbed behind build tags.

## Real (implemented + tested)

- **Config model & loader** (`config.go`, `embed.go`) — `config.default.toml` embedded via `go:embed`; user override at `OverridePath()` (`%APPDATA%\contextexif\config.toml`, XDG/OS equivalent elsewhere) with fallback to the embedded default. Tested.
- **Section renderer** (`internal/render`) — config-driven; per-section joiners, `label_prefix`, `order`, the attribution toggle, and the missing-value rule (drop empty lines, no dangling joiners). Tested.
- **Comments-block parse** (`internal/meta/comments.go`) — `Key: Value` parsing (first-colon split, trailer ignored); UserComment decode with 8-byte charset header (ASCII/UNICODE), XPComment UTF-16LE decode. Parser tested.
- **Parse contract wiring** (`internal/meta/resolve.go`) — Comments block → standard EXIF fallback → attribution, on top of `exifscalpel` jpeg/exif. String fallbacks work end-to-end: Camera←`Make`+`Model` combined (`combineMakeModel`, e.g. `Horizon 202`), Lens←`LensModel`, Artist/Copyright←IFD0.
- **ExifNotes normalization** (`internal/meta/exifnotes.go`) — maps the ExifNotes app's Comments-block vocabulary onto the canonical roll-CLI keys (1:1 aliases + composed Film/Developer/Scanner) and strips trailing-period artifacts; standard keys pass through untouched. Validated end-to-end on `masterdata/testdata` (all 29 photos, no crashes) and unit-tested against a verbatim real ExifNotes block.
- **Entry point** (`cmd/contextexif`) — argv contract (exactly one JPEG else error+exit 2), `install`/`uninstall`/`version`/`help`. Flag acceptance is universal (`--flag`, `-flag`, Windows `/flag` all normalise), while help prints the platform-native style (`--` off Windows, `/` on Windows) via `flagPrefix`. Tested.

## Stubbed (compiles, returns "not implemented"; docs point the way)

- **Windows editable window + clipboard** (`internal/ui/present_windows.go`) — the Win32 window (multiline EDIT + Copy button, auto-copy on open) is documented but not built. Non-Windows `Present` prints to stdout.
- **Windows context-menu registration** (`internal/shellmenu/register_windows.go`) — the exact HKCU keys + `MultiSelectModel=Document` are documented but not written to the registry. Off-Windows, `-install` prints the per-file-manager equivalents.
- **Numeric EXIF fallbacks** (`resolveExifFallback` in `internal/meta/resolve.go`) — RATIONAL/SHORT formatting for ExposureTime/FNumber/ISO/FocalLength is a TODO; Comments-block values for those fields already render.

## Open

- Comments-block reading is validated end-to-end via the CLI on `masterdata/testdata` (a sibling repo, not committed here) and unit-tested against a verbatim real ExifNotes block; a small committed `testdata/` fixture for `go test` would still be worth adding.
## In progress — XMP AnalogExif reading (resume here)

**Confirmed decision:** read the XMP `AnalogExif` namespace as the *preferred* ExifNotes source — it's cleaner and richer than the EXIF `UserComment` text block, and the **lens + scanner software live ONLY in XMP** on scans. High priority: most of the scanned library is tagged this way.

**Done (this session):** `exifscalpel` **v0.3.0** (committed + tagged locally in `../exifscalpel`, **not pushed**) adds the generic primitive `xmp.ReadProperties(payload, []xmp.Property{Namespace, Name}) (map[Property]string, error)` — reads scalar XMP props by namespace URI + local name, both attribute and element form. Unit-tested.

**Resume steps, in order:**
1. **Point contextexif at v0.3.0.** In `go.mod`: bump `require codeberg.org/elkarrde/exifscalpel v0.3.0` and add `replace codeberg.org/elkarrde/exifscalpel => ../exifscalpel` (local bridge until v0.3.0 is pushed to the proxy; drop the replace then). Run `GOFLAGS=-mod=mod go mod tidy && go mod vendor`; confirm `vendor/codeberg.org/elkarrde/exifscalpel/xmp/read.go` exists and `GOPROXY=off go build ./...` passes.
2. **Add `internal/meta/xmp.go`.** Get the XMP APP1 segment (extend `parseEXIF` or add `xmpSegment(data)` walking `jpeg.Parse` for `jpeg.IsXMP`). Call `xmp.ReadProperties` for:
   - AnalogExif `http://analogexif.sourceforge.net/ns/`: `FilmMaker`, `Film`, `FilmAlias`, `Developer`, `DeveloperDilution`, `DevelopTime`, `ScannerMaker`, `Scanner`, `ScannerSoftware`, `Filter`
   - Lens: `aux` `http://ns.adobe.com/exif/1.0/aux/` → `Lens`; `MicrosoftPhoto` `http://ns.microsoft.com/photo/1.0/` → `LensModel`
   Map to canonical fields, composing Film/Developer/Scanner like `exifnotes.go` but from the clean XMP names (no trailing-period cleanup needed). Add `Scanner software` ← `ScannerSoftware`.
3. **Wire into `meta.Resolve`** with precedence: **XMP AnalogExif → EXIF UserComment text block (`normalizeComments`) → standard EXIF fallback.** Prefer XMP lens over EXIF `LensModel`.
4. **Expected result** on `Scan-260309-0008`: adds `🔭: Tokina SZ-X 80-200mm F4.5-5.6`, and scanner becomes `🔬: Plustek OpticFilm 8100 + VueScan x64 9.5.60` (the config scanner section joins `Scanner` + `Scanner software` with ` + `).
5. **Verify + document.** Tests + real run across `../masterdata/testdata`; update `docs/DESIGN.md` interop "Status" line (→ built), this file, and CLAUDE.md; commit.

Best test files: `Scan-260309-0008` (full film/lab/scanner + XMP lens), `K5__8197` (Filter), `Scan-230816-0008` (XMP-only lens, empty UserComment). exiftool is installed for cross-checking.
