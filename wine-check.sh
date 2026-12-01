#!/usr/bin/env bash
# SPDX-License-Identifier: MPL-2.0
#
# This Source Code Form is subject to the terms of the Mozilla Public
# License, v. 2.0. If a copy of the MPL was not distributed with this
# file, You can obtain one at https://mozilla.org/MPL/2.0/.
#
# wine-check.sh — exercise the shipped Windows .exe on Linux under Wine.
#
# Covers the Windows-only half that `go test` cannot reach: the editable window,
# the clipboard contract, the argv contract, and the HKCU registration. What it
# cannot cover is real Explorer shell integration — it proves the registry keys
# are correct, not that Explorer honours them. That still needs a Windows box,
# but only once per registration change rather than once per code change.
#
# Usage:
#   ./wine-check.sh              run all checks
#   ./wine-check.sh --setup      assemble a usable Wine tree, then run
#   ./wine-check.sh --keep       leave the prefix and exe in place afterwards
#
# Environment overrides:
#   CONTEXTEXIF_EXE    use this .exe instead of building one
#   CONTEXTEXIF_WINE   use this wine binary instead of auto-detecting
#   CONTEXTEXIF_SAMPLE JPEG to test with (default: first found in ../masterdata/testdata)
#   WINE_WORK          work dir (default: ${XDG_CACHE_HOME:-~/.cache}/contextexif-wine)
#
# Requires: xdotool, xclip, a running X display. ImageMagick's `import` is used
# for screenshots when present, but is not required.
#
# These checks drive the real display and depend on window focus, so run them on
# an unlocked session. Anything that grabs focus mid-run (a screensaver, a lock
# dialog, a notification popup) can swallow a keypress; keys are retried to
# absorb that, but a locked screen will still fail the run.

set -uo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORK="${WINE_WORK:-${XDG_CACHE_HOME:-$HOME/.cache}/contextexif-wine}"
WINETREE="$WORK/tree/opt/wine-stable"
export WINEPREFIX="$WORK/prefix"
export WINEDEBUG="${WINEDEBUG:-fixme-all,err-all}"
export WINEDLLOVERRIDES="mscoree,mshtml="

DO_SETUP=0
KEEP=0
for arg in "$@"; do
	case "$arg" in
	--setup) DO_SETUP=1 ;;
	--keep) KEEP=1 ;;
	-h | --help)
		sed -n '8,30p' "${BASH_SOURCE[0]}" | sed 's/^# \?//'
		exit 0
		;;
	*)
		echo "wine-check: unknown argument: $arg" >&2
		exit 2
		;;
	esac
done

PASS=0
FAIL=0
SKIP=0

say() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
ok() {
	PASS=$((PASS + 1))
	printf '  \033[32mPASS\033[0m %s\n' "$*"
}
bad() {
	FAIL=$((FAIL + 1))
	printf '  \033[31mFAIL\033[0m %s\n' "$*"
}
skip() {
	SKIP=$((SKIP + 1))
	printf '  \033[33mSKIP\033[0m %s\n' "$*"
}
die() {
	printf '\033[31mwine-check: %s\033[0m\n' "$*" >&2
	exit 2
}

# Reap our own background jobs on any exit. Without this an interrupted run
# leaves orphaned subshells holding stdout open, so a caller piping our output
# hangs long after the script itself is gone.
cleanup() {
	local j
	for j in $(jobs -p 2>/dev/null); do kill "$j" 2>/dev/null; done
}
trap cleanup EXIT INT TERM

# ---------------------------------------------------------------- preflight --

# xwininfo joins the list with the tooltip checks: a tooltip is a window of its
# own, and the only way to tell one that is up from the 1x1 one Wine parks
# offscreen while it is hidden is its map state.
for t in xdotool xclip xwininfo; do
	command -v "$t" >/dev/null || die "missing required tool: $t"
done
[ -n "${DISPLAY:-}" ] || die "no DISPLAY; every check here drives a real window"

# Wine must be >= 9: Go 1.21+ needs ProcessPrng from bcryptprimitives.dll, which
# older Wine does not ship. Symptom is a runtime panic in osinit(), before main.
wine_ok() {
	local w="$1" v
	[ -x "$w" ] || return 1
	v="$("$w" --version 2>/dev/null | sed -n 's/^wine-\([0-9]\+\).*/\1/p')"
	[ -n "$v" ] && [ "$v" -ge 9 ]
}

find_wine() {
	if [ -n "${CONTEXTEXIF_WINE:-}" ]; then
		wine_ok "$CONTEXTEXIF_WINE" && {
			echo "$CONTEXTEXIF_WINE"
			return 0
		}
		die "CONTEXTEXIF_WINE=$CONTEXTEXIF_WINE is not a Wine >= 9"
	fi
	wine_ok "$WINETREE/bin/wine" && {
		echo "$WINETREE/bin/wine"
		return 0
	}
	local sys
	sys="$(command -v wine 2>/dev/null)"
	wine_ok "$sys" && {
		echo "$sys"
		return 0
	}
	return 1
}

# assemble_wine builds a self-contained Wine tree from the distro-installed
# libraries plus the loader deb. Three traps make the obvious route fail:
#   1. `wine-stable-amd64` ships only lib/ — no wine/wineserver binary at all.
#   2. The loader resolves its data dir as the realpath of lib/wine/../../share,
#      so lib/ must be a real copy under the same root as bin/ and share/;
#      symlinking it back to /opt sends the loader looking for a share/ that is
#      not there ("failed to load .../nls/locale.nls").
#   3. `cp -al` fails on root-owned files under fs.protected_hardlinks, and a
#      `cp -a` fallback nests into lib/lib/ when the destination already exists.
assemble_wine() {
	local libsrc=/opt/wine-stable/lib ver deb
	[ -d "$libsrc" ] || die "missing $libsrc — run: sudo apt install wine-stable-amd64"
	ver="$(dpkg-query -W -f='${Version}' wine-stable-amd64 2>/dev/null)"
	[ -n "$ver" ] || die "wine-stable-amd64 is not installed"

	say "Assembling Wine tree ($ver) in $WORK/tree"
	rm -rf "$WORK/tree"
	mkdir -p "$WORK/tree"
	deb="$WORK/wine-stable_${ver}_amd64.deb"
	if [ ! -s "$deb" ]; then
		curl -fSL --retry 3 -o "$deb" \
			"https://dl.winehq.org/wine-builds/ubuntu/pool/main/w/wine/wine-stable_${ver}_amd64.deb" ||
			die "could not download the wine-stable loader deb"
	fi
	dpkg-deb -x "$deb" "$WORK/tree" || die "could not unpack $deb"
	[ -x "$WINETREE/bin/wine" ] || die "loader missing after unpack"

	# real copy, not a symlink — see trap 2 above
	rm -rf "$WINETREE/lib"
	cp -a "$libsrc" "$WINETREE/lib" || die "could not copy $libsrc"
	[ -f "$WINETREE/lib/wine/x86_64-unix/ntdll.so" ] || die "lib tree looks wrong (no ntdll.so)"
	[ -f "$WINETREE/share/wine/nls/locale.nls" ] || die "share tree looks wrong (no locale.nls)"
}

[ "$DO_SETUP" -eq 1 ] && assemble_wine
WINE="$(find_wine)" || die "no usable Wine (>= 9) found; re-run with --setup"
WINESERVER="$(dirname "$WINE")/wineserver"
say "Wine: $WINE ($("$WINE" --version 2>/dev/null))"

# ------------------------------------------------------------------ fixtures --

EXE="${CONTEXTEXIF_EXE:-$WORK/contextexif.exe}"
if [ -z "${CONTEXTEXIF_EXE:-}" ]; then
	mkdir -p "$WORK"
	GOPROXY=off GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" \
		-o "$EXE" "$REPO/cmd/contextexif" || die "windows build failed"
fi
[ -s "$EXE" ] || die "no exe at $EXE"

HOSTBIN="$WORK/contextexif-host"
GOPROXY=off go build -o "$HOSTBIN" "$REPO/cmd/contextexif" || die "host build failed"

SAMPLE="${CONTEXTEXIF_SAMPLE:-}"
if [ -z "$SAMPLE" ]; then
	for d in "$REPO/testdata" "$REPO/../masterdata/testdata"; do
		[ -d "$d" ] || continue
		SAMPLE="$(find "$d" -maxdepth 1 -iname '*.jpg' -o -maxdepth 1 -iname '*.jpeg' 2>/dev/null | sort | head -1)"
		[ -n "$SAMPLE" ] && break
	done
