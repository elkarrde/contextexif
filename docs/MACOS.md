# contextexif — macOS delivery plan (deferred)

**Status: parked, not scheduled — but it is a *port*, not a rewrite, and the
name still means what it says.** Raised 2026-08-27, when the question was
whether the tool could reach the photographers who work on Macs. It can. What
stops it today is not the code: it is that there is no Mac to test on, and no
`wine-check.sh` equivalent to stand in for one.

This document reverses one specific claim the repo made before it: that a
Finder context-menu entry needs an `.app` bundle. It does not — see
"The installer ports" below. That error is why macOS sat under "Not doing"
rather than here.

Read `DESIGN.md` first: everything below is *delivery*, not behaviour. The
formatted block, the section rules, and the parse contract are unchanged on
macOS. What changes is how Finder launches the binary, and what the user gets
instead of the Win32 window.

`LINUX.md` is the sister document, and the two share most of their reasoning —
where they differ, it is noted. The short version of the difference: on Linux
the product has to become a CLI and lose the name along with the window,
because nothing about a shell invocation is *contextual*. On macOS the
right-click is real, so `contextexif` stays literal.

---

## What is already portable (no work)

More than for Linux, because the `_windows.go` / `_other.go` split was drawn in
the right place and macOS rides the `!windows` side of it. Verified
2026-08-27 from the Linux box, on the 0.7.0 tree, with no source changes:

```sh
GOPROXY=off GOOS=darwin GOARCH=arm64 go build ./cmd/contextexif   # clean Mach-O, no cgo
GOPROXY=off GOOS=darwin GOARCH=amd64 go vet ./...                 # clean
```

- `internal/meta` and `internal/render` are pure Go with no platform code.
- `config.OverridePath()` resolves through `os.UserConfigDir()`, i.e.
  `~/Library/Application Support/contextexif/config.toml`. `Load`, `Seed` and
  `Save` need nothing.
- `cmd/contextexif` accepts `--install` / `-install` / `/install` identically,
  and `doRegister` already routes results through `ui.Info` / `ui.ShowError`, so
  a macOS implementation plugs into the existing dispatch untouched.
- `ui.Present` on non-Windows prints the exact block the window shows.
- No cgo anywhere, so cross-compiling from Linux stays a one-liner. Em's
  MacBook Air is Intel, so `GOARCH=amd64` alone covers testing; a universal
  binary (and `lipo`, which only exists on macOS) is a release-day question,
  not a development one.

**One thing is actively wrong today**, and it is three lines: `ui.OpenInEditor`
in `present_other.go` shells out to `xdg-open`, which does not exist on macOS.
The macOS spelling is `open`, and the fix is a build-tag split of that single
function — or a `runtime.GOOS` switch on the command name, which is smaller and
keeps one file. The Settings button is otherwise complete on macOS: `Seed`
already writes to the right place, and TextEdit opens a `.toml` without argument
(the Windows app-picker problem that `settings_editor` exists for does not
arise, though the setting still works if someone prefers BBEdit).

---

## The installer ports (this is the finding)

**A Quick Action is a `.workflow` bundle, not an `.app`.** It is a plain
directory — `Contents/Info.plist` plus `Contents/document.wflow`, both property
lists — installed to `~/Library/Services/`. Per-user, no admin, no installer, no
signing required for one the user installs locally. Which means the model this
project is built on survives the crossing:

| | Windows | macOS |
| --- | --- | --- |
| Where the verb lives | `HKCU\…\SystemFileAssociations\.jpg\shell\contextexif` | `~/Library/Services/Copy image metadata.workflow` |
| Scoped to JPEG by | the `<ext>` key it sits under | the workflow's input UTI (`public.jpeg`) |
| Written by | `-install`, no admin | `-install`, no admin |
| Multi-select | `MultiSelectModel=Document` → one launch *per file* (verb hidden past 15; tested 2026-09-24) | the workflow receives N files in one launch → reject with "Select exactly one JPEG." |

So `internal/shellmenu` grows a `register_darwin.go` beside
`register_windows.go`, writing a directory instead of registry keys, and
`Uninstall` removes only the workflow it created. The pure path/value builders
in `keys.go` have an obvious counterpart: pure plist construction, unit-testable
on any host, exactly as `keys.go` is.

The fiddly part is `document.wflow`. It is a plist describing an Automator
action graph, and hand-authoring one from the spec is not the sane route. The
sane route is to build it **once in Automator on a Mac** ("Quick Action",
receives *image files* in *Finder*, one *Run Shell Script* action, `"$1"`
passed through), then commit it as a template with the binary path as a
placeholder that `-install` substitutes. That is a fifteen-minute job on a Mac
and impossible without one, which is the whole shape of this document.

Two known traps to expect there, neither verified: newly installed Services
sometimes do not appear until the Services cache is refreshed
(`/System/Library/CoreServices/pbs -flush`, or a log out), and the entry lands
under **Quick Actions** in the right-click menu rather than at the top level, so
it is one submenu deeper than the Windows verb.

