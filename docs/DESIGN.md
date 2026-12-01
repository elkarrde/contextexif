# contextexif — Design & Feature Spec

Windows Explorer right-click action: read a JPEG's film-photography metadata, format it as a short emoji-labelled block, show it in an editable window, copy to clipboard. Single Go binary that installs itself: `install.bat` (or a double-click, or `contextexif.exe -install`) copies it into place and registers everything. No installer, no admin.

Status: **implemented (v1-complete, verified on Windows)**. This doc + `config.default.toml` remain the spec + rationale; see `STATUS.md` for the per-component build state. Registration and the editable window are both confirmed working on Windows (2026-07-08).

---

## Data source (the parse contract)

Primary source: the **Comments block**, as specified in the roll CLI vault
(`Dev Docs/roll CLI/Metadata Standard.md`) — a `Key: Value`, one-per-line block written to:

- `Exif.Photo.UserComment` (primary)
- `Exif.Image.XPComment` (Windows mirror, fallback if UserComment absent/unreadable)

Example of what we're parsing:
```
Camera: Pentax MZ-S
Lens: smc Pentax-FA 50mm F1.4
Film: Fujichrome Sensia 200
Process: E-6
Frame: 34
Exposure: 1/90s
Aperture: f/2.8
EI: 200
Developed by: Foto-studio Centar, Zagreb
Developer: Adonal 1+50, 21°C
Scanner: Plustek OpticFilm 8100
Roll: 121

iso3200.net roll v1
```

Known key vocabulary (from Metadata Standard): `Camera`, `Lens`, `Film`, `Process`, `Frame`, `Exposure`, `Aperture`, `EI`, `Push/Pull`, `Developed by`, `Developer`, `Temperature`, `Time`, `Scanner`, `Roll`, `Filter`, `Orientation`, `Notes`.

**This means contextexif and the not-yet-built roll CLI read/write the same standard — no second format to maintain.**

### Fallback layers (in order, first hit wins per field)

1. Comments block key (above) — the designed, structured source. Two vocabularies are accepted here: the roll CLI Metadata Standard keys, and the **ExifNotes / AnalogExif** app's labels, normalised onto the standard (see "ExifNotes / AnalogExif interop" below). This is because roll CLI does not exist yet, so ExifNotes is how the existing library — the majority of scanned frames — is actually tagged.
2. Standard EXIF tags, for photos that were never tagged by roll CLI (e.g. straight off a scanner, no manual tagging yet):
   - Camera → IFD0 `Make` (0x010F) + `Model` (0x0110), combined. The maker's first word is prefixed only when the model does not already name it: `Horizon` + `202` → `Horizon 202`; `PENTAX` + `PENTAX K-5` stays `PENTAX K-5`; `NIKON CORPORATION` + `NIKON D800` stays `NIKON D800`. A bare model with no `Make` is used as-is.
   - Lens → ExifIFD `LensModel` (0xA434), if the body/lens actually reports it (rare on manual/adapted film lenses). **On scans the lens is usually only in XMP, not EXIF** — see interop section; the XMP lens (`XMP-aux:Lens` / `XMP-microsoft:LensModel`) is read and preferred over this EXIF tag.
   - Exposure/Aperture/EI/FocalLength → ExifIFD `ExposureTime` (0x829A), `FNumber` (0x829D), `ISOSpeedRatings` (0x8827), `FocalLength` (0x920A). Decoded from RATIONAL/SHORT and formatted to the hand-written exposure-line style (`internal/meta/exifnum.go`): `1/125`, `ƒ/7.1`, `1600`, `180mm`. Fill-only, so a Comments-block/XMP value always wins; cross-checked against exiftool on real digital frames.
3. `Exif.Image.ImageDescription` / `Xmp.dc.description` short caption, as a last resort — only useful for display, not reliably parseable into separate camera/lens/film (it's a single `·`-joined string per the Metadata Standard's "Description" field). Used only to avoid showing a totally empty camera line; never used to populate film/lab/scanner.

If a field resolves at none of these layers, it's simply absent — see "missing value rule" below.

### ExifNotes / AnalogExif interop

