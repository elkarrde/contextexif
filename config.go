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
	"strings"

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

	// CopyOnOpen decides whether the window copies the block the moment it
	// appears (the default) or waits for a deliberate action — a Copy click or
	// a checkbox toggle. Off is for reading a photo's metadata without
	// disturbing a clipboard you were using for something else.
	//
	// A pointer because the default is *true*: a config.toml written before
	// this key existed leaves it absent, and an absent key must mean the
	// documented default, not the zero value. Read it through CopiesOnOpen.
	CopyOnOpen *bool `toml:"copy_on_open,omitempty"`

	// SettingsEditor is the program the Settings button opens config.toml
	// with. Empty (the default) means Notepad — see ui.OpenInEditor for why
	// the file's own type association is deliberately not consulted.
	SettingsEditor string `toml:"settings_editor,omitempty"`

	// LocationFromGPS renders the 🌐 line from the JPEG's GPS coordinates when
	// nothing else supplied a location: GPSCoords (the default) writes them out,
	// GPSOpenStreetMap / GPSGoogleMaps write a map link instead, GPSOff reads no
	// GPS at all. A textual location always wins — see meta.gpsLocation.
	LocationFromGPS string `toml:"location_from_gps"`

	// CanonicalNames rewrites a product name that lands on exactly one record of
	// the embedded iso3200.net catalogue into the catalogue's spelling. Off by
	// default: the catalogue's spelling isn't always the better caption, and the
	// zero value of a config.toml predating the key means the same. Spelling
	// only: naming the lens behind a lens ID is IdentifyGear. See
	// internal/catalogue.
	CanonicalNames bool `toml:"canonical_names,omitempty"`

	// IdentifyGear lets the catalogue read gear off the photograph: the lens
	// behind the number an A-mount body writes, when the frame's own evidence
	// leaves one lens, and — once logged in to iso3200.net — a note under the
	// camera or lens row when a name a person wrote isn't in the collection. It
	// never picks between lenses and never changes a name to match the
	// collection: that is Roll Data Manager's job. On by default; a pointer so
	// that a config.toml written before the key existed means on too. Read it
	// through IdentifiesGear.
	IdentifyGear *bool `toml:"identify_gear,omitempty"`
}

// General.LocationFromGPS values.
const (
	GPSCoords        = "coords" // "45.7746°N, 15.9942°E" (default)
	GPSOpenStreetMap = "osm"    // an openstreetmap.org link
	GPSGoogleMaps    = "gmaps"  // a maps.google.com link
	GPSOff           = "off"    // do not read GPS
)

// CopiesOnOpen reports whether the window copies to the clipboard as soon as it
// opens. An absent key (nil) means the shipped default, which is on — the
// auto-copy is the reason the app exists at all, and the toggle is for the
// occasions when reading beats copying.
func (g General) CopiesOnOpen() bool { return boolOrDefault(g.CopyOnOpen, true) }

// IdentifiesGear reports whether the catalogue may read gear off the
// photograph (see IdentifyGear). An absent key means on.
func (g General) IdentifiesGear() bool { return boolOrDefault(g.IdentifyGear, true) }

