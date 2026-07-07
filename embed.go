// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package contextexif holds the shipped default configuration and the config
// model shared by the command and its internal packages. The command
// (cmd/contextexif) wires the metadata parse (internal/meta), the section
// renderer (internal/render), the shell context-menu registration
// (internal/shellmenu), and the editable window (internal/ui) on top of it.
//
// The design and rationale live in docs/DESIGN.md; the concrete default section set
// lives in config.default.toml, embedded below.
package contextexif

import _ "embed"

// DefaultConfigTOML is config.default.toml compiled into the binary via
// go:embed. It is used verbatim when no user override exists at the path
// returned by OverridePath, so the tool runs standalone with zero setup while
// staying fully editable without a rebuild.
//
//go:embed config.default.toml
var DefaultConfigTOML string
