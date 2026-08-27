# contextexif — web delivery plan (deferred)

**Status: parked, not scheduled — and the cheapest reach of the four platform
plans by a wide margin.** Raised 2026-08-27, from the question "could a web
version read the metadata without waiting for a potentially big upload?"

The answer turned out to be better than the question: **there is no upload at
all.** A browser can read the first few kilobytes of a file the user picked,
straight off their disk, without sending anything anywhere — and a few kilobytes
is all this tool has ever needed. That makes the web version a static page with
no backend, no accounts, and nothing to keep private, because nothing is ever
transmitted.

It also has a consequence worth taking seriously before scheduling `MACOS.md` or
`ANDROID.md`: a static page reaches Mac, iPhone, Android, Linux and Windows
users at once, with none of the per-platform work — and on Android it may reach
them *through the share sheet*, which was the entire point of the app. See "The
PWA question" below.

Read `DESIGN.md` first: the block, the section rules and the parse contract are
unchanged. What changes is how the bytes arrive and what the user does with the
result.

**This is not called `contextexif` either** — a web page has no context menu.
See `docs/ANDROID.md` §"The name"; of the four deferred platforms, the web page
is arguably the most natural home for a name about the *output* (the current
candidate being `EmoXIF`).

---

## The finding: how little has to be read

Everything this tool reads — the EXIF APP1 segment, the XMP APP1 segment, the
MakerNote inside EXIF — lives in the JPEG's header, before the `SOS` marker
where the entropy-coded image data begins. A reader walks the segment chain
(each segment is a two-byte marker plus a two-byte length), and stops at `SOS`.
It never touches the pixels.

Measured across `testdata/` and the masterdata library, 2026-08-27:

| file | header | file size | fraction |
| --- | --- | --- | --- |
| `IMG_20180726_183819_516.jpg` | 231 B | 1.30 MB | 0.02% |
| `2012-01-10 14.05.42.jpg` | 395 B | 0.78 MB | 0.05% |
| `2010-07-08 12.30.29.jpg` | 7.7 KB | 0.76 MB | 0.96% |
| `IMG_0231.JPG` | 17 KB | 5.71 MB | 0.28% |
| `DSC01294 e.jpg` | 22 KB | 5.85 MB | 0.37% |
| `CGJ_1075 e.jpg` | 27 KB | **24.03 MB** | 0.11% |
| `DSC01296.JPG` | 65 KB | 3.19 MB | 1.95% |

The worst case in a real library is under 2% of the file, and the largest frame
(a 24 MB scan) needs 27 KB. So:

```js
const head = await file.slice(0, 128 * 1024).arrayBuffer();
```

reads 128 KB off disk — not over a network — and covers every file above with
room to spare. A file object from `<input type="file">` or a drop event is a
`Blob`; slicing it is a ranged read, so the remaining 24 MB is never read into
memory at all, let alone uploaded. If a segment chain ran past the buffer (a
huge ICC profile, extended XMP), the walk asks for another slice. The common
case is one read and done, instantly, on a phone, on mobile data.

**This is the whole answer to the original question.** Waiting for an upload is
not a cost to be minimised here; it is a step that does not exist.

---

## What is already portable (verified)

The whole module compiles to WebAssembly today, on the 0.7.0 tree, with no
source changes:

```sh
GOPROXY=off GOOS=js GOARCH=wasm go build ./...          # clean
GOPROXY=off GOOS=js GOARCH=wasm go build ./cmd/contextexif   # 3.56 MB raw
```

| | size |
| --- | --- |
| raw `.wasm` | 3.56 MB |
| gzipped | **0.98 MB** |

That is a one-time, cacheable download for a page that then works offline. It is
not small, and it is the price of not having a second parse implementation —
which is the right trade, for the same reason `ANDROID.md` rejects a Kotlin
rewrite: the contract *is* this project (XMP AnalogExif → the Comments block
with the ExifNotes vocabulary mapped onto it → numeric EXIF fallbacks, first hit
wins per field), and the nineteen fixtures protect only the Go one. The JS
libraries in this space (`exifr`, `exif-js`) read standard EXIF tags; none of
them do the layering above those tags, which is where all the value is.

**TinyGo would shrink the payload substantially and is worth measuring** — but
`BurntSushi/toml` leans on reflection, which is where TinyGo's stdlib support
gets thin. Check before believing it; the fallback is plain Go and a 1 MB
cached download.

---

## The shape: a static page

1. **Get the file.** `<input type="file" accept="image/jpeg">` plus a drop zone
   covers every browser. (`showOpenFilePicker` is nicer and Chromium-only; not
   worth a dependency on it.) On mobile, the same input opens the system photo
   picker — so this works on phones today, with no app.
2. **Slice and walk**, as above. The JS side can either hand the head bytes to
   the wasm core, or — simpler — hand it a slice and let the Go side walk the
   segments, since `exifscalpel`'s `jpeg.Parse` already does exactly that walk.
   The boundary is one call: bytes plus the config TOML in, rendered lines out.
   `render.Lines` already returns per-line `Key` / `Text` / `Unset` / `Checked`,
   which is the shape a list of rows wants.