// boolOrDefault resolves an optional TOML boolean: nil (the key is absent from
// the user's config.toml, which is how every config predating a new key looks)
// means the documented default rather than Go's zero value.
func boolOrDefault(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

// GPSMode returns the configured GPS rendering, resolving "" (a config.toml
// predating the key) and unrecognised values to the default, for the same
// reason as Attribution.YearMode: a GUI app has nowhere to report a bad setting,
// so it falls back rather than failing the render.
func (g General) GPSMode() string {
	switch g.LocationFromGPS {
	case GPSOpenStreetMap, GPSGoogleMaps, GPSOff:
		return g.LocationFromGPS
	default:
		return GPSCoords
	}
}

// Section is one output line: an emoji label, the source fields it draws from
// (in priority/print order), and how they are joined. Sections are data, not
// code, so emoji, order, and joiners change without a rebuild.
type Section struct {
	Key    string   `toml:"key"`
	Emoji  string   `toml:"emoji"`
	Fields []string `toml:"fields"`
	Order  int      `toml:"order"`
	Joiner string   `toml:"joiner,omitempty"`

	// Label names the section in plain words. It is never printed: it is what
	// the window shows as the line's tooltip, because an emoji is only
	// self-explanatory to whoever chose it — a column of ten of them is a
	// puzzle to everyone else, and the unset rows are worse still, being an
	// emoji and nothing at all. Read it through LabelOrDefault: absent (which
	// is how every config.toml written before 0.7.1 looks) falls back to the
	// section's own field names.
	Label string `toml:"label,omitempty"`

	// LabelPrefix maps a field name to text prepended to its value (e.g.
	// EI = "ISO " renders the EI value as "ISO 1600").
	LabelPrefix map[string]string `toml:"label_prefix,omitempty"`

	// Source selects where the fields are read. "" (default) means the
	// Comments block with EXIF fallback; "exif_standard" reads IFD0 tags
	// directly (used by the attribution section).
	Source string `toml:"source,omitempty"`

	// Checked is the state of this line's include checkbox when the window
	// opens: nil/true means checked (the line is in the first copy), false
	// means the line is shown but excluded until ticked. The © line is what
	// this exists for — it belongs in the window, but not in every paste.
	// Read it through CheckedByDefault; a pointer for the reason CopyOnOpen is.
	Checked *bool `toml:"checked_by_default,omitempty"`
}

// SourceExifStandard is the Section.Source value that reads standard IFD0 tags
// (Artist/Copyright) directly rather than the Comments block.
const SourceExifStandard = "exif_standard"

// Attribution holds the [attribution] settings for the © line: the fallback
// Artist/Copyright values, whether they beat the JPEG's own IFD0 tags, and
// where the year comes from. See docs/DESIGN.md §"Notes on specific sections".
type Attribution struct {
	DefaultArtist    string `toml:"default_artist"`
	DefaultCopyright string `toml:"default_copyright"`

	// OverrideExif inverts the Artist/Copyright precedence: false (the
	// default) reads the file's own IFD0 tags and uses the values above only
	// to fill what the file lacks; true makes a non-empty configured value win
	// over the file. An empty configured value still falls back to the file's
	// tag either way, so this can never blank a line that had something in it.
	OverrideExif bool `toml:"override_exif"`

	// Owner is who "you" are, for deciding whether the values above apply to a
	// given photograph at all: when the file names an Artist who is not this
	// person, none of the configured attribution is used and the file's own
	// values stand alone — your "All rights reserved" does not belong on
	// somebody else's photo. Empty (the default) means the question is not
	// asked and every field falls back independently, which is the behaviour
	// this had before 0.3.0.
	Owner string `toml:"owner"`

	// Year selects the year prefixed to the artist ("© 2016 Name · rights"):
	// YearCapture (the default) from EXIF DateTimeOriginal, YearCurrent from
	// the clock, YearNone for no year at all. Unrecognised values, and the
	// empty string an older config.toml leaves here, mean the default.
	Year string `toml:"year"`
}

// Attribution.Year values.
const (
	YearCapture = "capture" // the year of EXIF DateTimeOriginal (default)
	YearCurrent = "current" // the year at the time of copying
	YearNone    = "none"    // no year — the pre-0.2.0 © line
)

// YearMode returns the configured year source, resolving "" (an older
// config.toml, which predates the key) and any unrecognised value to the
// default. There is no error channel here — the app is a GUI with no console —
// so an unreadable setting falls back rather than failing the whole render.
func (a Attribution) YearMode() string {
	switch a.Year {
	case YearCurrent, YearNone:
		return a.Year
	default:
		return YearCapture
	}
}

// CheckedByDefault reports whether this section's line starts included in the
// copy. Absent means checked: a line the app decided to render is one the user
// asked for, unless the config says otherwise.
func (s Section) CheckedByDefault() bool { return boolOrDefault(s.Checked, true) }

// LabelOrDefault returns the section's plain-words name for the window's
// tooltip. With no label configured it falls back to the field names the line
// is made of ("Developed by · Developer · Temperature · Time"), which says what
// the line holds without a second vocabulary to maintain, and to the section
// key when a section names no fields either.
func (s Section) LabelOrDefault() string {
	if s.Label != "" {
		return s.Label
	}
	if len(s.Fields) > 0 {
		return strings.Join(s.Fields, DefaultJoiner)
	}
	return s.Key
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