roll CLI is not built yet, so today the structured film metadata that actually exists on disk was written by **ExifNotes** (and the older **AnalogExif**). The tool reads it, mapping that vocabulary onto the roll CLI standard so the same renderer serves both. Confirmed against real scans; the majority of the scanned library is tagged this way, so this is high-priority, not a nicety.

ExifNotes/AnalogExif writes the *same* film data to **two** representations:

- **EXIF `UserComment` / `XPComment`** — a flat text block, e.g. `Photo information: · Film manufacturer: KosmoFoto. · Film name: Mono. · Developer: Adonal. · Developer dilution: 1+50. · …`. This is what the reader parses today. It is lossy: every value carries a trailing `.` artifact, and it omits the lens and scanner software entirely.
- **XMP `AnalogExif` namespace** — the *structured, clean, richer* form: `AnalogExif:FilmMaker`, `AnalogExif:Film`, `AnalogExif:FilmAlias`, `AnalogExif:Developer`, `AnalogExif:DeveloperDilution`, `AnalogExif:DevelopTime`, `AnalogExif:ScannerMaker`, `AnalogExif:Scanner`, `AnalogExif:ScannerSoftware`, `AnalogExif:Filter`, `AnalogExif:ExposureNumber`, … plus the **lens** in `XMP-aux:Lens` / `XMP-microsoft:LensModel`.

**Vocabulary mapping (ExifNotes → roll CLI standard field):**

| ExifNotes label | XMP-AnalogExif | → standard field | note |
|---|---|---|---|
| `Film manufacturer` + `Film name` (+ `Alias`) | `FilmMaker` + `Film` (+ `FilmAlias`) | `Film` | composed: `KosmoFoto Mono (Foma Fomapan)` |
| `Developer` + `Developer dilution` | `Developer` + `DeveloperDilution` | `Developer` | composed: `Adonal 1+50` |
| `Developing time` | `DevelopTime` | `Time` | |
| `Scanner manufacturer` + `Scanner model` | `ScannerMaker` + `Scanner` | `Scanner` | composed, maker de-duplicated |
| — | `ScannerSoftware` | `Scanner software` | **XMP only**, not in the text block |
| `Filter(s) used` | `Filter` | `Filter` | |
| (lens) | `XMP-aux:Lens` / `XMP-microsoft:LensModel` | `Lens` | **XMP only** on most scans |
| `Process`, `Developer maker`, `Exposure number` | `DevelopProcess`, `DeveloperMaker`, `ExposureNumber` | — | no section; ignored for now |

Every value is cleaned of the trailing-period artifact, keeping internal periods (`0.25x`, `f/1.4`).

**Status:** built. Both paths ship. The **XMP `AnalogExif` namespace** (plus `XMP-aux:Lens` / `XMP-microsoft:LensModel`) is read first and preferred per field, then the EXIF text block fills gaps, then standard EXIF (`internal/meta/xmp.go` → `meta.Resolve`). XMP is cleaner (no trailing-period cleanup) and is the *only* place the lens and scanner software live on scans, so it supersedes layer 3's "XMP as display-only last resort" for these structured fields. Verified end-to-end across the scanned library; e.g. `Scan-260309-0008` gains `🔭 Tokina SZ-X 80-200mm F4.5-5.6` (XMP lens, over a stale EXIF tag) and `🔬 Plustek OpticFilm 8100 + VueScan x64 9.5.60`.

---

## Output sections

Each output line is a **section**: an emoji, one or more source fields, a joiner if there's more than one field, and (since 0.7.1) a `label` — its name in plain words, never printed, shown as the line's tooltip in the window. Sections are defined in config, not hardcoded, so you can rearrange/re-emoji per config without a rebuild.

Default section set, in order:

