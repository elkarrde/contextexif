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
| **Filter-colour emoji auto-detection.** Derive the filter line's emoji from the filter type (ND → ⚫, CPL, coloured filters) instead of a manual per-shoot default, following the ExifNotes filter-emoji vocabulary already documented in the Roll Data Manager vault. | small | `docs/DESIGN.md` §"Notes on specific sections"; `config.default.toml` `[[section]]` filter block |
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

## Open — the two larger icon sizes

The application icon shipped in 0.9.0 at 16x16 and 32x32, which covers
Explorer's Details/List and Medium views and the Settings → Apps row. Windows
also asks for **48x48** (Large icons) and **256x256** (Extra large, and the
Start-menu tile); with neither present it upscales the 32, which is visibly
soft. Dropping the two PNGs into `docs/` and re-running
`go run cmd/contextexif/make_icon.go` is the whole job: since 0.9.1 the
generator globs `docs/icon*.png` and orders them by size, so there is no list to
keep in step. Verified with synthetic 48 and 256 art — the four-size icon links
and reads back correctly, 256 included, which is the size most likely to break
(the directory encodes it as a zero byte). The 16 and 32 are hand-drawn
pixel-by-pixel at exactly those sizes and should be kept rather than resampled
from a larger master. Size: small, and waiting only on the artwork.

## v2 — suggest a TOML editor on the website

0.7.0 made **Settings** open Notepad rather than the `.toml` association, which
on a stock Windows is the app picker (see `CHANGELOG.md`). `settings_editor` in
`[general]` names a better editor for anyone who has one — and the website,
when it exists, is where to suggest a few (Notepad++, VS Code, Sublime) with
the one-line config that points contextexif at them. Nothing to build here; it
is a documentation obligation on a document that does not exist yet.

## v2/v3 — a Settings editor, and a Settings button

**Asked for 2026-08-26; reverses the "no settings UI" line in `docs/DESIGN.md`
§"Editable window", which is now marked as a v1 scope decision rather than a
permanent one.** Today the only way to change a section — its emoji, its
joiner, its field list, the attribution defaults, `enable_exif_fallback` — is to
find `%APPDATA%\contextexif\config.toml`, create it by hand (the app ships with
*no* override file; it falls back to the embedded default), and know the TOML
schema. That is a lot to ask of the person who just wants a different separator.

Shape, roughly in order of cost:

1. ~~**A Settings button in the bottom bar**, beside Copy.~~ **Done** (0.6.0).
2. ~~**Seed the override file on first use.**~~ **Done** (0.6.0): the button
   writes the documented default to `OverridePath()` and hands it to
   `ShellExecuteW`; `save.go` also carries `Save`/`Encode`, the generated-file
   half a future editor needs, with the `config.toml.bak` move already
   implemented and tested. The config round-trips losslessly (`Save` then
   `Load` compares equal), so what is left of this item is **step 3 alone**.
3. **A real editor window.** The generally useful subset is per-section:
   on/off, emoji, joiner, order — plus the attribution settings and the
   booleans. A second Win32 window with a row per section, saving back to
   `config.toml` and re-rendering the block behind it. Note that 0.7.0 added
   three more settings to expose (`copy_on_open`, `settings_editor`, and
   per-section `checked_by_default`) and, in `nameTheOwner`, one value the
   editor must show as *derived* rather than empty: a blank `default_artist`
   means "use the Windows account name", and an editor that writes the resolved
   name back into the file would silently freeze it.

**Decided 2026-08-26, implemented 2026-08-27 in `save.go` — the app does not round-trip TOML comments.** Preserving
the comments that document `config.toml` while writing it back is the expensive
part of (3), and it buys little: the comments matter while you are learning the
schema, not after you have edited it through a UI. So the file is
comment-carrying up to the **first save through the app UI**; on that first save
the app moves the commented file aside (`config.toml.bak`, or keeps the shipped
`config.default.toml` as the `.example.toml` reference) and from then on writes a
plain generated file, comments discarded, with no obligation to preserve
formatting. The embedded default remains the documented copy for anyone who
wants to read the schema.

