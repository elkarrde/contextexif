// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"context"
	"fmt"
	"path/filepath"

	"codeberg.org/elkarrde/contextexif"
	"codeberg.org/elkarrde/contextexif/internal/account"
	"codeberg.org/elkarrde/contextexif/internal/ui"
)

// theAccount is the iso3200.net sign-in and the remembered answers, in the same
// folder as config.toml; nil when there is no config folder to keep them in, in
// which case the window has no iso3200.net button and remembers nothing.
func theAccount() *account.Account {
	p, err := contextexif.OverridePath()
	if err != nil {
		return nil
	}
	return &account.Account{Dir: filepath.Dir(p), UserAgent: "contextexif/" + version}
}

// accountUI is what the window's iso3200.net dialog calls. ui knows nothing about
// keys or collections; this is where its buttons become account calls, and
// where their results become sentences.
func accountUI(a *account.Account, reload func() []ui.Line) *ui.Account {
	return &ui.Account{
		State: func() ui.AccountState {
			s := a.State()
			return ui.AccountState{LoggedIn: s.LoggedIn, Text: describe(s), TokensURL: s.TokensURL}
		},
		Login: func(key string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), account.FetchTimeout)
			defer cancel()
			c, err := a.Login(ctx, key)
			if err != nil {
				return "", err
			}
			return "Logged in. " + account.Summary(c), nil
		},
		Sync: func() (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), account.FetchTimeout)
			defer cancel()
			c, err := a.Sync(ctx)
			if err != nil {
				return "", err
			}
			return "Synced. " + account.Summary(c), nil
		},
		Logout: func() (string, error) {
			if _, err := a.Logout(); err != nil {
				return "", err
			}
			return "Logged out: the key and the copy of your collection are gone from this computer. " +
				"The key still works on iso3200.net until you revoke it there.", nil
		},
		Reload: reload,
	}
}

// accountIntro is the dialog's text while logged out.
const accountIntro = "When a photograph leaves its lens open — a number the camera wrote that fits several " +
	"lenses, or a name like \"18-70\" — the lens you own settles it, and the window doesn't need to ask.\n\n" +
	"Make a key on iso3200.net's key page, copy it and paste it here. ContextEXIF keeps the key and a " +
	"copy of your lenses on this computer, and goes online only when you log in or sync."

// describe is the dialog's text for a state.
func describe(s account.State) string {
	var out string
	switch {
	case !s.LoggedIn:
		out = accountIntro
	default:
		who := s.User
		if who == "" {
			who = "your account"
		}
		out = fmt.Sprintf("Logged in to iso3200.net as %s", who)
		if s.Token != "" {
			out += fmt.Sprintf(" (key %q)", s.Token)
		}
		out += fmt.Sprintf(".\n\n%d lenses in your collection, %d counted as yours (not wishlist or incoming)", s.Lenses, s.Had)
		if !s.Fetched.IsZero() {
			out += ", last synced " + s.Fetched.Local().Format("2 Jan 2006, 15:04")
		}
		out += ". They settle the lens when a photograph leaves it open."
	}
	if s.Answers > 0 || s.Spellings > 0 {
		out += fmt.Sprintf("\n\nAnswers you gave the window, kept on this computer: %d lens%s you own, "+
			"%d lens name%s from your files and what they mean.", s.Answers, plural(s.Answers, "es"), s.Spellings, plural(s.Spellings, "s"))
	}
	if s.Problem != "" {
		out += "\n\n" + s.Problem
	}
	return out
}

func plural(n int, suffix string) string {
	if n == 1 {
		return ""
	}
	return suffix
}
