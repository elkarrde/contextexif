# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project status: v1-complete and verified on Windows

The Go project builds for both host and Windows and is **v1-complete and verified on Windows**: the **parse/format core**, the **HKCU context-menu registration**, and the **Win32 editable window + clipboard** are all implemented behind the build-tag split, and both the registration and the editable window are confirmed working on a real Windows box (2026-07-08). See `STATUS.md` for the per-component breakdown. The numeric EXIF fallbacks (`resolveExifFallback` + `internal/meta/exifnum.go`), the HKCU registration (`internal/shellmenu/register_windows.go` + `keys.go`), and the window (`internal/ui/present_windows.go` + `win32_windows.go`) are all implemented. The window is captioned `<file> · ContextEXIF`, shows one row per rendered line (include checkbox + editable line, greyed out when unchecked, each with a tooltip naming its section), plus a hidden row per *unset* section that **Show unset** reveals, and carries a bottom-left `ContextEXIF <version> · Press Esc to exit.`. **0.7.1 is verified on the Windows box** (2026-08-28), and with it 0.7.0 — the bottom bar, the grey rows, the tooltips and the Notepad hand-off all confirmed under a real theme and a real Explorer launch. **0.8.0 adds the self-install** (`internal/setup`): `-install` copies the binary to `%LOCALAPPDATA%\Programs\ContextEXIF`, writes a per-user Settings → Apps entry and a Start-menu folder, and points every registration at that copy; a bare double-click offers to do all of it and then opens a file chooser. Verified under Wine (54 checks), **not yet on the Windows box**.

The design intent lives in the handoff docs under `docs/` — read them before changing behavior, as they cross-reference each other:

