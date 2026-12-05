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

### Fixed

- **Uninstalling no longer flashes a console window** ("Pinging 127.0.0.1…",
  seen on Windows 11). The self-delete's `cmd.exe` was started with
  `CREATE_NO_WINDOW | DETACHED_PROCESS`; Windows ignores the first with the
  second, so `ping` got a visible console. Now `CREATE_NO_WINDOW` only.

## [0.12.0] — 2026-12-02

### Changed

- **The © line can name you as iso3200.net does.** When the settings file
  doesn't name you, the name comes from the display name on your iso3200.net
  profile if you are logged in, and only then from the Windows account. A
  display name you haven't set reaches the app as your username, which is a
  handle, not a name, so it is skipped. A collection fetched before 0.12.0 kept
  no username to compare against, so press **Sync now** once. Logging in
  through the dialog renames the line on the spot. The name only: the API
  carries no email.
- **The placeholder is `Default User <default_user@example.com>`** (was
  `ContextEXIF User`), for when nothing else names anybody. `example.com` is a
  reserved domain, so the address reaches nobody.
- **No real person in the tests or the docs.** The fixture tests' identity and
  every example are now `Default User`. Names still in `testdata/` are the
  fixture photographs' own Artist tags. A `config.toml` that the Settings button
  of 0.6.x created still holds the name that version shipped with. The app
  never edits a settings file, so change it by hand, or delete it and press
  Settings again.

## [0.11.0] — 2026-12-01

ContextEXIF reads; it does not decide. 0.10.0 let the window settle what a
photograph left open — by the lenses you own, or by asking — and remember every
answer. That is assigning metadata, and it moves to the tools that write it:
**Roll Data Manager** (the Metadata Standard's writer, until now "roll CLI")
first. What stays is what the app was for: show what is inside, edit before
copying. The collection now only tells you when a photograph disagrees with it.

### Added

- **A note when a photograph names gear you don't have.** Once logged in, a
  camera or lens name a person wrote that isn't in your iso3200.net collection
  gets one line under its row: `⚠ This camera isn't in your iso3200.net
  collection (closest there: Pentax MV). Roll Data Manager can correct the
  file.` The case that asked for it: a frame tagged "Pentax MV" by someone who
  has only ever had an MV1. The note is never copied and changes nothing; its
  tooltip says where to correct the file, or to add the gear on iso3200.net if
  the collection is what's wrong. "Closest there" names up to three owned
  near neighbours — the same maker, a shared mount, model names equal or a
  short suffix apart (MV and MV1, KX and K-x, FTb and FTbn), never a number
  grown into another (EOS 3 and EOS 30).

  *Whose name it is* matters: a digital camera's own Make and Model, and the
  lens it reported, are never checked. A camera or lens from the XMP or the
  Comments block is a person's, and so is Make and Model on a **film frame** (a
  film, developer, lab or scanner on record) — ExifNotes puts the body there
  and nowhere else. On a film frame only film bodies count, so a scan tagged
  "Pentax K-x" (a digital body) gets a note naming the film KX.

- **Log in and Sync now fetch your cameras** from `/my/api/cameras/`, beside the
  lenses (two requests a sync, plus the key check). The dialog counts both. A
  collection fetched by 0.10.0 has no cameras, and the dialog says to Sync.

### Removed

- **The window's questions.** No radio buttons under the 🔭 row, no typo
  suggestions, no **Keep as written**, and nothing settled by the lenses you
  own. A lens ID the photograph's own evidence leaves to one lens is still
  named; one it leaves to several is left unread (no lens line), where 0.10.0
  asked or picked the one you own. A vague name (`18-70`) and a typo are shown
  as written.
- **Remembered answers.** `lenses.json` and `spellings.json` are no longer read
  or written. They are left where they are, with your settings: they are yours,
  and Roll Data Manager could start from them.

### Changed

- **geardb-names v0.5.0**, and the embedded catalogue refreshed to 2026-12-01:
  the Pentax MV1 is its own record (it used to resolve to nothing), the Sigma
  fp2 and lens IDs 24/26721 and 66 are new, and unreleased gear is gone.
- "roll CLI" is now **Roll Data Manager** throughout the docs and comments.

## [0.10.0] — 2026-12-01

The release where the iso3200.net catalogue starts *identifying* lenses rather
than only spelling them, and the first time the app may go online — opt-in, to
iso3200.net only, and only when you press the button for it. It was held back
twice before it shipped, first to take the A-mount lens IDs and then the
collection and the questions, since the three are one feature.

### Added