| Section | Emoji (default) | Comments-block fields used | Joiner | Example output |
|---|---|---|---|---|
| Camera | 📷 | `Camera` | — | `Pentax MX` |
| Lens | 🔭 | `Lens` | — | `smc Pentax-M 20mm F4` |
| Film | 🎞️ | `Film` | — | `Kodak T-Max P3200` |
| Push / Pull | ↕️ | `Push/Pull` | — | `+2` |
| Filter | 🔴 | `Filter` | ` + ` | `IR820nm + ND8` |
| Lab / Developer | 🧪 | `Developed by`, `Developer`, `Temperature`, `Time` | ` · ` | `Rodinal 1+50 · 22°C` |
| Scanner | 🔬 | `Scanner`, `Scanner software` | ` + ` | `Plustek OpticFilm 8100` or `Canon CanoScan 8800F + VueScan` |
| Location | 🌐 | `Location` | — | `Verona, Italy` |
| Exposure | 🎬 (☀️ noted as a solid alternative) | `FocalLength`, `Exposure`, `Aperture`, `EI` | ` · ` | `1/125 · ƒ/7.1 · ISO 1600` or `180mm · 1/90 · f/11 · ISO 125` |
| Author / Copyright | © | `Artist`, `Copyright` (standard EXIF, not Comments block) | ` · ` | `© Neven Falica <nfalica@gmail.com> · All rights reserved. Do not use without permission.` |

Camera and Lens are separate lines (not joined) — confirmed by the newer examples, superseding the very first two mockups which joined them.

### Notes on specific sections

**Push/Pull has its own line (0.5.0).** `Push/Pull: +2` renders `↕️: +2`, placed straight after the film line — a push is a decision about the film's speed, and it reads at a glance there. Deliberately *not* a field on the 🧪 lab line, and not an `@EI`-style suffix on the film line (the deferred v2 idea below). The arrow is a placeholder like the exposure line's 🎬; 🔼, 📈 and ⏫ all read fine and swapping it is a one-line config change. Adding the section also meant adding the key to `canonicalFields` in `internal/meta/exifnotes.go` — a `[[section]]` asking for a field renders nothing while `normalizeComments` still drops it, which is exactly what had been happening.

**Film line — no `@EI` in v1.** Real examples show EI/ISO already carried on the Exposure line; doubling it onto the Film line isn't common usage. Deferred to v2. The editable window covers the rare case where you want it duplicated.

**Filter line.** Holds one or more filter names, joined with `+` when stacked (e.g. an IR filter plus an ND filter). The emoji is a manual per-shoot default for v1 — auto-detecting color from filter type (ND → black, CPL → white/polariser, colored filters → matching color emoji, following the existing ExifNotes filter emoji vocabulary already documented in the roll CLI vault) is a real v2 idea, not built yet. Section omitted entirely when no filter was used.

**Location line.** Freetext place name, not GPS coordinates — a new Comments-block key (`Location`), not yet in the vault's `Metadata Standard.md`.

**Exposure line's optional focal length.** Automatic from standard EXIF on digital bodies (`FocalLength` tag); on film, only appears if hand-recorded in the Comments block — mainly useful for zoom lenses where the lens name alone doesn't tell you what focal length was actually used for that frame. Omitted for primes at your discretion when tagging.

**Joiners are intentionally inconsistent** across your own real usage (middle dot in most places, a comma in one, "at" as a word joiner in another). v1 default is middle dot (` · `) everywhere, independently configurable per section in `config.default.toml` — not an attempt to force one true joiner. See "Future: per-copy separator choice" below.

**Author/Copyright section** confirmed as `© Artist · Copyright` (symbol style), not the full-sentence "Copyright by ... Do not use without permission" phrasing seen in one draft example. Reads plain standard EXIF `Artist`/`Copyright` tags (IFD0), independent of the Comments-block parse, with config-level fallback defaults (see `[attribution]` in the config) used only when a given JPEG's own tags are empty.

**Author/Copyright, extended in 0.2.0 (2026-08-26).** The v1 behaviour above — EXIF first, `[attribution]` defaults only as a fill — stays the default, and gains a year plus two switches:

- **Sources.** IFD0 `Artist` (0x013B) and `Copyright` (0x8298) as today, plus ExifIFD `DateTimeOriginal` (0x9003) for the year.
- **`override_exif`** (bool, default `false`). `false` is v1: the file's own tag wins, config fills only what the file lacks. `true` inverts it — a non-empty config value wins over the file's tag. An *empty* config value still falls back to EXIF either way, so turning the switch on can never blank a line that had something in it.
- **`year`** (`"capture"` | `"current"` | `"none"`). `capture` takes the year from `DateTimeOriginal`; if that tag is absent or unparseable the year is simply **omitted** — never silently replaced with the current year, since a wrong year on a copyright line is worse than no year. `current` uses the year at copy time (the right choice for a "© now, me" line on old scans). `none` is the v1 line, unchanged.
- **Where the year goes.** Folded into the *Artist* field, not added as a third joined field: `© 2016 Neven Falica <nfalica@gmail.com> · All rights reserved`, because a copyright line reads "© year holder" — not `© 2016 · Neven Falica · …`. With no artist but a year, the year stands alone ahead of the copyright.
- **`year` defaults to `capture`** (confirmed 2026-08-26): reading `DateTimeOriginal` is the point of the change. This moved every fixture golden that has the tag — the © line now carries a year by default — which is what made 0.2.0 a minor bump. `none` restores the v1 line byte-for-byte.

**The lens, and MakerNote (0.4.0).** A lens name is read from MakerNote only where the camera wrote a name: Panasonic `0x0051`, Canon `0x0095`. Numeric lens IDs — Pentax, Minolta/Sony, Nikon — are deliberately not decoded. The lookup tables that would decode them are large, stale within a year, and demonstrably wrong on this library's own third-party lenses, and a caption naming a lens the photographer does not own is worse than a caption with no lens line. That identification is the iso3200.net camera/lens database's job — **and since 0.10.0 the database does it** (`identify_gear`, on by default), for the one system it carries. The A-mount LensType a Minolta or Sony body writes (`0x010C` / `0xB027`) is looked up in the embedded catalogue's lens-ID rows (`internal/meta/lensid.go` reads, `internal/catalogue/lensid.go` names), and the records for a number are narrowed by the photograph's own evidence — EXIF LensInfo, then this frame's focal length and max aperture, ExifTool's tolerances as kmd-exif ports them, then the camera's own LensModel if it wrote one. The same question is asked of a *vague name*: one that is nothing but a spec (`18-70`) is matched against the lenses of the camera's mount, and one the catalogue reads as several lenses is taken as it reads it.

What the evidence leaves is settled in the order Neven set (2026-11-30): one lens left is that lens; several, of which exactly one is **owned** — in the iso3200.net collection, or picked in the window before — is that one; otherwise the window asks, between the owned ones if several are owned, else between them all. The catalogue's default for a number only leads the list: it never names a lens on its own, which reverses the first cut of this (2026-11-29), where the default was named when everything else was a flagged generation of it. A spec search's single match is asked about too unless owned, because a third-party lens missing from the catalogue would look unique. A written f-number is compared exactly — ExifTool's 0.15 absorbs APEX rounding, and applied to text it makes "F1.7" an F1.8 lens. The number is read only from a body the catalogue knows on that mount, never replaces a lens a person wrote (though a vague one gives way to the one lens the collection confirms), and replaces a camera's own LensModel only when they agree on focal length and aperture. Pentax and Nikon have no system in the catalogue yet, so their numbers stay unread.

**Typos in the files (0.10.0, asked for 2026-11-30).** A lens name a *person* wrote — by hand, or through a tagging tool like ExifNotes — that the catalogue does not know but can suggest close spellings for (`smc Pentx-M 28mm F2.8`) is asked about: the suggestions that fit the camera's mount, owned ones first, and **Keep as written**. Never settled silently, not even by ownership — the suggestions are fuzzy, and owning an F1.4 says nothing about whether "Minolat 50mm F1.7" meant it. Every question about a written name (typo, vague name, bare spec) remembers its answer in `spellings.json` under a *spelling key*: the name as `names.Normalise` folds it plus the camera's mount slugs (`smcpentxm28mmf28@pentax-k`), because the same text is a different lens on another mount. So a typo is corrected once, a correct name the catalogue lacks is kept once, and a vague name is settled even when both of its lenses are owned. A camera's own string is the maker's spelling, not a typo, and gets no suggestions (respelling it is `canonical_names`): a GF2 fitted with the M.Zuiko 45mm F1.8 — a native Micro Four Thirds pairing — writes `OLYMPUS M.45mm F1.8`, and the one suggestion the catalogue had for that string was an OM-mount Olympus AF 50mm F1.8, offered alone, until both rules were added. (The catalogue does have the lens, as "Olympus M.Zuiko Digital 45mm F1.8"; the string Olympus bodies write for it is a missing alias — `docs/ROADMAP.md`.) Only what is displayed and copied changes; the file is never written. Whether these corrections should also reach the catalogue, as aliases for everyone, is a proposal for iso3200-geardb (`docs/ROADMAP.md`). Values are validated as printable text before use, so a file whose MakerNote offsets were left stale by an editing tool renders nothing rather than rubbish.