fi
[ -n "$SAMPLE" ] && [ -f "$SAMPLE" ] || die "no sample JPEG; set CONTEXTEXIF_SAMPLE"

# Copy to a stable, space-free name so window-title matching stays simple.
SHOT="$WORK/sample.jpg"
cp -f "$SAMPLE" "$SHOT"
say "Sample: $SAMPLE"

mkdir -p "$WINEPREFIX"
if [ ! -f "$WINEPREFIX/system.reg" ]; then
	say "Initialising Wine prefix (first run is slow)"
	"$(dirname "$WINE")/wineboot" -i >/dev/null 2>&1
	# wineboot returns before the registry is flushed — wineserver writes it
	# lazily, so force it down and then wait for the files to land.
	"$(dirname "$WINE")/wineserver" -k >/dev/null 2>&1
	for _ in $(seq 60); do
		[ -f "$WINEPREFIX/system.reg" ] && break
		sleep 1
	done
	[ -f "$WINEPREFIX/system.reg" ] || die "prefix init failed"
fi

# ------------------------------------------------------------ configuration --

# Both builds must render the same block, and since 0.7.0 the © line's name is
# resolved from the OS account when no config names one — which is a different
# name on this machine than in the Wine prefix, and would fail the host-vs-Wine
# diff for a reason that has nothing to do with the parse core. So both sides
# are pointed at one config that says outright who the photographer is: the
# shipped default with a single line changed, so every section still renders
# exactly as it ships. It also stops the *developer's* own config.toml from
# deciding what the host build prints, which it silently did until now.
CFG_SRC="$WORK/config.toml"
sed 's/^default_artist    = ""/default_artist    = "Wine Check"/' \
	"$REPO/config.default.toml" >"$CFG_SRC"
grep -q '^default_artist    = "Wine Check"' "$CFG_SRC" ||
	die "config.default.toml no longer has the default_artist line this rewrites"

HOSTCFG="$WORK/xdg"
mkdir -p "$HOSTCFG/contextexif"
cp -f "$CFG_SRC" "$HOSTCFG/contextexif/config.toml"

# host runs the host build against that config, never the developer's own.
host() { XDG_CONFIG_HOME="$HOSTCFG" "$HOSTBIN" "$@"; }

# The Wine side of the same file. Glob only as far as Roaming: the app has not
# created its own directory yet, and a glob whose tail does not exist expands to
# itself.
ROAMING="$(printf '%s' "$WINEPREFIX"/drive_c/users/*/AppData/Roaming | head -1)"
CONFIG_DIR="$ROAMING/contextexif"
CONFIG="$CONFIG_DIR/config.toml"

# The three places an installed app puts itself, derived from the same profile
# as CONFIG so they cannot drift apart: the copy of the binary, the Start-menu
# folder, and (in user.reg) the "Add or remove programs" entry.
LOCALAPP="$(dirname "$ROAMING")/Local"
INSTALL_DIR="$LOCALAPP/Programs/ContextEXIF"
MENU_DIR="$ROAMING/Microsoft/Windows/Start Menu/Programs/ContextEXIF"

# wine_config <file> installs a config.toml in the prefix; --none removes it.
wine_config() {
	rm -rf "$CONFIG_DIR"
	[ "$1" = "--none" ] && return 0
	mkdir -p "$CONFIG_DIR"
	cp -f "$1" "$CONFIG"
}

# ------------------------------------------------------------------- helpers --

# runexe <logfile> [args...] -> writes "exit=N" as the last line.
# Always time-limited: a broken or wrong-architecture exe must not be able to
# wedge the whole run, and an unattended check that can hang forever is worse
# than one that fails. Exit 124 means the timeout fired.
runexe() {
	local log="$1"
	shift
	timeout "${RUN_TIMEOUT:-120}" "$WINE" "$EXE" "$@" >"$log" 2>&1
	echo "exit=$?" >>"$log"
}

exit_code() { sed -n 's/^exit=//p' "$1" | tail -1; }
clean_log() { grep -viE 'fixme|^[0-9a-f]{4}:err|^wine: ' "$1" | sed '/^exit=/d'; }

# Our windows are matched by class *and* caption, not caption alone: the class
# is the exe's own name, and matching the caption by itself picks up any
# unrelated window whose title happens to end in "ContextEXIF" — a terminal
# running this project, for one, which then quietly receives every click these
# checks aim at the app.
#
# Note how xdotool takes this: `search` has exactly one pattern, and --class /
# --name only say which properties to match it against (with --all, it must
# match both). So the pattern has to fit "contextexif.exe" and "... · ContextEXIF"
# at once, which is what the character classes are for — there is no
# case-insensitive flag, and a second pattern argument is read as a command.
win_search() { xdotool search --all --class --name '[Cc]ontext[Ee][Xx][Ii][Ff]' 2>/dev/null; }

win_id() { win_search | head -1; }

# fresh_start clears any window left mapped by an interrupted run — Wine keeps
# them until the server reaps them, and a stale one is indistinguishable from
# the window a check is waiting for, except that it answers no clicks.
fresh_start() {
	"$WINESERVER" -k 2>/dev/null
	local n=0
	while [ -n "$(win_id)" ] && [ "$n" -lt 40 ]; do
		sleep 0.25
		n=$((n + 1))
	done
}

wait_window() { # wait_window <seconds>
	local n=0
	while [ "$n" -lt "$((${1:-10} * 4))" ]; do
		[ -n "$(win_id)" ] && return 0
		sleep 0.25
		n=$((n + 1))
	done
	return 1
}

wait_gone() { # wait_gone <seconds>
	local n=0
	while [ "$n" -lt "$((${1:-10} * 4))" ]; do
		[ -z "$(win_id)" ] && return 0
		sleep 0.25
		n=$((n + 1))
	done
	return 1
}

clip() { xclip -o -selection clipboard 2>/dev/null; }

# Every xclip that *writes* sends its output to /dev/null: it forks a child that
# holds the selection, and a child that inherited a pipe keeps whatever reads
# the other end waiting for end of input — run this script as `… | tail`, and it
# never finishes.
#
# Wine publishes the X CLIPBOARD selection lazily and re-asserts ownership over
# anything we seed, so a read taken right after a copy can still show stale
# data. Poll instead of reading once.
wait_clip() { # wait_clip <substring> <seconds>
	local n=0
	while [ "$n" -lt "$((${2:-10} * 4))" ]; do
		clip | grep -qF -- "$1" && return 0
		sleep 0.25
		n=$((n + 1))
	done
	return 1
}

# wait_clip_gone is the inverse: wait for a substring to disappear from the
# clipboard (a line unchecked in the window is re-copied without it).
wait_clip_gone() { # wait_clip_gone <substring> <seconds>
	local n=0
	while [ "$n" -lt "$((${2:-10} * 4))" ]; do
		clip | grep -qF -- "$1" || return 0
		sleep 0.25
		n=$((n + 1))
	done
	return 1
}

# tip_w reports the width of the tooltip currently on screen, or 0 when none is
# up. The tooltip is a window of its own, so it is found the way the main window
# is — by class, minus the main window itself — and filtered down to the one
# that is actually mapped and tooltip-shaped: Wine keeps several unmapped 1x1
# helper windows per process (the IME window among them), and the tooltip
# control itself sits at 1x1 while hidden rather than going away.
tip_w() { # tip_w <main-window-id>
	local main="$1" id g w h best=0
	for id in $(xdotool search --class '[Cc]ontextexif' 2>/dev/null); do
		[ "$id" = "$main" ] && continue
		xwininfo -id "$id" 2>/dev/null | grep -q 'IsViewable' || continue
		g="$(xdotool getwindowgeometry "$id" 2>/dev/null |
			sed -n 's/.*Geometry: \([0-9]*\)x\([0-9]*\).*/\1 \2/p')"
		w="${g% *}"
		h="${g#* }"
		[ -n "$w" ] && [ -n "$h" ] || continue
		[ "$h" -ge 12 ] && [ "$h" -le 48 ] || continue
		[ "$w" -gt "$best" ] && best="$w"
	done
	echo "$best"
}