- **A lens the photograph leaves open is identified** (`identify_gear`, on by
  default). Two ways a photograph can leave it open:

  - **A lens ID.** A Minolta, Konica Minolta or Sony A-mount body writes the lens
    as a number in its MakerNote, and until now that number was not read: a
    Dynax 7D frame had no 🔭 line at all, and a Sony SLT showed only its own
    short form, `50mm F1.7`. The catalogue carries which lenses report which
    number, so the app looks it up there — never in an ExifTool-style table,
    which misnames third-party glass. One number can mean several lenses (25551
    is a Minolta 70-210mm F4 *and* three Sigmas), so the candidates are narrowed
    by the photograph itself: LensInfo where a body writes it, then this frame's
    focal length and widest aperture.
  - **A vague name.** "18-70" on an A55 is a Konica Minolta DT 18-70mm or a
    Sony. A name that is nothing but a spec is matched against the lenses of the
    camera's mount; a name the catalogue reads as several lenses is taken as it
    reads it.

  What the photograph cannot settle, the lenses you own do: if exactly one of
  the candidates is in your iso3200.net collection, or is one you picked before,
  that is the lens. If none is, or several are, **the window asks** — a radio
  button per lens under the 🔭 row, nothing selected and nothing copied until
  you pick. A pick fills the row, copies it, and is remembered as a lens you
  own, so the next photograph asking the same question is settled without
  asking.

  A lens a person wrote is never replaced by a number, though a vague one is
  replaced by the one lens your collection confirms.