- `docs/DESIGN.md` — the feature spec and the *why* behind every decision (parse fallbacks, section rules, Windows invocation contract, open questions and their resolutions).
- `docs/ROADMAP.md` — the single index of everything deferred (v2/v3 features, the Linux CLI, the cross-repo format obligations, the open test-fixture debt). Check it before proposing or planning unbuilt work; the detailed rationale stays in the docs it points at.
- `docs/LINUX.md` — the *deferred* Linux delivery plan: a CLI that copies via `xclip` (not a port of the Win32 window), plus what a Thunar/Xfce and other file-manager context-menu entry would take. Parked, not scheduled; read it before answering "could this run on Linux?" again.
- `docs/examples.txt` — real-world reference output (Neven's actual usage), the informal variety the formatter standardizes.
- `docs/MACOS.md` — the *deferred* macOS delivery plan: a Finder **Quick Action**, which is a `.workflow` bundle (two plists in `~/Library/Services/`) and needs **no `.app`** and no admin, so the self-registering `-install` model ports directly; the window does not (Cocoa means cgo), so the product is `pbcopy` + a notification, with AppleScript dialogs as the middle option. Parked on one thing: there is no Mac to test on and no `wine-check.sh` equivalent to stand in for one. Read it before answering "could this run on a Mac?" — it *corrects* the claim this repo made until 2026-08-27, that a Finder entry needs an `.app`.
- `docs/ANDROID.md` — the *deferred* Android plan, and the largest deferred item in the repo: a **share target** (`ACTION_SEND` for `image/jpeg`) plus a launcher **SAF picker** and an "Open with" filter, all converging on one screen that mirrors the desktop window, with the **clipboard** as the point (paste into the caption of the post you are already writing). The module already compiles for `GOOS=android`; `gomobile bind` keeps one parse contract by making the core an `.aar` — a Kotlin reimplementation is rejected outright. Read it before answering "could this be an app?", and note the two traps that decide the design: `ACCESS_MEDIA_LOCATION` (Android 10+ redacts GPS, so the 🌐 line silently empties) and upstream apps that strip metadata before sharing.
- `docs/WEB.md` — the *deferred* web plan, and the cheapest reach of the four: **no upload at all**. Everything read sits in the JPEG header before `SOS` (0.02–1.95% of a real file; 27 KB of a 24 MB scan), so the browser slices the first 128 KB off disk and never reads the rest — a static page with no backend. The module already compiles to `GOOS=js GOARCH=wasm` (3.56 MB raw, 0.98 MB gzipped), keeping one parse contract. Read it before answering "could this be a web app?", and note the strategic point: an installed PWA can be an Android **Web Share Target for files**, which may retire most of `docs/ANDROID.md`.

`config.default.toml` stays at the repo root (not under `docs/`) because it is a live embedded source file, not just documentation: `embed.go` pulls it in via `go:embed`, which cannot reach a parent or sibling directory. It is the concrete section configuration — the exact keys, emoji, field lists, joiners, and `source`/`label_prefix`/`order` attributes here *are* the rendering behavior — decoded by `config.go` in the root package.

## What is being built

A single Go binary for **Windows only**: a right-click Explorer context-menu action on `.jpg`/`.jpeg` files that reads a photo's film-photography metadata, formats it as an emoji-labelled text block, and shows it in a small editable window that auto-copies to the clipboard.

End-to-end flow: Explorer invokes the exe with one JPEG path → parse metadata → render sections per config → show editable window (copies to clipboard **on open**, every line checked; each line has a checkbox that includes/excludes it — a toggle re-copies immediately — and an edit box for optional tweaks; "Copy" re-copies the checked, edited text). Nothing is ever written back to the image file.

The same binary installs itself: `-install` copies it to `%LOCALAPPDATA%\Programs\ContextEXIF`, writes the `HKCU` context-menu keys pointing at *that* copy, adds a per-user uninstall entry (Settings → Apps) and a Start-menu folder; `-uninstall` removes all of it and keeps the user's config. No installer, no admin. A launch with **no arguments** is a double-click rather than an Explorer invocation: it offers, once, to install, then opens a JPEG file chooser. `./package.sh` assembles the release zip — the exe, two one-line `.bat` wrappers, a plain-text README and the licence.

## Architecture that spans multiple files

**The parse contract (first hit wins, per field).** This is the core logic and lives split between `docs/DESIGN.md` §"Data source" and the section `fields` in the config:
1. **XMP AnalogExif** — the *preferred* structured source (`internal/meta/xmp.go`). ExifNotes writes a cleaner, richer copy of the film metadata to the XMP `AnalogExif` namespace, and on scans the **lens and scanner software live only here**. Read via `exifscalpel` `xmp.ReadProperties` (scalar props by namespace URI + local name): AnalogExif `FilmMaker`/`Film`/`FilmAlias`, `Developer`/`DeveloperDilution`/`DeveloperTemperature` (bare Celsius → `22.25°C`, via `analogExifTemperature`), `DevelopTime`, `ScannerMaker`/`Scanner`/`ScannerSoftware`, `Filter`, plus the lens from `aux:Lens` (preferred) / `MicrosoftPhoto:LensModel`. The developing temperature lives only here, never in the ExifNotes Comments block. It composes Film/Developer/Scanner with the *same* helpers as the Comments block (`composeFilm`/`composeDeveloper`/`composeScanner`) — only the source field names differ, and XMP values need no trailing-period cleanup.
2. The **Comments block** — a `Key: Value`-per-line block read from `Exif.Photo.UserComment` (primary), falling back to `Exif.Image.XPComment` (Windows mirror) if UserComment is absent/unreadable. This is the designed, structured source. Two vocabularies are accepted here (`internal/meta/exifnotes.go`, `normalizeComments`): the roll-CLI Metadata Standard keys pass through verbatim, and the **ExifNotes** app's labels are mapped onto them — because until roll CLI exists, ExifNotes is how the real library is tagged. The mapping aliases 1:1 keys (`Filter(s) used`→Filter, `Developing time`→Time, …), composes fields ExifNotes splits (`Film manufacturer`+`Film name`(+`Alias`)→Film; `Developer`+`Developer dilution`→Developer; `Scanner manufacturer`+`Scanner model`→Scanner), and strips the trailing-period artifact ExifNotes appends to every value. Standard keys win over the ExifNotes fill. Fills only fields XMP did not supply.
3. **Standard EXIF tags**, only when `enable_exif_fallback` and only for the few fields that map. Lens also comes from the two MakerNotes that hold a *name* rather than a numeric ID (`internal/meta/makernote.go`: Panasonic `0x0051`, Canon `0x0095`) — never from a lens-ID lookup table, which this repo deliberately does not have and should not gain: the tables misidentify third-party glass, and identification belongs to the iso3200.net camera/lens database. Camera is IFD0 `Make`+`Model` combined (`combineMakeModel`: brand prefixed only when the model doesn't already name it, so `Horizon`+`202`→`Horizon 202` but `PENTAX`+`PENTAX K-5` stays put); Lens→ExifIFD `LensModel` (only when neither XMP nor the Comments block supplied a lens — the XMP lens wins over this EXIF tag, which on scans is often stale); Exposure/Aperture/EI/FocalLength→ExposureTime/FNumber/ISOSpeedRatings/FocalLength, decoded from RATIONAL/SHORT and formatted to the hand-written style (`internal/meta/exifnum.go`: `1/125`, `ƒ/7.1`, `1600`, `180mm`).
4. `ImageDescription` / `Xmp.dc.description` as a last resort — display only, used only to avoid an empty camera line, never to populate film/lab/scanner. **Documented but not implemented**: no code reads either tag, and the real files argue against building it as specified (the Sony writes `SONY DSC`, the Dynax 7D `KONICA MINOLTA DIGITAL CAMERA`). Tracked in `docs/ROADMAP.md` §Engineering debt.

**Beside the parse contract:** the 🌐 line falls back to the GPS sub-IFD when no place name was recorded (`location_from_gps` = `coords`/`osm`/`gmaps`/`off`, `internal/meta/gps.go`) — no reverse geocoding, ever, since that needs a network service. The © line reads IFD0 `Artist`/`Copyright` plus `DateTimeOriginal` for its year, and `[attribution]`'s `owner` decides whether the configured attribution applies to a given photograph at all (`resolveAttribution`).

**Not every UserComment is a Comments block.** Panoramas in the library are stitched from several **Horizon 202** scans in Kolor Autopano or Microsoft ICE, and the stitcher writes its own report there (`Kolor stitching | 2 pictures | Size: … | Projection: Planar | …`) plus an `ImageDescription` of `Stitched Panorama`. `ParseCommentsBlock` finds no `Key: Value` lines it recognises and yields nothing, which is the correct outcome — `testdata/camera-bare-model.jpg` is one of these frames and asserts none of that text reaches the rendered block. Treat a foreign UserComment as absent, never as data.

**Config-driven sections, not hardcoded.** Sections are `[[section]]` tables in `config.default.toml`, embedded via `go:embed` and overridable at `%APPDATA%\contextexif\config.toml` (fall back to the embedded default if that file is absent — the app must work standalone with zero setup). Each section renders its present `fields` joined by its `joiner`, in `order`, and its `label` is its plain-words name for the window's tooltip (never printed). The `attribution` section is special: `source = "exif_standard"` means it reads IFD0 `Artist`/`Copyright` directly (independent of the Comments-block parse), with `[attribution]` defaults used only when the JPEG's own tags are empty.

**Missing-value rule (applied everywhere).** If *every* field in a section is empty, drop the whole line — no blank lines, no `Lab: —` placeholders. If *some* fields are present, render those and skip the rest with no dangling joiners.

**Windows invocation contract (easy to get wrong).** Detailed in `docs/DESIGN.md` §"Context menu / invocation rules":
- Register per-user under `HKCU\Software\Classes\SystemFileAssociations\<ext>\shell\<verb>\command` — this alone makes the verb absent on non-JPEG types.
- Set `MultiSelectModel = Document` so Explorer invokes the exe **once** with all selected paths as separate argv entries. The app must require exactly one: `len(os.Args) != 2` → show an error dialog ("Select exactly one JPEG.") and exit.
- Build/link with `-H=windowsgui` so there is no console flash.

## The shared-format constraint

contextexif is the **reader** half of a metadata format shared with a not-yet-built "roll CLI" **writer**. The format spec ("Metadata Standard.md") lives in an external vault (`Dev Docs/roll CLI/`), *not* in this repo — do not invent a second format. Some keys used here (`Scanner software`, `Location`, film-side `FocalLength`) are not yet in that standard; both `docs/DESIGN.md` and the config header flag them for adding upstream. Keep the reader aligned to that standard's key vocabulary.

## Versioning

`version` in `cmd/contextexif/main.go` is the single source — `-version` prints
it and the window footer shows it — and the `.exe` in `dist/` plus the README
line naming it are kept in step with it. The convention (stated in full at the
top of `CHANGELOG.md`): **bump the minor** for a significant, visible change —
the window layout or interaction, a feature added or removed, a change in how
metadata is parsed or rendered; **bump the patch** for a batch of bug fixes or
small tweaks that leave the shape of the app alone. Bump in the same commit as
the change, and open the matching `CHANGELOG.md` section.

## Scope discipline (v1 vs later)

`docs/DESIGN.md` and the config explicitly defer several ideas — do not build them for v1 unless asked:
- Filter-color emoji auto-detection (ND→⚫ etc.) — v2.
- `@EI` suffix on the film line — v2 (EI already appears on the exposure line).
- Per-copy separator choice (pick the joiner at copy time) — v2/v3; for now joiners are fixed per-section in config.

## Module, layout, and build

Module `codeberg.org/elkarrde/contextexif` (Go 1.22), a sibling of `exifscalpel` / `tidy-exif` / `lapis` and following their conventions: the shared metadata engine is `codeberg.org/elkarrde/exifscalpel` (its `jpeg` + `exif` + `xmp` packages), every `.go` file carries the `SPDX-License-Identifier: MPL-2.0` + Exhibit A header, and the project is **MPL-2.0**. The only other dependency is `golang.org/x/sys/windows` (pinned to v0.30.0 — the last release supporting Go 1.22; v0.31+ requires 1.23), used by the Windows registration (`.../registry`) and the editable window/clipboard (the windowing + clipboard entry points not wrapped by the package are bound via `LazyProc`); it is pure Go, so "no cgo, no run-time deps" still holds. `vendor/` is committed so builds are offline and the shipped binary stays one self-contained file.

```
docs/                        handoff docs: DESIGN.md (spec + rationale), ROADMAP.md (all deferred work),
                             LINUX.md + MACOS.md + ANDROID.md + WEB.md (deferred per-platform plans),
                             examples.txt (reference output)
config.default.toml          canonical config, embedded via embed.go — must stay at root for go:embed
config.go                    root pkg: Config/Section model + Load (override → OverridePath → embedded default)
account.go                   root pkg: AccountArtist — the OS account's name for the © line when the
                             config names nobody, with the generic account names filtered to a placeholder
save.go                      root pkg: writing config back — Seed (the commented default, what the
                             Settings button creates) and Save/Encode (a generated file; first save
                             moves a hand-written config to config.toml.bak — no comment round-tripping)
cmd/contextexif/main.go      entry: argv contract, install/uninstall/version dispatch, read→resolve→render→present
internal/meta/               parse contract: xmp.go (preferred XMP AnalogExif + lens source),
                             comments.go (Comments-block + UserComment/XPComment decode),
                             exifnotes.go (ExifNotes→canonical mapping + shared composers),
                             resolve.go (field precedence, EXIF fallback, attribution)
internal/render/             config-driven section renderer (pure; missing-value rule lives here).
                             Lines() returns every section, marking the ones it dropped as Unset —
                             that is what the window's "Show unset" rows are built from; Block() is
                             Lines() minus those, so the two cannot disagree
internal/shellmenu/          context-menu registration — keys.go (pure HKCU path/value builders, tested),
                             register_windows.go (real registry writes; InstallAt registers a *given*
                             path, Registered answers the first-run offer) / register_other.go (note)
internal/setup/              the app installing itself — setup.go (pure: uninstall-key path and values,
                             quoting, EstimatedSize, shortcut names; tested), setup_windows.go (copy the
                             exe into %LOCALAPPDATA%\Programs, write the Settings→Apps entry and the
                             Start-menu folder, Uninstall + RemoveSelf), shortcut_windows.go (.lnk via
                             IShellLink + IPersistFile COM), setup_other.go (ErrUnsupported)
packaging/                   what ships in the zip beside the exe: install.bat, uninstall.bat (one
                             `start` line each, no logic) and README.txt — CRLF via .gitattributes
package.sh                   builds the .exe and assembles dist/contextexif-<ver>-windows-amd64.zip
wine-check.sh                runs the shipped .exe under Wine on Linux: window, clipboard, argv, HKCU
                             keys, and the installed app (copy, shortcuts, uninstall entry)
fixture_test.go              end-to-end: testdata JPEG -> Resolve -> Block, vs .golden (go test . -update)
testdata/                    committed fixtures: real metadata, no photograph; make_fixtures.go regenerates
                             (testdata/originals/ is a gitignored staging area for full-size source photos)
internal/ui/                 the editable window — present_windows.go + win32_windows.go (real Win32 window,
                             clipboard, MessageBox) / present_other.go (stdout dev fallback)
```

The `_windows.go` / `_other.go` build-tag split (borrowed from `lapis/internal/timestamp`) is deliberate: the parse/format core is cross-platform, only registration + window + clipboard are Windows-specific. On non-Windows, `ui.Present` prints the block to stdout so the core is runnable during development.

```sh
GOPROXY=off go build ./...            # host build, offline from vendor/
GOPROXY=off go test ./...             # tests (config, render, comments parse, testdata fixtures)
GOPROXY=off go test . -update         # refresh testdata/*.golden after an intended format change
GOPROXY=off go run testdata/make_fixtures.go   # regenerate the fixture JPEGs (needs ../masterdata, and testdata/originals for the -local ones)
go vet ./...
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" -o contextexif.exe ./cmd/contextexif   # the shipped binary; -H=windowsgui = no console flash
./wine-check.sh                       # run the shipped .exe under Wine (54 checks); --setup assembles the Wine tree
```

**The Windows half is testable on Linux — use it before asking for a Windows round trip.** `wine-check.sh` runs the real `.exe` under Wine and asserts the window, clipboard, argv, and HKCU-registration contracts that `go test` cannot reach; it also diffs the copied block against the host build's output, so the two builds of the shared core cannot drift. It needs Wine **>= 9** (Go 1.21+ requires `ProcessPrng` from `bcryptprimitives.dll`; older Wine panics in `runtime.osinit()` before `main`, which looks like an app crash but is not), plus `xdotool`, `xclip`, and an X display. It does **not** prove Explorer honours the keys — only that they are correct; that one check still needs the Windows box.

Three things to know before touching the install, all of them Windows facts rather than choices:
- **The copy is what makes an uninstall entry safe.** Registering the verb at whatever path the exe sits at was fine until Windows started offering an Uninstall button; that button implies a path outliving the folder the user unzipped into. So `setup.Install` copies first and returns the installed path, and `shellmenu.InstallAt` (not `Install`) registers *that*. Anything new that records a path — a shortcut, a registry value — takes it from the same return, never from `os.Executable()`.
- **A running `.exe` cannot be overwritten or deleted, but it can be renamed.** That is why an upgrade renames the old copy to `.old` before writing (so `-install` works while a window is open), and why `-uninstall` cannot finish its own removal: when the *installed* exe is the one uninstalling — which both the Settings button and the Start-menu shortcut do — the directory delete goes to a detached `cmd.exe` (`RemoveSelf`), called after the last dialog and never before it, since the wait is racing whatever is still on screen. The wait is `ping`, not `timeout`: `timeout` reads the console, and a `-H=windowsgui` process has none.
- **A `.lnk` has no Win32 call behind it.** It is a COM object — `CLSID_ShellLink` configured through `IShellLinkW`, written through `IPersistFile::Save` — which is all `shortcut_windows.go` is. The vtable field order *is* the interface (they are indexes into a function table), so a missing entry calls the wrong method rather than failing to compile; keep them complete and in header order. `runtime.LockOSThread` is not optional: a COM apartment belongs to a thread.

Two behaviours to know before touching the window or the script, both learned the hard way:
- The bottom bar holds the version label and a grey hint (left) and three buttons (right): **Show unset**, **Settings**, **Copy**. The two labels read as one sentence — `ContextEXIF 0.7.1 · Press Esc to exit.` — and are *measured* (`textWidth`, filling `verW`/`hintW` in `measureFooter`) rather than given fixed column widths, which is what closed the gap that sat in the middle of the pair through 0.7.0. `Settings` calls the `func() error` `cmd` passes into `ui.Present` — `ui` knows nothing about the config beyond `settings_editor` — which seeds `config.toml` and opens it in Notepad (**not** the `.toml` association: on a stock Windows that is the app picker, not an editor); a failure there becomes a MessageBox naming the file's path, so the action always tells the user something. `wine-check.sh` clicks Copy at `(W-53, H-22)`, Settings at `(W-151, H-22)` and Show unset at `(W-249, H-22)` — one button-width plus `btnGap` apart.
- **Every row has a tooltip naming its section** (`label` in each `[[section]]`, read through `Section.LabelOrDefault`, carried as `render.Line.Label` → `ui.Line.Tooltip`). One comctl32 `tooltips_class32` control per window, with the checkbox and the edit of each row added as tools (`TTM_ADDTOOL`, `TTF_IDISHWND|TTF_SUBCLASS` — the control subclasses the tools and picks up their mouse messages, so `runMessageLoop` relays nothing). Two things to know: the `TOOLINFO` struct is deliberately the *short* form without `lpReserved` (`TTTOOLINFO_V2_SIZE` — a binary with no application manifest gets comctl32 v5, which rejects the v6 size), and the text pointer is kept by the control rather than copied, which is why each `row` holds its own `tip *uint16` alive.

- **The window copies what it shows.** Three rules, and they are the ones to preserve when touching `outputText`: an unchecked row is dropped; a *hidden* unset row is dropped whatever it holds (so "Hide unset" is an undo, not a way to leave something invisible on the clipboard); and a revealed unset row still holding nothing but its label (`🧪: `) is dropped even when ticked — the renderer's missing-value rule, applied to the window. With `copy_on_open = false` a checkbox toggle only *re*-copies: `copied` is what separates "keep the clipboard in step" from "start using it".
- **`copy_on_open` and `checked_by_default` are `*bool`.** A `config.toml` written before a key existed has no key, and for both of these an absent key must mean the documented default (on / checked), not Go's zero value — otherwise upgrading the app silently turns the auto-copy and the © line off. Read them through `CopiesOnOpen()` / `CheckedByDefault()`, never the field.
- **Nothing personal ships in `config.default.toml`.** `default_artist` and `owner` are empty there; `cmd`'s `nameTheOwner` fills *both* from `contextexif.AccountArtist()` when both are empty (they travel together, or an auto-detected name would claim copyright on a stranger's photograph). This is why the fixture tests configure their own identity via `testConfig` — an OS account name differs on every machine, and the goldens must not.
- `runMessageLoop` runs `IsDialogMessage` (added with the per-line checkboxes, which would otherwise be mouse-only), so Tab moves between rows and Space toggles a checkbox; Esc is still checked *before* it, or the dialog handling would swallow the key. `layoutChildren` owns all geometry (margin 8, rows 24 high with a 4px gap stacked from the top, checkbox column 20 wide, buttons 90×28 bottom-right), so the Copy button's centre is always `(W-53, H-22)` and the *i*-th **visible** row sits at `y = 8 + i*28` — hidden unset rows take no space, which is what keeps that arithmetic true for the script. The window sizes itself to its visible rows and refuses (`WM_GETMINMAXINFO`) to shrink below them — there is no scrolling; revealing or hiding unset rows resizes it by `28px` each, height only, so a window the user widened stays wide.
- `wine-check.sh` matches our windows by **class *and* caption** (`--all --class contextexif --name ContextEXIF`). Caption alone matches any window whose title ends in "ContextEXIF" — a terminal running this project, for one, which then silently receives every click the checks aim at the app. It also points both builds at one generated config (`$WORK/config.toml`, the shipped default with `default_artist` filled in), because the © line otherwise resolves to a different OS account name on each side and the host-vs-Wine diff fails for a reason that has nothing to do with the parse core.
- Wine publishes the X clipboard selection **lazily** and re-asserts ownership over anything you seed, so a read taken right after a copy can show stale data. Poll for the expected content instead of reading once. Likewise `user.reg` is written lazily — run `wineserver -k` before grepping it. The sharpest form of this, found while adding the `copy_on_open = false` checks (2026-08-27, confirmed against `WINEDEBUG=+clipboard` traces): when another X client owns the selection and the Wine window is **up**, a copy made from the window is kept inside Wine and only reaches X **when the process exits** — no amount of polling will see it, and moving focus away does not help either. The auto-copy path never hits this because that copy happens before the window is shown and is published straight away; so a check on a click-driven *first* copy has to close the app before reading. None of it is Windows behaviour — on Windows the copy lands immediately.

After bumping the `exifscalpel` version in `go.mod`, re-run `go mod tidy && go mod vendor` and commit `vendor/`.

## Output format

Each labelled line is `emoji + ": " + value` (`📷: Pentax MX`), the `docs/examples.txt` style (`internal/render.EmojiSep`). **Exception:** the attribution line is symbol style — `© Artist · Copyright`, no colon — because `©` is a copyright symbol, not a label; `docs/DESIGN.md` fixes that form. In `render`, the attribution section is detected by its `source = "exif_standard"` (`sepFor`). The joiner *between* a section's values is per-section in `config.default.toml` (middle dot by default).