**Cameras (0.11.0, from iso3200-geardb's handoff, 2026-12-01).** The case that started it: a frame tagged "Pentax MV" by someone who has only ever had an MV1. A camera name **a person wrote** is checked against the bodies they own (`/my/api/cameras/`, fetched with the lenses), and when it names a body they don't own but a *near neighbour* of one they do, the 📷 row asks — the neighbours owned, then **Keep as written**. It is **never settled silently**, not even with one neighbour owned: a wrong camera on a photograph is worse than the one the file says. The answer is kept like a lens name's, in `spellings.json` under `camera:` + the normalised name, and the body as owned (`lenses.json`'s `cameras`); the lens is then read on the answered body's mounts. Nothing owned, nothing asked.

*Whose name it is* decides whether it is checked, as for lens typos: a digital camera's own Make and Model are the maker's spelling and never questioned. A name is a person's when the XMP or the Comments block carries it — or when the photograph is a **film frame** (a film, developer, lab or scanner on record), because ExifNotes writes the body into Make and Model and nowhere else, so on a scan those were set by hand. Scanner *software* does not make a film frame: a raw developer lands there too (`digital-exif-filter.jpg`, a K-5 frame, names Ansel). On a film frame only **film bodies** count as owned (and bodies whose medium the collection doesn't record, and answers): a scan tagged "Pentax K-x", a digital body, is asked about even by someone who owns one, when they also own the film KX.