- **Typos in lens names are corrected once and stay corrected.** A name a
  person wrote that the catalogue doesn't know but can suggest spellings for
  (`smc Pentx-M 28mm F2.8`) is asked about: the suggestions that fit the
  camera's mount, the closest first, and **Keep as written** last. Either answer
  is kept in `spellings.json` under the name and the camera's mount (`50mm
  F1.7` is a different lens on a Minolta and on a Pentax), so the same typo is
  fixed without asking next time, and a correct name the catalogue simply lacks
  is never asked about again. A question about a vague name offers Keep as
  written too, and remembers its answer the same way, which also settles a
  vague name when you own both lenses it could be. Suggestions are fuzzy, so
  owning one only puts it first; and they are for names a person wrote — a
  camera's own spelling (`LEICA DG SUMMILUX 25/F1.4`) is the maker's, not a
  typo. Nothing in the image file changes: the correction is in what is shown
  and copied. A camera's own string is
  replaced only when the two agree on focal length and aperture. The number is
  read only from a body the catalogue knows on that mount, so a Sony compact
  writing the same tag gets nothing; Pentax and Nikon numbers stay unread, as
  the catalogue has no system for them yet. Over every test photograph (70) the
  lens IDs change exactly the six A-mount frames, the lens line only, and agree
  with kmd-exif on each.

- **The iso3200.net… button**, the fourth in the bottom bar. Its dialog takes a
  key made on iso3200.net's key page, checks it, and keeps it on this computer
  with a copy of your lenses; Sync now fetches them again, Log out removes both.
  **This is the only time the app goes online** — opening a photograph reads the
  copy on disk, so a window never waits on a connection or fails without one.
  The key, the collection and your answers live beside `config.toml`, as
  `iso3200.key`, `collection.json`, `lenses.json` and `spellings.json`, readable
  by you only; logging out removes the first two.
  Closing the dialog reads the photograph again, so a question your collection
  answers goes away. `/my/api/` is reachable from the home network only for
  now; `CONTEXTEXIF_SERVER` points the app at another server.

- **`canonical_names`, off by default** — spells camera, lens, film, filter,
  scanner and developer names the way the iso3200.net catalogue does: `NIKON D800`
  becomes `Nikon D800`. Spelling only: identifying a lens is `identify_gear`. A
  name only changes when it lands on exactly one record; an ambiguous or unknown
  one stays as written. The catalogue exports ranges with a hyphen; this app
  shows them with an en dash.

  Off because the catalogue's spelling is not always the better caption
  (`F4.5-5.6` can become `1:4.5-5.6`). A run with it on takes about 0.1 s longer.


- **Uninstalling asks what to do with the iso3200.net key** — when one is
  saved: *Will you be installing ContextEXIF again?* **Yes** keeps the key and
  the copy of the collection, so the next install is logged in; **No**, the
  default button, removes both, as Log out does. `-uninstall-quiet` asks
  nothing and removes them. The settings and the answers given in the window
  stay either way. An update needs none of this: installing over the old copy
  is not an uninstall, and the key lives in `%APPDATA%\contextexif`, outside the
  install folder.

- **The embedded catalogue is refreshed** to the 2026-11-29 release, with
  `geardb-names` v0.4.0: the lens-ID rows, and the `/my/api/` client behind the
  iso3200.net dialog.

- **The zip's `README.txt` now says to unblock the download first** — right-click
  the `.zip` → Properties → Unblock, *before* extracting.

  Windows marks anything that came from the internet and passes that mark to
  whatever is extracted from a marked `.zip`. contextexif is not signed by a
  certificate authority, so on a marked copy Windows shows the full-screen blue
  "Windows protected your PC" and hides **Run anyway** behind a **More info**
  link most people never click. Unblocking the zip clears the mark before it
  spreads, and nothing warns about anything — which is a better instruction than
  "click through the scary dialog".

  It went unnoticed until 0.9.1 shipped because every copy tested so far was
  *copied* to the Windows box rather than downloaded, and a copied file carries
  no mark. The first person to download a release is the first person to see it.

### Changed

- **The window is 700 pixels wide by default** (was 620), to fit the fourth
  button beside the version and the Esc hint.

- **The binary is bigger: 12.3 MB, from 3.8 MB in 0.9.1.** The embedded
  catalogue is about 1.6 MB of it; most of the rest is Go's HTTPS stack, which
  the iso3200.net sign-in needs. Still one self-contained file.

### Fixed

- **A Make that glues its company words together is cleaned up.** An Olympus
  Optical-era body such as the E-1 writes `OLYMPUS OPTICAL CO.,LTD`, and the
  📷 line read `OLYMPUS CO.,LTD E-1`: the corporate words were dropped only when
  spaces separated them. Commas now separate words too, so it reads `OLYMPUS
  E-1` — which also lets the catalogue recognise the body, and with it the
  mount that a lens like `7.0-14.0mm f/4` is looked up on. And Samsung's
  `SAMSUNG TECHWIN CO.,LTD` reads `SAMSUNG`: Techwin was the camera division,
  a corporate name people don't know the cameras by.

- **The docs no longer claim Explorer hands the app a whole selection.**
  `MultiSelectModel = Document` does not batch: tested on real Windows
  (2026-09-24), selecting 2–15 JPEGs launches one process per file, each with
  one path — so a multi-selection opens one window per photograph, not the
  "Select exactly one JPEG." dialog — and from 16 files up the verb is not
  shown at all. No behaviour changed; `docs/DESIGN.md` §"Context menu /
  invocation rules" and the comments in `internal/shellmenu` now say what
  Windows actually does. The argv check stays as a guard for command-line use.


## [0.9.1] — 2026-08-28

### Changed

- **`make_icon.go` finds the icons itself**, globbing `docs/icon*.png` and
  ordering them by size rather than working from a hardcoded list. Adding a size
  is now dropping the file in and re-running it.

  The ordering has to happen here, not at the call site: a glob comes back in
  lexical order, where `icon256x256.png` sorts *before* `icon32x32.png`. And two
  files of the same size is now an error rather than something Windows resolves
  by picking one and not saying which.

  Checked against synthetic 48 and 256 artwork: the four-size icon links and
  reads back out of the `.exe` at the right sizes — 256 included, which is the
  one most likely to break, since an icon directory encodes it as a zero byte.

## [0.9.0] — 2026-08-28

The app has a face. Neven drew a film frame with the sprockets top and bottom
and glyphs where the image would be — it says "film" and "text" at once, which
is the whole app — and this release is the plumbing that gets it into the
binary.

### Added

- **An application icon**, at 16x16 and 32x32. Nothing had to be re-registered
  for it: `iconValue` has pointed the context-menu entry at `<exe>,0` — the
  exe's first icon resource — since the beginning, and 0.8.0 pointed the
  uninstall entry's `DisplayIcon` and both Start-menu shortcuts at the same
  place. The resource appearing is the only change; Explorer, Settings → Apps
  and the Start menu all pick it up at once.

- **A version resource**, so the .exe's Properties → Details tab is filled in —
  product name, description, company, copyright, and a file version read from
  `main.go` rather than typed twice. This matters more since 0.8.0 than it would
  have before: the app now appears in a list of installed programs, and a blank
  Details tab there reads like something that arrived by accident.

- **`cmd/contextexif/make_icon.go`** — a build-tag-`ignore` generator that
  writes `icon.syso` itself, following the `testdata/make_fixtures.go`
  precedent. Go can only embed a Windows resource as a `.syso` COFF object
  beside the main package and has no way to make one, which normally means
  taking on `goversioninfo` or `rsrc`. This repo has two dependencies and means
  to keep it that way — and a committed `.syso` produced by a tool nobody has
  installed is an opaque blob: you cannot see what is in it, change the icon, or
  re-cut it after a version bump without first going and finding the tool. So it
  is written here, from formats that have not changed since the 1990s, in about
  250 lines with no dependency at all.

  `-check <exe>` reads the resources back out of a linked binary, which is how
  the round trip is verified without a Windows box. It earned its keep
  immediately: **Go's linker does not resolve `.rsrc` relocations the general
  way.** For a resource section it writes `section RVA + addend` and never looks
  at the relocation's symbol (`cmd/link/internal/ld/pe.go`, `addpersrc`), so the
  blob's offset has to be sitting in `OffsetToData` already. Get that wrong — as
  the first cut did — and everything still links, the `.exe` still runs, and
  every resource points at the top of the section. Explorer answers that with a
  blank icon and no error.

- Six `wine-check.sh` checks (60 now): the three resource types are present,
  both icon images are non-empty, the version block parses in a reader that is
  not ours (exiftool, which is what caught the relocation bug), and it names the
  same version `main.go` does.

### Known

- Only 16x16 and 32x32 ship. Windows also asks for 48 (Large icons) and 256
  (Extra large, and the Start-menu tile) and upscales the 32 when they are
  missing, which is visibly soft. The generator takes any number of sizes, so
  this is waiting on artwork and nothing else — see `docs/ROADMAP.md`.

## [0.8.0] — 2026-08-28

The app installs itself. Until now "installing" meant finding a command prompt
and typing `contextexif.exe -install`, which is a reasonable thing to ask of the
person who wrote it and of nobody else. 0.8.0 makes it something Windows knows
about: a copy of the binary in a stable place, an entry in Settings → Apps with
a working Uninstall button, a Start-menu folder, and a first launch that offers
to do all of it.

### Added

- **`-install` installs the app rather than just registering a verb.** It copies
  the running binary to `%LOCALAPPDATA%\Programs\ContextEXIF` and points the
  context-menu entry, the shortcuts and the uninstall command at *that* copy.

  This is the change everything else here rests on. The old registration wrote
  whatever path the exe happened to sit at, which was fine while that path was
  the user's own choice — but the moment Windows offers an Uninstall button, the
  path has to outlive the download folder somebody unzipped into and will delete
  next week. A verb pointing at a deleted exe is a worse outcome than no verb.
  `%LOCALAPPDATA%\Programs` is where per-user installs go by convention, so the
  downloaded zip is now genuinely disposable. Re-running `-install` is an upgrade
  in place — including while an older copy is still open, since a running `.exe`
  on Windows cannot be overwritten but can be renamed out of the way.

- **An uninstall entry in Settings → Apps**, under `HKCU\…\CurrentVersion\Uninstall`
  — the per-user half of that list, so still no installer and no admin. It
  carries the name, version, publisher, size, install location and icon, and both
  an `UninstallString` and a `QuietUninstallString`; `NoModify`/`NoRepair`
  suppress the two buttons there is nothing behind.

- **A Start-menu folder** holding `ContextEXIF` (which opens the file chooser)
  and `Uninstall ContextEXIF`. A `.lnk` has no Win32 call behind it — it is a COM
  object written through `IShellLink` and `IPersistFile` — which is
  `internal/setup/shortcut_windows.go` and the reason that file exists at all.

- **Double-clicking the exe now does something.** It used to be an argv error:
  the app required exactly one path and a bare launch had none. It now offers,
  once, to add itself to the right-click menu — and then opens the standard Open
  dialog, because someone who opened the app wants to read a photograph either
  way. The offer stops being made as soon as the verb is registered, and either
  answer leads to the chooser.

  This is the whole point of the release. Someone who has never opened a command
  prompt can now unzip, double-click, say Yes, and have the feature the app
  exists for — without having to discover that a `.bat` file is the way in.

- **`-uninstall` removes all of it**: the verb, the Start-menu folder, the
  Settings entry and the installed binary. The user's `config.toml` is
  deliberately kept, and the message says so. When Windows runs the *installed*
  exe to uninstall itself — which both the Settings button and the Start-menu
  shortcut do — the last step is handed to a detached `cmd.exe` that waits for
  this process to exit, since a running image cannot delete itself.

- **`-uninstall-quiet`**, the verb behind `QuietUninstallString`: the same work
  with no dialogs, including on failure. It is a separate verb rather than a flag
  because the flag dispatch takes a single token.

- **A release zip** — `./package.sh` builds `contextexif-<version>-windows-amd64.zip`
  holding the exe, `install.bat`, `uninstall.bat`, a `README.txt` written for
  whoever unzipped it, and the licence. The two `.bat` files are one `start` line
  each and contain no logic: every step of the install lives in the binary, which
  is what keeps the `.bat`, the first-run offer and the Settings entry from ever
  disagreeing about what "installed" means.

- Sixteen `wine-check.sh` checks (54 now), in two places: the bare-launch flow
  (offer → confirmation → chooser, that a cancelled chooser exits 0, that the
  offer registers the verb, and that it is not asked a second time) and a new
  section 8 covering the installed copy, that the verb command names it, both
  `.lnk` files (verified by their shell-link header, so a truncated shortcut
  cannot pass), the uninstall entry's required values, and that uninstalling
  removes every one of them while keeping the settings file.

### Changed

- `shellmenu.Install` gained `InstallAt(exe)` — registration at a given path
  rather than at `os.Executable()` — and `Registered()`, which is what the
  first-run offer asks before offering.

## [0.7.1] — 2026-08-27

Two small things about *reading* the window rather than using it — the emoji
column now says what it means, and the bottom-left reads as one sentence — plus
the four platform plans written since 0.7.0.

### Fixed

- **The macOS line in `-install`'s platform note was wrong.** It said a Finder
  Quick Action needs an `.app` bundle. It does not: a Quick Action is a
  `.workflow` bundle — two plists in a directory under `~/Library/Services/` —
  needing no app and no admin. The same claim was repeated in `docs/ROADMAP.md`
  and `docs/LINUX.md`, and it is why macOS sat under "Not doing" rather than in
  a plan of its own. Corrected in all three.

### Added

- **A tooltip on every line**, naming its section in plain words: hovering
  `🔬: Plustek OpticFilm 8200i` says "Scanner — model and software". The emoji
  are the output's whole point and are not going anywhere, but a column of ten
  of them only reads to whoever chose them — and a revealed **unset** row, which
  is an emoji and an empty box, gave nothing away at all. That row is the one
  this was really added for.

- **`label` on every `[[section]]`** — the plain-words name the tooltip shows,
  configurable like everything else about a section. A `config.toml` written
  before the key existed falls back to the section's own field names
  ("Developed by · Developer · Temperature · Time"), which says what the line
  holds rather than nothing.

- Three `wine-check.sh` checks (38 now): a tooltip appears over a line, it
  differs from line to line (its *width* is measured — the text cannot be read
  from outside the app, but one label shown on every row would be the same size
  everywhere), and it goes when the pointer leaves.

### Changed

- **The bottom-left is one sentence again.** "Esc to close" sat in a column of
  its own, a fixed 130px from the version label with a gap in the middle of the
  pair. It now reads `ContextEXIF 0.7.1 · Press Esc to exit.`, separated by the
  same middle dot the window caption uses between the file name and the app
  name, and both labels are measured to their own text rather than given a
  column wide enough for the longest string anyone might reach.

- **`docs/WEB.md`** — the deferred web plan, and the answer to "could it read
  the metadata without waiting for an upload?": there is no upload. The measured
  numbers are in it — every JPEG header in the library is 0.02–1.95% of its
  file, 27 KB of the largest 24 MB scan — so a 128 KB `file.slice()` covers
  everything and the rest is never read. Also records that the module already
  compiles to WebAssembly unchanged (3.56 MB raw, 0.98 MB gzipped), that the
  clipboard's user-gesture requirement is exactly 0.7.0's `copy_on_open = false`
  path, and the strategic point: an installed PWA can be an Android Web Share
  Target for files, which may retire most of `docs/ANDROID.md`.

- A first **name candidate** for the platforms where `contextexif` describes
  nothing: **`EmoXIF`** (emoji + EXIF), recorded in `docs/ANDROID.md` §"The
  name" with why the instinct is right — it names the output, not the mechanism
  — and the two things to weigh before it is settled. A placeholder, not a
  decision.

- **`docs/ANDROID.md`** — the deferred Android plan: a share target plus a
  launcher SAF picker and "Open with", all converging on the desktop window's
  screen, with the clipboard as the point. Records what is already true (the
  module compiles for `GOOS=android` unchanged), the `gomobile bind` boundary
  that keeps one parse contract, the two traps that decide the design
  (`ACCESS_MEDIA_LOCATION` redacting GPS, and upstream apps stripping metadata
  before they share), and the naming problem it shares with the Linux CLI. It is
  the largest deferred item in the repo, and the only one not blocked on
  hardware.

- **`docs/MACOS.md`** — the deferred macOS delivery plan, alongside
  `docs/LINUX.md`: what already cross-compiles (all of it — verified
  `GOOS=darwin` on this tree, no source changes), how the self-registering
  installer ports to a Quick Action, the three options for what replaces the
  Win32 window, Gatekeeper as the real distribution cost, and the one thing it
  is blocked on — no Mac to test on, and no `wine-check.sh` equivalent to stand
  in for one. macOS moves out of `docs/ROADMAP.md` §"Not doing" into a section
  of its own; a Finder Sync extension stays not-doing, since *that* really does
  need an `.app`.

## [0.7.0] — 2026-08-27

Everything in this release came out of using 0.6.0 on Windows for a day. It is
mostly window work — what the window shows, what it copies, and when — plus the
end of one embarrassment: the shipped configuration no longer carries its
author's name.

### Added

- **Lines the photograph never had.** A **Show unset** button reveals a row for
  every section the missing-value rule dropped — the lab, the filter, a place
  name — each holding just its label (`🧪: `) and waiting to be typed into.
  Until now those sections were simply invisible, and adding one by hand meant
  editing another line and hoping. Two rules keep them honest, both of them the
  window copying what it shows: a row still holding nothing but its label is
  dropped even when ticked, and **Hide unset** takes what was typed off the
  clipboard along with the row. Section granularity, not field: a line is one
  section, so a partly-filled lab line still cannot be split apart.

- **`copy_on_open`** in `[general]`. On (the default) is what the app has always
  done: the block reaches the clipboard the moment the window appears. Off means
  nothing is copied until you ask — the Copy button, or a checkbox toggle once
  something has been copied — so the window can be used to *read* a photograph's
  metadata without losing whatever the clipboard was holding.

- **`checked_by_default`** on any `[[section]]`, and set on the © line where it
  was asked for. `false` renders the line in the window with its box unticked:
  present when you want it, one click away, out of every paste that does not.

- **`settings_editor`** in `[general]`, and Notepad as the fallback. See below.

- **An "Esc to close" hint**, grey, beside the version label — the window has
  always closed on Esc, and nothing said so.

- **`AccountArtist`** (`account.go`): the OS account's display name, with the
  generic ones (`User`, `Administrator`, `Owner`, `Default`, …) filtered out in
  favour of the placeholder `ContextEXIF User`. A name that belongs to nobody is
  worse on a copyright line than an obvious placeholder.

- Ten `wine-check.sh` checks (35 now): the Show unset geometry and its two
  drop rules, Hide unset shrinking the window back and taking the typed line off
  the clipboard with it, and the whole `copy_on_open = false` story — nothing on
  open, nothing on a toggle, and Copy still copying what is ticked.

### Changed

- **Settings opens Notepad, not the file-type association.** Clicking Settings
  on a stock Windows box produced the "How do you want to open this file?" app
  picker, because nothing is registered for `.toml` — a settings button that
  answers with a puzzle. It now runs Notepad, which is on every Windows install;
  `settings_editor = "code"` (or a full path) names something better, and a typo
  there falls back to Notepad rather than locking you out of the file that holds
  the setting.

- **The shipped `config.default.toml` names nobody.** `default_artist` and
  `owner` ship empty; when both are, `cmd` fills them from the OS account at run
  time. The config is embedded in every copy of the binary, and one
  photographer's name has no business in another photographer's default output.
  The two fill in together on purpose: an auto-detected artist with no owner set
  would let your copyright notice attach itself to a photograph somebody else
  took. **If you were relying on the embedded defaults, click Settings and put
  your name in `config.toml`** — a configured name always wins over the account.

- **An unchecked line is greyed out** (`WM_CTLCOLOREDIT` in the system's grey
  text colour), so what is and is not going to the clipboard is visible without
  reading the checkbox column.

- The window is 620px wide by default, up from 560: the bottom bar now holds
  three buttons, the version label and the hint.

- `ui.Present` takes a `ui.Request` rather than six positional arguments, and
  `render.Lines` — the section-aware form of `Block`, which is now written in
  terms of it — is what the window is built from. The two cannot disagree about
  what a line is, since there is one traversal.

- `wine-check.sh` points both builds at one config file rather than letting each
  find its own, which also stops the *developer's* own `config.toml` from
  quietly deciding what the host build prints. It also matches our windows by
  class as well as caption: matching the caption alone picked up any window
  whose title happened to end in "ContextEXIF" — a terminal running this
  project, for one, which then received every click aimed at the app.

## [0.6.0] — 2026-08-27

The first half of the settings work (`docs/ROADMAP.md` §"a Settings editor"):
the write path, and the button that uses it. The editor window itself is still
ahead — but it is now a UI problem with a tested file layer underneath.

### Added

- **A Settings button**, beside Copy in the bottom bar. It writes the
  *documented* default — comments and all — to
  `%APPDATA%\contextexif\config.toml` and hands the file to the shell, which
  opens it in whatever is registered for `.toml`. Until now that file did not
  exist until you created it by hand and knew the schema, which was most of the
  friction in "settings live in config.toml". An existing config is never
  replaced, and when nothing is registered for the file type the app says where
  the file is rather than failing silently. `ui` holds no config knowledge:
  `Present` takes a `func() error`, and `cmd` decides what settings mean.

- **`save.go`: `Seed`, `Save`, `Encode`.** `Seed` is what the button uses.
  `Save` writes the *generated* form a settings editor will need — comments
  discarded, per the decision recorded on 2026-08-26 — and moves a hand-written
  config to `config.toml.bak` the first time it replaces one, recognising its
  own output by a marker line thereafter so backups never chain. Both write
  atomically (temp file + rename), so an interrupted save cannot leave a
  truncated config the app then refuses to start on. The property everything
  rests on is tested directly: a saved config loads back equal to what was
  saved.

- Two `wine-check.sh` checks (25 now): clicking Settings seeds the file at the
  prefix's `%APPDATA%`, and what lands there is the commented default rather
  than a generated file.

### Changed

- `Joiner`, `Source` and `LabelPrefix` gained `,omitempty`, so a generated
  config is not littered with `joiner = ""` on every section. No effect on
  reading — an absent joiner already meant the default.

## [0.5.0] — 2026-08-27

### Added

- **A push/pull line.** `Push/Pull: +2` in the Comments block now renders
  `↕️: +2`, on its own line straight after the film line — a push is a decision
  about the film's speed and reads at a glance there, rather than buried in the
  🧪 lab line or suffixed onto the film line (the deferred `@EI` idea). The
  arrow is a placeholder in the same spirit as the exposure line's 🎬: 🔼, 📈 and
  ⏫ all read fine, and swapping it is a one-line config change.

  The `[[section]]` was only half of it: `Push/Pull` was missing from
  `canonicalFields` in `internal/meta/exifnotes.go`, so `normalizeComments`
  dropped the key before the renderer could ask for it. A section asking for a
  field it never receives renders nothing, silently — worth knowing before
  adding the next line. The standard's other unrendered keys (`Process`,
  `Frame`, `Roll`, `Orientation`, `Notes`) stay dropped on purpose: no section
  asks for them.

- **Hand-authored Comments-block fixtures**, for the fields no camera writes.
  A lab's name, a place name, a filter stack and the roll CLI key vocabulary
  itself come from a tagging tool, not from a camera — and roll CLI, the tool
  that will write the last of them, does not exist, so waiting for the right
  photograph meant never testing them. `make_fixtures.go` grew a `setComments`
  field: the photograph underneath is still real and so is every other tag on
  it, but the Comments block is written by hand.
  `roll-standard-vocabulary.jpg` carries the standard keys verbatim — the
  *designed primary* source of the whole format, exercised for the first time —
  and `comments-sparse.jpg` puts three keys in three sections so the 🧪 line
  renders its first field alone with no dangling joiner. 19 fixtures now.

  That fixture is what surfaced the push/pull gap above, and one more thing
  recorded rather than acted on: the **filter section's `joiner = " + "` never
  fires** — a joiner joins a section's *fields*, and that section has exactly
  one, so a stack renders exactly as the source wrote it. What a real tagging
  tool writes for two filters is still unknown.

### Changed

- Section `order` values renumbered from the filter line down, to make room at
  4. No visible effect — `OrderedSections` sorts by the number, and the relative
  order is unchanged.

### Notes

- **Layer 4 of the parse contract (`ImageDescription` as a last resort) is
  parked**, not resolved: documented in four places, implemented nowhere, and
  the real files argue against building it as written.

## [0.4.0] — 2026-08-27

### Added

- **The lens name out of MakerNote — but only where the camera wrote a name.**
  Panasonic (tag `0x0051`, "OLYMPUS DIGITAL 12-60mm Lens") and Canon (`0x0095`,
  "EF50mm f/1.4 USM") store the lens as plain text, and those are now read when
  nothing earlier in the parse contract supplied a lens. Pentax, Minolta/Sony
  and Nikon store a numeric ID that means nothing without a per-maker lookup
  table, and this reader deliberately has none: the tables are large, go stale
  with every new lens, and on this library's own files they are wrong — a Cosina
  19-35 decodes as "Sigma 30mm F1.4 DC HSM", a Sigma 50-200 as a 70-200. Those
  cameras render no lens line, and identification is left to the iso3200.net
  camera/lens database when it exists. Every value read is checked for being
  printable text first, so a stale offset yields no line rather than rubbish.

- **Three fixtures for it**, one per outcome: `lens-makernote-string.jpg`
  (Panasonic), `lens-makernote-canon.jpg` (Canon — its XMP is removed on
  purpose, so `aux:Lens` cannot be what supplies the name), and
  `lens-makernote-numeric.jpg`, the deliberate blank: a Pentax MakerNote full of
  lens data that must still render no 🔭 line. That last one fails the day
  somebody adds a lookup table.

### Fixed

- **`make_fixtures.go` now relocates MakerNote offsets.** A MakerNote's values
  live at offsets counted from the start of the TIFF block, and rebuilding the
  EXIF moves the blob without touching those numbers — so the Canon fixture came
  out with no lens name at all. The generator now finds where the blob landed,
  shifts every top-level value offset by the delta, and rebuilds. Nested maker
  sub-directories are not followed, so a fixture's MakerNote is only promised
  correct for the top-level string tags contextexif itself reads. The mismatch
  was caught by the generator's own verify step, which is what it is for.

## [0.3.0] — 2026-08-27

Fourteen new photographs arrived — Sony A55V frames with GPS, a spread of Pentax
K20D lenses, two Konica Minolta Dynax 7D frames, a photo by another
photographer, a Microsoft ICE panorama — and running the reader over them found
two bugs and settled four open questions. Five of them are now fixtures.

### Fixed

- **`ƒ/0` on a fully manual lens.** A K-mount body with no electrical contacts
  writes `FNumber = 0`; that is an absence, not an aperture, and now renders as
  nothing at all. `FocalLength = 0` and `ISO = 0` are treated the same way.

- **A two-word EXIF `Make` lost half its brand.** `combineMakeModel` prefixed
  the maker's *first word* only, so `KONICA MINOLTA` + `DYNAX 7D` rendered
  "KONICA DYNAX 7D" and `Zenza Bronica` + `GS-1` rendered "Zenza GS-1" — naming
  a maker that never made the camera. The whole brand is kept now, with the
  corporate-form words cameras append (`CORPORATION`, `IMAGING`, `LTD`, …)
  trimmed, which is what the first-word rule was really for. This changed
  `scan-xmp-lens-only.golden`, where the bug had been sitting in a golden file
  since the fixtures were written.

### Changed

- **Exposures of a second and longer now carry the seconds mark**: `6"`, `1"`,
  `1.5"`, in the notation on a shutter dial. A bare `6` between a focal length
  and an aperture read as nothing at all. Sub-second exposures are unchanged
  (`1/125`).

