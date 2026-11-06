#!/usr/bin/env bash
# SPDX-License-Identifier: MPL-2.0
#
# This Source Code Form is subject to the terms of the Mozilla Public
# License, v. 2.0. If a copy of the MPL was not distributed with this
# file, You can obtain one at https://mozilla.org/MPL/2.0/.
#
# update-name-index.sh — refresh the catalogue embedded in the binary, from the
# iso3200.net API. A development step: the app itself never touches a network.
# The file only changes when the catalogue did, not on every run.
set -euo pipefail
cd "$(dirname "$0")"

URL="https://api.iso3200.org/v1/name-index/"
DEST="internal/catalogue/name-index.json.gz"
TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT

curl -fsS --compressed "$URL" | gzip -9n > "$TMP"

fingerprint() { gzip -dc "$1" | grep -om1 '"fingerprint": *"[^"]*"'; }
if [ -f "$DEST" ] && [ "$(fingerprint "$TMP")" = "$(fingerprint "$DEST")" ]; then
	echo "unchanged: $(fingerprint "$DEST")"
	exit 0
fi

install -m 644 "$TMP" "$DEST"
echo "updated: $(fingerprint "$DEST")"
GOPROXY=off go test ./internal/catalogue