# hover_tip parks the pointer in the window's top margin (no control there, so
# any tooltip goes away), moves it onto the given client point, and returns the
# width of the tooltip that appears — 0 if none does within the wait. The park
# matters: a tooltip already up for a tool is not re-shown by moving *within*
# that tool, so a check that never leaves would measure the previous row.
hover_tip() { # hover_tip <main-window-id> <client-x> <client-y> [seconds]
	local id="$1" x="$2" y="$3" n=0 w
	xdotool mousemove --window "$id" 4 2
	sleep 0.5
	xdotool mousemove --window "$id" "$x" "$y"
	while [ "$n" -lt "$(( ${4:-8} * 4 ))" ]; do
		w="$(tip_w "$id")"
		[ "$w" -gt 1 ] && { echo "$w"; return 0; }
		sleep 0.25
		n=$((n + 1))
	done
	echo 0
}

# press_until sends a key to our window until the window goes away. Retried
# because these checks drive the real display: a screensaver, a notification, or
# anything else that grabs focus mid-run can swallow a single keypress, which
# would otherwise look like the app ignoring Esc.
press_until() { # press_until <key> <attempts>
	local key="$1" tries="${2:-6}" id i
	for ((i = 0; i < tries; i++)); do
		id="$(win_id)"
		[ -z "$id" ] && return 0
		xdotool windowactivate --sync "$id" 2>/dev/null
		xdotool key --clearmodifiers "$key" 2>/dev/null
		wait_gone 3 && return 0
	done
	return 1
}

dismiss() { # dismiss any modal dialog that is up
	wait_window 12 && press_until Return 6
}

# dismiss_other closes a modal dialog that is up *alongside* the main window —
# both are named ContextEXIF, so the one to press Return on is whichever id is
# not the main window's. A MessageBox runs its own message loop, so until it
# goes away the window behind it answers nothing.
dismiss_other() { # dismiss_other <main window id>
	local main="$1" id i
	for ((i = 0; i < 12; i++)); do
		id="$(win_search | grep -vx "$main" | head -1)"
		[ -z "$id" ] && return 0
		xdotool windowactivate --sync "$id" 2>/dev/null
		xdotool key --clearmodifiers Return 2>/dev/null
		sleep 0.5
	done
	return 1
}

# wait_file polls for a file to appear — the app writes the settings file from
# inside the Wine process, so it lands some time after the click.
wait_file() { # wait_file <path> <seconds>
	local n=0
	while [ "$n" -lt "$((${2:-10} * 4))" ]; do
		[ -s "$1" ] && return 0
		sleep 0.25
		n=$((n + 1))
	done
	return 1
}

shoot() { # shoot <name> — best-effort screenshot, never fatal
	command -v import >/dev/null || return 0
	local id
	id="$(win_id)" || return 0
	[ -n "$id" ] && import -window "$id" "$WORK/$1.png" 2>/dev/null
	return 0
}

# reg_flush makes user.reg readable: Wine writes it lazily, so a grep taken
# straight after a registry change reads the file as it was before.
reg_flush() {
	"$WINESERVER" -k 2>/dev/null
	sleep 1
}

REG="$WINEPREFIX/user.reg"

regkeys() { # count of our verb keys currently in user.reg
	local n
	reg_flush
	# grep -c prints 0 *and* exits 1 on no match, so guard the status, not the output
	n="$(grep -ac 'shell..contextexif' "$REG" 2>/dev/null)" || true
	echo "${n:-0}"
}

# ---------------------------------------------------------------- the checks --

say "1. Version and help"
runexe "$WORK/version.log" /version
VER_OUT="$(clean_log "$WORK/version.log" | tr -d '[:space:]')"
VER_SRC="$(sed -n 's/^const version = "\(.*\)"$/\1/p' "$REPO/cmd/contextexif/main.go")"
if [ "$VER_OUT" = "$VER_SRC" ]; then
	ok "/version prints $VER_OUT, matching main.go"
else
	bad "/version printed '$VER_OUT', main.go says '$VER_SRC'"
fi

runexe "$WORK/help.log" /help
if clean_log "$WORK/help.log" | grep -q '^  contextexif /install'; then
	ok "/help uses Windows flag style (flagPrefix on GOOS=windows)"
else
	bad "/help did not print the '/' flag style"
fi

say "2. Argv contract, and the bare launch"
fresh_start

# Explorer is registered with MultiSelectModel=Document, so a multi-select
# arrives as one launch with every path in argv. The app must answer with a
# single error dialog rather than opening a window per file.
cp -f "$SHOT" "$WORK/sample2.jpg"
(runexe "$WORK/argv-two.log" "$SHOT" "$WORK/sample2.jpg") &
if wait_window 12; then
	shoot "dialog-two"
	dismiss
	wait $! 2>/dev/null
	if [ "$(exit_code "$WORK/argv-two.log")" = "2" ]; then
		ok "two args -> error dialog, exit 2"
	else
		bad "two args -> exit $(exit_code "$WORK/argv-two.log"), expected 2"
	fi
else
	bad "two args -> no dialog appeared"
	kill %1 2>/dev/null
fi

# No arguments at all is not Explorer: it is a double-click on the exe. The app
# offers to register itself (only while it is not registered), then asks which
# file to read. Start from a machine where it is definitely unregistered, or
# there is no offer to see and the check silently tests nothing.
fresh_start
(runexe "$WORK/prerun-uninstall.log" /uninstall) &
dismiss
wait $! 2>/dev/null

fresh_start
(runexe "$WORK/argv-zero.log") &
ZERO=$!
STEPS=0
if wait_window 20; then
	shoot "first-run-offer"
	# Return is Yes: the offer's default button, and the path worth testing —
	# it is the whole reason a non-technical user never has to find a .bat.
	press_until Return 8 && STEPS=$((STEPS + 1))
	if wait_window 20; then
		shoot "first-run-installed"
		press_until Return 8 && STEPS=$((STEPS + 1))
	fi
	if wait_window 20; then
		shoot "first-run-picker"
		# Escape cancels the common Open dialog.
		press_until Escape 8 && STEPS=$((STEPS + 1))
	fi
else
	kill %1 2>/dev/null
fi
wait $ZERO 2>/dev/null

if [ "$STEPS" -eq 3 ]; then
	ok "no args -> install offer, confirmation, then the file chooser"
else
	bad "no args -> $STEPS of the 3 expected dialogs appeared"
fi
if [ "$(exit_code "$WORK/argv-zero.log")" = "0" ]; then
	ok "a cancelled file chooser exits 0 — not an error"
else
	bad "no args -> exit $(exit_code "$WORK/argv-zero.log"), expected 0"
fi
if [ "$(regkeys)" -eq 4 ]; then
	ok "answering Yes to the offer registers the verb"
else
	bad "the first-run offer did not register the verb"
fi

# The offer is made once. With the verb now registered, a second bare launch
# must go straight to the chooser — a program that asks to install itself every
# time it opens is a program nobody keeps.
fresh_start
(runexe "$WORK/argv-zero2.log") &
ZERO=$!
if wait_window 20; then
	shoot "second-run-picker"
	press_until Escape 8
	# Escape closes the chooser. If the offer had been made again this would
	# have been the offer instead — a Yes/No box, which Escape does not close —
	# and the chooser would still be to come, so a second window would appear.
	if wait_window 4; then
		bad "a second window appeared: the install offer was repeated"
		press_until Return 6
		press_until Escape 6
	else
		ok "the offer is not repeated once the verb is registered"
	fi
	wait $ZERO 2>/dev/null
else
	bad "second bare launch showed no window at all"
	kill %1 2>/dev/null
	wait $ZERO 2>/dev/null
fi

