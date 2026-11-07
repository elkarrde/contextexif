# contextexif — Linux delivery plan (deferred)

**Status: parked, not scheduled — but cheaper than it first looked.** The Linux
user base is small next to the Windows one, so this is not on the roadmap.
The first pass at this document assumed Linux needed a port of the Win32
editable window, which is what made it look expensive. It does not. The Linux
shape is **a CLI that copies to the clipboard via `xclip`**, and that collapses
the costly half into a handful of `exec.Command` calls. Nothing here is a
commitment, and nothing in the repo depends on it.

Read `DESIGN.md` first: everything below is *delivery*, not behaviour. The
formatted block, the section rules, and the parse contract are unchanged on
Linux. What changes is how the file manager launches the binary, and what the
user gets instead of a window.

**The CLI will not be called `contextexif`** (noted 2026-08-27): there is no
context menu in a shell invocation, and the name would be describing something
that is not there. The same is true of the Android app in `docs/ANDROID.md`, so
this is **one** family-naming decision rather than two separate renamings —
taken with the iso3200.net naming, and keeping `contextexif` for the Windows
integration where the name is literally true. First candidate, with the
reasoning and the two caveats, is in `docs/ANDROID.md` §"The name": **`EmoXIF`**. Nothing below depends on the
answer; the `.desktop` file's display name and the Thunar action's label are the
only places it would land.

---

## What is already portable (no work)

The `_windows.go` / `_other.go` build-tag split was drawn in the right place, so
this is genuinely a two-file job and not a port:

- `internal/meta` and `internal/render` are pure Go with no platform code.
- `config.OverridePath()` already resolves via `os.UserConfigDir()`, i.e.
  `~/.config/contextexif/config.toml` (or `$XDG_CONFIG_HOME`) — no change needed.
- `cmd/contextexif` already accepts `--install` / `-install` / `/install`
  identically and prints the platform-native flag style in help (`flagPrefix`).
- `doRegister` in `cmd/contextexif/main.go` already routes install results
  through `ui.Info` / `ui.ShowError`, so a Linux implementation plugs into the
  existing dispatch with no changes to `main`.
- `ui.Present` on non-Windows already prints the exact block the Windows window
  shows (`internal/ui/present_other.go`). The CLI path below is that function
  plus a clipboard call — not a rewrite.

Exactly two things are stubs: `shellmenu.Install` / `Uninstall` (return
`ErrUnsupported`, and `-install` prints `platformNote`), and the clipboard/feedback
half of `ui.Present`.

---

## The shape: a CLI, not a window

The Windows product is an editable window with a checkbox per line. The Linux
product should be a **fire-and-forget CLI**: read the JPEG, render the block,
put it on the clipboard, tell the user it happened. Right-click → the metadata
is on the clipboard → paste. No window to dismiss.

This is not a lesser fallback dressed up as a decision. The window exists on
Windows because Explorer has nowhere else to put the output and because the
clipboard there is content-based, so the copy has to happen while something is
open. On Linux, `xclip` covers both.

### `xclip` solves the clipboard-ownership problem

On X11 a selection belongs to a **live process**, not to the system — so a
program that copies and exits leaves the clipboard empty. That is genuinely a
blocker for a fire-and-forget CLI, and it is exactly what `xclip` exists to
handle: it reads stdin, then **forks into the background and stays on as the
selection owner** until another application claims the selection.

Verified on the author's own Xubuntu box (2026-08-25): a script that pipes to
`xclip -selection clipboard` and exits leaves the content pasteable, with the
lingering `xclip` process holding it, and the emoji and middle-dot separators
survive the round-trip byte-for-byte.

Two details worth writing down, both classic ways to get this wrong:

- **`-selection clipboard` is not the default.** Bare `xclip` writes the PRIMARY
  selection (middle-click), not the Ctrl+V clipboard. Always pass it explicitly.
- Pass `-t 'text/plain;charset=utf-8'` so the emoji labels negotiate correctly
  with whatever is pasting.

The alternative — owning the selection ourselves in pure Go via `xgb` — would
mean the process lingering after its work is done to serve selection requests.
That is precisely the job `xclip` already does, and doing it ourselves buys
nothing.

