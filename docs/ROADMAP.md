# contextexif — roadmap

An index of everything considered and **not built**, in one place. Until now
these lived scattered across `docs/DESIGN.md`, `config.default.toml`,
`STATUS.md` and `CLAUDE.md`; this file collects them and points back at the
rationale rather than repeating it. Where an item has a detailed write-up
elsewhere, that write-up is the source of truth — edit it there, and keep the
one-liner here in sync.

**Nothing below is scheduled.** v1 is complete and verified on Windows
(`STATUS.md`); everything here is deferred by choice, not blocked. Sizes are
rough and exist only to say what is cheap and what is not.

---

## v2 — deferred features

| Item | Size | Rationale lives in |
| --- | --- | --- |
| **Filter-colour emoji auto-detection.** Derive the filter line's emoji from the filter type (ND → ⚫, CPL, coloured filters) instead of a manual per-shoot default, following the ExifNotes filter-emoji vocabulary already documented in the roll CLI vault. | small | `docs/DESIGN.md` §"Notes on specific sections"; `config.default.toml` `[[section]]` filter block |
| **`@EI` suffix on the film line**, opt-in. Planned for v1, then dropped: real usage never doubles EI onto the film line because it is already on the exposure line. Opt-in only, so the default output does not change. | small | `docs/DESIGN.md` §"Notes on specific sections" + open question 2; `config.default.toml` film block |

## v2/v3 — per-copy separator choice

Choose the joiner at the moment of copying — a small control or a hotkey
cycling `·` / `,` / `-` / space — rather than only by hand-editing the TOML.
Joiners are deliberately per-section in `config.default.toml` because real usage
is inconsistent; this would make that a per-copy decision instead of a per-file
one. Until it exists, the editable window's free-text box is the workaround.

Rationale: `docs/DESIGN.md` §"Future: per-copy separator choice";
`config.default.toml` (end of file). Size: small on the config side, moderate in
the window.

## Linux delivery — a CLI, not a window

The Linux shape is a **fire-and-forget CLI**: render the block, copy it with
`xclip` (which forks and holds the X11 selection, so the clipboard survives
process exit), confirm with `notify-send`, and let file-manager actions launch
it. Explicitly *not* a port of the Win32 editable window — GTK/Qt would mean
cgo, which kills the cross-compiled dependency-free single binary.

Staged as: clipboard + notify in `ui.Present` → a `.desktop` MIME association
("Open With" in every file manager) → Thunar `uca.xml` install/uninstall for
Xfce → `--skip` / `--only` section flags to recover the useful part of the
per-line checkboxes → other file managers on demand. The first three are the
shippable unit; two to three days in total.

**Full write-up: `docs/LINUX.md`** — including the `uca.xml` merge hazard, the
`%f` vs `%F` multi-select difference from the Windows contract, and the
clipboard-tool degradation ladder. Parked because the Linux user base is small,
not because it is hard.

## Cross-repo — the shared metadata format

contextexif is the **reader** half of a format whose writer, the roll CLI, does
not exist yet. Two things are outstanding, and neither is tracked anywhere but
here:

- **Three keys used by this reader are not in the vault's `Metadata Standard.md`
  yet** — `Scanner software`, `Location`, and the film-side `FocalLength`. They
  need adding upstream so a future writer emits them and read/write stay in
  sync. Flagged in `config.default.toml` (header) and `docs/DESIGN.md` §"Notes on
  specific sections" + open question 1.
- **roll CLI itself.** Out of scope for this repo, but it is the reason the key
  vocabulary here is constrained: do not invent a second format
  (`CLAUDE.md` §"The shared-format constraint").

## Engineering debt

- **A committed `testdata/` JPEG fixture** exercising the full JPEG → XMP →
  render path inside `go test`. Today that path is validated by running the CLI
  against the sibling `masterdata/testdata` repo, which is not committed — so it
  is not reproducible in CI, and the unit tests cover the parsers with synthetic
  inputs instead. The single most useful thing on this list. (`STATUS.md` §Open)
- **The Windows box has no Go toolkit**, so delivery stays a cross-compiled
  `.exe`. `wine-check.sh` covers most of the gap; only real Explorer shell
  integration still needs a manual check there, and only when the registration
  changes. (`STATUS.md` §Open)

## Not doing

- **A native Linux window** — see the Linux section above. The CLI is the better
  fit for the platform, not a compromise.
- **macOS.** A Quick Action / Service or a Finder Sync extension, both of which
  need a real `.app` bundle rather than a bare binary. `platformNote` in
  `internal/shellmenu/register_other.go` keeps a one-line summary for anyone who
  runs `--install` there.
- **In-app settings UI.** Settings live in `config.toml`, edited directly; the
  window has no menu bar and no preferences by design (`docs/DESIGN.md`
  §"Editable window").
- **Writing anything back to the image file.** Non-negotiable across every
  document here: contextexif is read-only.