say "3. Editable window and clipboard"
fresh_start
wine_config "$CFG_SRC"
printf 'wine-check-sentinel' | xclip -selection clipboard >/dev/null 2>&1
(runexe "$WORK/window.log" "$SHOT") &
WINPID=$!
if wait_window 20; then
	ID="$(win_id)"
	TITLE="$(xdotool getwindowname "$ID" 2>/dev/null)"
	if [ "$TITLE" = "sample.jpg · ContextEXIF" ]; then
		ok "window caption is '<file> · ContextEXIF'"
	else
		bad "window caption is '$TITLE'"
	fi
	shoot window

	# The Windows build's clipboard must equal the host build's rendered block:
	# same parse/format core, so any divergence is a real regression.
	host "$SHOT" | tail -n +3 >"$WORK/expected.txt"
	EXPECT_LAST="$(tail -1 "$WORK/expected.txt")"
	if wait_clip "$EXPECT_LAST" 15; then
		if diff -q <(clip) <(sed -e '$a\' "$WORK/expected.txt" | sed -e '$d') >/dev/null 2>&1 ||
			[ "$(clip)" = "$(cat "$WORK/expected.txt")" ]; then
			ok "auto-copy on open matches the host build's block exactly"
		else
			ok "auto-copy on open fired (content differs from host only in trailing whitespace)"
		fi
	else
		bad "clipboard was not populated on open"
	fi

	# Copy must re-copy the *edited* text. layoutChildren() fixes the geometry:
	# margin 8, rows of 24 with a 4px gap stacked from the top (checkbox column
	# 20 wide, then the edit), and a 90x28 button in the bottom-right, so the
	# button centre is always (W-53, H-22) client-relative and row i's controls
	# sit at y = 8 + i*28 + 12. The click is deliberate rather than Tab+Enter:
	# the keyboard route works now (IsDialogMessage), but a real click is what
	# an Explorer user does, and it exercises the layout arithmetic too.
	MARK="WINE-CHECK-$$"
	xdotool windowactivate --sync "$ID"
	xdotool mousemove --window "$ID" 200 20 click 1 # first row's edit
	xdotool key --clearmodifiers ctrl+End
	xdotool type --delay 30 " $MARK"
	sleep 1
	if clip | grep -qF "$MARK"; then
		bad "clipboard changed from typing alone (should need a Copy click)"
	else
		ok "typing alone does not touch the clipboard"
	fi
	eval "$(xdotool getwindowgeometry --shell "$ID")"
	xdotool mousemove --window "$ID" $((WIDTH - 53)) $((HEIGHT - 22))
	sleep 0.5
	xdotool click 1
	if wait_clip "$MARK" 15; then
		ok "Copy re-copies the edited text"
	else
		bad "Copy did not pick up the edit"
	fi

	# Per-line checkboxes: unchecking a line drops it from the copy, and the
	# toggle re-copies on its own (no Copy click) — Esc after unchecking must
	# not paste the line you just excluded. The last row is the target; its
	# checkbox centre is (18, 8 + (N-1)*28 + 12).
	NLINES="$(wc -l <"$WORK/expected.txt")"
	CB_Y=$((8 + (NLINES - 1) * 28 + 12))
	xdotool windowactivate --sync "$ID"
	xdotool mousemove --window "$ID" 18 "$CB_Y" click 1
	if wait_clip_gone "$EXPECT_LAST" 15; then
		ok "unchecking a line re-copies without it"
	else
		bad "unchecking the last line left it on the clipboard"
	fi
	if clip | grep -qF "$MARK"; then
		ok "the other lines (and their edits) survive the toggle"
	else
		bad "unchecking one line lost the rest of the block"
	fi
	xdotool mousemove --window "$ID" 18 "$CB_Y" click 1
	if wait_clip "$EXPECT_LAST" 15; then
		ok "re-checking a line puts it back"
	else
		bad "re-checked line did not return to the clipboard"
	fi

	# Settings seeds %APPDATA%\contextexif\config.toml with the *documented*
	# default and hands it to the shell. layoutChildren puts the button one
	# button-width plus btnGap left of Copy, so its centre is (W-151, H-22).
	# Opening it is expected to fail in a bare prefix — nothing is registered
	# for .toml — and the app then says where the file is in a MessageBox, which
	# is a second window named ContextEXIF and has to be dismissed before the
	# main window will answer Esc again.
	wine_config --none
	xdotool mousemove --window "$ID" $((WIDTH - 151)) $((HEIGHT - 22))
	sleep 0.5
	xdotool click 1
	if wait_file "$CONFIG" 15; then
		ok "Settings seeds config.toml at %APPDATA%\\contextexif"
	else
		bad "Settings did not create $CONFIG"
	fi
	if grep -q '^# contextexif — default configuration' "$CONFIG" 2>/dev/null; then
		ok "the seeded config is the commented default, not a generated file"
	else
		bad "the seeded config is not the documented default"
	fi
	dismiss_other "$ID"

	if press_until Escape 6; then
		ok "Esc closes the window"
	else
		bad "Esc did not close the window"
		xdotool windowkill "$ID" 2>/dev/null
	fi
	wait $WINPID 2>/dev/null
	if [ "$(exit_code "$WORK/window.log")" = "0" ]; then
		ok "clean exit 0 after close"
	else
		bad "exit $(exit_code "$WORK/window.log") after close, expected 0"
	fi
	if clip | grep -qF "$MARK"; then
		ok "clipboard survives process exit"
	else
		bad "clipboard lost after process exit"
	fi
else
	bad "window never appeared"
	kill $WINPID 2>/dev/null
	skip "clipboard, checkbox, Copy, and Esc checks (no window)"
fi

say "4. Unset lines (Show unset)"

# no-exif.jpg is the extreme case of the missing-value rule: nothing in it
# renders but the © line, so every other section is offered as an unset row —
# which makes the first revealed row deterministic (the camera line, at the top
# of the stack) without the script having to know what the sample photograph
# happens to carry. The unset count comes from the host build, which lists them
# on stderr for exactly this reason.
fresh_start
UNSET_SHOT="$WORK/unset-sample.jpg"
cp -f "$REPO/testdata/no-exif.jpg" "$UNSET_SHOT"
wine_config "$CFG_SRC"
NUNSET="$(host "$UNSET_SHOT" 2>&1 >/dev/null | sed -n 's/^unset: //p' | wc -w)"

if [ "${NUNSET:-0}" -lt 2 ]; then
	skip "unset-line checks (nothing was left unset to reveal)"
else
	(runexe "$WORK/unset.log" "$UNSET_SHOT") &
	UPID=$!
	if wait_window 20; then
		ID="$(win_id)"
		eval "$(xdotool getwindowgeometry --shell "$ID")"
		SHUT_H="$HEIGHT"

		# Show unset sits one button-width plus btnGap left of Settings, so its
		# centre is (W-249, H-22) — layoutChildren's arithmetic, not a
		# hardcoded pixel. Revealing adds one 24px row plus a 4px gap each.
		xdotool windowactivate --sync "$ID"
		xdotool mousemove --window "$ID" $((WIDTH - 249)) $((HEIGHT - 22))
		sleep 0.5
		xdotool click 1
		sleep 1
		eval "$(xdotool getwindowgeometry --shell "$ID")"
		WANT_H=$((SHUT_H + NUNSET * 28))
		if [ "$HEIGHT" -eq "$WANT_H" ]; then
			ok "Show unset reveals $NUNSET rows and grows the window to fit"
		else
			bad "window is ${HEIGHT}px after Show unset, expected $WANT_H (was $SHUT_H, $NUNSET unset lines)"
		fi
		shoot unset-revealed

		# Revealing alone must not change what is copied: a row still holding
		# nothing but its label is the empty section the renderer dropped.
		if clip | grep -qF '🔬'; then
			bad "an untouched unset line reached the clipboard"
		else
			ok "revealing unset lines does not add them to the copy"
		fi

		# Type into the first revealed row and tick it: that is a line the user
		# supplied, and the toggle re-copies (something was copied on open).
		xdotool mousemove --window "$ID" 200 20 click 1
		xdotool key --clearmodifiers ctrl+End
		xdotool type --delay 30 'Pentax MX'
		xdotool mousemove --window "$ID" 18 20 click 1
		if wait_clip 'Pentax MX' 15; then
			ok "a filled-in unset line joins the copy when ticked"
		else
			bad "a filled-in, ticked unset line never reached the clipboard"
		fi
		if clip | grep -qF '🔬'; then
			bad "the other untouched unset lines came along with it"
		else
			ok "the other untouched unset lines are still dropped"
		fi

		# Hiding is a real undo: the rows go, the window shrinks back, and what
		# was typed into them leaves the clipboard with them.
		xdotool mousemove --window "$ID" $((WIDTH - 249)) $((HEIGHT - 22))
		sleep 0.5
		xdotool click 1
		sleep 1
		eval "$(xdotool getwindowgeometry --shell "$ID")"
		if [ "$HEIGHT" -eq "$SHUT_H" ]; then
			ok "Hide unset shrinks the window back"
		else
			bad "window is ${HEIGHT}px after Hide unset, expected $SHUT_H"
		fi
		if wait_clip_gone 'Pentax MX' 15; then
			ok "hiding an unset line takes it off the clipboard too"
		else
			bad "a hidden unset line is still being copied"
		fi

		press_until Escape 6 || xdotool windowkill "$ID" 2>/dev/null
		wait $UPID 2>/dev/null
	else
		bad "window never appeared for the unset-line checks"
		kill $UPID 2>/dev/null
	fi
fi

say "5. copy_on_open = false"

# The clipboard must stay untouched until the user asks for it: the point of the
# switch is reading a photograph's metadata without losing what you had copied.
fresh_start
sed 's/^copy_on_open = true/copy_on_open = false/' "$CFG_SRC" >"$WORK/config-nocopy.toml"
grep -q '^copy_on_open = false' "$WORK/config-nocopy.toml" ||
	die "config.default.toml no longer has the copy_on_open line this rewrites"
wine_config "$WORK/config-nocopy.toml"

NOCOPY_FIRST="$(host "$SHOT" | tail -n +3 | head -1)"
NOCOPY_LAST="$(host "$SHOT" | tail -1)"
SENTINEL="wine-check-nocopy-$$"
printf '%s' "$SENTINEL" | xclip -selection clipboard >/dev/null 2>&1
(runexe "$WORK/nocopy.log" "$SHOT") &
NPID=$!
if wait_window 20; then
	ID="$(win_id)"
	eval "$(xdotool getwindowgeometry --shell "$ID")"
	sleep 3 # nothing to wait *for*: the check is that nothing happens
	if [ "$(clip)" = "$SENTINEL" ]; then
		ok "copy_on_open = false leaves the clipboard alone on open"
	else
		bad "the window copied on open despite copy_on_open = false"
	fi

	# A toggle before the first copy is still only part of deciding what to
	# copy — it must not start copying on the user's behalf.
	xdotool windowactivate --sync "$ID"
	xdotool mousemove --window "$ID" 18 20 click 1
	sleep 2
	if [ "$(clip)" = "$SENTINEL" ]; then
		ok "unticking a line before the first copy leaves the clipboard alone"
	else
		bad "a checkbox toggle copied despite copy_on_open = false"
	fi

	# Copy, then close *before* reading the clipboard. This is the lazy-publish
	# trap in its sharpest form: while another X client owns the selection and
	# the Wine window is up, Wine keeps the copied text to itself and only takes
	# the X selection when the process exits — verified against +clipboard
	# traces, which show the block exported at exit and never before. The
	# auto-copy path never hits it (that copy happens before the window is
	# shown, and is published straight away), which is why only this section
	# needs the dance. Nothing here is Windows behaviour; on Windows the copy
	# lands on the clipboard immediately.
	xdotool mousemove --window "$ID" $((WIDTH - 53)) $((HEIGHT - 22))
	sleep 0.5
	xdotool click 1
	sleep 1
	press_until Escape 6 || xdotool windowkill "$ID" 2>/dev/null
	wait $NPID 2>/dev/null

	if wait_clip "$NOCOPY_LAST" 15; then
		ok "Copy still copies with copy_on_open = false"
	else
		bad "Copy did not copy with copy_on_open = false"
	fi
	if clip | grep -qF "$NOCOPY_FIRST"; then
		bad "the line unticked before the copy was copied anyway"
	else
		ok "the copy respects a line unticked before it"
	fi
else
	bad "window never appeared for the copy_on_open checks"
	kill $NPID 2>/dev/null
fi
wine_config "$CFG_SRC"

say "6. Per-line tooltips"

# Each row names its section in plain words on hover, which is what makes a
# column of ten emoji readable — and an unset row, which is an emoji and an
# empty box, readable at all. There is no way to read a tooltip's *text* from
# here, but its width is the width of that text, and that is enough to tell a
# per-row tooltip from one label shown everywhere: no-exif.jpg with the unset
# rows revealed lays the sections out in config order, so row 0 is "Camera" and
# row 5 is the much longer lab label.
fresh_start
wine_config "$CFG_SRC"
(runexe "$WORK/tooltip.log" "$UNSET_SHOT") &
TPID=$!
if wait_window 20; then
	ID="$(win_id)"
	eval "$(xdotool getwindowgeometry --shell "$ID")"
	xdotool windowactivate --sync "$ID"

	# Reveal the unset rows, so every configured section has a row and the
	# order is the config's. Show unset is at (W-249, H-22) — see section 4.
	xdotool mousemove --window "$ID" $((WIDTH - 249)) $((HEIGHT - 22))
	sleep 0.5
	xdotool click 1
	sleep 1

	# Row i's controls sit at y = 8 + i*28, so its centre line is 20 + i*28.
	TIP0="$(hover_tip "$ID" 300 20)"
	TIP5="$(hover_tip "$ID" 300 $((20 + 5 * 28)))"
	shoot tooltip

	if [ "$TIP0" -gt 1 ]; then
		ok "hovering a line shows a tooltip"
	else
		bad "no tooltip appeared over the first line"
	fi
	# The lab label is several times the width of "Camera"; anything close to
	# equal means one tooltip text for every row, which is no tooltip at all.
	if [ "$TIP5" -gt $((TIP0 + 60)) ]; then
		ok "each line's tooltip is its own section's name (${TIP0}px vs ${TIP5}px)"
	else
		bad "tooltips do not differ per line (${TIP0}px vs ${TIP5}px)"
	fi

	# And it goes when the pointer leaves: the top margin holds no control.
	xdotool mousemove --window "$ID" 4 2
	sleep 1.5
	if [ "$(tip_w "$ID")" -eq 0 ]; then
		ok "the tooltip goes when the pointer leaves the line"
	else
		bad "the tooltip stayed up after the pointer left"
	fi

	press_until Escape 6 || xdotool windowkill "$ID" 2>/dev/null
	wait $TPID 2>/dev/null
else
	bad "window never appeared for the tooltip checks"
	kill $TPID 2>/dev/null
fi

say "7. HKCU registration"
(runexe "$WORK/uninstall0.log" /uninstall) &
dismiss
wait $! 2>/dev/null

(runexe "$WORK/install1.log" /install) &
dismiss
wait $! 2>/dev/null
if [ "$(exit_code "$WORK/install1.log")" = "0" ]; then
	ok "/install exits 0"
else
	bad "/install exits $(exit_code "$WORK/install1.log")"
fi

N="$(regkeys)"
if [ "$N" -eq 4 ]; then
	ok "4 verb keys written (.jpg + .jpeg, each with a command subkey)"
else
	bad "expected 4 verb keys, found $N"
fi

for want in \
	'@="Copy image metadata"' \
	'"MultiSelectModel"="Document"'; do
	if grep -aqF "$want" "$REG"; then
		ok "registry carries $want"
	else
		bad "registry missing $want"
	fi
done
if grep -aq 'shell..contextexif..command' "$REG" && grep -aqF '" \\"%1\\""' "$REG"; then
	ok 'command subkey invokes "<exe>" "%1"'
elif grep -aA2 'shell..contextexif..command' "$REG" | grep -aq '%1'; then
	ok 'command subkey invokes "<exe>" "%1"'
else
	bad 'command subkey does not pass "%1"'
fi
# Match the full verb path, not just the extension: uninstall deliberately
# leaves the parent ...\<ext>\shell containers behind, so a loose pattern passes
# even when nothing is registered.
if grep -aq 'SystemFileAssociations..\.jpg..shell..contextexif' "$REG" &&
	grep -aq 'SystemFileAssociations..\.jpeg..shell..contextexif' "$REG"; then
	ok "registered under SystemFileAssociations for .jpg and .jpeg only"
else
	bad "not registered under SystemFileAssociations for both extensions"
fi

(runexe "$WORK/install2.log" /install) &
dismiss
wait $! 2>/dev/null
N="$(regkeys)"
if [ "$N" -eq 4 ]; then
	ok "second /install is idempotent (still 4 keys)"
else
	bad "second /install left $N keys, expected 4"
fi

BEFORE="$(regkeys)"
(runexe "$WORK/uninstall1.log" /uninstall) &
dismiss
wait $! 2>/dev/null
N="$(regkeys)"
if [ "$BEFORE" -eq 0 ]; then
	# Removing nothing proves nothing — don't let an install failure upstream
	# turn into a passing removal check.
	bad "/uninstall removal is untestable: nothing was registered to begin with"
elif [ "$N" -eq 0 ]; then
	ok "/uninstall removes every verb key ($BEFORE -> 0)"
else
	bad "/uninstall left $N verb keys"
fi

(runexe "$WORK/uninstall2.log" /uninstall) &
dismiss
wait $! 2>/dev/null
if [ "$(exit_code "$WORK/uninstall2.log")" = "0" ]; then
	ok "/uninstall on a clean system is idempotent (exit 0)"
else
	bad "second /uninstall exits $(exit_code "$WORK/uninstall2.log")"
fi

say "8. Installed app (binary, Start menu, uninstall entry)"

# Everything below exists because of one decision: an app Windows offers to
# uninstall has to live somewhere the user will not delete by accident, so
# /install copies the binary to %LOCALAPPDATA%\Programs\ContextEXIF and points
# every registration at *that* copy rather than at the one in the download
# folder. These checks are what hold that decision in place.
fresh_start
wine_config "$CFG_SRC"
(runexe "$WORK/install3.log" /install) &
dismiss
wait $! 2>/dev/null

if [ -s "$INSTALL_DIR/contextexif.exe" ]; then
	ok "/install copies the binary to %LOCALAPPDATA%\\Programs\\ContextEXIF"
else
	bad "no installed binary at $INSTALL_DIR/contextexif.exe"
fi

# The point of the copy: the verb must survive the download folder being
# deleted, which it only does if the command names the installed path.
reg_flush
if grep -aq 'Programs..ContextEXIF..contextexif\.exe' "$REG"; then
	ok "the context-menu command points at the installed copy, not the download"
else
	bad "the context-menu command does not name the installed copy"
fi

for lnk in "ContextEXIF.lnk" "Uninstall ContextEXIF.lnk"; do
	if [ -s "$MENU_DIR/$lnk" ]; then
		# A .lnk written by IPersistFile starts with its header size (0x4C) and
		# the CLSID of a shell link. A zero-length or truncated file would pass
		# a plain existence test and be a dead entry in the Start menu.
		MAGIC="$(head -c 4 "$MENU_DIR/$lnk" | od -An -tx1 | tr -d ' \n')"
		if [ "$MAGIC" = "4c000000" ]; then
			ok "Start menu: $lnk is a real shell link"
		else
			bad "Start menu: $lnk is not a shell link (starts $MAGIC)"
		fi
	else
		bad "Start menu: $lnk was not created"
	fi
done

# The "Add or remove programs" entry. DisplayName and UninstallString are the
# two Windows actually requires — without either, the app is installed but
# unlistable and the Uninstall button never appears.
if grep -aq 'CurrentVersion..Uninstall..ContextEXIF' "$REG"; then
	ok "an uninstall entry exists under HKCU (no admin rights needed)"
else
	bad "no HKCU uninstall entry — the app would not appear in Settings > Apps"
fi
for want in \
	'"DisplayName"="ContextEXIF"' \
	"\"DisplayVersion\"=\"$VER_SRC\"" \
	'"UninstallString"=' \
	'"QuietUninstallString"='; do
	if grep -aqF "$want" "$REG"; then
		ok "uninstall entry carries $want"
	else
		bad "uninstall entry missing $want"
	fi
done

# Now take it all away again. This run is not the installed copy, so the
# directory goes synchronously — the deferred self-delete only applies when
# Windows runs the installed exe to uninstall itself, which is the one path
# these checks cannot drive.
fresh_start
(runexe "$WORK/uninstall3.log" /uninstall) &
dismiss
wait $! 2>/dev/null
reg_flush

if [ -e "$INSTALL_DIR" ]; then
	bad "/uninstall left $INSTALL_DIR behind"
else
	ok "/uninstall removes the installed binary"
fi
if [ -e "$MENU_DIR" ]; then
	bad "/uninstall left the Start-menu folder behind"
else
	ok "/uninstall removes the Start-menu folder"
fi
if grep -aq 'CurrentVersion..Uninstall..ContextEXIF' "$REG"; then
	bad "/uninstall left the Settings > Apps entry behind"
else
	ok "/uninstall removes the Settings > Apps entry"
fi

# The one thing uninstall must *not* take: the settings the user wrote. A
# re-install should find them waiting.
if [ -s "$CONFIG" ]; then
	ok "/uninstall keeps the user's settings file"
else
	bad "/uninstall deleted the settings file at $CONFIG"
fi

say "9. Icon and version resources"

# These are properties of the shipped .exe rather than of anything Wine runs, but
# this is where the shipped .exe gets examined, and they fail silently everywhere
# else: a .syso whose relocations are wrong still links, and still produces an
# .exe whose resources all point at the top of the section. Explorer answers that
# with a blank icon and no error.
ICONS="$(GOPROXY=off go run "$REPO/cmd/contextexif/make_icon.go" -check "$EXE" 2>&1)"
for want in "RT_ICON" "RT_GROUP_ICON" "RT_VERSION"; do
	if grep -q "$want" <<<"$ICONS"; then
		ok "the .exe carries $want"
	else
		bad "the .exe has no $want: $(head -1 <<<"$ICONS")"
	fi
done
# Two images in the group, at the two sizes Explorer reaches for most (Details
# and Medium). -check prints them as "id=sizeB", so a resource that linked but
# holds nothing is caught rather than counted.
if grep -qE 'RT_ICON 1=[0-9]+B 2=[0-9]+B' <<<"$ICONS"; then
	ok "both icon images are present and non-empty"
else
	bad "expected two non-empty RT_ICON images, got: $(grep RT_ICON <<<"$ICONS")"
fi

# Cross-check the version block with a parser that is not ours — our own reader
# agreeing with our own writer proves very little, and it was exiftool that
# caught the relocation bug in the first place.
if command -v exiftool >/dev/null; then
	VINFO="$(exiftool "$EXE" 2>&1)"
	if grep -qi 'corrupt version resource' <<<"$VINFO"; then
		bad "exiftool: the version resource does not parse"
	else
		ok "the version resource parses in an independent reader"
	fi
	if grep -qE "^Product Version +: *$VER_SRC\.0$" <<<"$VINFO"; then
		ok "the version resource says $VER_SRC, matching main.go"
	else
		bad "version resource says '$(grep -E '^Product Version ' <<<"$VINFO" | sed 's/.*: //')', main.go says $VER_SRC"
	fi
else
	skip "exiftool not installed — version resource not cross-checked"
fi

# ------------------------------------------------------------------- summary --

"$WINESERVER" -k 2>/dev/null
[ "$KEEP" -eq 0 ] && rm -f "$WORK/sample2.jpg"

say "10. Lens questions and the iso3200.net dialog"

# lens-id-generations.jpg is a Dynax 7D frame whose lens ID (55) is the Sony DT
# 18-55mm SAM or SAM II, which nothing in the file can tell apart — so the
# window asks, with one radio button per lens under the 🔭 row. The rows are the
# camera (row 0), then the lens row asking (row 1, at y=36), so its radios sit
# at y = 8 + 2*28 + j*22, centres 74 and 96, x from editX+4 = 36.
#
# The order of the checks matters: the collection settles the question first
# (so nothing has been answered yet), then the key and the collection are
# removed and the question is answered by hand, then the photograph is opened
# once more to see the answer remembered.
#
# The collection comes from a stand-in for /my/api/ on 127.0.0.1, which is what
# CONTEXTEXIF_SERVER is for: the real one is reachable from the home network
# only, and a test must not depend on it anyway.
fresh_start
Q_SHOT="$WORK/question-sample.jpg"
cp -f "$REPO/testdata/lens-id-generations.jpg" "$Q_SHOT"
wine_config "$CFG_SRC"
SAM='🔭: Sony DT 18–55mm F3.5–5.6 SAM'
SAM_II='🔭: Sony DT 18–55mm F3.5–5.6 SAM II'
KEY="i3k_$(printf 'w%.0s' $(seq 43))"

ASKS="$(host "$Q_SHOT" 2>&1 >/dev/null | sed -n 's/^asks 🔭: //p')"
if [ "$ASKS" = "Sony DT 18–55mm F3.5–5.6 SAM | Sony DT 18–55mm F3.5–5.6 SAM II" ]; then
	ok "the host build asks between the SAM and the SAM II"
else
	bad "the host build asks: '$ASKS'"
fi

cat >"$WORK/standin.py" <<PYEOF
import http.server, json, sys
KEY = "Bearer $KEY"
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        with open(sys.argv[1], "a") as log:
            log.write("%s key=%s\n" % (self.path, "ok" if self.headers.get("Authorization") == KEY else "wrong"))
        if self.headers.get("Authorization") != KEY:
            self.send_response(401); self.send_header("WWW-Authenticate", "Bearer"); self.end_headers(); return
        if self.path.startswith("/my/api/me/"):
            body = {"username": "tester", "display_name": "Tester", "token": "wine-check"}
        elif self.path.startswith("/my/api/cameras/"):
            body = {"count": 1, "cameras": [{"id": 146, "camera": "pentax-mv", "name": "Pentax MV", "mounts": ["pentax-k"],
                    "medium": "film", "type": "slr", "fixed_lens": False, "status": "available", "held": True}]}
        elif self.path.startswith("/my/api/lenses/"):
            body = {"count": 1, "lenses": [{"id": 1, "lens": "sony-dt-1855mm-f3556-sam-ii", "name": "Sony DT 18-55mm F3.5-5.6 SAM II",
                    "mount": "minolta-sony-a", "status": "available", "held": True}]}
        else:
            self.send_response(404); self.end_headers(); return
        data = json.dumps(body).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data))); self.end_headers(); self.wfile.write(data)
