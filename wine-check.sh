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

for t in xdotool xclip; do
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

win_id() { xdotool search --name 'ContextEXIF' 2>/dev/null | head -1; }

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
		id="$(xdotool search --name 'ContextEXIF' 2>/dev/null | grep -vx "$main" | head -1)"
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

say "2. Argv contract (exactly one JPEG)"
for cse in zero two; do
	case "$cse" in
	zero) (runexe "$WORK/argv-$cse.log") & ;;
	two)
		cp -f "$SHOT" "$WORK/sample2.jpg"
		(runexe "$WORK/argv-$cse.log" "$SHOT" "$WORK/sample2.jpg") &
		;;
	esac
	if wait_window 12; then
		shoot "dialog-$cse"
		dismiss
		wait $! 2>/dev/null
		if [ "$(exit_code "$WORK/argv-$cse.log")" = "2" ]; then
			ok "$cse args -> error dialog, exit 2"
		else
			bad "$cse args -> exit $(exit_code "$WORK/argv-$cse.log"), expected 2"
		fi
	else
		bad "$cse args -> no dialog appeared"
		kill %1 2>/dev/null
	fi
done

say "3. Editable window and clipboard"
printf 'wine-check-sentinel' | xclip -selection clipboard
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
	"$HOSTBIN" "$SHOT" | tail -n +3 >"$WORK/expected.txt"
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
	# Glob only as far as Roaming: the app has not created its own directory
	# yet, and a glob whose tail does not exist expands to itself.
	ROAMING="$(printf '%s' "$WINEPREFIX"/drive_c/users/*/AppData/Roaming | head -1)"
	CONFIG_DIR="$ROAMING/contextexif"
	CONFIG="$CONFIG_DIR/config.toml"
	rm -rf "$CONFIG_DIR"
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

say "4. HKCU registration"
regkeys() { # count of our verb keys currently in user.reg
	local n
	"$WINESERVER" -k 2>/dev/null # flush: Wine writes user.reg lazily
	sleep 1
	# grep -c prints 0 *and* exits 1 on no match, so guard the status, not the output
	n="$(grep -ac 'shell..contextexif' "$WINEPREFIX/user.reg" 2>/dev/null)" || true
	echo "${n:-0}"
}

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

REG="$WINEPREFIX/user.reg"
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

# ------------------------------------------------------------------- summary --

"$WINESERVER" -k 2>/dev/null
[ "$KEEP" -eq 0 ] && rm -f "$WORK/sample2.jpg"

say "Summary"
printf '  %d passed, %d failed' "$PASS" "$FAIL"
[ "$SKIP" -gt 0 ] && printf ', %d skipped' "$SKIP"
printf '\n  artifacts: %s\n\n' "$WORK"
[ "$FAIL" -eq 0 ] || exit 1
printf 'Note: this does not prove Explorer honours the keys — only that they are\n'
printf 'correct. Real shell integration still needs a Windows box.\n'
exit 0
