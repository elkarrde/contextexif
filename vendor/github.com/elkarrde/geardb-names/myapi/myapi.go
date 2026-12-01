// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package myapi reads a photographer's own gear from iso3200.net with the key
// they made at /my/tokens/: who they are, and the lenses and cameras they have
// had.
//
// Unlike package names, this one goes on the network, and only when called. The
// format is MY-API.md in the iso3200-geardb repo. Read-only: nothing here can
// change the photographer's data.
//
//	c := myapi.New(key)
//	me, err := c.Me(ctx)
//	lenses, err := c.Lenses(ctx, "minolta-sony-a")
//	cameras, err := c.Cameras(ctx, "")
//
// A key is a password: keep it in a file only its owner can read (SaveKey).
package myapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultBase is where /my/api/ is served today. It is behind the Admin's
// address allow list while it is being tested, so expect it to move: let the
// photographer override it.
const DefaultBase = "https://admin.iso3200.net"

// KeyPrefix starts every key.
const KeyPrefix = "i3k_"

// ErrUnauthorized: no key, a wrong or revoked one, or a disabled account. Retrying
// won't help; ask the photographer for a new key.
var ErrUnauthorized = errors.New("iso3200.net: the key was refused (wrong, revoked, or the account is disabled)")

// RateLimited is returned on a 429. RetryAfter is zero when the server didn't say.
type RateLimited struct{ RetryAfter time.Duration }

func (e *RateLimited) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("iso3200.net: too many requests, try again in %s", e.RetryAfter)
	}
	return "iso3200.net: too many requests, try again later"
}

// Client talks to /my/api/. The zero HTTP uses a client with a 20 s timeout.
type Client struct {
	Base      string // DefaultBase when empty
	Key       string
	UserAgent string // name the program, e.g. "kmd-exif/0.10.0"
	HTTP      *http.Client
}

// New is a Client for key at DefaultBase.
func New(key string) *Client { return &Client{Key: key} }

// Me is who a key belongs to.
type Me struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Token       string `json:"token"` // the key's name, as its owner gave it
}

// Lens is one copy of a lens the photographer has had.
type Lens struct {
	ID       int    `json:"id"`       // this copy; two copies of one lens share Lens
	Lens     string `json:"lens"`     // the catalogue slug: match on this
	Name     string `json:"name"`     // for showing, not matching
	Mount    string `json:"mount"`    // mount slug; empty if the record has none
	Status   string `json:"status"`   // MY-API.md lists the values
	Held     bool   `json:"held"`     // in the photographer's hands now
	Acquired string `json:"acquired"` // ISO date, often empty
	Sold     string `json:"sold"`     // ISO date, often empty
}

// Had reports whether the photographer has had this copy: anything but a lens
// on the wishlist or one still on its way. Sold and lost ones count, since a
// photograph may be older than the sale.
func (l Lens) Had() bool { return l.Status != "wishlist" && l.Status != "incoming" }

// Camera is one body the photographer has had.
type Camera struct {
	ID        int      `json:"id"`         // this body; two bodies of one model share Camera
	Camera    string   `json:"camera"`     // the catalogue slug: match on this
	Name      string   `json:"name"`       // for showing, not matching
	Mounts    []string `json:"mounts"`     // mount slugs, the primary first; empty for fixed-lens or unknown
	Medium    string   `json:"medium"`     // "film" or "digital"
	Type      string   `json:"type"`       // the catalogue's camera type ("slr", ...): a hint
	FixedLens bool     `json:"fixed_lens"` // the lens is built in
	Status    string   `json:"status"`     // MY-API.md lists the values
	Held      bool     `json:"held"`       // in the photographer's hands now
	Acquired  string   `json:"acquired"`   // ISO date, often empty
	Sold      string   `json:"sold"`       // ISO date, often empty
}

// Had reports whether the photographer has had this body, as Lens.Had.
func (c Camera) Had() bool { return c.Status != "wishlist" && c.Status != "incoming" }

// ValidKey reports whether s looks like a key (it may still be refused).
func ValidKey(s string) bool {
	return strings.HasPrefix(s, KeyPrefix) && len(s) > len(KeyPrefix)+20 && !strings.ContainsAny(s, " \t\r\n")
}

// Me asks who the key belongs to: the check after a key is pasted.
func (c *Client) Me(ctx context.Context) (*Me, error) {
	var me Me
	if err := c.get(ctx, "/my/api/me/", nil, &me); err != nil {
		return nil, err
	}
	return &me, nil
}

// Lenses lists the photographer's lenses, every status; mount narrows to one
// mount by slug ("" for all).
func (c *Client) Lenses(ctx context.Context, mount string) ([]Lens, error) {
	q := url.Values{}
	if mount != "" {
		q.Set("mount", mount)
	}
	var body struct {
		Count  int    `json:"count"`
		Lenses []Lens `json:"lenses"`
	}
	if err := c.get(ctx, "/my/api/lenses/", q, &body); err != nil {
		return nil, err
	}
	return body.Lenses, nil
}

// Cameras lists the photographer's cameras, every status; mount keeps the bodies
// that take that mount, by slug ("" for all).
func (c *Client) Cameras(ctx context.Context, mount string) ([]Camera, error) {
	q := url.Values{}
	if mount != "" {
		q.Set("mount", mount)
	}
	var body struct {
		Count   int      `json:"count"`
		Cameras []Camera `json:"cameras"`
	}
	if err := c.get(ctx, "/my/api/cameras/", q, &body); err != nil {
		return nil, err
	}
	return body.Cameras, nil
}

func (c *Client) get(ctx context.Context, path string, q url.Values, into any) error {
	if c.Key == "" {
		return ErrUnauthorized
	}
	base := strings.TrimRight(c.Base, "/")
	if base == "" {
		base = DefaultBase
	}
	u := base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("iso3200.net: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(into); err != nil {
			return fmt.Errorf("iso3200.net: %s: %w", path, err)
		}
		return nil
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusTooManyRequests:
		secs, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &RateLimited{RetryAfter: time.Duration(secs) * time.Second}
	case http.StatusForbidden:
		// nginx's allow list, not the API: the address isn't let in.
		return fmt.Errorf("iso3200.net: %s refused this network (403); while it is being tested it answers only some addresses", base)
	default:
		return fmt.Errorf("iso3200.net: %s: %s", path, resp.Status)
	}
}

// SaveKey writes key to path, readable by its owner only, creating the folder.
func SaveKey(path, key string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(key+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadKey reads a key SaveKey wrote; "" and no error when there is none.
func LoadKey(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}