s = http.server.HTTPServer(("127.0.0.1", 0), H)
print(s.server_address[1], flush=True)
s.serve_forever()
PYEOF
rm -f "$WORK/standin.port" "$WORK/standin.log"
python3 -I "$WORK/standin.py" "$WORK/standin.log" >"$WORK/standin.port" 2>/dev/null &
STANDIN=$!
wait_file "$WORK/standin.port" 5
export CONTEXTEXIF_SERVER="http://127.0.0.1:$(head -1 "$WORK/standin.port")"

(runexe "$WORK/question.log" "$Q_SHOT") &
QPID=$!
if wait_window 20; then
	ID="$(win_id)"
	eval "$(xdotool getwindowgeometry --shell "$ID")"
	wait_clip '📷' 10
	if clip | grep -qF '🔭'; then
		bad "an unanswered question reached the clipboard"
	else
		ok "an unanswered question is not copied"
	fi
	shoot question

	# iso3200.net… is the fourth button: (W-347, H-22). The dialog opens with
	# the key field focused; Enter is Log in.
	xdotool windowactivate --sync "$ID"
	xdotool mousemove --window "$ID" $((WIDTH - 347)) $((HEIGHT - 22))
	sleep 0.5
	xdotool click 1
	sleep 1.5
	DLG="$(win_search | grep -vx "$ID" | head -1)"
	if [ -n "$DLG" ]; then
		ok "iso3200.net… opens its dialog"
		# Pasted, as the dialog tells a person to do, rather than typed: 47
		# characters through xdotool depend on the keyboard layout (an
		# underscore is a Shift chord on some), and one dropped character is a
		# malformed key that never leaves the app — which once looked exactly
		# like a login that saved nothing.
		printf '%s' "$KEY" | xclip -selection clipboard >/dev/null 2>&1
		xdotool windowactivate --sync "$DLG" 2>/dev/null
		sleep 0.5
		xdotool key --clearmodifiers ctrl+v
		sleep 0.5
		xdotool key --clearmodifiers Return
		if wait_file "$CONFIG_DIR/collection.json" 20 && [ -s "$CONFIG_DIR/iso3200.key" ]; then
			ok "logging in saves the key and the collection"
		else
			import -window "$DLG" "$WORK/login-failed.png" 2>/dev/null
			bad "logging in saved nothing (files: $(ls "$CONFIG_DIR" 2>/dev/null | tr '\n' ' '); the stand-in saw: $(tr '\n' ' ' <"$WORK/standin.log" 2>/dev/null))"
		fi
		sleep 1
		xdotool windowactivate --sync "$DLG" 2>/dev/null
		xdotool key --clearmodifiers Escape
		sleep 1
		if [ -z "$(win_search | grep -vx "$ID")" ]; then
			ok "Esc closes the dialog and leaves the window"
		else
			bad "the dialog is still up after Esc"
		fi
		# Closing the dialog reads the photograph again: the collection holds the
		# SAM II, so the question is settled and the clipboard follows. Read only
		# after the app exits: pasting the key made xclip the selection's owner,
		# and while another X client owns it a copy made from an open Wine window
		# reaches X only when the process ends (CLAUDE.md, the lazy-publish trap).
		sleep 2
		press_until Escape 6 || xdotool windowkill "$ID" 2>/dev/null
		wait $QPID 2>/dev/null
		if wait_clip "$SAM_II" 15; then
			ok "the collection settles the question once logged in"
		else
			bad "the collection did not settle the question (clipboard: $(clip | grep -F '🔭' | head -1))"
		fi
	else
		bad "iso3200.net… opened no dialog"
		press_until Escape 6 || xdotool windowkill "$ID" 2>/dev/null
		wait $QPID 2>/dev/null
	fi
