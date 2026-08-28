// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Command contextexif reads a single JPEG's film-photography metadata, formats
// it as an emoji-labelled block, and shows it in an editable window that copies
// to the clipboard. The same binary registers/removes its own Explorer
// context-menu entry via -install / -uninstall.
//
// Invocation contract (docs/DESIGN.md): Explorer is configured with
// MultiSelectModel=Document, so it launches this exe once with every selected
// path as a separate argument. Exactly one JPEG path is required; anything else
// is an error, which is what turns a multi-select into a single error dialog
// rather than N silent launches.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/meta"
	"codeberg.org/elkarrde/contextexif/internal/render"
	"codeberg.org/elkarrde/contextexif/internal/shellmenu"
	"codeberg.org/elkarrde/contextexif/internal/ui"
)

// version is the single source of truth for the version the window's footer
// label and -version print. Bump it with the change that earns it, per the
// versioning convention in CHANGELOG.md: the minor for anything visible (a
// window-layout or behaviour change, a change in how metadata is parsed), the
// patch for a batch of fixes or small tweaks.
const version = "0.7.1"

func main() {
	args := os.Args[1:]

	// Management flags take a single token and never mix with a file path.
	if len(args) == 1 && looksLikeFlag(args[0]) {
		os.Exit(runFlag(canonicalFlag(args[0])))
	}

	// The verb contract: exactly one positional path, nothing flag-like.
	if len(args) != 1 || looksLikeFlag(args[0]) {
		ui.ShowError("Select exactly one JPEG.")
		os.Exit(2)
	}

	if err := run(args[0]); err != nil {
		ui.ShowError(err.Error())
		os.Exit(1)
	}
}

// run performs the read-format-present pipeline for a single JPEG path.
func run(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", path, err)
	}

	cfg, err := contextexif.Load()
	if err != nil {
		return err
	}
	nameTheOwner(&cfg.Attribution)

	fields, err := meta.Resolve(data, cfg)
	if err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}

	return ui.Present(ui.Request{
		FileName:   filepath.Base(path),
		Version:    version,
		Lines:      presentable(render.Lines(cfg, fields)),
		CopyOnOpen: cfg.General.CopiesOnOpen(),
		Settings:   func() error { return openSettings(cfg) },
	})
}

// nameTheOwner fills in who "you" are when the configuration does not say.
//
// The shipped config.default.toml carries no name — it is embedded in every
// copy of the binary, and one photographer's name has no business in another's
// default output — so on a machine that has never been configured the © line
// would have nothing to put on it. The OS account answers that well enough
// (contextexif.AccountArtist, which falls back to a placeholder when the account
// is called something like "Administrator").
//
// Owner is filled from the same name, and this is the part worth being careful
// about: owner is what stops the configured attribution being stamped on a
// photograph somebody else took. Leaving it empty while filling in an artist
// would mean an auto-detected name quietly claiming the copyright on a
// stranger's frame. They travel together or not at all.
func nameTheOwner(a *contextexif.Attribution) {
	if a.DefaultArtist != "" {
		return
	}
	a.DefaultArtist = contextexif.AccountArtist()
	if a.Owner == "" {
		a.Owner = a.DefaultArtist
	}
}

// presentable turns the rendered lines into the window's rows. The two types
// are deliberately separate — render knows about sections, ui knows about rows,
// and neither imports the other — so this is where one becomes the other.
func presentable(lines []render.Line) []ui.Line {
	out := make([]ui.Line, 0, len(lines))
	for _, l := range lines {
		out = append(out, ui.Line{
			Text: l.Text, Checked: l.Checked, Unset: l.Unset, Tooltip: l.Label,
		})
	}
	return out
}

// openSettings backs the window's Settings button: make sure a config.toml
// exists at the override path, then open it in an editor. Seeding writes the
// *documented* default — the copy with the comments that explain every key —
// because until there is a settings editor, reading that file is how settings
// are changed, and a commented file that already exists beats a schema you have
// to learn. It is deliberately the app's only write to that path today (see
// contextexif.Save for the generated form a future editor will write).
//
// Which editor is ui.OpenInEditor's business: Notepad unless settings_editor
// names another, never the shell's file-type association, which on a stock
// Windows box answers a .toml with the "How do you want to open this file?"
// picker rather than an editor.
//
// The error is written to be read by a person: if not even Notepad will start,
// the useful thing to say is where the file is.
func openSettings(cfg contextexif.Config) error {
	path, _, err := contextexif.Seed()
	if err != nil {
		return err
	}
	if err := ui.OpenInEditor(path, cfg.General.SettingsEditor); err != nil {
		return fmt.Errorf("Settings file:\n%s\n\nIt could not be opened automatically (%v) — open it in a text editor.", path, err)
	}
	return nil
}

// runFlag handles the management verbs and returns a process exit code.
func runFlag(flag string) int {
	switch flag {
	case "-install":
		return doRegister(shellmenu.Install, "installed")
	case "-uninstall":
		return doRegister(shellmenu.Uninstall, "removed")
	case "-version":
		fmt.Println(version)
		return 0
	case "-help":
		printHelp()
		return 0
	default:
		printHelp()
		return 2
	}
}

// doRegister runs an Install/Uninstall action and reports the outcome through
// the ui layer, so the result is visible on Windows too (under -H=windowsgui the
// console verbs have no stdout — ui.Info/ui.ShowError are MessageBoxes there and
// plain stdout/stderr in the dev fallback). The platform note (Linux/macOS
// manual steps) is appended to the error message when present.
func doRegister(action func() error, done string) int {
	if err := action(); err != nil {
		msg := err.Error()
		if note := shellmenu.PlatformNote(); note != "" {
			msg += "\n\n" + note
		}
		ui.ShowError(msg)
		return 1
	}
	ui.Info("Context menu " + done + ".")
	return 0
}

// looksLikeFlag reports whether a token is an option rather than a file path.
// GNU "--install", short "-install", and Windows "/install" are all recognised;
// a real POSIX path with multiple slashes (e.g. /home/x/a.jpg) is not.
func looksLikeFlag(s string) bool {
	if strings.HasPrefix(s, "-") {
		return true
	}
	return strings.HasPrefix(s, "/") && strings.Count(s, "/") == 1
}

// canonicalFlag normalises any accepted style ("--install", "-install",
// "/install") to the internal "-install" form dispatched by runFlag. Acceptance
// is platform-independent; only the help text (flagPrefix) is platform-native.
func canonicalFlag(s string) string {
	s = strings.TrimLeft(s, "-/")
	return "-" + strings.ToLower(s)
}

// flagPrefix returns the flag style native to the host platform, for help text
// only — "/" on Windows, "--" elsewhere. All styles are accepted regardless
// (see canonicalFlag); this just prints the form a user of that platform
// expects. Mirrors the sibling tidy-exif/lapis convention.
func flagPrefix() string {
	if runtime.GOOS == "windows" {
		return "/"
	}
	return "--"
}

func printHelp() {
	fmt.Printf(`contextexif — copy a JPEG's film-photography metadata to the clipboard.

Usage:
  contextexif <file.jpg>   read metadata, show the editable window, copy to clipboard
  contextexif %[1]sinstall     register the file-manager context-menu entry
  contextexif %[1]suninstall   remove the context-menu entry
  contextexif %[1]sversion     print version
  contextexif %[1]shelp        print this help

Configuration: edit the file at the OS config path (see OverridePath) to
override the embedded default; no rebuild needed.
`, flagPrefix())
}
