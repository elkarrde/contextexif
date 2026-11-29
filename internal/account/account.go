// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package account is the lenses the photographer owns, as far as this computer
// knows: their iso3200.net collection, fetched with a key they made there, and
// the answers they gave the window when it asked which lens a photograph was
// taken with. Both say "I have had this lens", by catalogue slug, and Owns reads
// them as one.
//
// The network is touched by Login and Sync and nothing else; both run only when
// the photographer presses the button for them. Opening a photograph reads the
// copies on disk, so a window never waits on a connection or fails without one.
// The key sits beside them, readable by its owner only (myapi.SaveKey).
//
// This is kmd-exif's internal/collection and internal/answers, adapted: the same
// files, the same rule for what counts as owned, but every mount rather than the
// A-mount alone, since this app reads every camera.
package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/elkarrde/geardb-names/myapi"
)

// ServerEnv overrides the server, for testing or once /my/api/ moves.
const ServerEnv = "CONTEXTEXIF_SERVER"

// FetchTimeout bounds one Login or Sync.
const FetchTimeout = 30 * time.Second

// ErrNotLoggedIn: there is no saved key.
var ErrNotLoggedIn = errors.New("not logged in to iso3200.net")

// ErrNotAKey: what was pasted isn't shaped like a key.
var ErrNotAKey = fmt.Errorf("that isn't a key (they start %s)", myapi.KeyPrefix)

// Account is the sign-in and the answers on this computer, in Dir.
type Account struct {
	Dir       string
	UserAgent string // "contextexif/<version>", sent with every request
}

// The three files in Dir. config.toml lives there too; nothing here touches it.
func (a *Account) keyPath() string     { return filepath.Join(a.Dir, "iso3200.key") }
func (a *Account) cachePath() string   { return filepath.Join(a.Dir, "collection.json") }
func (a *Account) answersPath() string { return filepath.Join(a.Dir, "lenses.json") }

// Cache is the collection as last fetched.
type Cache struct {
	Note    string       `json:"note"`
	Server  string       `json:"server"`
	User    string       `json:"user"`  // the account's display name
	Token   string       `json:"token"` // the key's name, as its owner gave it
	Fetched time.Time    `json:"fetched"`
	Lenses  []myapi.Lens `json:"lenses"`
}

const cacheNote = "Your lenses from iso3200.net, as last fetched (the window's iso3200.net button: Log in / Sync now). " +
	"ContextEXIF counts every lens here you have had as yours. Log out there, or delete this file, to stop."

// answers is lenses.json: the lenses the photographer told the window they own.
type answers struct {
	Note  string   `json:"note"`
	Owned []string `json:"owned"` // catalogue slugs
}

const answersNote = "Lenses you told ContextEXIF you own, by iso3200.net catalogue slug, from the times it asked " +
	"which lens a photograph was taken with. They settle the same question next time. Delete this file to forget them."

// State is what the iso3200.net dialog shows.
type State struct {
	LoggedIn  bool
	User      string // from the last fetch
	Token     string
	Lenses    int // in the collection
	Had       int // of those, counted as owned
	Fetched   time.Time
	Answers   int    // lenses remembered from the window's questions
	TokensURL string // where keys are made
	Problem   string // a copy on disk that can't be read
}

// State reads the sign-in and the answers from disk.
func (a *Account) State() State {
	c, err := a.Cache()
	s := State{LoggedIn: a.LoggedIn(), TokensURL: tokensURL(server(c))}
	if err != nil {
		s.Problem = fmt.Sprintf("%s can't be read: %v", a.cachePath(), err)
	} else if c != nil {
		s.User, s.Token, s.Fetched, s.Lenses, s.Had = c.User, c.Token, c.Fetched, len(c.Lenses), len(had(c))
	}
	if ans, err := a.loadAnswers(); err == nil {
		s.Answers = len(ans.Owned)
	}
	return s
}

// LoggedIn reports whether a key is saved.
func (a *Account) LoggedIn() bool {
	key, err := myapi.LoadKey(a.keyPath())
	return err == nil && key != ""
}

// Cache is the collection as last fetched; nil and no error when there is none.
func (a *Account) Cache() (*Cache, error) {
	var c Cache
	ok, err := readJSON(a.cachePath(), &c)
	if !ok || err != nil {
		return nil, err
	}
	return &c, nil
}