### Added

- **The 🌐 line can come from GPS.** `location_from_gps` in `[general]`:
  `"coords"` (the default) renders `45.7746°N, 15.9943°E`, `"osm"` and
  `"gmaps"` render a map link, `"off"` reads no GPS. A place name from XMP or
  the Comments block always wins — this only fills a line that would otherwise
  be empty. No reverse geocoding: naming the place needs a network service and
  somebody's gazetteer, and this app is one offline binary.

- **`owner` in `[attribution]`.** When a JPEG names someone *else* as its
  Artist, none of the configured attribution is applied to it: the file's own
  values stand alone, and this outranks `override_exif`. Filling a stranger's
  photograph with your copyright notice is a false claim, not a fallback. The
  comparison ignores case and any `<email>` trailer. Empty (the pre-0.3.0
  behaviour) means the question is never asked.

- **Five new fixtures**, and the two paths that had been waiting on a
  photograph nobody had shot yet: `gps-long-exposure.jpg` (the 🌐 line's first
  real file, and `formatShutter`'s ≥ 1 second branch, a 6-second frame),
  `other-owner.jpg`, `manual-lens.jpg`, `two-word-maker.jpg`, and
  `stitch-ice.jpg` (a Microsoft ICE panorama, which unlike the Kolor Autopano
  one leaves no stitcher report in UserComment). `make_fixtures.go` grew a
  `keepGPS` flag — GPS is still stripped from every fixture that is not about
  the location line — and a `-local` staging directory for photographs not yet
  filed in the masterdata repo.

## [0.2.0] — 2026-08-26

Minor, not patch: the `©` line now carries a year by default, so the rendered
block changes for every photo with a readable capture date.

### Added

- **A year on the attribution line, from EXIF `DateTimeOriginal`.** The `©` line
  reads `© 2016 Default User <default_user@example.com> · All rights reserved` — the
  year folded into the artist, the way a copyright line reads, rather than
  joined as a third field (`© 2016 · Default User · …`). Controlled by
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