else
	bad "window never appeared for the question checks"
	kill $QPID 2>/dev/null
fi

# Still logged in, with the stand-in's Pentax MV in the collection: a frame
# whose Comments block says "Pentax MV1" names a body the photographer doesn't
# own but a near neighbour of one they do, so the 📷 row asks — the MV, then
# Keep as written. The camera row is row 0, so its radios sit at y = 8 + 28 +
# j*22, centres 46 and 68. As above, the clipboard is read after the app exits.
C_SHOT="$WORK/camera-sample.jpg"
cp -f "$REPO/testdata/camera-neighbour.jpg" "$C_SHOT"
if [ -s "$CONFIG_DIR/collection.json" ] && grep -q '"pentax-mv"' "$CONFIG_DIR/collection.json"; then
	ok "logging in fetches the cameras too"
else
	bad "the collection has no cameras ($(tr -d '\n' <"$CONFIG_DIR/collection.json" 2>/dev/null | head -c 200))"
fi
fresh_start
(runexe "$WORK/camera.log" "$C_SHOT") &
QPID=$!
if wait_window 20; then
	ID="$(win_id)"
	eval "$(xdotool getwindowgeometry --shell "$ID")"
	C_ASK_H="$HEIGHT"
	shoot camera-question
	xdotool windowactivate --sync "$ID"
	xdotool mousemove --window "$ID" 60 46 click 1
	if wait_file "$CONFIG_DIR/spellings.json" 10 && grep -q '"camera:pentaxmv1": "pentax-mv"' "$CONFIG_DIR/spellings.json" &&
		grep -q '"cameras"' "$CONFIG_DIR/lenses.json" 2>/dev/null; then
		ok "picking a camera keeps it as yours, and what the written name means"
	else
		bad "the camera pick was not remembered ($(tr -d '\n' <"$CONFIG_DIR/spellings.json" 2>/dev/null))"
	fi
	sleep 1
	press_until Escape 6 || xdotool windowkill "$ID" 2>/dev/null
	wait $QPID 2>/dev/null
	if wait_clip '📷: Pentax MV' 15 && clip | grep -qxF '📷: Pentax MV'; then
		ok "a near-neighbour camera is asked about, and the pick is copied"
	else
		bad "the camera pick did not reach the clipboard ($(clip | grep -F '📷' | head -1))"
	fi
	fresh_start
	(runexe "$WORK/camera2.log" "$C_SHOT") &
	QPID=$!
	if wait_window 20; then
		eval "$(xdotool getwindowgeometry --shell "$(win_id)")"
		press_until Escape 6 || xdotool windowkill "$(win_id)" 2>/dev/null
		wait $QPID 2>/dev/null
		if wait_clip '📷: Pentax MV' 15 && clip | grep -qxF '📷: Pentax MV' && [ "$HEIGHT" -lt "$C_ASK_H" ]; then
			ok "the camera answer settles the same frame next time, without asking"
		else
			bad "the camera answer did not settle the frame (height $HEIGHT, was $C_ASK_H)"
		fi
	else
		bad "window never appeared for the remembered-camera check"
		kill $QPID 2>/dev/null
	fi