---

## What is lost, and how to get some of it back

The Win32 window cannot come along: Cocoa means Objective-C, which means cgo,
which ends the cross-compiled dependency-free single binary the project is built
around. Three honest options, cheapest first.

1. **No window — copy and notify.** Render, `pbcopy`, then
   `osascript -e 'display notification …'`. Right-click → the block is on the
   clipboard → paste.

   This is *better* on macOS than the equivalent is on Linux, and the reason is
   worth writing down: the X11 selection belongs to a live process, which is why
   `LINUX.md` needs `xclip` and its fork-and-hold trick. macOS has a real system
   pasteboard — `pbcopy` writes and exits, and the content stays. The whole
   clipboard-ownership section of the Linux plan simply does not exist here.
   (It is also why the Wine lazy-publish trap in `CLAUDE.md` has no macOS
   counterpart.)

2. **AppleScript dialogs**, if the interaction matters more than the looks.
   `choose from list … with multiple selections allowed` maps the per-line
   include checkboxes closely — the user picks which lines to copy — and
   `display dialog … default answer` gives an editable field for a final tweak.
   Two dialogs, `osascript` only, no dependencies, no cgo. It is uglier than the
   Win32 window and it is not a grid, but it keeps the decision the window
   exists for (dropping the `©` line before posting publicly).

3. **cgo, or `purego` + Cocoa** — a real window, at the cost of the single
   self-contained binary, a third dependency, and a Mac to develop against.
   Listed for completeness; it should not gate a first release, and on this
   project's terms it is close to a non-starter.

The `--skip` / `--only` section flags proposed in `LINUX.md` §"What is lost"
apply here unchanged and are shared work: pure argument parsing over
`OrderedSections`, testable on any host, useful in a workflow's shell script.

---

## Distribution: Gatekeeper is the real cost

Everything above is per-user and unsigned, which is fine for a binary you built
yourself and fine for testing. It is **not** fine the moment someone downloads
one:

- A file fetched by a browser carries `com.apple.quarantine`. Unsigned, it
  refuses to open — "cannot be opened because the developer cannot be verified".
- The user-side escapes are right-click → Open (once), or
  `xattr -dr com.apple.quarantine /path/to/contextexif`. Both are fine in a
  README and both lose a share of users who reasonably will not do that.
- The real fix is a Developer ID certificate (Apple Developer Program, ~$99/yr)
  plus notarization and stapling — and Apple's signing tooling runs on macOS, so
  it needs the same machine this document is otherwise blocked on.

For a free niche tool the honest options are "document the `xattr` dance" or
"pay and notarize". Worth deciding *before* announcing it anywhere, not after.

---

## The test machine

There is no `wine-check.sh` for macOS and there will not be one: Darling does
not run Cocoa or Finder integration, and Codeberg CI has no macOS runners. So
unlike the Windows half — which is exercised end to end on Linux, 35 checks
deep, before anything is asked of a real box — every line of the macOS delivery
half would be written blind and verified by hand.

**Candidate hardware (noted 2026-08-27):** a MacBook Air, 2018 or 2019, Intel,
in Em's possession. Intel is not the limitation it sounds like here — `amd64` is
one `GOARCH`, the parse core is architecture-blind, and Finder integration is
the same on both. Parked for the future rather than pursued; the machine has to
be in reach, not merely to exist, before any of this is schedulable.

---

## If it is ever picked up: suggested staging

1. **`open` instead of `xdg-open`** (minutes). Correct today regardless of
   whether the rest happens, since the Settings button is otherwise complete on
   macOS.
2. **Clipboard + notify in `ui.Present`** (~half a day). `pbcopy` and
   `osascript`, plus the tty check so a shell invocation still prints. Useful
   from a plain terminal before any Finder integration exists.
3. **The Quick Action template** (~a day, and the first step that *needs* a
   Mac). Build one in Automator, commit it, teach `-install` / `-uninstall` to
   write and remove it, `keys.go`-style pure builders with host-side tests.
4. **`--skip` / `--only` flags** (~half a day, shared with Linux).
5. **Signing and notarization**, only if it is going to be handed to strangers.

Stages 1–2 are independently useful and carry no risk. Stages 1–3 are the
shippable unit — call it two days with a Mac in hand, plus whatever the
Gatekeeper decision costs.

## Not doing

- **A Finder Sync extension.** *That* genuinely needs an `.app` bundle, a
  containing application, entitlements and signing — and it exists to decorate
  files with badges and sync state, which is not what this tool does. The Quick
  Action is the right primitive.
- **A native Cocoa window.** See option 3 above: cgo ends the single
  dependency-free binary, and the pasteboard makes the window less necessary
  here than it is on Windows.
- **Homebrew, or any packaging.** A tap is a fine idea the day there are users
  asking for one; it is not part of making the tool work.