### Degradation ladder, not a hard dependency

Detect at run time, in order: `wl-copy` when `$WAYLAND_DISPLAY` is set, then
`xclip`, then `xsel --clipboard --input` (it daemonises the same way). If none
is present, print the block to stdout and say so — the tool still works, it just
cannot copy. The binary itself stays pure Go and self-contained; the run-time
dependency is optional and detected, which is a different thing from a link-time
one.

On this Xubuntu install, `xclip`, `notify-send` and `zenity` were already
present; `yad` was not. Do not assume any of them.

### Feedback without a window

Launched from a file-manager action there is no terminal, so stdout goes
nowhere and the user gets no confirmation. `notify-send` is the answer: title
`<file> · ContextEXIF`, the rendered block as the body (Xfce's `xfce4-notifyd`
renders multi-line bodies fine). The same channel serves `ui.ShowError` — the
"Select exactly one JPEG." dialog becomes `notify-send -u critical`.

One binary, two behaviours, no flag needed: if stdout is a terminal, print the
block as today; if it is not, notify instead. `os.Stdout.Stat()` plus
`mode & os.ModeCharDevice` is a pure-Go tty check.

### What is lost, and how to get some of it back

The per-line checkboxes and the inline edit go away — on Windows those are the
whole point of the window (unticking the `©` line before posting publicly).
The CLI recovery is flags, not widgets: `--skip=attribution,scanner` and
`--only=camera,film,exposure`, matching the section keys already in
`config.default.toml`. That is pure-Go argument parsing over the existing
`OrderedSections`, testable on any host, and it works in a Thunar action's
command string. It covers the common case (drop a line you don't want) without
a UI.

If an interactive pass is ever wanted, `zenity --text-info --editable` piped
back into the clipboard is the cheap version. `yad --list --checklist --editable`
would reproduce the Windows grid almost exactly, but it is rarely installed.
Neither should gate the first release.

---

## The context-menu entry (the remaining real work)

There is no system-wide context-menu API on Linux. Every file manager has its
own mechanism, so "register the menu entry" means "write N files, one per file
manager that is actually installed". With the window gone, **this is now the
larger half of the job.**

### Xfce / Thunar (the primary target)

Thunar Custom Actions live in `~/.config/Thunar/uca.xml`: one `<action>` element
per entry, with a command, a display name, a stable `<unique-id>`, filename
`<patterns>`, and type conditions (`<image/>` and friends). Scoping to
`*.jpg;*.jpeg` plus the image condition is the analogue of registering only
under `SystemFileAssociations\.jpg`.

Three things to get right, all of which differ from the Windows path:

- **`uca.xml` is shared.** It holds every custom action the user has ever
  defined. Install must parse and merge; uninstall must remove only the element
  carrying our `<unique-id>`. Overwriting the file is not acceptable, and this
  is the one place where a bug destroys user data — unlike the HKCU keys, where
  we own the whole subtree.
- **Thunar rewrites the file from memory on exit.** Writing `uca.xml` while
  Thunar is running can be silently clobbered when it later shuts down. Install
  should tell the user to restart Thunar (`thunar -q`) rather than assume the
  entry is live; verify the actual behaviour of the installed version before
  promising anything smarter.
- **`%f` is the *first* selected file, not all of them.** (Windows turned out
  not to batch either: `MultiSelectModel = Document` launches once per file —
  see `DESIGN.md` §"Context menu / invocation rules", corrected 2026-09-24 —
  so no platform delivers the "one launch, N argv, one error dialog" contract
  this plan originally assumed.) Either accept that multi-select quietly
  acts on one file (`%f`), or use `%F` and let the existing "Select exactly one
  JPEG." guard fire — as a notification, now.

### Other desktops

Roughly in order of how little work each one is:

| Desktop / file manager | Mechanism | Notes |
| --- | --- | --- |
| **Every file manager** | `~/.local/share/applications/contextexif.desktop` with `MimeType=image/jpeg` | Trivial: one file, no merging. Gives "Open With → ContextEXIF" everywhere. Worth doing first even where a proper action exists. |
| Cinnamon / **Nemo** | `~/.local/share/nemo/actions/*.nemo_action` | Easiest real action: an ini file with `Exec=`, `Extensions=jpg;jpeg;`, `Selection=s`. Own file, so no merge. Top-level entry. |
| KDE / **Dolphin** | `~/.local/share/kio/servicemenus/*.desktop` | `MimeType=image/jpeg`; must be executable on current Plasma. Older Plasma reads `~/.local/share/kservices5/ServiceMenus/` — check both. |
| LXQt / **PCManFM** | `$XDG_DATA_HOME/file-manager/actions/*.desktop` | The freedesktop DES-EMA spec — the closest thing to a standard, but Thunar and Dolphin do not honour it. |
| GNOME / **Nautilus** | `~/.local/share/nautilus/scripts/<name>` | An executable shim; paths arrive in `$NAUTILUS_SCRIPT_SELECTED_FILE_PATHS`, not argv. Buried under a *Scripts* submenu; a top-level entry needs a `nautilus-python` extension, i.e. a Python run-time dependency — out of scope. |
| MATE / **Caja** | `~/.config/caja/scripts/` (same shim shape), or `caja-actions` | As Nautilus. |

Each mechanism passes paths differently (`%f`, `%F`, env var), and some launch
the binary once per selected file instead of once for the selection. A Linux
implementation needs a per-mechanism note on which it is, and the shim scripts
need to translate their convention into our one-path argv contract.

---

## Shared work, whichever way it goes

- Split `register_other.go` into `register_linux.go` / `register_darwin.go`.
  `Install` / `Uninstall` signatures stay as they are.
- Keep the `keys.go` pattern: pure builders for paths and file contents,
  unit-tested on any host, with the actual writes behind the build tag. It is
  what makes the Windows registration testable, and it applies unchanged to
  `uca.xml` fragments and `.desktop` files.
- Install should detect which file managers are present (`$XDG_CURRENT_DESKTOP`
  plus `exec.LookPath`), write to each, and report what it wrote; uninstall
  removes all of them. Writing entries for file managers that are not installed
  is harmless but noisy.
- A Linux counterpart to `wine-check.sh` is nearly free, and is now a better fit
  than it was for a window: the assertions are "run the binary on a fixture,
  read the clipboard back with `xclip -o`, diff against the host build's
  output". No `xdotool`, no window geometry, no focus races — the parts of
  `wine-check.sh` that were painful to write.

---

## If it is ever picked up: suggested staging

1. **Clipboard + notify in `ui.Present`** (~half a day). `xclip`/`wl-copy`/`xsel`
   detection, the tty check, `notify-send` for the non-tty path and for errors.
   Immediately useful from a plain shell, before any menu integration exists.
2. **`.desktop` + MIME association** (~half a day). One file, every file
   manager, "Open With → ContextEXIF". Forces the packaging question (where the
   binary lives) early.
3. **Thunar `uca.xml` install/uninstall** (~a day). The merge and `<unique-id>`
   handling, and the `%f` vs `%F` decision.
4. **`--skip` / `--only` section flags** (~half a day), recovering the useful
   part of the per-line checkboxes.
5. **Other file managers**, one at a time, driven by whether anyone asks.

Stage 1 is independently useful and carries no risk; stages 1–3 together are the
shippable unit. Call it two to three days for a Linux release that does the job,
against the week-plus a native window would have cost — but still two to three
days that nobody has asked for yet, which is why it stays parked.

## Not doing

- **A native Linux window.** GTK/Qt mean cgo, which kills the cross-compiled
  dependency-free single binary the project is built around; pure-Go X11 means
  hand-drawing checkboxes and implementing text editing. The CLI is not a
  compromise here, it is the better fit for the platform.
- **macOS** — not *here*, at least: it has its own plan in `docs/MACOS.md`
  (2026-08-27), which corrects the claim this line used to make. A Quick Action
  is a `.workflow` bundle, not an `.app`, so the self-registering installer
  ports; and a real pasteboard means `pbcopy` needs none of the
  selection-ownership machinery above. `platformNote` in `register_other.go`
  keeps the one-line summary for anyone who runs `--install` there.