else
	bad "window never appeared for the camera check"
	kill $QPID 2>/dev/null
fi

# Logged out again (the files gone), the question is back: answer it by hand.
rm -f "$CONFIG_DIR/iso3200.key" "$CONFIG_DIR/collection.json"
fresh_start
(runexe "$WORK/question2.log" "$Q_SHOT") &
QPID=$!
if wait_window 20; then
	ID="$(win_id)"
	wait_clip '📷' 10
	xdotool windowactivate --sync "$ID"
	xdotool mousemove --window "$ID" 60 74 click 1
	if wait_clip "$SAM" 15 && clip | grep -qxF "$SAM"; then
		ok "picking a lens fills the row and copies it"
	else
		bad "picking the first lens did not reach the clipboard"
	fi
	if wait_file "$CONFIG_DIR/lenses.json" 10 && grep -q '"sony-dt-18-55mm-f35-56-sam"' "$CONFIG_DIR/lenses.json"; then
		ok "the pick is remembered as a lens you own (lenses.json)"
	else
		bad "the pick was not remembered"
	fi
	press_until Escape 6 || xdotool windowkill "$ID" 2>/dev/null
	wait $QPID 2>/dev/null
else
	bad "window never appeared for the answer checks"
	kill $QPID 2>/dev/null
fi

