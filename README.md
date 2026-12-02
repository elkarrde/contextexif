# contextexif

A single Go binary for Windows: a right-click Explorer context-menu action on
`.jpg`/`.jpeg` files that reads a photo's film-photography metadata, formats it
as an emoji-labelled text block, and shows it in a small editable window that
auto-copies to the clipboard.

Nothing is ever written back to the image file. The window's checkboxes and edit
boxes only shape what lands on the clipboard — they do not touch the JPEG.

```
📷: Pentax MX
🔭: smc Pentax-M 20mm F4
🎞️: Kodak T-Max P3200
🧪: Rodinal 1+50 at 22°C
🔬: Plustek OpticFilm 8100
🌐: Verona, Italy
🎬: 1/125 · ƒ/7.1 · ISO 1600
© 2016 Default User · All rights reserved
```

## How it works

1. Select one JPEG in Explorer, right-click → **Copy image metadata**.
2. contextexif parses the file's metadata (see [Metadata sources](#metadata-sources)).
3. It renders the configured sections as an emoji-labelled block.
4. A small window opens with the block pre-filled and **already copied to the
   clipboard** — one line per row, each with a checkbox in front of it. Untick
   a line (the `©` line, say) to leave it out: it greys out and the clipboard
   updates on the spot. **Show unset** adds a row for every section this
   photograph had nothing for, ready to be typed into. Hover a line to see which
   section it is — the emoji are short, the tooltips are not. Edit any line if
   you like, press **Copy** to re-copy, `Esc` or close to exit.

   ContextEXIF shows what is in the photograph and lets you edit it before
   copying — it never decides what the photograph meant. If you are logged in
   to iso3200.net and a camera or lens someone wrote isn't in your collection,
   a note says so under that line (`⚠ This camera isn't in your iso3200.net
   collection (closest there: Pentax MV)`). The note is never copied; to
   correct the file itself, use Roll Data Manager.

   Set `copy_on_open = false` if you would rather nothing reached the clipboard
   until you press **Copy** — handy for reading a file's metadata without
   losing what you had copied.

The block is meant to be pasted straight into a caption, post, or notes field.

## Install

Download `contextexif-0.11.0-windows-amd64.zip`, unzip it, and double-click
**install.bat**.

That copies the app into your own user folder, adds the **Copy image metadata**
entry to the right-click menu for `.jpg`/`.jpeg` files only, and puts ContextEXIF
in the Start menu and in Settings → Apps. Everything is per-user — `HKCU` and
`%LOCALAPPDATA%` — so there is no installer and no admin rights. Once it has run
you can delete the unzipped folder: the app is installed to
`%LOCALAPPDATA%\Programs\ContextEXIF`, not left where you unzipped it.

If you would rather not run a `.bat` file, double-click `contextexif.exe`
instead. The first time it opens it asks whether to add the right-click entry,
and then lets you choose a photograph. Both do the same thing — the `.bat` is a
one-line wrapper around the exe's own `-install`.

### Uninstalling

Any one of:

- Start menu → **ContextEXIF** → **Uninstall ContextEXIF**
- Settings → Apps → Installed apps → **ContextEXIF** → Uninstall
- `uninstall.bat`, if you still have the unzipped folder

Your `config.toml` is kept, in `%APPDATA%\contextexif`, in case you install
again (and so are the answers you gave version 0.10.0's lens questions, if
any). If you logged in to
iso3200.net, the uninstaller asks whether you will be installing ContextEXIF
again: **Yes** keeps the key, so the next install is logged in; **No** (the
default) removes the key and the copy of your collection. An update never asks:
installing a new version over the old one uninstalls nothing.

### From a command line

```
contextexif.exe -install     install and register
contextexif.exe -uninstall   remove it all (settings are kept)
contextexif.exe -version     print the version
contextexif.exe -help        print usage
```

Flags are accepted in every style (`-install`, `--install`, `/install`).

A prebuilt, dependency-free binary ships at `dist/contextexif-0.11.0.exe`, and
`./package.sh` assembles the release zip from it.

## Metadata sources

Fields are filled in precedence order — first hit wins per field:

1. **XMP AnalogExif** — the preferred structured source. On scans the lens,
   scanner software, and developing temperature live here. Written by the
   [ExifNotes](https://github.com/exifnotes) app.
2. **Comments block** — a `Key: Value`-per-line block in
   `Exif.Photo.UserComment` (falling back to the Windows `XPComment` mirror).
   Both the Metadata Standard keys and ExifNotes' own labels are
   accepted here.
3. **Standard EXIF tags** — camera (`Make`+`Model`), lens (`LensModel`), and the
   exposure line (exposure time, aperture, EI, focal length), used only as a
   fallback and only when `enable_exif_fallback` is set. Where a camera wrote
   the lens name as text in its MakerNote (Panasonic, Canon) that is read too.
   Makers that write a numeric lens ID instead are decoded only through the
   iso3200.net catalogue (below) — never through an ExifTool-style lookup table,
   which misidentifies third-party lenses. No lens line is better than the wrong
   lens.
4. **ImageDescription / dc:description** — last resort, display only.

The iso3200.net catalogue is built into the binary, and with `identify_gear` (on
by default) it names the lens behind a lens ID. A Minolta or Sony A-mount body
writes its lens as a number: when the photograph's own focal length and aperture
leave one lens for it, the catalogue names it (`Minolta AF 50mm F1.7` where a
Sony SLT wrote only `50mm F1.7`, or a lens line where there was none). When they
leave several, the number stays unread: ContextEXIF doesn't guess, and doesn't
ask. A lens a person wrote is never replaced by a number, a typo or a vague name
(`18-70`) is shown as written, and nothing is ever written back to the file.
Picking between lenses and correcting names is what Roll Data Manager, the
writer of this format, is for.

Once you are logged in to iso3200.net (below), a camera or lens name *a person
wrote* — in XMP or the Comments block, or on a scan the body ExifNotes put in
Make and Model — is checked against your collection, and one you have never had
gets a note under its line, naming the closest you do have: a frame tagged
`Pentax MV1` by someone whose camera is an MV. Nothing changes, and the note is
not copied. A digital camera's own name, and the lens it reported, are never
checked.

With `canonical_names = true` (off by default), a camera, lens, film, filter,
scanner or developer name that fits exactly one catalogue record is also
respelled the catalogue's way.

### iso3200.net, and when the app goes online

Your lens and camera collection on iso3200.net is what the notes compare
against. Press **iso3200.net…**, make a key on the key page it opens, and paste
it in: the app checks it, then keeps the key and a copy of your lenses and
cameras beside `config.toml` (`iso3200.key`, `collection.json`), readable by you
only. **Log in and Sync now are the only times the app goes online** — opening a
photograph reads the copy on disk, so a window never waits on a connection. Log
out removes the key and the copy. (Version 0.10.0 also kept your answers to its
lens questions in `lenses.json` and `spellings.json`; 0.11.0 no longer reads
them, and leaves them where they are.) For now `/my/api/` answers from the home
network only; `CONTEXTEXIF_SERVER` points the app at another server.

If every field in a section is empty, the whole line is dropped — no blank lines,
no placeholder dashes.

## Configuration

Sections, emoji, field order, and joiners are all config-driven, not hardcoded.
The canonical configuration is `config.default.toml`, embedded into the binary,
so the app works standalone with zero setup.

The **Settings** button in the window creates that file for you: it writes the
documented default — comments and all — to `%APPDATA%\contextexif\config.toml`
and opens it in **Notepad**. (Not in whatever is associated with `.toml`:
nothing is, on a stock Windows, so the shell answers with the "How do you want
to open this file?" picker instead of an editor. Name a better one with
`settings_editor` — anything on `PATH` or a full path — and it is used instead.)
An existing config is never overwritten. Edit, save, and the next run picks it
up; no rebuild needed to change emoji, field lists, or separators.

Every `[[section]]` also takes `checked_by_default = false`, which renders its
line in the window with the box unticked — present when you want it, out of
every paste that does not. That is the setting the `©` line asked for: it ships
ticked, and is one edit away from not being.

The `🌐` line falls back to the JPEG's GPS coordinates when no place name was
recorded: `location_from_gps` in `[general]` renders them as `45.7746°N,
15.9943°E` (`"coords"`, the default), as an OpenStreetMap or Google Maps link
(`"osm"` / `"gmaps"`), or not at all (`"off"`). There is no reverse geocoding —
naming the place needs a network service, and this is one offline binary.

The `©` line has its own settings under `[attribution]`. It reads the JPEG's own
IFD0 `Artist` and `Copyright` tags, using `default_artist` / `default_copyright`
to fill whatever the file lacks; `override_exif = true` flips that round so the
configured values win instead. The year comes from `year`: `"capture"` (the
default) takes it from EXIF `DateTimeOriginal` — and leaves it out entirely when
the file has no readable date, rather than guessing — while `"current"` uses
today's year and `"none"` drops it.

`owner` says who *you* are. When a photograph names somebody else as its Artist,
none of the configured attribution is applied to it — your "All rights reserved"
does not belong on another photographer's frame, and that outranks
`override_exif`. Leave `owner` empty to skip the question entirely.

Nothing personal ships in the embedded config: `default_artist` and `owner` are
both empty there, and when both are, contextexif fills them at run time: from
the display name you set on iso3200.net if you are logged in, else from your
Windows account's own name, falling back to `Default User
<default_user@example.com>` when the account is called something like
`Administrator`. Put your name in `config.toml` to say it outright — a
configured name always wins. (A `config.toml` made by the Settings button of
0.6.x still holds the name that version shipped with; edit it, or delete it and
press Settings again.)

## Build

Module `codeberg.org/elkarrde/contextexif` (Go 1.22). `vendor/` is committed, so
builds are offline and the shipped binary is one self-contained file (pure Go,
no cgo).

```sh
GOPROXY=off go build ./...            # host build, offline from vendor/
GOPROXY=off go test ./...             # tests
go vet ./...

# the shipped binary — -H=windowsgui suppresses the console flash
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" -o contextexif.exe ./cmd/contextexif
```

The parse/format core is cross-platform; only registration, the window, and the
clipboard are Windows-specific (behind a `_windows.go` / `_other.go` build-tag
split). On non-Windows, the app prints the block to stdout so the core is
runnable during development.

## Testing the Windows build on Linux

`go test` covers the cross-platform core. The Windows-only half — the editable
window, the clipboard, the argv contract, and the HKCU registration — is covered
by `wine-check.sh`, which runs the real cross-compiled `.exe` under Wine:

```sh
./wine-check.sh            # run the checks
./wine-check.sh --setup    # assemble a usable Wine tree first, then run
```

It builds the `.exe`, opens the window, drives it with `xdotool`, reads the
clipboard back with `xclip`, and inspects the prefix's `user.reg` — 69 checks in
all, the iso3200.net dialog included, against a stand-in for `/my/api/` it starts
on `127.0.0.1`. The copied block is diffed against the **host** build's output, so the two
builds of the shared parse/format core cannot drift apart unnoticed.

Requirements: `xdotool`, `xclip`, `python3` (the stand-in server), an X display, and Wine **9 or newer**. Older
Wine fails before `main` with `bcryptprimitives.dll not found`, because Go 1.21+
needs `ProcessPrng` from it — that is a Wine version problem, not an app bug.
`--setup` builds a suitable tree from `wine-stable-amd64` plus the loader deb
(roughly 1.6 GB in `~/.cache/contextexif-wine`; override with `WINE_WORK`).

What this does **not** prove is that Explorer honours the registry keys — only
that the keys are correct. Real shell integration still needs a Windows box, but
only when the registration changes rather than on every code change.

## Status

v1-complete and verified on Windows (2026-07-08): parse/format core, HKCU
context-menu registration, and the Win32 editable window + clipboard are all
implemented and confirmed working on a real Windows box. See
[STATUS.md](STATUS.md) for the per-component breakdown and
[CHANGELOG.md](CHANGELOG.md) for the release history.

## Documentation

- [docs/DESIGN.md](docs/DESIGN.md) — the feature spec and the rationale behind
  every decision.
- [docs/ROADMAP.md](docs/ROADMAP.md) — everything considered and not built, in
  one place: the v2/v3 ideas, the deferred Linux CLI, and the open debt.
- [docs/LINUX.md](docs/LINUX.md) — the deferred Linux delivery plan (a CLI that
  copies via `xclip`, plus file-manager context-menu registration).
- [docs/examples.txt](docs/examples.txt) — real-world reference output.
- [CLAUDE.md](CLAUDE.md) — architecture notes for contributors.

## License

[MPL-2.0](LICENSE).
