// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package contextexif

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// isolateConfigDir points OverridePath at a temporary directory, on either
// platform: os.UserConfigDir reads XDG_CONFIG_HOME on Linux and AppData on
// Windows. Without this a test would write into the developer's own config.
func isolateConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)

	path, err := OverridePath()
	if err != nil {
		t.Fatalf("OverridePath: %v", err)
	}
	if !strings.HasPrefix(path, dir) {
		t.Fatalf("OverridePath %q escaped the temporary directory %q", path, dir)
	}
	return path
}

// TestSeedWritesTheDocumentedDefault: seeding is how a config.toml first comes
// to exist, and what it leaves behind must be the commented file people learn
// the schema from — not a generated one.
func TestSeedWritesTheDocumentedDefault(t *testing.T) {
	path := isolateConfigDir(t)

	got, created, err := Seed()
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	if !created {
		t.Error("Seed reported no file created, but there was none to begin with")
	}
	if got != path {
		t.Errorf("Seed wrote %q, want %q", got, path)
	}

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded config: %v", err)
	}
	if string(body) != DefaultConfigTOML {
		t.Error("the seeded file is not the embedded default verbatim")
	}
	if IsGenerated(body) {
		t.Error("the seeded file is marked as generated; it is the documented copy")
	}
	if !strings.Contains(string(body), "# Fill the 🌐 location line") {
		t.Error("the seeded file lost the comments that are the point of seeding")
	}

	// It must also be loadable — a seeded file is the config from then on.
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load after Seed: %v", err)
	}
	if len(cfg.Sections) == 0 {
		t.Error("the seeded config loaded with no sections")
	}
}

// TestSeedLeavesAnExistingConfigAlone: seeding never replaces a config, however
// old or odd — that file is the user's.
func TestSeedLeavesAnExistingConfigAlone(t *testing.T) {
	path := isolateConfigDir(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const mine = "# my own config\n[general]\nshow_author_copyright = false\n"
	if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, created, err := Seed(); err != nil || created {
		t.Fatalf("Seed on an existing config: created=%v err=%v", created, err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != mine {
		t.Errorf("Seed overwrote an existing config:\n%s", body)
	}
}

// TestSaveRoundTrips is the property everything else rests on: what Save writes,
// Load must read back as the same configuration.
func TestSaveRoundTrips(t *testing.T) {
	isolateConfigDir(t)

	cfg, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	cfg.General.ShowAuthorCopyright = false
	cfg.General.LocationFromGPS = GPSOpenStreetMap
	cfg.Attribution.Year = YearNone
	cfg.Attribution.Owner = "Someone Else"
	cfg.Sections[0].Emoji = "📸"
	cfg.Sections[0].Joiner = " / "

	if _, err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	back, err := Load()
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if !reflect.DeepEqual(cfg, back) {
		t.Errorf("a saved config did not load back as itself\n saved %+v\n read  %+v", cfg, back)
	}
}

// TestSaveBacksUpAHandWrittenConfigOnce covers the decision behind all of this:
// the commented file is moved aside the first time the app writes over it, and
// only that first time — a save over the app's own file must not produce a
// chain of backups, nor bury the copy the user actually wrote.
func TestSaveBacksUpAHandWrittenConfigOnce(t *testing.T) {
	path := isolateConfigDir(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const handWritten = "# mine, with comments\n[general]\nenable_exif_fallback = true\n"
	if err := os.WriteFile(path, []byte(handWritten), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Save(cfg); err != nil {
		t.Fatalf("first Save: %v", err)
	}

	backup, err := os.ReadFile(path + BackupSuffix)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backup) != handWritten {
		t.Errorf("the backup is not the hand-written file:\n%s", backup)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !IsGenerated(saved) {
		t.Error("the saved config is not marked as generated")
	}

	// A second save overwrites the app's own file and leaves the backup as it
	// was: it is the only copy of what the user wrote by hand.
	cfg.General.ShowAuthorCopyright = false
	if _, err := Save(cfg); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	if _, err := os.Stat(path + BackupSuffix + BackupSuffix); !os.IsNotExist(err) {
		t.Error("a second save chained another backup")
	}
	again, err := os.ReadFile(path + BackupSuffix)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != handWritten {
		t.Error("the second save overwrote the backup of the hand-written config")
	}
}

// TestEncodeOmitsEmptyKeys: a generated file is what a person reads next, so it
// should not be littered with the empty values every section would otherwise
// carry.
func TestEncodeOmitsEmptyKeys(t *testing.T) {
	cfg, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	body, err := Encode(cfg)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	for _, unwanted := range []string{`joiner = ""`, `source = ""`, `label_prefix = {}`} {
		if strings.Contains(string(body), unwanted) {
			t.Errorf("generated config contains %s", unwanted)
		}
	}
	if !IsGenerated(body) {
		t.Error("Encode did not mark its output as generated")
	}
	// The values that are set must survive, empty-key trimming or not.
	for _, wanted := range []string{`joiner = " · "`, `source = "exif_standard"`, `label_prefix`} {
		if !strings.Contains(string(body), wanted) {
			t.Errorf("generated config is missing %s", wanted)
		}
	}
}
