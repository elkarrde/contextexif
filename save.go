// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package contextexif

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Writing the configuration back out (docs/ROADMAP.md §"a Settings editor").
//
// Two ways a config.toml comes to exist, and they are deliberately different:
//
//   - Seed writes the shipped default *with its comments*, which is how anyone
//     learns the schema. That is what the Settings button does, and the file it
//     leaves behind is meant to be read and hand-edited.
//   - Save writes a generated file, comments and all formatting discarded. Once
//     settings are edited through the app, preserving the commentary of a file
//     the app now owns costs more than it is worth — so the first Save moves a
//     hand-written config aside to config.toml.bak and never looks at it again.
//
// A generated file is recognised by its first line (generatedMarker), so the
// two kinds never get confused and the .bak move happens exactly once.
const generatedMarker = "# contextexif — written by the app."

// generatedHeader tops every saved file. It says where the documented copy went
// and how to get back to it, because a generated file has no comments of its
// own to explain the schema.
const generatedHeader = generatedMarker + ` Edited by hand or through the
# Settings button, this file is rewritten whole on the next save: comments and
# formatting are not preserved. The commented copy that ships with the app is
# the schema reference — if this file replaced one, that one is beside it as
# config.toml.bak.
`

// BackupSuffix is appended to a hand-written config the first time the app
// saves over it.
const BackupSuffix = ".bak"

// Seed writes the embedded default configuration, comments intact, to the
// override path — the file OverridePath names and Load prefers. An existing
// file is left exactly as it is: seeding is how a config.toml first comes to
// exist, never how one is replaced. It returns the path either way, so a caller
// can open it in an editor whether or not it had to be created.
func Seed() (path string, created bool, err error) {
	path, err = OverridePath()
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(path); err == nil {
		return path, false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", false, fmt.Errorf("create config directory: %w", err)
	}
	if err := writeFileAtomic(path, []byte(DefaultConfigTOML)); err != nil {
		return "", false, err
	}
	return path, true, nil
}

// Save writes cfg to the override path as a generated file. The first time it
// replaces a hand-written config, that config is moved to config.toml.bak — see
// the note above; from then on the file belongs to the app and is rewritten
// whole. The written path is returned.
func Save(cfg Config) (string, error) {
	path, err := OverridePath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("create config directory: %w", err)
	}

	body, err := Encode(cfg)
	if err != nil {
		return "", err
	}
	if err := backupHandWritten(path); err != nil {
		return "", err
	}
	if err := writeFileAtomic(path, body); err != nil {
		return "", err
	}
	return path, nil
}

// Encode renders cfg as the TOML the app writes: the generated header, then the
// configuration. It is separate from Save so the encoding can be tested without
// touching the filesystem, and so a caller can preview what a save would write.
func Encode(cfg Config) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(generatedHeader)
	buf.WriteString("\n")
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return buf.Bytes(), nil
}

// backupHandWritten moves an existing config aside if it was not written by the
// app. A file the app wrote is overwritten in place (no .bak.bak chains), and a
// missing file needs nothing. An existing backup is replaced: the interesting
// copy is the one the user hand-wrote most recently, and os.Rename overwrites
// on both platforms this ships to.
func backupHandWritten(path string) error {
	body, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read existing config: %w", err)
	}
	if IsGenerated(body) {
		return nil
	}
	if err := os.Rename(path, path+BackupSuffix); err != nil {
		return fmt.Errorf("back up hand-written config: %w", err)
	}
	return nil
}

// IsGenerated reports whether a config file was written by the app rather than
// by hand, by looking for the marker Encode puts on its first line.
func IsGenerated(body []byte) bool {
	line, _, _ := strings.Cut(string(body), "\n")
	return strings.HasPrefix(strings.TrimSpace(line), generatedMarker)
}

// writeFileAtomic writes body to path via a temporary file in the same
// directory and a rename, so an interrupted save cannot leave a half-written
// config behind — the app would refuse to start on it, and the settings it
// describes are the ones it needs to render anything at all.
func writeFileAtomic(path string, body []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op once the rename below succeeds

	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary config: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}