3. **Show the same screen the desktop shows**: a row per line, an include
   checkbox and an editable field each, plus Copy — and the "unset" rows behind
   a Show unset toggle, exactly as in 0.7.0.

### The clipboard difference

`navigator.clipboard.writeText()` needs a **secure context (https) and a user
gesture**, so a web page cannot copy on load. That is not a compromise to
explain away: it is precisely the `copy_on_open = false` behaviour shipped in
0.7.0, which exists for the same instinct — do not touch someone's clipboard
until they ask. The web version simply has no choice about it, and the Copy
button becomes the only path.

### Configuration

`localStorage` holds the same `config.toml` **as a string**, handed to the Go
side and back through the existing `Load` / `Encode`. The config round-trips
losslessly (`save.go`, tested), so a settings panel is a form over the decoded
structure with no second schema — the same reasoning as `ANDROID.md`. The
embedded default remains the documented copy, and "reset to defaults" is
deleting a key.

---

## The PWA question (this is the strategic part)

A page that can be installed to the home screen changes what the other two plans
are worth:

- **Web Share Target.** An installed PWA can declare `share_target` in its
  manifest and receive **files** from the Android share sheet — which is the
  central idea of `docs/ANDROID.md`, without the Kotlin app, the NDK, the
  `gomobile bind` boundary, or a store listing. It is Chromium-on-Android only;
  **iOS Safari does not implement it**, and it must be verified on a device
  before anything is planned around it.
- **Offline.** A service worker caching the page and the `.wasm` makes it work
  with no connection, which for a 1 MB payload is worth doing on the first
  release rather than later.
- **No permissions.** The user picks a file; the page gets that file. There is
  no library access to request, so the whole `ACCESS_MEDIA_LOCATION` problem
  from `ANDROID.md` does not arise — the browser hands over the file the user
  chose, unredacted.

If the share-target route holds up on a real Android device, **the web version
plausibly retires most of `docs/ANDROID.md`** and reaches iPhone users the
native plan never addressed at all. That is the single most valuable thing to
test early, and it needs one afternoon and one phone.

---

## What would bite

- **HEIC.** iPhones shoot HEIC by default and this reader is JPEG-only. iOS
  often transcodes to JPEG when a file leaves Photos, but "often" is not a
  design. Needs testing on a real device; a clear "this is not a JPEG" message
  is the minimum, and it matters more here than on any other platform because
  the web page is how iPhone users would arrive.
- **Upstream stripping**, same as Android: a photo that has been through a
  messaging app has nothing left to read, and the page will look broken unless
  it says so.
- **The wasm payload** on a slow connection, first visit. Mitigated by caching,
  a service worker, and possibly TinyGo.
- **No context menu, anywhere.** The page cannot be "right-click → copy
  metadata" on any platform. It is a destination you go to, which is a genuinely
  weaker interaction than the Explorer verb — and the reason this does not
  replace the Windows tool.

---

## Hosting

A static page: the `.wasm`, `wasm_exec.js`, one HTML file and one stylesheet. It
belongs on **iso3200.net**, which already has to exist for other reasons (the
camera/lens database, and the "suggest a TOML editor" item in `ROADMAP.md`).
Codeberg Pages would serve it just as well for a preview.

**No network calls, ever** — the same line `DESIGN.md` draws about reverse
geocoding, and on this platform it is verifiable by anyone with devtools open.
That is a stronger privacy claim than any desktop build can make, and it should
be said plainly on the page itself.

---

## If it is ever picked up: suggested staging

1. **A wasm spike** (~a day). Build the core with a small JS boundary, drop a
   fixture JPEG on a bare page, confirm the block matches the desktop build's
   output byte for byte. This is also where the TinyGo question gets answered.
2. **The slice-and-walk read path** (~half a day). 128 KB slice, segment walk,
   the "not a JPEG" and "no metadata found" states.
3. **The screen** (~two days). Rows, checkboxes, editable fields, Show unset,
   Copy. It is the 0.7.0 window in HTML.
4. **PWA + share target** (~a day, needs an Android phone). Manifest, service
   worker, `share_target`; verify a photo shared from the gallery arrives with
   its metadata intact.
5. **Settings panel** (~a day), over the same TOML through the wasm boundary.

Stages 1–3 are a genuinely useful thing on their own — a page you can send to
any photographer on any platform. Stage 4 is the one that decides how much of
`docs/ANDROID.md` still needs building.

## Not doing

- **Any server side.** No upload endpoint, no "we resize it for you", no
  analytics. The moment a byte of somebody's photograph leaves their machine,
  the best property this version has is gone.
- **A second parse implementation in JavaScript.** See above, and `ANDROID.md`;
  it would be the end of one parse contract.
- **Reading anything but the header.** There is no reason to touch the image
  data, and not touching it is what makes a 24 MB file feel like a 27 KB one.
- **Writing anything back to the image.** Non-negotiable on every platform.
