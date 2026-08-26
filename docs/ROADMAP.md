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

## v2/v3 — a Settings editor, and a Settings button

**Asked for 2026-08-26; reverses the "no settings UI" line in `docs/DESIGN.md`
§"Editable window", which is now marked as a v1 scope decision rather than a
permanent one.** Today the only way to change a section — its emoji, its
joiner, its field list, the attribution defaults, `enable_exif_fallback` — is to
find `%APPDATA%\contextexif\config.toml`, create it by hand (the app ships with
*no* override file; it falls back to the embedded default), and know the TOML
schema. That is a lot to ask of the person who just wants a different separator.

Shape, roughly in order of cost:

1. **A Settings button in the bottom bar**, beside Copy. Cheap; `layoutChildren`
   already owns the geometry, and `wine-check.sh` derives its clicks from that,
   so the button positions in the script move with it.
2. **Seed the override file on first use.** Write the embedded default to
   `OverridePath()` and open it in the user's editor (`ShellExecute` on the
   `.toml`). Small, and it removes the worst of the friction — a commented file
   that already exists beats a schema you have to learn. A plausible v1.5 on its
   own.
3. **A real editor window.** The generally useful subset is per-section:
   on/off, emoji, joiner, order — plus the two attribution defaults and the two
   booleans. A second Win32 window with a row per section, saving back to
   `config.toml` and re-rendering the block behind it. This is the expensive
   part: TOML *round-tripping* (writing back without destroying the comments
   that document the file) is the real work, not the window.

Open questions worth settling before building: does saving re-render the open
block in place, or does it apply next launch? Does the editor expose the field
lists (the part most likely to produce an unrenderable config), or only the
safe knobs? Size: small for 1–2, moderate-to-large for 3.

## Captured, needs scoping

- **"Use the Copyright info from the EXIF"** (raised 2026-08-26). Note that the
  reader already does exactly this: the `attribution` section is
  `source = "exif_standard"` and `meta.Resolve` reads IFD0 `Artist` (0x013B) and
  `Copyright` (0x8298) straight from the file, using `[attribution]`'s
  `default_artist` / `default_copyright` only when the file's own tags are
  empty. So this is either already done, or it means something more — the year
  from `DateTimeOriginal` (`© 2024 Name`), preferring the file's copyright over
  the configured default in a different way, or a second copyright-ish tag
  (XMP `dc:rights`, IPTC `CopyrightNotice`) that is not being read. **Ask before
  building.**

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

- ~~A committed `testdata/` JPEG fixture exercising the full JPEG → XMP →
  render path inside `go test`.~~ **Done** (2026-08-26): `fixture_test.go` plus
  nine generated fixtures in `testdata/`. See `STATUS.md`.

### Test data still wanted

Six paths through the reader have never seen a real file, because no photo in
the library has the shape they need. Neven is collecting them; add each as a
fixture in `testdata/make_fixtures.go` as it turns up, with an assertion naming
the branch it covers. Roughly in order of value:

1. **A long exposure, 1 second or slower.** `formatShutter` renders `num >= den`
   as `2` rather than `1/2`, and every exposure in the library is 1/13 or
   faster. Any night or bulb frame.
2. **Stacked filters.** The filter section joins with `" + "`; only one
   single-filter photo exists. An IR + ND frame, say.
3. **A lab-developed roll** with `Developed by` recorded — the 🧪 line's first
   field, never populated by any fixture (only Developer/Temperature/Time are).
4. **Anything carrying `Location`.** The 🌐 section has never rendered once.
   ExifNotes does not write the key, so this likely needs hand-tagging — and the
   key is one of the three not yet in the vault's Metadata Standard (above).
5. **A file with no Make/Model but an ImageDescription** — the layer-3 last
   resort, which exists only to avoid an empty camera line and is entirely
   untested.
6. **A roll-CLI-vocabulary Comments block** (`Camera:`, `Developed by:`,
   `Push/Pull:` verbatim). The *designed primary* source, and impossible to
   capture until roll CLI writes one; hand-writing a UserComment is the only
   way to cover it sooner.

Also untested at fixture level, though needing no photograph:
`enable_exif_fallback = false` and `show_author_copyright = false`.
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
- ~~**In-app settings UI.**~~ **Reversed 2026-08-26** — Neven asked for a
  Settings button and a built-in editor. Moved up to its own section above.
- **Writing anything back to the image file.** Non-negotiable across every
  document here: contextexif is read-only.
