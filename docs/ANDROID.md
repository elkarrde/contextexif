# contextexif — Android delivery plan (deferred)

**Status: parked, not scheduled — and the biggest item in this repo's deferred
pile by some distance.** Raised 2026-08-27. Unlike `MACOS.md`, this is not a
port of a bare binary plus a system hook: Android has no such thing, so it is a
real app, in Kotlin, with the Go core bound in. Unlike `MACOS.md`, though,
nothing here is blocked on hardware we do not have — the entire toolchain and
emulator run on the Linux box this is developed on. What stops it is scope, not
access.

Read `DESIGN.md` first: the formatted block, the section rules and the parse
contract are unchanged on Android. What changes is how a photograph reaches the
app, what the user does with the result, and where the configuration lives.

**The name will not be `contextexif`.** Android has no context menus; the idiom
is the share sheet. Noted as a decision to make once, at the end of this
document, because the Linux CLI has the same problem and making the call twice
separately would be a mistake.

---

## What is already portable (verified)

The whole module compiles for Android today, with no source changes and no cgo,
on the 0.7.0 tree:

```sh
GOPROXY=off CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build ./...   # clean
```

That is the parse contract, the renderer, the config model, `save.go`, and the
non-Windows `ui.Present` fallback. Everything this project actually *is* already
runs on Android. What does not exist is the app around it.

---

## The shape: one screen, three ways in

### 1. The share target (the original idea)

An `<intent-filter>` for `ACTION_SEND` with `image/jpeg` puts the app in the
system share sheet: open a photo in the gallery, share, pick this app, get the
block. That is the Android analogue of the Explorer right-click, and it is the
primary entry point.

`ACTION_SEND_MULTIPLE` should be declared too — and **rejected**, with the same
message the desktop's argv check uses ("Select exactly one JPEG."): it is better
to be handed everything and refuse clearly than to silently process only the
first. (This was once argued from a Windows `MultiSelectModel=Document`
"one launch, N argv" contract; tested 2026-09-24, Windows actually launches once
per file — see `DESIGN.md` §"Context menu / invocation rules". The Android
reasoning stands on its own.)

### 2. The launcher icon (decided 2026-08-27)

An app that only exists inside another app's share sheet is a confusing app. So
tapping the icon opens a **file picker**, and the same screen follows: open a
photo, see its metadata, copy it.

The picker should be the Storage Access Framework (`ACTION_OPEN_DOCUMENT`,
filtered to `image/jpeg`), not a home-grown browser over external storage. SAF
returns a `content://` URI with read permission granted for that one file, which
means **no `READ_MEDIA_IMAGES` permission at all** — the app never asks for
access to the photo library, only for the single file the user pointed at. For a
tool that reads private metadata out of personal photographs, "this app cannot
see your library" is worth more than the convenience of a custom gallery grid.

### 3. Open-with (nearly free)

An `ACTION_VIEW` filter on `image/jpeg` puts the app in a file manager's
"Open with" list. It is a few lines of manifest and reuses the same code path as
the other two, and it is the closest thing Android has to the desktop
right-click. Worth having; not worth designing around.

All three converge on one activity holding one `content://` URI. Read it with
`ContentResolver.openInputStream`, hand the bytes to the Go core, render.

---

## The output: the clipboard (decided 2026-08-27)

The clipboard is the point, and the workflow it serves is specific: **start
posting a photograph somewhere, then paste the metadata into whatever caption or
description field that app or site puts in front of you.** Not an export, not a
file — a paste into a text box that is already open and waiting.

That settles a question this document opened with. The alternative was to make
the result itself a share (`ACTION_SEND` of the text onward into the target
app), which is arguably more idiomatic, and it is wrong here: sharing text
onward means leaving the post you are already composing, and it hands the block
to an app that may or may not put it where you wanted. Pasting goes exactly
where the cursor is.

So the screen matches the desktop window: a row per rendered line, each with an
include checkbox and an editable field, copying to the clipboard on open with
every line checked, and a Copy button that re-copies the checked, edited text.
`copy_on_open` and `checked_by_default` mean the same things they do on the
desktop.