Open questions still worth settling before building the editor window: does
saving re-render the open block in place, or does it apply next launch? Does the
editor expose the field lists (the part most likely to produce an unrenderable
config), or only the safe knobs? Is it modal? And one the code will insist on:
`runMessageLoop` calls `IsDialogMessage` against a hardcoded `mainHwnd` and
`WM_DESTROY` posts `WM_QUIT` unconditionally — a second window means the loop
must follow the active one, and closing settings must not quit the app. **0.10.0's
iso3200.net dialog is that second window, and solved both the same way kmd-exif
does:** it is modal, runs its own nested message loop with `IsDialogMessage`
against itself, and its `WM_DESTROY` clears its handle instead of quitting
(`internal/ui/account_windows.go`). A settings window can copy the pattern. Size:
moderate, now that round-tripping and the write path are both off the table.

## v2 — auto-update, walleria's way

**Raised 2026-12-01, while deciding what an uninstall does with the iso3200.net
key.** Today an update is the user downloading the new zip and running its
`install.bat`, which installs over the old copy (the old exe renamed aside to
`.old`). `../walleria` already does the automatic version: `cmd/walleria/updates.go`
checks a manifest, verifies its ed25519 signature, downloads and unpacks the zip
into its data folder, and runs the new exe's `-install -quiet` over the top.
Ported here, nothing about the account changes: an update never uninstalls, and
the key and the collection sit in `%APPDATA%\contextexif`, outside
the install folder, so they carry over untouched. That is what lets the
uninstaller's key question (0.10.0, `forgetKey`) be only "is this for good?".

What it would add: a manifest and a signing key on the release shelf, an
`-install -quiet` that shows no closing box, and a check — a network call, so
opt-in like Log in / Sync (`docs/DESIGN.md`, the network stance) and never on
opening a photograph. Size: moderate; walleria's code is the template.

## Done — attribution: a year, and two switches

~~Read `DateTimeOriginal` for a year on the © line, plus `override_exif` and a
`year` switch.~~ **Shipped in 0.2.0** (2026-08-26): `internal/meta`'s
`resolveAttribution` + `[attribution]`'s `override_exif` / `year`. Spec and
rationale in `docs/DESIGN.md` §"Notes on specific sections"; behaviour summary
in `STATUS.md`.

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

## macOS delivery — a Quick Action, and a test machine that is elsewhere

**Moved out of "Not doing" on 2026-08-27, on a corrected fact.** This roadmap,
`docs/LINUX.md` and `platformNote` all said a Finder context-menu entry needs an
`.app` bundle. It does not: a Quick Action is a **`.workflow` bundle** — two
plists in a directory under `~/Library/Services/` — so the per-user, no-admin,
no-installer model this project is built on ports directly, with
`register_darwin.go` writing a directory where `register_windows.go` writes
registry keys. The parse/format core already cross-compiles to darwin from the
Linux box with no source changes (verified on the 0.7.0 tree).

Two things it costs, and one thing it is blocked on: the Win32 window cannot
come (Cocoa means cgo), so the product is copy-and-notify via `pbcopy` —
easier than the Linux equivalent, since a real pasteboard needs no `xclip`
ownership trick — with AppleScript dialogs as the middle option if the per-line
choice matters. Gatekeeper is the real distribution cost the day a stranger
downloads it. And there is **no Mac to test on and no `wine-check.sh`
equivalent to substitute for one**, which is what keeps it parked: unlike the
Windows half, every line would be written blind.