// Owns reports whether the photographer has had the lens with this catalogue
// slug: a copy in the collection that is not on the wishlist or still on its way
// (sold ones count, as a photograph may be older than the sale), or an answer
// given in the window. A copy on disk that can't be read owns nothing — the
// window then asks, which is the safe way to be wrong.
func (a *Account) Owns() func(slug string) bool {
	owned := map[string]bool{}
	if c, err := a.Cache(); err == nil {
		for _, l := range had(c) {
			owned[l.Lens] = true
		}
	}
	if ans, err := a.loadAnswers(); err == nil {
		for _, s := range ans.Owned {
			owned[s] = true
		}
	}
	return func(slug string) bool { return owned[slug] }
}

// Remember records that the photographer owns the lens with this slug: the
// answer they just gave the window.
func (a *Account) Remember(slug string) error {
	if slug == "" {
		return nil
	}
	ans, err := a.loadAnswers()
	if err != nil {
		return err
	}
	for _, s := range ans.Owned {
		if s == slug {
			return nil
		}
	}
	ans.Owned = append(ans.Owned, slug)
	sort.Strings(ans.Owned)
	ans.Note = answersNote
	return writeJSON(a.answersPath(), ans)
}

// Login checks key, fetches the collection and saves both. Nothing is saved
// unless the key works.
func (a *Account) Login(ctx context.Context, key string) (*Cache, error) {
	key = strings.TrimSpace(key)
	if !myapi.ValidKey(key) {
		return nil, ErrNotAKey
	}
	srv := server(nil)
	c, err := a.fetch(ctx, srv, key)
	if err != nil {
		return nil, err
	}
	if err := myapi.SaveKey(a.keyPath(), key); err != nil {
		return nil, err
	}
	return c, a.save(c)
}

// Sync fetches the collection again with the saved key. A failure leaves the
// copy on disk as it was.
func (a *Account) Sync(ctx context.Context) (*Cache, error) {
	key, err := myapi.LoadKey(a.keyPath())
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, ErrNotLoggedIn
	}
	old, _ := a.Cache()
	c, err := a.fetch(ctx, server(old), key)
	if err != nil {
		return nil, err
	}
	return c, a.save(c)
}

// Logout deletes the key and the copy of the collection; the answers stay,
// since they are the photographer's own and not the server's. removed is false
// when there was neither. The key itself works on the server until it is
// revoked there.
func (a *Account) Logout() (removed bool, err error) {
	for _, p := range []string{a.keyPath(), a.cachePath()} {
		switch err := os.Remove(p); {
		case err == nil:
			removed = true
		case !errors.Is(err, os.ErrNotExist):
			return removed, err
		}
	}
	return removed, nil
}

// Summary is one line on what a fetch brought.
func Summary(c *Cache) string {
	es := "es"
	if len(c.Lenses) == 1 {
		es = ""
	}
	return fmt.Sprintf("%d lens%s in your collection, %d counted as yours (not wishlist or incoming).",
		len(c.Lenses), es, len(had(c)))
}

func (a *Account) fetch(ctx context.Context, srv, key string) (*Cache, error) {
	cl := &myapi.Client{Base: srv, Key: key, UserAgent: a.UserAgent}
	me, err := cl.Me(ctx)
	if err == nil {
		var lenses []myapi.Lens
		if lenses, err = cl.Lenses(ctx, ""); err == nil {
			return &Cache{Server: srv, User: me.DisplayName, Token: me.Token,
				Fetched: time.Now().UTC(), Lenses: lenses}, nil
		}
	}
	if errors.Is(err, myapi.ErrUnauthorized) {
		return nil, fmt.Errorf("%w; make a new one at %s", err, tokensURL(srv))
	}
	return nil, err
}

func (a *Account) save(c *Cache) error {
	c.Note = cacheNote
	return writeJSON(a.cachePath(), c)
}

func (a *Account) loadAnswers() (*answers, error) {
	var ans answers
	if _, err := readJSON(a.answersPath(), &ans); err != nil {
		return nil, err
	}
	return &ans, nil
}

// server is where to ask: the environment, else what the cache was fetched
// from, else myapi.DefaultBase.
func server(c *Cache) string {
	if s := os.Getenv(ServerEnv); s != "" {
		return s
	}
	if c != nil && c.Server != "" {
		return c.Server
	}
	return myapi.DefaultBase
}

func tokensURL(srv string) string { return strings.TrimRight(srv, "/") + "/my/tokens/" }

func had(c *Cache) []myapi.Lens {
	if c == nil {
		return nil
	}
	var out []myapi.Lens
	for _, l := range c.Lenses {
		if l.Had() {
			out = append(out, l)
		}
	}
	return out
}

// readJSON decodes path into v; ok is false (and err nil) when there is no file.
func readJSON(path string, v any) (ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return false, err
	}
	return true, nil
}

// writeJSON writes v to path through a temp file and a rename, owner-only: the
// collection is the photographer's gear, not something for other accounts on
// the machine to read.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