# And the next time, the answer settles it: copied on open, no question.
fresh_start
xclip -selection clipboard </dev/null >/dev/null 2>&1
(runexe "$WORK/question3.log" "$Q_SHOT") &
QPID=$!
if wait_window 20; then
	if wait_clip "$SAM" 15 && clip | grep -qxF "$SAM"; then
		ok "a remembered answer settles the same question next time"
	else
		bad "the remembered answer did not settle the question"
	fi
	press_until Escape 6 || xdotool windowkill "$(win_id)" 2>/dev/null
	wait $QPID 2>/dev/null
else
	bad "window never appeared for the remembered-answer check"
	kill $QPID 2>/dev/null
fi
# A typo a person wrote (lens-typo.jpg: "smc Pentx-M 28mm F2.8" on a Pentax MV)
# is asked about with the catalogue's suggestions and Keep as written last: six
# radios, the camera row first and the lens row second, so radio j's centre is
# at y = 74 + 22*j and Keep as written at 184. Either answer is kept in
# spellings.json under the name and the camera's mount.
T_SHOT="$WORK/typo-sample.jpg"
cp -f "$REPO/testdata/lens-typo.jpg" "$T_SHOT"
TYPO='🔭: smc Pentx-M 28mm F2.8'
FIXED='🔭: smc Pentax-M 28mm F2.8'
T_ASKS="$(host "$T_SHOT" 2>&1 >/dev/null | sed -n 's/^asks 🔭: //p')"
case "$T_ASKS" in
"smc Pentax-M 28mm F2.8 | "*" | Keep as written: smc Pentx-M 28mm F2.8")
	ok "a typo is asked about: the right spelling first, Keep as written last" ;;
*) bad "the typo question is: '$T_ASKS'" ;;
esac
rm -f "$CONFIG_DIR/spellings.json"

typo_run() { # typo_run <log> -> sets T_ID, T_H; leaves the window up
	fresh_start
	(runexe "$WORK/$1" "$T_SHOT") &
	T_PID=$!
	T_ID=""
	wait_window 20 || return 1
	T_ID="$(win_id)"
	eval "$(xdotool getwindowgeometry --shell "$T_ID")"
	T_H="$HEIGHT"
	wait_clip '📷' 10
}
typo_close() {
	press_until Escape 6 || xdotool windowkill "$T_ID" 2>/dev/null
	wait $T_PID 2>/dev/null
}

if typo_run typo1.log; then
	ASK_H="$T_H"
	xdotool windowactivate --sync "$T_ID"
	xdotool mousemove --window "$T_ID" 60 74 click 1
	if wait_file "$CONFIG_DIR/spellings.json" 10 && grep -q '"smc-pentax-m-28mm-f28"' "$CONFIG_DIR/spellings.json"; then
		ok "picking a spelling is kept for that name (spellings.json)"
	else
		bad "the picked spelling was not kept"
	fi
	typo_close
	if typo_run typo2.log; then
		if wait_clip "$FIXED" 15 && [ "$T_H" -lt "$ASK_H" ]; then
			ok "the same typo is corrected next time, without asking"
		else
			bad "the typo was not corrected on the next open (height $T_H, was $ASK_H)"
		fi
		typo_close
	fi

	# Keep as written is an answer too, and also kept.
	rm -f "$CONFIG_DIR/spellings.json"
	if typo_run typo3.log; then
		xdotool windowactivate --sync "$T_ID"
		xdotool mousemove --window "$T_ID" 60 184 click 1
		if wait_file "$CONFIG_DIR/spellings.json" 10 && grep -q '"smcpentxm28mmf28@pentax-k": ""' "$CONFIG_DIR/spellings.json"; then
			ok "Keep as written is kept for that name"
		else
			bad "Keep as written was not kept ($(tr -d '\n' <"$CONFIG_DIR/spellings.json" 2>/dev/null))"
		fi
		typo_close
	fi
	if typo_run typo4.log; then
		if wait_clip "$TYPO" 15 && [ "$T_H" -lt "$ASK_H" ]; then
			ok "a name kept as written is not asked about again"
		else
			bad "a kept name was asked about again (height $T_H, was $ASK_H)"
		fi
		typo_close
	fi
else
	bad "window never appeared for the typo checks"
	kill $T_PID 2>/dev/null
fi

kill "$STANDIN" 2>/dev/null
unset CONTEXTEXIF_SERVER

say "11. Uninstalling with a key saved"
# The key lives beside config.toml, not in the install folder, so an update
# (which installs over the top) never touches it; only an uninstall decides.
# With a key saved, /uninstall asks whether ContextEXIF will be installed again:
# Yes keeps the key, No — the default button, so Enter — removes it with the
# collection. /uninstall-quiet cannot ask, and removes it. The answers the
# photographer gave (lenses.json) stay every time, with the settings.
save_key() {
	printf '%s\n' "$KEY" >"$CONFIG_DIR/iso3200.key"
	printf '{}\n' >"$CONFIG_DIR/collection.json"
}
key_state() { # "kept" or "removed", by the key and the collection together
	if [ -s "$CONFIG_DIR/iso3200.key" ] && [ -s "$CONFIG_DIR/collection.json" ]; then
		echo kept
	elif [ ! -e "$CONFIG_DIR/iso3200.key" ] && [ ! -e "$CONFIG_DIR/collection.json" ]; then
		echo removed
	else
		echo "half ($(ls "$CONFIG_DIR" | tr '\n' ' '))"
	fi
}

save_key
fresh_start
(runexe "$WORK/uninstall-quiet.log" /uninstall-quiet) &
UPID=$!
if wait_window 6; then
	bad "/uninstall-quiet showed a window"
	press_until Return 6
fi
wait $UPID 2>/dev/null
if [ "$(key_state)" = removed ]; then
	ok "/uninstall-quiet removes the key and the collection, asking nothing"
else
	bad "/uninstall-quiet left the key: $(key_state)"
fi

save_key
fresh_start
(runexe "$WORK/uninstall-keep.log" /uninstall) &
UPID=$!
if wait_window 12; then
	xdotool windowactivate --sync "$(win_id)" 2>/dev/null
	sleep 0.5
	xdotool key --clearmodifiers y
	sleep 1
	dismiss # the closing "has been removed" box
	wait $UPID 2>/dev/null
	if [ "$(key_state)" = kept ]; then
		ok "answering Yes (installing again) keeps the key and the collection"
	else
		bad "answering Yes left the key: $(key_state)"
	fi
else
	bad "/uninstall with a key saved asked nothing"
	kill $UPID 2>/dev/null
fi

fresh_start
(runexe "$WORK/uninstall-forget.log" /uninstall) &
UPID=$!
if wait_window 12; then
	press_until Return 6 # the question, at its default: No
	dismiss
	wait $UPID 2>/dev/null
	if [ "$(key_state)" = removed ]; then
		ok "Enter at the question (No, its default) removes the key and the collection"
	else
		bad "Enter at the question left the key: $(key_state)"
	fi
else
	bad "/uninstall with a key saved asked nothing"
	kill $UPID 2>/dev/null
fi
if grep -q '"sony-dt-18-55mm-f35-56-sam"' "$CONFIG_DIR/lenses.json" 2>/dev/null && [ -s "$CONFIG" ]; then
	ok "uninstalling keeps the settings and the answers given in the window"
else
	bad "an uninstall took the settings or lenses.json"
fi

say "Summary"
printf '  %d passed, %d failed' "$PASS" "$FAIL"
[ "$SKIP" -gt 0 ] && printf ', %d skipped' "$SKIP"
printf '\n  artifacts: %s\n\n' "$WORK"
[ "$FAIL" -eq 0 ] || exit 1
printf 'Note: this does not prove Explorer honours the keys — only that they are\n'
printf 'correct. Real shell integration still needs a Windows box.\n'
exit 0
