# Changelog

All notable changes to contextexif are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project aims
to adhere to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Versioning convention

While the project is pre-1.0 the two moving parts are the **minor** and the
**patch**:

- **Minor** (`0.1.0` → `0.2.0`) — a *significant, visible* change: the window
  layout or its interaction changes, a feature is added or removed, or the way
  metadata is read/parsed/rendered changes. Anything that would make a user say
  "this is not the app I had yesterday".
- **Patch** (`0.1.0` → `0.1.1`) — a batch of bug fixes, or small tweaks and
  adjustments that leave the shape of the app alone (a spacing nudge, a wording
  change, a parse edge case, a doc or test-only change worth shipping).

Bump `version` in `cmd/contextexif/main.go` — the single source, read by
`-version` and by the window's footer label — in the same commit as the change
that earns it, and open a matching section here. The `.exe` in `dist/` is named
after that version, so `README.md` names it too.

## [Unreleased]

## [0.2.0] — 2026-08-26

Minor, not patch: the `©` line now carries a year by default, so the rendered
block changes for every photo with a readable capture date.

### Added

- **A year on the attribution line, from EXIF `DateTimeOriginal`.** The `©` line
  reads `© 2016 Neven Falica <nfalica@gmail.com> · All rights reserved` — the
  year folded into the artist, the way a copyright line reads, rather than
  joined as a third field (`© 2016 · Neven Falica · …`). Controlled by
  `year` in `[attribution]`: `"capture"` (the new default) takes the year from
  `DateTimeOriginal`, `"current"` takes it from the clock — the right choice for
  a "© now, me" line on old scans — and `"none"` restores the pre-0.2.0 line.
  A file with no readable date gets **no year** rather than today's: a wrong
  year on a copyright line is worse than no year, so a camera with a dead clock
  (`0000:00:00`) and a file with no EXIF at all both simply render without one.
  An unrecognised value in a hand-edited `config.toml`, and the empty string an
  older `config.toml` leaves behind, both fall back to the default — the app is
  a GUI with no console, so a bad setting must not fail the render.

- **`override_exif` in `[attribution]`.** The JPEG's own IFD0 `Artist`/
  `Copyright` still win by default, with the configured values filling only what
  the file lacks; `override_exif = true` inverts that so the configured values
  win over the file's tags. An *empty* value yields to the other side either
  way, so turning the switch on can never blank a line that had something in it.

- **Coverage for both switches** (`TestAttributionSettings` in
  `fixture_test.go`, `attribution_test.go` in `internal/meta`, `TestYearMode` in
  `config_test.go`), including the branches no photograph in the library has:
  the dead-clock date, a non-numeric date, and a config typo. Verified by
  mutation — ignoring `override_exif`, dropping the year, or accepting `0000`
  each fails a test.

### Changed

- Every `testdata/*.golden` gains a year on its `©` line (`no-exif.golden`
  excepted — no EXIF, no date, no year), which is the visible half of this
  release.

## [0.1.0] — 2026-08-26

The first release under the versioning convention above, and a minor bump
because the window gained a row of controls per line and the parse layers gained
their first end-to-end coverage.

### Added

- **End-to-end fixture tests** (`fixture_test.go`, `testdata/`). Four committed
  JPEGs carry the real metadata of real photographs with the image data thrown
  away — XMP verbatim, EXIF rebuilt without the thumbnail, GPS or MakerNote, an
  8x8 grey image in place of the photo — so the whole JPEG → XMP → Comments
  block → EXIF → renderer path runs under `go test` for the first time. They
  cover the full film path, the missing-value rule, the digital/filter path, the
  film-alias and bare-model composition branches, big-endian EXIF, and a file
  with no EXIF at all. `testdata/make_fixtures.go` regenerates them from the
  sibling masterdata repo and refuses to write a fixture that renders
  differently from its source photo.

- **Coverage for the ExifNotes Comments block, which had none.** Mutation
  testing showed the entire layer could be deleted with every test still
  passing: XMP AnalogExif shadows the text block in every photo that has both,
  yet the Comments block is how most of the existing library is tagged. Two
  derived fixtures fix that — `comments-only.jpg` (the XMP segment removed) and
  `xpcomment-only.jpg` (UserComment removed too, leaving the Windows UTF-16LE
  mirror) — each failing loudly if its layer is disabled.

- **Per-line include checkboxes in the editable window.** Every rendered line now
  sits in its own row: a checkbox in front, the editable line beside it. All
  start checked, so the auto-copy on open is unchanged; unticking a line (the
  `©` line before posting somewhere public, say) drops it from the copy with no
  blank line left behind, and re-copies immediately — Esc after a toggle pastes
  what the window shows. Typing still needs the **Copy** button. The window
  sizes itself to its rows, and `IsDialogMessage` makes the checkboxes
  keyboard-reachable (Tab, Space). Verified on the real Windows box
  (2026-08-25): emoji render in colour, and swapping the `.exe` in place picks
  up the new window with no re-`/install`.

- `wine-check.sh` — runs the shipped Windows `.exe` on Linux under Wine and
  asserts the Windows-only contracts that `go test` cannot reach: the argv
  contract, the editable window, the clipboard (auto-copy on open, and that
  **Copy** re-copies edits), and the HKCU registration including idempotency.
  The copied block is diffed against the host build's output, so the two builds
  of the shared parse/format core cannot drift apart unnoticed. Requires Wine
  9 or newer. It does not cover real Explorer shell integration.

### Fixed

- **Grey patches behind the version label and the row checkboxes.** The window
  paints itself in the window colour (white on the default theme), but STATIC
  controls and checkboxes ask their parent for a background brush via
  `WM_CTLCOLORSTATIC`, and `DefWindowProc` answers with the dialog face
  (`COLOR_BTNFACE`, light grey) — so each of them sat on its own grey rectangle.
  The window procedure now answers that message itself with the `COLOR_WINDOW`
  brush and colours, and the client area is one flat surface again.

## [0.0.1] — 2026-07-08

First build. Covers everything planned for v1: the cross-platform parse/format
core, the Windows HKCU context-menu registration, and the Win32 editable window
with clipboard auto-copy. Registration and the editable window are both verified
working on a real Windows box; the binary ships as a cross-compiled, dependency-free
`.exe` (`dist/contextexif-0.0.1.exe`).
