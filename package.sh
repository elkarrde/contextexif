#!/usr/bin/env bash
# SPDX-License-Identifier: MPL-2.0
#
# Build the shipped Windows binary and assemble the release zip.
#
#   ./package.sh            -> dist/contextexif-<version>-windows-amd64.zip
#                              and dist/contextexif-<version>.exe
#
# The zip holds exactly what a person who has never used a terminal needs: the
# binary, the two .bat wrappers that run its own -install/-uninstall, a README
# written for whoever unzipped it, and the licence. There is no installer to
# build because there is no installer: contextexif.exe registers itself.
#
# The version is read from cmd/contextexif/main.go, which is the single source
# (CLAUDE.md, "Versioning") — so this script cannot ship a zip whose name
# disagrees with what -version prints.

set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$REPO"

VERSION="$(sed -n 's/^const version = "\(.*\)"$/\1/p' cmd/contextexif/main.go)"
if [ -z "$VERSION" ]; then
	echo "package.sh: cannot read version from cmd/contextexif/main.go" >&2
	exit 1
fi

NAME="contextexif-$VERSION-windows-amd64"
STAGE="dist/$NAME"
ZIP="dist/$NAME.zip"

echo "==> building contextexif $VERSION (windows/amd64)"
# -H=windowsgui: no console window flashes when Explorer launches the verb.
GOPROXY=off GOOS=windows GOARCH=amd64 go build \
	-ldflags "-H=windowsgui" \
	-o "dist/contextexif-$VERSION.exe" ./cmd/contextexif

echo "==> staging $STAGE"
rm -rf "$STAGE" "$ZIP"
mkdir -p "$STAGE"
cp "dist/contextexif-$VERSION.exe" "$STAGE/contextexif.exe"
cp packaging/install.bat packaging/uninstall.bat packaging/README.txt "$STAGE/"
cp LICENSE "$STAGE/LICENSE.txt"
# LICENSE is committed with Unix endings (it is a source file); the copy that
# ships beside a README the same reader opens should match it.
sed -i 's/\r$//; s/$/\r/' "$STAGE/LICENSE.txt"

echo "==> zipping $ZIP"
# -X drops the extra file attributes; the zip is then reproducible enough that
# rebuilding an unchanged tree gives an identical archive.
(cd dist && zip -q -r -X "$NAME.zip" "$NAME")
rm -rf "$STAGE"

echo
echo "$ZIP"
unzip -l "$ZIP"
