# contextexif — status

**Stage:** scaffolded. Builds for host and `GOOS=windows` (with `-ldflags -H=windowsgui`); `go vet` clean; unit tests pass. The cross-platform parse/format core is implemented; the Windows-only delivery layer is stubbed behind build tags.

## Real (implemented + tested)

- **Config model & loader** (`config.go`, `embed.go`) — `config.default.toml` embedded via `go:embed`; user override at `OverridePath()` (`%APPDATA%\contextexif\config.toml`, XDG/OS equivalent elsewhere) with fallback to the embedded default. Tested.
- **Section renderer** (`internal/render`) — config-driven; per-section joiners, `label_prefix`, `order`, the attribution toggle, and the missing-value rule (drop empty lines, no dangling joiners). Tested.
- **Comments-block parse** (`internal/meta/comments.go`) — `Key: Value` parsing (first-colon split, trailer ignored); UserComment decode with 8-byte charset header (ASCII/UNICODE), XPComment UTF-16LE decode. Parser tested.
- **Parse contract wiring** (`internal/meta/resolve.go`) — XMP → Comments block → standard EXIF fallback → attribution, on top of `exifscalpel` jpeg/exif/xmp. String fallbacks work end-to-end: Camera←`Make`+`Model` combined (`combineMakeModel`, e.g. `Horizon 202`), Lens←`LensModel`, Artist/Copyright←IFD0.
- **Numeric EXIF fallbacks** (`internal/meta/exifnum.go`, wired in `resolveExifFallback`) — decodes the Exif sub-IFD RATIONAL/SHORT tags to the hand-written exposure-line style: ExposureTime→`1/125` (reciprocal), FNumber→`ƒ/7.1`, ISOSpeedRatings→`1600`, FocalLength→`180mm` (both byte orders; malformed/wrong-typed entries leave the field empty). Fill-only, so XMP/Comments win. Unit-tested (`exifnum_test.go`) and cross-checked against exiftool on real digital frames (K-5, Canon, Sony, Panasonic all match).
- **ExifNotes normalization** (`internal/meta/exifnotes.go`) — maps the ExifNotes app's Comments-block vocabulary onto the canonical roll-CLI keys (1:1 aliases + composed Film/Developer/Scanner) and strips trailing-period artifacts; standard keys pass through untouched. Validated end-to-end on `masterdata/testdata` (all 29 photos, no crashes) and unit-tested against a verbatim real ExifNotes block.
- **XMP AnalogExif reading** (`internal/meta/xmp.go`) — reads the structured AnalogExif copy (plus `aux:Lens` / `MicrosoftPhoto:LensModel`) from the XMP APP1 segment via `exifscalpel` `xmp.ReadProperties`, composing Film/Developer/Scanner with the same helpers as the text-block path. Wired into `meta.Resolve` as the **preferred** source: XMP AnalogExif → EXIF Comments block → standard EXIF, first hit per field. This is where the lens and scanner-software live on scans. Unit-tested (`xmp_test.go`) and validated end-to-end across `masterdata/testdata` (30 files, no crashes).
- **Entry point** (`cmd/contextexif`) — argv contract (exactly one JPEG else error+exit 2), `install`/`uninstall`/`version`/`help`. Flag acceptance is universal (`--flag`, `-flag`, Windows `/flag` all normalise), while help prints the platform-native style (`--` off Windows, `/` on Windows) via `flagPrefix`. Tested.

## Stubbed (compiles, returns "not implemented"; docs point the way)

- **Windows editable window + clipboard** (`internal/ui/present_windows.go`) — the Win32 window (multiline EDIT + Copy button, auto-copy on open) is documented but not built. Non-Windows `Present` prints to stdout.
- **Windows context-menu registration** (`internal/shellmenu/register_windows.go`) — the exact HKCU keys + `MultiSelectModel=Document` are documented but not written to the registry. Off-Windows, `-install` prints the per-file-manager equivalents.
## Open

- Comments-block and XMP reading are validated end-to-end via the CLI on `masterdata/testdata` (a sibling repo, not committed here) and unit-tested (verbatim ExifNotes block; synthetic AnalogExif property sets); a small committed `testdata/` fixture exercising the full JPEG→XMP path in `go test` would still be worth adding.
- Dependency is on the published `exifscalpel v0.3.1` (v0.3.0 was skipped) via the module proxy — no `replace`, `vendor/` committed. **Windows testing constraint:** the target Windows box has no Go toolkit, so the Windows-only pieces (registration, window) must be delivered as a cross-compiled `.exe` for manual verification there.

## Done — XMP AnalogExif reading (preferred source)

Shipped. `exifscalpel` v0.3.1 added `xmp.ReadProperties(payload, []xmp.Property) (map[Property]string, error)` (scalar XMP props by namespace URI + local name, attribute and element form). `internal/meta/xmp.go` reads the AnalogExif schema (`FilmMaker`/`Film`/`FilmAlias`, `Developer`/`DeveloperDilution`, `DevelopTime`, `ScannerMaker`/`Scanner`/`ScannerSoftware`, `Filter`) plus the lens (`aux:Lens`, `MicrosoftPhoto:LensModel`), composes Film/Developer/Scanner with the shared helpers, and `meta.Resolve` applies it ahead of the text block: **XMP AnalogExif → EXIF Comments block → standard EXIF**, first hit per field. Verified on the reference frames — `Scan-260309-0008` → `🔭: Tokina SZ-X 80-200mm F4.5-5.6` + `🔬: Plustek OpticFilm 8100 + VueScan x64 9.5.60`; `Scan-230816-0008` surfaces its XMP-only lens; `K5__8197` its `Filter` — and no crashes across all 30 testdata files.
