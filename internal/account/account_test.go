// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elkarrde/geardb-names/myapi"
)

const goodKey = "i3k_" + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ" // 43 characters

// standIn is /my/api/ as MY-API.md describes it, for one key. requests counts
// what reached it, which is how the tests prove what does not go online.
func standIn(t *testing.T, requests *int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests++
		if r.Header.Get("Authorization") != "Bearer "+goodKey {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/my/api/me/":
			w.Write([]byte(`{"username":"tester","display_name":"Tester","token":"contextexif on the test box"}`))
		case "/my/api/cameras/":
			w.Write([]byte(`{"count":4,"cameras":[
				{"id":146,"camera":"pentax-mv","name":"Pentax MV","mounts":["pentax-k"],"medium":"film","status":"available","held":true},
				{"id":7,"camera":"pentax-k-x","name":"Pentax K-x","mounts":["pentax-k"],"medium":"digital","status":"sold","held":false},
				{"id":8,"camera":"pentax-lx","name":"Pentax LX","mounts":["pentax-k"],"medium":"film","status":"wishlist","held":false},
				{"id":9,"camera":"horizon-202","name":"Horizon 202","mounts":[],"medium":"","status":"available","held":true}]}`))
		case "/my/api/lenses/":
			if r.URL.Query().Get("mount") != "" {
				t.Errorf("the collection is fetched for every mount, got mount=%q", r.URL.Query().Get("mount"))
			}
			w.Write([]byte(`{"count":3,"lenses":[
				{"id":1,"lens":"sony-dt-18-70mm-f35-56","name":"Sony DT 18–70mm F3.5–5.6","mount":"minolta-sony-a","status":"available","held":true},
				{"id":2,"lens":"minolta-af-zoom-70210mm-f4","name":"Minolta AF Zoom 70–210mm F4","mount":"minolta-sony-a","status":"sold","held":false},
				{"id":3,"lens":"sony-dt-18-55mm-f35-56-sam-ii","name":"Sony DT 18–55mm F3.5–5.6 SAM II","mount":"minolta-sony-a","status":"wishlist","held":false}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv(ServerEnv, srv.URL)
	return srv
}

func TestLoginOwnsLogout(t *testing.T) {
	var n int
	standIn(t, &n)
	a := &Account{Dir: t.TempDir(), UserAgent: "contextexif/test"}

	if a.LoggedIn() || a.Owns()("sony-dt-18-70mm-f35-56") {
		t.Fatal("a fresh account owns nothing")
	}
	c, err := a.Login(context.Background(), "  "+goodKey+"\n") // pasted with whitespace
	if err != nil {
		t.Fatal(err)
	}
	if c.User != "Tester" || len(c.Lenses) != 3 {
		t.Errorf("cache = %+v", c)
	}
	if !a.LoggedIn() {
		t.Error("the key was not saved")
	}
	owns := a.Owns()
	for slug, want := range map[string]bool{
		"sony-dt-18-70mm-f35-56":        true,  // available
		"minolta-af-zoom-70210mm-f4":    true,  // sold: a photograph may be older than the sale
		"sony-dt-18-55mm-f35-56-sam-ii": false, // wishlist: never had
		"minolta-dt-18-70mm-f35-56":     false, // not in the collection
	} {
		if owns(slug) != want {
			t.Errorf("Owns(%s) = %v, want %v", slug, !want, want)
		}
	}
	if s := a.State(); !s.LoggedIn || s.Lenses != 3 || s.Had != 2 || s.User != "Tester" ||
		s.Cameras != 4 || s.CamerasHad != 3 || s.NoCameras {
		t.Errorf("state = %+v", s)
	}
	if got := Summary(c); got != "3 lenses and 4 cameras in your collection; 2 and 3 counted as yours (not wishlist or incoming)." {
		t.Errorf("summary = %q", got)
	}
	body := a.OwnsCamera()
	for _, b := range []struct {
		slug, medium string
		want         bool
	}{
		{"pentax-mv", "film", true},
		{"pentax-mv", "", true},
		{"pentax-k-x", "film", false},   // a digital body never settles a scan
		{"pentax-k-x", "digital", true}, // sold, still had
		{"pentax-k-x", "", true},
		{"pentax-lx", "film", false},  // wishlist
		{"horizon-202", "film", true}, // no medium on record: counts
		{"pentax-mv1", "film", false}, // not in the collection
	} {
		if body(b.slug, b.medium) != b.want {
			t.Errorf("OwnsCamera(%s, %q) = %v, want %v", b.slug, b.medium, !b.want, b.want)
		}
	}

	// Opening photographs reads the disk: nothing here goes online.
	before := n
	a.Owns()("sony-dt-18-70mm-f35-56")
	a.State()
	if n != before {
		t.Errorf("reading the collection made %d requests", n-before)
	}

	if _, err := a.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n == before {
		t.Error("Sync did not go online")
	}

	if err := a.Remember("minolta-dt-18-70mm-f35-56"); err != nil {
		t.Fatal(err)
	}
	if err := a.RememberCamera("pentax-mv1"); err != nil {
		t.Fatal(err)
	}
	if removed, err := a.Logout(); err != nil || !removed {
		t.Fatalf("Logout = %v, %v", removed, err)
	}
	if a.LoggedIn() || a.Owns()("sony-dt-18-70mm-f35-56") {
		t.Error("logged out, the collection still counts")
	}
	if !a.Owns()("minolta-dt-18-70mm-f35-56") || !a.OwnsCamera()("pentax-mv1", "film") {
		t.Error("logging out forgot the answers the photographer gave")
	}
	if a.OwnsCamera()("pentax-mv", "") {
		t.Error("logged out, the collection's cameras still count")
	}
}

// A server answering with no camera list at all ("cameras": null) still means
// "fetched, and none": only a copy from before 0.11.0 asks for a Sync.
func TestLoginNoCameras(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/my/api/me/":
			w.Write([]byte(`{"username":"m","display_name":"M","token":"t"}`))
		case "/my/api/lenses/":
			w.Write([]byte(`{"count":0,"lenses":[]}`))
		case "/my/api/cameras/":
			w.Write([]byte(`{"count":0,"cameras":null}`))
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv(ServerEnv, srv.URL)
	a := &Account{Dir: t.TempDir()}
	if _, err := a.Login(context.Background(), goodKey); err != nil {
		t.Fatal(err)
	}
	if s := a.State(); s.NoCameras || s.Cameras != 0 {
		t.Errorf("state = %+v, want fetched with none", s)
	}
}

// A collection fetched by 0.10.0 has no cameras: the dialog asks for a Sync
// rather than claiming the photographer owns none.
func TestCacheBeforeCameras(t *testing.T) {
	a := &Account{Dir: t.TempDir()}
	if err := myapi.SaveKey(a.keyPath(), goodKey); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.cachePath(), []byte(`{"user":"Tester","lenses":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := a.State(); !s.NoCameras {
		t.Errorf("a 0.10.0 copy: %+v", s)
	}
	if err := writeJSON(a.cachePath(), &Cache{Cameras: []myapi.Camera{}}); err != nil {
		t.Fatal(err)
	}
	if s := a.State(); s.NoCameras {
		t.Error("an empty camera list was read as never fetched")
	}
}

func TestLoginRefusals(t *testing.T) {
	var n int
	standIn(t, &n)
	a := &Account{Dir: t.TempDir()}

	if _, err := a.Login(context.Background(), "not a key"); !errors.Is(err, ErrNotAKey) {
		t.Errorf("a malformed key: %v", err)
	}
	if n != 0 {
		t.Error("a malformed key was sent to the server")
	}

	wrong := "i3k_" + strings.Repeat("x", 43)
	_, err := a.Login(context.Background(), wrong)
	if !errors.Is(err, myapi.ErrUnauthorized) || !strings.Contains(err.Error(), "/my/tokens/") {
		t.Errorf("a refused key: %v (should name the key page)", err)
	}
	if a.LoggedIn() {
		t.Error("a refused key was saved")
	}
	if _, err := os.Stat(filepath.Join(a.Dir, "collection.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a refused key left a collection behind")
	}
	if _, err := a.Sync(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("Sync with no key: %v", err)
	}
}

func TestRemember(t *testing.T) {
	a := &Account{Dir: t.TempDir()}
	for _, s := range []string{"b-lens", "a-lens", "b-lens", ""} {
		if err := a.Remember(s); err != nil {
			t.Fatal(err)
		}
	}
	ans, err := a.loadAnswers()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(ans.Owned, ",") != "a-lens,b-lens" {
		t.Errorf("answers = %v, want each once, sorted", ans.Owned)
	}
	for _, s := range []string{"z-body", "y-body", "z-body", ""} {
		if err := a.RememberCamera(s); err != nil {
			t.Fatal(err)
		}
	}
	if ans, _ = a.loadAnswers(); strings.Join(ans.Cameras, ",") != "y-body,z-body" || len(ans.Owned) != 2 {
		t.Errorf("answers = %+v, want the cameras beside the lenses, each once, sorted", ans)
	}
	if !a.OwnsCamera()("y-body", "film") || a.Owns()("y-body") {
		t.Error("a camera answer should count as a body, not a lens")
	}
	if st := a.State(); st.Answers != 2 || st.CameraAnswers != 2 || st.LoggedIn {
		t.Errorf("state = %+v", st)
	}
	info, err := os.Stat(filepath.Join(a.Dir, "lenses.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("lenses.json is %v, want owner-only", info.Mode().Perm())
	}
}

func TestSpellings(t *testing.T) {
	a := &Account{Dir: t.TempDir()}
	if _, ok := a.Spelling()("minolat af 50mm f17@minolta-sony-a"); ok {
		t.Fatal("a fresh account knows a spelling")
	}
	for _, kv := range [][2]string{
		{"minolat af 50mm f17@minolta-sony-a", "minolta-af-50mm-f14"},
		{"minolat af 50mm f17@minolta-sony-a", "minolta-af-50mm-f17"}, // changed their mind
		{"photoline af wide ii 24mm f28@pentax-k", ""},                // keep as written
		{"", "ignored"},
	} {
		if err := a.RememberSpelling(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	sp := a.Spelling()
	if slug, ok := sp("minolat af 50mm f17@minolta-sony-a"); !ok || slug != "minolta-af-50mm-f17" {
		t.Errorf("the later answer should win: %q, %v", slug, ok)
	}
	if slug, ok := sp("photoline af wide ii 24mm f28@pentax-k"); !ok || slug != "" {
		t.Errorf("keep as written: %q, %v", slug, ok)
	}
	if st := a.State(); st.Spellings != 2 {
		t.Errorf("state = %+v, want 2 spellings", st)
	}
	if _, err := a.Logout(); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Spelling()("photoline af wide ii 24mm f28@pentax-k"); !ok {
		t.Error("logging out forgot what the photographer said their names mean")
	}
}
