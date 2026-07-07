// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package meta

import "testing"

// TestParseCommentsBlock covers the DESIGN example block: Key: Value lines,
// a blank separator, and the trailing tool signature (no colon) being ignored.
func TestParseCommentsBlock(t *testing.T) {
	block := "Camera: Pentax MZ-S\n" +
		"Lens: smc Pentax-FA 50mm F1.4\n" +
		"Film: Fujichrome Sensia 200\n" +
		"Developed by: Foto-studio Centar, Zagreb\n" +
		"\n" +
		"iso3200.net roll v1\n"

	got := ParseCommentsBlock(block)

	want := map[string]string{
		"Camera":       "Pentax MZ-S",
		"Lens":         "smc Pentax-FA 50mm F1.4",
		"Film":         "Fujichrome Sensia 200",
		"Developed by": "Foto-studio Centar, Zagreb",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("key %q = %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["iso3200.net roll v1"]; ok {
		t.Error("trailer line was parsed as a Key: Value pair")
	}
	if len(got) != len(want) {
		t.Errorf("parsed %d keys, want %d: %v", len(got), len(want), got)
	}
}

// TestParseCommentsBlockValueWithColon ensures only the first colon splits, so
// values containing colons (e.g. developer dilutions/temps) survive intact.
func TestParseCommentsBlockValueWithColon(t *testing.T) {
	got := ParseCommentsBlock("Developer: Rodinal 1:50 at 20:00")
	if got["Developer"] != "Rodinal 1:50 at 20:00" {
		t.Errorf("value with colons = %q, want %q", got["Developer"], "Rodinal 1:50 at 20:00")
	}
}
