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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/account"
	"codeberg.org/elkarrde/contextexif/internal/catalogue"
	"codeberg.org/elkarrde/contextexif/internal/meta"
	"codeberg.org/elkarrde/contextexif/internal/render"
	"codeberg.org/elkarrde/contextexif/internal/setup"
	"codeberg.org/elkarrde/contextexif/internal/shellmenu"
	"codeberg.org/elkarrde/contextexif/internal/ui"
)

// version is the single source of truth for the version the window's footer
// label and -version print. Bump it with the change that earns it, per the
// versioning convention in CHANGELOG.md: the minor for anything visible (a
// window-layout or behaviour change, a change in how metadata is parsed), the
// patch for a batch of fixes or small tweaks.
const version = "0.11.0"

func main() {
	args := os.Args[1:]

	// No arguments at all is not Explorer calling: it is somebody who
	// double-clicked the exe. That is the one launch the app is not told what
	// to work on, so it asks — see firstRun.
	if len(args) == 0 {
		os.Exit(firstRun())
	}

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

// firstRun handles a launch with no arguments — a double-click on the exe, the
// Start-menu shortcut, or the app opened from the downloaded folder before
// anything has been set up.
//
// It does two things in order. If the context-menu entry is not registered it
// offers to add it, because this is very likely the first thing a new user does
// and the right-click entry is what the app is *for*; someone who found the exe
// and opened it should not have to also find a .bat file to discover that. The
// offer is made once — once the verb is registered the question stops being
// asked — and either answer leads to the second thing, which is the file
// picker. A person who opened the app wants to read a photograph either way.
func firstRun() int {
	if !shellmenu.Registered() {
		if ui.Confirm(installOffer) {
			if code := doInstall(); code != 0 {
				return code
			}
		}
	}

	path, err := ui.PickFile()
	if err != nil {
		ui.ShowError(err.Error())
		return 2
	}
	if path == "" {
		return 0 // Cancelled: a normal way to leave, not a failure.
	}
	if err := run(path); err != nil {
		ui.ShowError(err.Error())
		return 1
	}
	return 0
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

	acct := theAccount()
	var picks map[string]pick // what each choice on screen does when picked
	read := func() ([]ui.Line, error) {
		var known catalogue.Known
		if acct != nil {
			known = catalogue.Known{Owns: acct.Owns(), OwnsCamera: acct.OwnsCamera(), Spelling: acct.Spelling()}
		}
		res, err := meta.Analyse(data, cfg, known)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		lines, p := presentable(cfg, res)
		picks = p
		return lines, nil
	}
	lines, err := read()
	if err != nil {
		return err
	}

	req := ui.Request{
		FileName:   filepath.Base(path),
		Version:    version,
		Lines:      lines,
		CopyOnOpen: cfg.General.CopiesOnOpen(),
		Settings:   func() error { return openSettings(cfg) },
	}
	if acct != nil {
		req.Picked = func(key string) error { return picks[key].remember(acct) }
		req.Account = accountUI(acct, func() []ui.Line {
			if l, err := read(); err == nil {
				return l
			}
			return nil
		})
	}
	return ui.Present(req)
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

// presentable turns a read photograph into the window's rows. The two types
// are deliberately separate — render knows about sections, ui knows about rows,
// and neither imports the other — so this is where one becomes the other.
//
// A field the catalogue could not settle becomes radio buttons under the row
// of the section that shows it. Each choice carries the whole row as it would
// read with that lens, rendered here, so the window only swaps text and never
// needs to know what a section or a joiner is. A question about a written name
// also offers "Keep as written", since leaving the photographer's text alone is
// an answer too. What a pick means to remember is returned beside the rows,
// under the choice's Key, which is all the window hands back.
func presentable(cfg contextexif.Config, res *meta.Result) ([]ui.Line, map[string]pick) {
	lines := render.Lines(cfg, res.Fields)
	out := make([]ui.Line, 0, len(lines))
	for _, l := range lines {
		out = append(out, ui.Line{
			Text: l.Text, Checked: l.Checked, Unset: l.Unset, Tooltip: l.Label,
		})
	}
	picks := map[string]pick{}
	for _, field := range askedFields(res.Questions) {
		q := res.Questions[field]
		i := sectionShowing(cfg, lines, field)
		if i < 0 || len(out[i].Choices) > 0 {
			// No section renders this field, or its row already asks about
			// another (a config showing camera and lens on one line): one
			// question to a row, the camera's first, since the lens is read on
			// the body's mounts.
			continue
		}
		for j, c := range q.Choices {
			alt := make(map[string]string, len(res.Fields))
			for k, v := range res.Fields {
				alt[k] = v
			}
			alt[field] = c.Name
			for _, l := range render.Lines(cfg, alt) {
				if l.Key == lines[i].Key {
					key := fmt.Sprintf("%s/%d", field, j)
					out[i].Choices = append(out[i].Choices, ui.Choice{Label: c.Name, Text: l.Text, Key: key})
					picks[key] = pick{slug: c.Slug, spelling: q.Key, camera: field == "Camera"}
				}
			}
		}
		if q.Key != "" && res.Fields[field] != "" && !lines[i].Unset {
			key := field + "/keep"
			out[i].Choices = append(out[i].Choices, ui.Choice{
				Label: "Keep as written: " + res.Fields[field], Text: lines[i].Text, Key: key,
			})
			picks[key] = pick{spelling: q.Key, keep: true}
		}
	}
	return out, picks
}

// askedFields is the fields with a question, in the order they are put to a
// row: Camera, then Lens, then any other by name.
func askedFields(qs map[string]meta.Question) []string {
	rank := map[string]int{"Camera": 0, "Lens": 1}
	out := make([]string, 0, len(qs))
	for f := range qs {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		ri, oki := rank[out[i]]
		rj, okj := rank[out[j]]
		if oki != okj {
			return oki
		}
		if oki {
			return ri < rj
		}
		return out[i] < out[j]
	})
	return out
}

// pick is what one choice in the window means to remember.
type pick struct {
	slug     string // the lens or body picked, remembered as one the photographer owns
	spelling string // the written name's spelling key, if the question was about one
	keep     bool   // "keep as written": the name means what it says
	camera   bool   // slug is a body, not a lens
}

// remember records a pick: the lens or body as owned, and what the written name
// means. The zero pick — a key this reading doesn't have — remembers nothing.
func (p pick) remember(a *account.Account) error {
	if p.keep {
		return a.RememberSpelling(p.spelling, "")
	}
	if p.slug == "" {
		return nil
	}
	own := a.Remember
	if p.camera {
		own = a.RememberCamera
	}
	if err := own(p.slug); err != nil {
		return err
	}
	return a.RememberSpelling(p.spelling, p.slug)
}

// sectionShowing is the index of the line whose section renders field, or -1.
func sectionShowing(cfg contextexif.Config, lines []render.Line, field string) int {
	for i, l := range lines {
		for _, s := range cfg.Sections {
			if s.Key != l.Key {
				continue
			}
			for _, f := range s.Fields {
				if f == field {
					return i
				}
			}
		}
	}
	return -1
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
		return doInstall()
	case "-uninstall":
		return doUninstall(false)
	case "-uninstall-quiet":
		return doUninstall(true)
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

// installOffer is the question firstRun asks. It names the menu entry the user
// will be looking for afterwards, and answers the two things anyone is entitled
// to ask before letting a downloaded program change their machine: what it
// costs them (nothing, no admin) and how to undo it.
const installOffer = `Add "` + shellmenu.Label + `" to the right-click menu for JPEG files?

No administrator rights are needed, and you can remove it at any time from
Settings > Apps > Installed apps.`

// doInstall performs the whole installation, in the order the pieces depend on
// each other: setup.Install copies the binary to its stable per-user home and
// hands back that path, and every registration after it points there rather
// than at the copy the user is running — which is very often inside the
// unzipped download folder they are about to delete.
func doInstall() int {
	exe, err := setup.Install(version)
	if err != nil {
		return failWithNotes(err)
	}
	if err := shellmenu.InstallAt(exe); err != nil {
		return failWithNotes(err)
	}
	ui.Info(fmt.Sprintf(`%s is installed.

Right-click any JPEG and choose "%s".

Installed to:
%s

To remove it: Settings > Apps > Installed apps > %[1]s.`,
		setup.AppName, shellmenu.Label, filepath.Dir(exe)))
	return 0
}

// doUninstall removes everything doInstall added, and reports what it could not.
//
// Both halves are attempted whatever the other does: a failure to delete a
// Start-menu shortcut must not leave the context-menu verb behind, since a verb
// pointing at a deleted exe is the one outcome worse than not uninstalling at
// all. quiet backs QuietUninstallString, which promises the same work with no
// dialogs — errors included, since a "quiet" uninstall that pops a message box
// is exactly what the caller asked it not to do.
//
// setup.RemoveSelf is last and unconditional: when the exe being run is the
// installed one, deleting it is a job for a process that outlives this one, and
// it must not start counting down while a modal box is still open.
func doUninstall(quiet bool) int {
	var failures []string
	if err := shellmenu.Uninstall(); err != nil {
		failures = append(failures, err.Error())
	}
	if err := setup.Uninstall(); err != nil {
		failures = append(failures, err.Error())
	}

	keyNote, err := forgetKey(theAccount(), quiet, ui.ConfirmNo)
	if err != nil {
		failures = append(failures, err.Error())
	}

	code := 0
	switch {
	case len(failures) > 0:
		code = 1
		if !quiet {
			failWithNotes(errors.New(strings.Join(failures, "\n")))
		}
	case !quiet:
		ui.Info(fmt.Sprintf(`%s has been removed.

Your settings were left in place, in case you install it again:
%s%s`, setup.AppName, settingsLocation(), keyNote))
	}

	// After the last dialog, never before it.
	if err := setup.RemoveSelf(); err != nil && !quiet {
		ui.ShowError(err.Error())
		code = 1
	}
	return code
}

// keepKeyQuestion is what the uninstaller asks when an iso3200.net key is
// saved. An update never comes here — it installs over the top — so the
// question is only whether this uninstall is for good.
const keepKeyQuestion = `Will you be installing ContextEXIF again?

Yes keeps your iso3200.net key on this computer, so the next install is
logged in straight away.

No removes the key and the copy of your collection. (The key still works
on iso3200.net until you revoke it there.)`

// forgetKey decides what an uninstall does with the iso3200.net sign-in, which
// lives beside config.toml and so outlives the install folder. With no key there
// is nothing to ask. Otherwise ask decides — yes keeps it for a reinstall — and
// a quiet uninstall, which may ask nothing, removes it: a credential left
// behind by an uninstall nobody watched is the worse mistake. Removing is
// Logout, so the photographer's own answers and spellings stay with the
// settings either way. note is a paragraph for the closing message.
func forgetKey(a *account.Account, quiet bool, ask func(string) bool) (note string, err error) {
	if a == nil || !a.LoggedIn() {
		return "", nil
	}
	if !quiet && ask(keepKeyQuestion) {
		return "\n\nYour iso3200.net key was kept, so the next install is logged in.", nil
	}
	if _, err := a.Logout(); err != nil {
		return "", fmt.Errorf("the iso3200.net key could not be removed: %w", err)
	}
	return "\n\nYour iso3200.net key and the copy of your collection were removed from this computer.", nil
}

// settingsLocation names the config file for the uninstall message, falling
// back to the folder\'s conventional description if the path cannot be resolved
// — the point of the sentence is "we did not throw your settings away", and it
// still makes that point without an exact path.
func settingsLocation() string {
	path, err := contextexif.OverridePath()
	if err != nil {
		return "the contextexif folder in your application data"
	}
	return path
}

// failWithNotes reports a setup/registration failure, appending whatever the
// platform has to say about doing the job by hand. Off Windows that note is the
// entire useful content of the message — Install cannot work there, and the
// note lists the per-desktop equivalents — which is why both are appended and
// not just the error.
func failWithNotes(err error) int {
	msg := err.Error()
	for _, note := range []string{setup.PlatformNote(), shellmenu.PlatformNote()} {
		if note != "" {
			msg += "\n\n" + note
		}
	}
	ui.ShowError(msg)
	return 1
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
  contextexif              with no arguments: choose a file, offering to install first
  contextexif %[1]sinstall     install: copy the app into place, register the context-menu
                           entry, and add the Start-menu and uninstall entries
  contextexif %[1]suninstall   remove all of it (settings are kept)
  contextexif %[1]sversion     print version
  contextexif %[1]shelp        print this help

Configuration: edit the file at the OS config path (see OverridePath) to
override the embedded default; no rebuild needed.
`, flagPrefix())
}