Two notes, both in Android's favour:

- Clipboard **writes** from a foreground activity are unrestricted (the reads
  are what Android 10+ locked down, and this app never reads). On Android 13+
  the system shows its own confirmation preview of what was copied, which is a
  better version of the feedback the Linux plan needs `notify-send` for.
- Emoji render in colour, natively, at any size. No `DEFAULT_GUI_FONT` question,
  no Wine-style font gap.

A "Share text" button beside Copy is a reasonable *secondary* action for the
times the destination is a different app entirely. Secondary, not primary.

---

## The Go core in an Android app

`gomobile bind` compiles the Go packages into an `.aar` that Kotlin calls
directly. The exported surface is small — something like "here are the bytes and
the config TOML, give me back the rendered lines" — because `meta.Resolve` and
`render.Lines` already are that shape, and `render.Lines` already returns
per-line `Key` / `Text` / `Unset` / `Checked`, which is exactly what a
`RecyclerView` or a Compose list needs.

This costs cgo and the Android NDK **at build time**. It does not touch the
desktop binary, which stays cgo-free and self-contained; it does mean the
Android artifact is not "one Go file" and that the build has a real toolchain
behind it.

The alternative — reimplementing the parse contract in Kotlin — is rejected
outright. That contract *is* this project: XMP AnalogExif, then the Comments
block with the ExifNotes vocabulary mapped onto it, then the numeric EXIF
fallbacks, first hit wins per field. Two implementations would drift within a
release, and the fixtures that protect it (`fixture_test.go`, nineteen of them)
only protect the Go one. AndroidX's `ExifInterface` is not a shortcut either: it
reads standard EXIF tags, and the layering above those tags is where all the
value is.

---

## What would actually bite

**`ACCESS_MEDIA_LOCATION`, and the 🌐 line.** Since Android 10, media handed to
an app has its **location metadata redacted** unless the app holds that
permission. Without it, a photograph with perfectly good GPS tags renders no
location line and nothing explains why — the worst kind of bug, because the app
looks like it is working. The permission is the fix, but it means a runtime
prompt on a tool that otherwise needs no permissions at all, which is a real
cost to the "this app cannot see anything" pitch above. **Whether the redaction
also applies to a file opened through SAF rather than MediaStore must be checked
on a device before the design is settled** — the answer decides whether the
prompt can be deferred to the first photograph that actually has coordinates,
which would be the nicest outcome.

