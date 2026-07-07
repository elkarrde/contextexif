// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package contextexif

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/BurntSushi/toml"
)

// DefaultJoiner is applied between a section's present field values when the
// section does not set its own joiner. Middle dot matches real usage; each
// section overrides it independently (see config.default.toml).
const DefaultJoiner = " · "

// Config is the parsed configuration: global toggles, the ordered section set
// that drives rendering, and the attribution fallbacks.
type Config struct {
	General     General     `toml:"general"`
	Sections    []Section   `toml:"section"`
	Attribution Attribution `toml:"attribution"`
}

// General holds the top-level toggles from [general].
type General struct {
	ShowAuthorCopyright bool `toml:"show_author_copyright"`
	EnableExifFallback  bool `toml:"enable_exif_fallback"`
}

// Section is one output line: an emoji label, the source fields it draws from
// (in priority/print order), and how they are joined. Sections are data, not
// code, so emoji, order, and joiners change without a rebuild.
type Section struct {
	Key    string   `toml:"key"`
	Emoji  string   `toml:"emoji"`
	Fields []string `toml:"fields"`
	Order  int      `toml:"order"`
	Joiner string   `toml:"joiner"`

	// LabelPrefix maps a field name to text prepended to its value (e.g.
	// EI = "ISO " renders the EI value as "ISO 1600").
	LabelPrefix map[string]string `toml:"label_prefix"`

	// Source selects where the fields are read. "" (default) means the
	// Comments block with EXIF fallback; "exif_standard" reads IFD0 tags
	// directly (used by the attribution section).
	Source string `toml:"source"`
}

// SourceExifStandard is the Section.Source value that reads standard IFD0 tags
// (Artist/Copyright) directly rather than the Comments block.
const SourceExifStandard = "exif_standard"

// Attribution holds the [attribution] fallbacks used only when a JPEG's own
// IFD0 Artist/Copyright tags are empty.
type Attribution struct {
	DefaultArtist    string `toml:"default_artist"`
	DefaultCopyright string `toml:"default_copyright"`
}

// JoinerOrDefault returns the section's joiner, or DefaultJoiner when unset.
func (s Section) JoinerOrDefault() string {
	if s.Joiner == "" {
		return DefaultJoiner
	}
	return s.Joiner
}

// OrderedSections returns the sections sorted by their Order field. TOML array
// order is preserved by the decoder, but Order is authoritative so a user can
// rearrange lines by number without moving blocks around.
func (c Config) OrderedSections() []Section {
	out := make([]Section, len(c.Sections))
	copy(out, c.Sections)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

// OverridePath is the per-user config location checked before the embedded
// default: %APPDATA%\contextexif\config.toml on Windows, and the XDG/OS
// equivalent elsewhere (via os.UserConfigDir).
func OverridePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "contextexif", "config.toml"), nil
}

// Load returns the effective configuration: the user override at OverridePath
// if it exists and parses, otherwise the embedded default. A missing override
// is not an error — that is the standalone, zero-setup path.
func Load() (Config, error) {
	if path, err := OverridePath(); err == nil {
		if _, statErr := os.Stat(path); statErr == nil {
			var cfg Config
			if _, err := toml.DecodeFile(path, &cfg); err != nil {
				return Config{}, fmt.Errorf("override config %s: %w", path, err)
			}
			return cfg, nil
		}
	}
	return Default()
}

// Default parses the embedded default configuration.
func Default() (Config, error) {
	var cfg Config
	if _, err := toml.Decode(DefaultConfigTOML, &cfg); err != nil {
		return Config{}, fmt.Errorf("embedded default config: %w", err)
	}
	return cfg, nil
}
