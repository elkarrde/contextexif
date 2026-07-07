# contextexif — status

**Stage:** scaffolded. Builds for host and `GOOS=windows` (with `-ldflags -H=windowsgui`); `go vet` clean; unit tests pass. The cross-platform parse/format core is implemented; the Windows-only delivery layer is stubbed behind build tags.

## Real (implemented + tested)

- **Config model & loader** (`config.go`, `embed.go`) — `config.default.toml` embedded via `go:embed`; user override at `OverridePath()` (`%APPDATA%\contextexif\config.toml`, XDG/OS equivalent elsewhere) with fallback to the embedded default. Tested.
- **Section renderer** (`internal/render`) — config-driven; per-section joiners, `label_prefix`, `order`, the attribution toggle, and the missing-value rule (drop empty lines, no dangling joiners). Tested.
- **Comments-block parse** (`internal/meta/comments.go`) — `Key: Value` parsing (first-colon split, trailer ignored); UserComment decode with 8-byte charset header (ASCII/UNICODE), XPComment UTF-16LE decode. Parser tested.
- **Parse contract wiring** (`internal/meta/resolve.go`) — Comments block → standard EXIF fallback → attribution, on top of `exifscalpel` jpeg/exif. String fallbacks (Camera←Model, Lens←LensModel, Artist/Copyright←IFD0) work end-to-end.
- **Entry point** (`cmd/contextexif`) — argv contract (exactly one JPEG else error+exit 2), `install`/`uninstall`/`version`/`help`. Flag acceptance is universal (`--flag`, `-flag`, Windows `/flag` all normalise), while help prints the platform-native style (`--` off Windows, `/` on Windows) via `flagPrefix`. Tested.

## Stubbed (compiles, returns "not implemented"; docs point the way)

- **Windows editable window + clipboard** (`internal/ui/present_windows.go`) — the Win32 window (multiline EDIT + Copy button, auto-copy on open) is documented but not built. Non-Windows `Present` prints to stdout.
- **Windows context-menu registration** (`internal/shellmenu/register_windows.go`) — the exact HKCU keys + `MultiSelectModel=Document` are documented but not written to the registry. Off-Windows, `-install` prints the per-file-manager equivalents.
- **Numeric EXIF fallbacks** (`resolveExifFallback` in `internal/meta/resolve.go`) — RATIONAL/SHORT formatting for ExposureTime/FNumber/ISO/FocalLength is a TODO; Comments-block values for those fields already render.

## Open

- Emoji/value separator: space vs `": "` — see `internal/render.EmojiSep` and CLAUDE.md.
- No `testdata/` fixture JPEG with a Comments block yet — the UserComment/XPComment decode paths are unit-tested at the parser level but not yet end-to-end on a real file.