*A near neighbour* is the same maker (a maker's parents count: Asahi Pentax is Pentax), a shared mount (or none on record for either), and model names — the maker's name set aside, normalised — that are equal (KX, K-x) or where one runs on past the other by at most two characters (MV/MV1, FTb/FTbn, RTS/RTS II, 7000/7000AF) **but never a number run on into a bigger one** (EOS 3/30, Z-1/Z-10, R5/R50 are different cameras). Measured over the catalogue's 915 bodies that is 247 pairs, nearly all one body and its variant or successor; the digit rule removed 126 that were not. A name the catalogue doesn't know at all gets its close spellings among the bodies owned; a suffix rule on the bare text was tried and dropped, since across every body it only ever caught truncated text ("Canon EOS ").

**Location, and GPS (0.3.0).** The 🌐 line is a place name — "Verona, Italy" — hand-recorded in the Comments block or XMP. When no one wrote one, it falls back to the JPEG's own GPS coordinates, in the form `location_from_gps` selects: `"coords"` (default) `45.7746°N, 15.9943°E`, `"osm"` / `"gmaps"` a map link, `"off"` no GPS at all. A text location always wins; half a fix (latitude with no longitude) renders nothing. **No reverse geocoding, now or later** — turning coordinates into a place name means a network service and somebody's gazetteer. Since 0.10.0 the app does go online, but only to iso3200.net, this project's own data source, only when the photographer presses Log in or Sync, and never while a photograph is open (decided 2026-11-29); a third party's gazetteer is none of those.

**Exposures of a second and longer (0.3.0)** carry the photographic seconds mark: `6"`, `1"`, `1.5"`. A bare `6` sitting between a focal length and an aperture reads as nothing; sub-second exposures keep the reciprocal form (`1/125`).

**Whose photograph is it (0.3.0).** `owner` in `[attribution]` names the person the configured Artist/Copyright belong to. When a file names somebody else as its Artist, none of the configured attribution is applied to it — the file's own values stand alone, ahead of `override_exif`, because filling a stranger's photograph with your copyright notice is a false claim rather than a fallback. Comparison ignores case and any `<email>` trailer. Empty `owner` means the question is never asked, which is the pre-0.3.0 behaviour.

### Missing-value rule (applies to all sections)

If **every** field in a section is empty/absent, the whole line is dropped — no blank lines, no "Lab: —" noise. This is exactly the Metadata Standard's own "omit empty fields" rule, applied consistently on the read side.

If a section has **some but not all** fields (e.g. `Developed by` present, `Temperature`/`Time` absent — self-developed but temp not logged), print what's there, skip the rest, don't leave dangling joiners.

### Future: per-copy separator choice (v2/v3)

Rather than only fixing joiners in `config.toml`, a nicer long-term UX would let you choose the separator at the moment of copying — e.g. a small control in the editable window, or a hotkey cycling `·` / `,` / `-` / space. Not built for v1; noted here so it's not lost. Until it exists, the editable window's free-text box is the practical way to fix up joiner style per photo.

---

## Config file

TOML, embedded via `go:embed` as the shipped default, optionally overridden by `%APPDATA%\contextexif\config.toml` (falls back to the embedded default if that file doesn't exist — so the app works standalone with zero setup, but is fully editable without a rebuild).

See `config.default.toml` in this folder for the concrete draft.

---

## Editable window (the UX Neven confirmed)

- Single window: one row per rendered line — an **include checkbox** and a textbox holding that line — plus a "Copy" button and "Cancel"/close.
- Auto-copies to clipboard **on open** as well, with every line checked — so if you just want the default output, click-away/Esc is enough; the edit boxes are there for the cases where you want to tweak before pasting (add a push/pull note, fix a typo, etc.).
- **Per-line checkboxes** decide what the copy contains: unchecking a line (the `©` line before posting somewhere public, say) leaves it out, with no blank line where it was — the same missing-value rule the renderer applies to empty sections. The line stays visible and editable, so re-checking puts it back.
- A toggle **re-copies immediately**, on the same reasoning as the auto-copy on open: unchecking a line is a decision about what the clipboard should hold, and unchecking Copyright then pressing Esc must not paste the copyright anyway. Typing does *not* re-copy — an edit in progress is not a decision yet.
- "Copy" button re-copies whatever is currently checked, textbox contents included (i.e. copies your edits, not the original parse).
- **Unset lines** (0.7.0) are the other half of the missing-value rule. A section nothing filled is dropped from the block — but it is still a line this photograph *could* have, so the window builds a hidden row for it holding just its label (`🧪: `), and **Show unset** reveals them all. That is how a lab or a place name that was never recorded gets typed in at copy time, instead of being wedged into another line by hand. What keeps the feature from lying is that the window copies what it *shows*: a revealed row still holding nothing but its label is dropped even when ticked (the renderer's own rule, applied to the window), and hiding the rows again takes whatever was typed off the clipboard with them, so "Hide unset" is a real undo. Granularity is the section, not the field: one line is one section, so a partly-filled 🧪 line cannot be split into its four fields.
- **`copy_on_open = false`** (0.7.0) turns the auto-copy off for people who open the window to *read* metadata: nothing reaches the clipboard until the Copy button, and a checkbox toggle only *re*-copies — it never starts. The default stays on; the auto-copy is the reason the app exists.
- **`checked_by_default = false`** (0.7.0) on any section renders its line with the box unticked. Asked for the `©` line, which is wanted when publishing a photograph and in the way when jotting down exposure notes.
- An **unchecked line is greyed out** (0.7.0), so what is and is not going to the clipboard reads without checking the checkbox column.
- **Every line has a tooltip** (0.7.1) naming its section in plain words — `🔬: …` answers "Scanner — model and software". The emoji labels are the output's point and stay exactly as they are, but they are a private vocabulary: a column of ten of them reads only to whoever chose them, and a *revealed unset* row is an emoji, a colon and an empty box, which is the case this was really added for. The text is the section's `label` in the config, so it is as configurable as the emoji it explains; a config predating the key falls back to the section's own field names.
- **A lens the photograph leaves open is asked about** (0.10.0): radio buttons under the 🔭 row, one per lens, none selected. Nothing is copied for that row until a pick, and a pick fills the row, ticks it and re-copies — it is a decision about the clipboard, like a tick. The radios stay after a pick, so a wrong click is one more click to undo. Radio buttons rather than a dropdown (decided 2026-11-30): every option is in view and a pending question cannot be missed, at the cost of one short row per option; a question is never asked between more than six lenses. A question about a written name adds **Keep as written** as its last option. A pick is remembered as a lens the photographer owns (`lenses.json`) and, for a written name, as what that name means (`spellings.json`), which is what keeps the questions rare — see §"The lens, and MakerNote" for when one is asked at all.
- **iso3200.net…** (0.10.0), the fourth button, opens a modal dialog for the key that reads the photographer's collection: paste, Log in, and later Sync now / Log out. The network calls run off the window's thread, and closing the dialog reads the photograph again so that a question the collection now answers goes away. It is the first window beyond the main one, and the shape an in-app settings editor will grow from (`docs/ROADMAP.md`).
- Chrome is four buttons and two labels: **iso3200.net…**, **Show unset**, **Settings** and **Copy** bottom-right; the version and a grey hint bottom-left, reading as one sentence since 0.7.1 — `ContextEXIF 0.7.1 · Press Esc to exit.`, separated by the same middle dot the caption puts between the file name and the app name, with both labels measured to their own text instead of sitting in fixed columns. Settings (0.6.0) creates `config.toml` from the documented default and opens it — in **Notepad** since 0.7.0, because the file-type association route answers a `.toml` with the "How do you want to open this file?" picker on a machine that has no TOML editor; `settings_editor` names a better one. Settings are still *edited* in the file, not in the app. **v1 scope only:** a built-in editor was asked for on 2026-08-26 and is scoped in `docs/ROADMAP.md` §"a Settings editor, and a Settings button"; the reasoning above is about keeping v1 small, not about the window never gaining one.

---

## Context menu / invocation rules

- Registered only under `.jpg` / `.jpeg` via `HKCU\Software\Classes\SystemFileAssociations\<ext>\shell\<verb>\command` — per-user, no admin needed, and this alone satisfies "does nothing on other file types" since the verb won't appear at all.
- `MultiSelectModel = Document` is set on the verb key. **It does not batch the selection.** This section used to claim Explorer then invokes the exe once with all selected paths as separate argv entries; tested on real Windows (2026-09-24), that is false:
  - **2–15 files selected → one process per file**, each with exactly one path. So `len(os.Args) != 2` never trips from Explorer, and a multi-selection opens one window per file rather than one "Select exactly one JPEG." dialog. (The argv check stays as a guard for command-line misuse.)
  - **16 or more files → the verb is not shown at all.**
  - The order of the launches depends on where in the selection you right-clicked, not on the selection's own order.

  A static registry verb therefore never hands the app a whole selection in one process; that takes a **"Send to" shortcut** (one process, the whole selection in argv), single-instance aggregation over a named pipe, or a COM `IExplorerCommand` extension. A single-file tool needs none of them — see `../tidy-exif/FUTURE.md` §"Multi-select findings" for the multi-file case.
- `-H=windowsgui` link flag → no console flash.
- Same binary handles `-install` / `-uninstall`, so it's still one file end to end.

### Installing (0.8.0)

`-install` is not just the registry keys. In order:

1. **Copy the running exe to `%LOCALAPPDATA%\Programs\ContextEXIF`.** This is the load-bearing step and the reason the rest is safe. Registration used to point at whatever path the exe sat at, which was fine while that path was the user's own choice — but an Uninstall button in Settings implies a path that outlives the folder somebody unzipped into and will delete. `%LOCALAPPDATA%\Programs` is the per-user install convention. Everything below points at the copy, never at `os.Executable()`.
2. **The context-menu keys**, via `shellmenu.InstallAt(<installed exe>)`.
3. **A per-user uninstall entry** at `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\ContextEXIF`. The HKLM twin is the one that needs admin; Settings → Apps reads both. `DisplayName` and `UninstallString` are the only values Windows requires; the rest (version, publisher, icon, size, install location, `NoModify`/`NoRepair`) is what separates an app from a leftover. `QuietUninstallString` is a *separate verb* (`-uninstall-quiet`) rather than a flag, because the flag dispatch takes one token.
4. **A Start-menu folder** with `ContextEXIF` and `Uninstall ContextEXIF`. A `.lnk` has no Win32 call behind it — it is `CLSID_ShellLink` configured through `IShellLinkW` and written through `IPersistFile::Save`.

Three Windows facts shape the code:

- A running `.exe` cannot be overwritten or deleted, **but it can be renamed**. Upgrading in place renames the old copy aside first, so `-install` works while a window is open.
- Which is why `-uninstall` cannot always finish. When the *installed* exe is the one uninstalling — what both the Settings button and the Start-menu shortcut do — the directory delete is handed to a detached `cmd.exe` (`setup.RemoveSelf`), called after the last dialog, since its wait races whatever is still on screen. The wait is `ping`, not `timeout`: `timeout` reads the console and a `-H=windowsgui` process has none.
- The user's `config.toml` is deliberately **kept**. It is the one thing here they wrote themselves. So are `lenses.json` and `spellings.json` (0.10.0), the answers they gave the window.
- **The iso3200.net key is asked about** (0.10.0, `forgetKey`). It sits beside `config.toml` in `%APPDATA%\contextexif`, not in the install folder, so an update — the new exe's `-install` over the old copy, which is also how an auto-update would work (walleria's model) — never uninstalls and never touches it. Only a deliberate uninstall decides, and the only question is whether it is for good: *Will you be installing ContextEXIF again?* Yes keeps the key and the collection copy; No removes both, exactly as Log out does. **No is the default button** (`ui.ConfirmNo`), and `-uninstall-quiet`, which may show nothing, removes the key: a credential left behind by an uninstall nobody watched is the worse of the two mistakes. With no key saved nothing is asked. The question comes before the closing message, and both before `RemoveSelf`.

### The bare launch

A launch with no arguments is not Explorer — it is a double-click on the exe, or the Start-menu shortcut. Two steps: if the verb is not registered, offer once to install (and stop offering once it is); then, either way, open the standard Open dialog scoped to JPEGs.

Before 0.8.0 this was an argv error, which meant the only way in for someone who does not open a command prompt was finding a `.bat` file. The `.bat` files still ship — `install.bat` and `uninstall.bat`, one `start` line each — but they contain **no logic**: every step lives in the binary. That is what keeps the `.bat`, the first-run offer and the Settings → Apps entry from ever disagreeing about what "installed" means.

---

## Open questions — status

1. **Scanner field** — resolved. `Scanner` is hardware only (e.g. `"Canon CanoScan 8800F"`); a new `Scanner software` Comments-block key is appended when present (`"Canon CanoScan 8800F + VueScan"`). This key isn't in the vault's `Metadata Standard.md` yet — worth adding there too so a future roll CLI writes it, keeping read/write in sync.
2. **EI-in-film-line rule** — superseded. Originally planned as `"Ilford HP5+ @<EI>"` when EI present, but the second example batch showed real usage never doubles EI onto the film line (it's already on the Exposure line) — so `@EI` is dropped entirely for v1 and deferred to v2 as an opt-in.
3. **Author/Copyright defaults** — resolved, then narrowed in 0.7.0. `Copyright = "All rights reserved. Do not use without permission."` is the shipped fallback; the *artist* is no longer shipped at all. `default_artist` and `owner` are empty in `config.default.toml`, because that file is embedded in every copy of the binary and one photographer's name has no business in another's default output — the app fills both from the Windows account's own name at run time when both are empty (`account.go`, falling back to `ContextEXIF User` for a generic account name), and a name written into `config.toml` always wins. Both are used only when a given JPEG's own EXIF tags are empty. The editable window remains the per-photo override (e.g. stripping the email before sharing somewhere public) — nothing is ever written back to the file.
4. **Additional sections/fields** — resolved by the second example batch: Lens split to its own line, plus new Filter, Location, and FocalLength (exposure line) sections. See the section table and notes above. Filter color-auto-detection and per-copy separator choice are both explicitly noted as v2/v3, not v1.