**Full write-up: `docs/MACOS.md`** — including the `document.wflow` template
that has to be built in Automator once, the Services-cache trap, and the
staging. Size: two days with a Mac in hand, plus the signing decision.
Candidate hardware noted there (an Intel MacBook Air in Em's possession),
parked for the future rather than pursued.

## Android delivery — a share target, and the biggest item here

**Raised 2026-08-27.** Share a photograph to the app from the gallery, get the
block, paste it into the caption field of the post you are already writing —
that is the shape, and the clipboard is the point (decided the same day, over
the more idiomatic-looking alternative of sharing the text onward, which means
leaving the post you are composing). Two more ways in: the launcher icon opens a
**SAF file picker**, so the app never asks for library access at all, and an
`ACTION_VIEW` filter puts it in "Open with" for a few lines of manifest. All
three converge on one screen that is the desktop window — a row per line, a
checkbox each, copy on open.

The whole module already compiles for `GOOS=android` with no source changes, and
`gomobile bind` keeps **one** parse contract by making the Go core an `.aar` the
Kotlin app calls (a Kotlin reimplementation is rejected: that contract is what
this project *is*, and AndroidX `ExifInterface` cannot do the XMP layering).
`save.go`'s lossless round-trip means the settings screen can hand TOML back and
forth through the Go side rather than inventing a second config format.

What would bite: **`ACCESS_MEDIA_LOCATION`** (Android 10+ redacts GPS from media
handed to an app without it, so the 🌐 line silently empties — and whether SAF is
exempt has to be checked on a device), upstream apps that strip metadata before
sharing (needs an explicit empty state, or this app gets the blame), and the
configuration story, which is the settings-editor problem in another toolkit.

Unlike macOS this is **not blocked on hardware** — SDK, NDK, Gradle and the
emulator all run on the Linux box, and the committed fixtures are the right
inputs to push at it. It is parked purely on size: a week to something worth
installing, against two days for macOS.

**Full write-up: `docs/ANDROID.md`** — including the three entry points, the
`gomobile bind` boundary, F-Droid vs Play, and the naming problem: with the
Linux CLI and Android both needing a non-"context" name, that is one family
decision to take with the iso3200.net naming, not two separate renamings.
First candidate on the table (2026-08-27): **`EmoXIF`**, emoji + EXIF — a
placeholder, but one that names the output rather than the mechanism, which is
the property `contextexif` lacks off Windows.

## Web delivery — no upload at all, and the cheapest reach

**Raised 2026-08-27**, from "could a web version read the metadata without
waiting for a big upload?" The answer is better than the question: **there is no
upload**. Everything this tool reads sits in the JPEG header before `SOS`, which
is 0.02%–1.95% of a real file — 27 KB of a 24 MB scan, measured across the
library — so a browser slices the first 128 KB off disk with `file.slice()` and
never reads, let alone transmits, the rest. A static page, no backend, nothing
to keep private because nothing is sent.

The core already compiles to WebAssembly unchanged (`GOOS=js GOARCH=wasm`):
3.56 MB raw, **0.98 MB gzipped**, cached once. That keeps one parse contract, on
the same reasoning that rejects a Kotlin rewrite in `ANDROID.md` — the JS EXIF
libraries read standard tags and none of them do the XMP AnalogExif layering.
The clipboard needs a user gesture, which is exactly 0.7.0's `copy_on_open =
false` path; settings live in `localStorage` as the same TOML, round-tripped
through `save.go`.

**Why it may reorder the other plans:** one static page reaches Mac, iPhone,
Android, Linux and Windows at once, and an installed PWA can register as an
Android **Web Share Target for files** — the central idea of `docs/ANDROID.md`
without the Kotlin app, the NDK or a store listing (Chromium/Android only, not
iOS Safari; needs a device to confirm). No library permission is involved, so
the `ACCESS_MEDIA_LOCATION` problem does not arise either. If that holds up, the
web version plausibly retires most of the Android plan and reaches iPhone users
the native plans never addressed.

**Full write-up: `docs/WEB.md`** — the measured header sizes, the wasm numbers,
the HEIC and upstream-stripping traps, and the staging. Stages 1–3 (a spike, the
read path, the screen) are a useful thing on their own; stage 4 is the one that
decides how much of Android is still worth building.

## Cross-repo — lens identification, now that the database exists

Cameras that write a numeric lens ID (Pentax, Minolta/Sony, Nikon) are read no
further than the number, on purpose: turning it into a name needs a per-maker
lookup table, the tables go stale with every lens released, and on this
library's own files they are wrong — exiftool reads a Cosina 19-35 as a "Sigma
30mm F1.4 DC HSM", Lightroom reads a Sigma 50-200 as a 70-200. **The
iso3200.net system/camera/lens database is where that belongs** (decided
2026-08-27); until it can answer, those photographs render no 🔭 line, which is
the correct answer rather than a gap. Cameras that write the lens as *text*
(Panasonic, Canon) are already read — see `internal/meta/makernote.go`, where
adding another such maker is a two-line change.

**As of 2026-11-29 the database answers**, in two layers that differ in the one
thing this app has always refused, the network. Neither is built here; kmd-exif
(`../kmdexr`) built both first and is the reference for each.

**Scope, decided 2026-12-01: ContextEXIF reads, it does not assign.** 0.10.0
and the unreleased first cut of 0.11.0 had the window settle what a photograph
left open — by the lenses the photographer owned, or by asking, with radio
buttons, typo suggestions and "Keep as written", and remembering every answer.
Neven: that is editing metadata, and other tools will do it — **Roll Data
Manager** (the Metadata Standard's writer, until now "roll CLI") first. What
stays here is reading what is inside, editing before copying, and a note when
the file disagrees with the collection. Anything that picks between readings
of a photograph, corrects a name, or remembers an answer belongs in those
tools, not on this list.

1. ~~**Lens IDs in the name index — offline.**~~ **Done in 0.10.0**, under
   `identify_gear` (on by default) rather than `canonical_names` as first
   planned. The reader and the narrowing are in `STATUS.md` §"Lens
   identification". The question this item left open — what one number
   standing for several lenses renders — was answered three times: on
   2026-11-29 the catalogue's default was named; on 2026-11-30 the collection
   or a question settled it; **since 2026-12-01 nothing does**: one lens left by
   the evidence is named, several leave the number unread.
2. ~~**Owned gear through `/my/api/` — network, and a key.**~~ **Done in 0.10.0**
   (lenses) **and 0.11.0** (cameras): the iso3200.net… dialog (a key, Log in,
   Sync now, Log out — kmd-exif's, ported) and the collection on disk
   (`internal/account`). Network only on Log in / Sync. Since 0.11.0 the
   collection is used for one thing: a note under the row of a camera or lens a
   person wrote that the collection doesn't have, naming the near neighbours
   owned (`catalogue.CheckCamera` / `CheckLens`; `docs/DESIGN.md` §"Collection
   notes"). The decisions it needed, as taken: the app may go online, opt-in
   (2026-11-29); the key lives in an owner-only file beside `config.toml` and
   gets there through a dialog of its own, the way kmd-exif does it, since the
   settings editor is coming anyway (2026-11-30). What is left of it:
   - **Mount packs** (Neven, 2026-11-29): at download or install, pick the
     mounts you shoot and fetch only their slice of the catalogue, so the data
     on disk is what you could use and the app connects only when it has to —
     in effect a cache, and a smaller one than the whole index compiled in.
     Needs an endpoint on the iso3200-geardb side first.
   - **`/my/api/` is reachable only from the home network** for now, behind the
     Admin allow list (`iso3200-geardb/CLAUDE.md`, open items). A public route
     is a decision in that repo; until it exists the dialog works at home only,
     and `CONTEXTEXIF_SERVER` points it elsewhere.
   - **An email for the © line** (asked 2026-12-02). Since 0.12.0 the © line
     takes the photographer's iso3200.net display name, but `/my/api/me/` has
     no email, so the line has none unless `config.toml` gives one. Wanted: an
     opt-in field on the profile ("show on photo credits"), returned by
     `/my/api/me/` and carried by geardb-names' `myapi.Me`. A change in
     iso3200-geardb first; here it is one field more in `Cache` and
     `nameTheOwner`.
   - ~~**The real server**~~ answered 0.10.0 on the Windows box (2026-12-01).
     The cameras route (0.11.0) is so far tested against the stand-ins only.
3. **Typos back to the catalogue — a proposal for iso3200-geardb, now Roll
   Data Manager's** (raised 2026-11-30). 0.10.0 corrected a typo in a lens name
   once on this computer, asking and keeping the answer in `spellings.json`;
   0.11.0 stopped (the scope decision above), and the correcting moves to Roll
   Data Manager, which can start from the `spellings.json` files 0.10.0 left
   behind. The catalogue already has the place these belong —
   `NameAlias`, whose docstring is about "absorbing spellings found in the wild"
   one at a time, from real data — but its sources are `import`, `merge` and
   `manual`, and `/my/api/` is read-only. What it would take, in that repo: a
   write endpoint for *proposed* aliases (key, text, kind, the record chosen),
   a new source such as `reported`, and a review step in the Admin before one
   goes live, because an alias is global and one person's "Pentx" must not
   rename a lens for everybody unchecked. Then the writer sends its
   corrections, opt-in — never "keep as written", which is about one person's
   files. Size: moderate, nearly all of it on the geardb side, and the decision
   is the owner's there.

   Aliases to add meanwhile, found 2026-11-30, for geardb:
   - **M.Zuiko primes.** A Micro Four Thirds body writes the M.Zuiko 45mm F1.8
     as `OLYMPUS M.45mm F1.8`, which resolves to nothing (and draws only an
     OM-mount AF 50mm as a suggestion), though the catalogue has the lens as
     "Olympus M.Zuiko Digital 45mm F1.8". The string comes from the *lens*, not
     the body — Neven: Panasonic bodies report it the same way — so one
     `import` alias per lens covers every body. Likely the whole `OLYMPUS
     M.<focal>mm F<n>` family.
   - **Four Thirds lenses are less tidy.** Neven recalls the E-1 labelling a
     Zuiko Digital as a bare spec, `7.0-14.0mm f/4`, where later bodies name
     it — so either the bodies map lens IDs to names internally, or the E-1
     doesn't read everything the lens reports. A Panasonic L1 in the fixtures
     writes `OLYMPUS DIGITAL 12-60mm Lens` (`lens-makernote-string.jpg`). The
     E-1's form needs no alias: it is a bare spec, which 0.10.0 matched on the
     camera's mount — and then asked between "Zuiko Digital 7–14mm F4 ED" and
     "Zuiko Digital SHG 7–14mm F4 ED".
     **Those are one lens catalogued twice** (Neven, 2026-11-30: there was only
     ever one 7-14mm, and it was always the SHG; the non-SHG ultra-wide is the
     9-18mm F4-5.6, a different lens). To fix in geardb: merge the non-SHG
     record into `olympus-zuiko-digital-shg-714mm-f4-ed`, leaving the dead name
     as a `merge` alias.

   Camera names that find no body, found 2026-12-01 while building the camera
   check, for geardb (Neven confirmed the XD) — they matter to the collection
   notes too, since a name that resolves to no body gets a note only when a
   close spelling is owned:
   - **`Minolta 7000`** resolves to nothing; the record is "Minolta 7000 AF"
     (`minolta-7000-af`). "7000" is how the body is usually written.
   - **`Minolta 7000i`** resolves to nothing; the record is "Minolta Dynax
     7000i", the European name. The Maxxum (US) and α-7700i (Japan) names are
     likely missing too, as aliases of the same record.
   - **`Minolta XD`** resolves to nothing. XD (Japan), XD-7 (Europe) and XD-11
     (US) are one body under three regional names, so these are aliases, not
     three cameras: today `minolta-xd-7` and `minolta-xd-11` are separate
     records, which want merging the way the Zuiko 7-14 does.

## Cross-repo — catalogue names (`canonical_names`)

The name half of that database arrived with `internal/catalogue`. It ships off,
because over `masterdata/testdata` it made no wrong match but did make some
captions worse, in the catalogue's own
spelling: `F4.5-5.6` → `1:4.5-5.6`, `Canon EOS 5D Mark II` → `Canon 5D Mark II`,
`1:3.5 80mm` → `1:3.5 f=80mm`. Those are catalogue names to tidy in geardb, along
with its same-mount duplicates. Whether it can then default to on is the open
question.

## Cross-repo — the shared metadata format

contextexif is the **reader** half of a format whose writer, Roll Data Manager, does
not exist yet. Two things are outstanding, and neither is tracked anywhere but
here:

- **Three keys used by this reader are not in the vault's `Metadata Standard.md`
  yet** — `Scanner software`, `Location`, and the film-side `FocalLength`. They
  need adding upstream so a future writer emits them and read/write stay in
  sync. Flagged in `config.default.toml` (header) and `docs/DESIGN.md` §"Notes on
  specific sections" + open question 1.
- **Roll Data Manager itself.** Out of scope for this repo, but it is the reason the key
  vocabulary here is constrained: do not invent a second format
  (`CLAUDE.md` §"The shared-format constraint").

## Engineering debt

- ~~A committed `testdata/` JPEG fixture exercising the full JPEG → XMP →
  render path inside `go test`.~~ **Done** (2026-08-26): `fixture_test.go` plus
  fourteen generated fixtures in `testdata/`. See `STATUS.md`.

- **Layer 4 of the parse contract is documented but not implemented.**
  `CLAUDE.md`, `README.md`, `docs/DESIGN.md` and `STATUS.md` all describe
  `ImageDescription` / `Xmp.dc.description` as a last-resort source used to
  avoid an empty camera line; no code reads either tag. Noticed 2026-08-27
  while surveying the new photographs — and they are an argument against
  building it as specified: the Sony writes `ImageDescription = "SONY DSC"` and
  the Dynax 7D writes `"KONICA MINOLTA DIGITAL CAMERA"`, so the layer would
  surface a camera line saying nothing at all. **Parked 2026-08-27** — resolve
  it later, either by building it with a junk filter or by striking it from the
  docs. Until then the four documents describe a reader that does not exist,
  which is the debt.

### Test data still wanted

**Decided 2026-08-27: the fields no camera writes get hand-authored test data
rather than a wait for the right photograph.** A lab's name, a place name, a
filter stack and the Metadata Standard key vocabulary itself are written by a tagging
tool, not by a camera — and Roll Data Manager, the tool that will write the last of
them, does not exist. `make_fixtures.go` grew a `setComments` field for that:
the photograph underneath a fixture is still real, and so is every other tag on
it, but its Comments block is written by hand. `roll-standard-vocabulary.jpg`
and `comments-sparse.jpg` are the first two, and they close items 3, 4 and 6
below along with the stacked-filter *rendering* of item 2.

The list as it stands; add each remaining one as a fixture with an assertion
naming the branch it covers:

1. ~~**A long exposure, 1 second or slower.**~~ **Done** (2026-08-27):
   `gps-long-exposure.jpg`, a 6-second Sony A55V frame, plus the 1-second
   `two-word-maker.jpg` on the branch boundary. Both render in the seconds
   notation (`6"`, `1"`) the branch gained at the same time.
2. **Stacked filters, as a real tagging tool writes them.** A hand-authored
   `Filter: Yellow K2 + ND8` renders correctly
   (`roll-standard-vocabulary.jpg`), but what remains unknown is what
   *ExifNotes* puts in `Filter(s) used` for two filters — a comma, a semicolon,
   something else — **Neven to check the app, 2026-08-28**. Note the filter
   section's `joiner = " + "` never fires: a
   joiner joins a section's *fields*, and that section has exactly one. So a
   stack renders exactly as the source wrote it, and normalising it would be a
   reader change, not a config one. Open question, needs one real two-filter
   photo to answer.
3. ~~**A lab-developed roll** with `Developed by` recorded.~~ **Done**
   (2026-08-27, hand-authored): the 🧪 line's first field renders in
   `roll-standard-vocabulary.jpg`, and alone — no dangling joiner — in
   `comments-sparse.jpg`.
4. ~~**A hand-tagged textual `Location`.**~~ **Done** (2026-08-27,
   hand-authored): "Verona, Italy" renders in both new fixtures, and beats the
   GPS coordinates when a file has each. The key is still one of the three not
   yet in the vault's Metadata Standard (above).
5. **A file with no Make/Model but an ImageDescription** — the layer-3 last
   resort, which exists only to avoid an empty camera line and is entirely
   untested.
6. ~~**A Metadata-Standard-vocabulary Comments block**~~ **Done** (2026-08-27,
   hand-authored): `roll-standard-vocabulary.jpg` carries the standard keys
   verbatim — the designed primary source, exercised for the first time. It
   also surfaced that `Push/Pull` was read and thrown away — **fixed in 0.5.0**,
   which gave it a line (`↕️: +2`) and, the half a config section cannot
   provide, a place in `canonicalFields`. The standard's other unrendered keys
   (`Process`, `Frame`, `Roll`, `Orientation`, `Notes`) are still dropped on
   purpose: no section asks for them.

Also untested at fixture level, though needing no photograph:
`enable_exif_fallback = false` and `show_author_copyright = false`.
- **The Windows box has no Go toolkit**, so delivery stays a cross-compiled
  `.exe`. `wine-check.sh` covers most of the gap; only real Explorer shell
  integration still needs a manual check there, and only when the registration
  changes. (`STATUS.md` §Open)

## Not doing

- **A native Linux window** — see the Linux section above. The CLI is the better
  fit for the platform, not a compromise.
- **A Finder Sync extension on macOS.** *That* one does need a real `.app`
  bundle, a containing app and signing, and it exists to badge files with sync
  state — not what this tool does. The Quick Action is the right primitive; see
  the macOS section above.
- ~~**In-app settings UI.**~~ **Reversed 2026-08-26** — Neven asked for a
  Settings button and a built-in editor. Moved up to its own section above.
- **Writing anything back to the image file.** Non-negotiable across every
  document here: contextexif is read-only.