**Upstream stripping, and who gets blamed for it.** Share from a gallery app and
the bytes arrive intact. Share from a messaging app and you often get a
re-encoded copy with the metadata gone — and this app is the one that appears to
have failed. It needs an explicit empty state saying so ("no metadata found —
the app you shared from may have removed it"), not an empty block. On the
desktop this problem does not exist, because Explorer hands over the file.

**Configuration.** Sections, emoji, joiners and the attribution settings *are*
the rendering behaviour, and a hand-edited TOML in app storage is not an Android
idiom — nobody is going to find it, and the Settings button's whole premise
(open the file in an editor) has no counterpart. This wants a real settings
screen, which is `ROADMAP.md` §"a Settings editor" step 3 in a different
toolkit.

The good news is that `save.go` already carries the hard half. The config
**round-trips losslessly** — `Save` then `Load` compares equal — so the Kotlin
settings screen can hand the Go core a TOML string, get a decoded structure
back, edit it, and hand it back to be re-encoded, with no second config format
and no schema duplication. The embedded default remains the documented copy.

**Storage of the settings themselves.** App-private storage, written through the
Go side for one code path. Not `SharedPreferences` with a key per setting, which
would be a second schema by another name.

---

## Testing, which is the one thing that is easy

Everything needed runs on Linux: the Android SDK, the NDK, Gradle, and an
emulator image. Instrumented tests can drive the share intent directly with
`adb shell am start -a android.intent.action.SEND -t image/jpeg …`, and the
committed fixtures in `testdata/` are exactly the right inputs to push at it —
including `no-exif.jpg` for the empty state and `gps-long-exposure.jpg` for the
`ACCESS_MEDIA_LOCATION` question.

Compare `MACOS.md`, which is blocked on a machine nobody has in reach. Nothing
here would be written blind. That is the strongest argument for Android over
macOS if only one of the two ever happens.

---

## Distribution

- **F-Droid** suits an MPL-2.0 tool with no tracking and no network access, and
  it is where this app's likely users would look first. Its build pipeline is
  fussy about NDK and generated `.aar` artifacts, so the `gomobile` step needs to
  be reproducible from source in their builder — worth checking early rather
  than at release.
- **Google Play** is a $25 one-off, plus the recurring cost of target-API
  updates and a privacy declaration (which is easy here: the app reads one file
  and makes no network calls, ever — the same "no reverse geocoding" line that
  `DESIGN.md` draws).
- **A plain APK** covers friends and a beta with no gatekeeper at all.

No network permission should ever appear in the manifest. That is the strongest
possible statement of what this tool does, and it is enforceable rather than
promised.

---

## The name

`contextexif` is literally true on Windows: it is a context-menu action. On
Android there is no context menu, and on the Linux CLI there is no context
either — so **two** of the three deferred platforms need a different name, which
means the answer is a family, not two independent renamings. Decide it once: a
project name that covers the desktop tool, the CLI and the app, with
`contextexif` kept for the Windows integration where it still says what it does.
That decision belongs with the iso3200.net naming, not with this document.

**Candidate, 2026-08-27: `EmoXIF`** (emoji + EXIF), Neven's, offered as "not the
brightest idea, but an idea; good for now". It is a placeholder to work against
rather than a settled name, and it has the right instinct behind it: it names
the **output** — an emoji-labelled block of EXIF — rather than the mechanism,
which is exactly why `contextexif` does not travel. A name about what comes out
works identically on a share sheet, a shell and a context menu.

Two things to weigh whenever the decision is actually taken, recorded here so
they do not have to be rediscovered:

- "Emo" reads as the music/subculture word before it reads as "emoji" for a lot
  of people, which is either a harmless quirk or a lasting explanation to give,
  depending on taste.
- Capitalisation needs settling with it — `EmoXIF` / `EmoXif` / `emoxif` — since
  the binary name, the module path and the display name all inherit it, and
  `contextexif` currently gets away with being lowercase everywhere and
  `ContextEXIF` in the window caption.

---

## If it is ever picked up: suggested staging

1. **`gomobile bind` spike** (~a day). Prove the `.aar` builds, that the core's
   API surface is small, and that a fixture JPEG renders identically to the
   desktop build. Everything else depends on this working.
2. **One activity, share target only** (~two days). `ACTION_SEND`, the row list,
   copy on open, the empty state. This is already a usable app.
3. **Launcher + SAF picker, and open-with** (~a day). The other two entry
   points, converging on the same screen.
4. **The GPS question** (~half a day, must be on a device):
   `ACCESS_MEDIA_LOCATION`, and whether SAF is exempt.
5. **Settings screen** (~two to three days), over the same TOML through the Go
   side.
6. **Packaging and store presence**, only when there is something to ship.

Stages 1–2 are the honest minimum for something worth installing. Call it a
week to that point with Kotlin already in hand, and meaningfully more without —
which, next to the two days `MACOS.md` costs, is the whole reason this one is
parked rather than queued.

## Not doing

- **A gallery browser of the user's photo library.** SAF gives one file with no
  library permission; a browser would need `READ_MEDIA_IMAGES` and turn a
  single-purpose tool into something that wants to see everything.
- **Writing anything back to the image.** Non-negotiable on every platform, and
  Android is where it would be most tempting, since the editing apps live right
  there.
- **Any network access**, including "just" a camera/lens lookup. When the
  iso3200.net database exists, that is a decision to take deliberately and
  document, not something to let in through the side door of a mobile app.
- **A second parse implementation in Kotlin.** See above; it would be the end of
  one parse contract.
