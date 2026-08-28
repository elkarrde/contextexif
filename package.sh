#!/usr/bin/env bash
# SPDX-License-Identifier: MPL-2.0
#
# Build the shipped Windows binary and assemble the release zip.
#
#   ./package.sh            -> dist/contextexif-<version>-windows-amd64.zip
#                              and dist/contextexif-<version>.exe
#   ./package.sh --release  -> the same, then tag it and publish the zip as a
#                              GitHub release
#
# The zip holds exactly what a person who has never used a terminal needs: the
# binary, the two .bat wrappers that run its own -install/-uninstall, a README
# written for whoever unzipped it, and the licence. There is no installer to
# build because there is no installer: contextexif.exe registers itself.
#
# The version is read from cmd/contextexif/main.go, which is the single source
# (CLAUDE.md, "Versioning") — so this script cannot ship a zip whose name
# disagrees with what -version prints.
#
# On --release, and why the two hosts differ: Codeberg is the origin and stays
# canonical — it is the Go module path (`codeberg.org/elkarrde/contextexif`),
# which is also the import path, so it cannot move without changing every import
# in this repo and eventually in exifscalpel too. GitHub is a mirror kept for one
# thing: releases there are a single command, where Codeberg's are a curl and a
# token. So the *tag* goes to both hosts (it belongs to the history, and history
# is the same in both places) and the *release* goes only to GitHub.
#
# The guards below exist because a release is the one thing here that cannot be
# taken back once someone has downloaded it. Publishing a zip built from
# uncommitted code, or from a commit nobody else can fetch, produces a download
# that matches no version of the source.

set -euo pipefail

RELEASE=0
for arg in "$@"; do
	case "$arg" in
	--release) RELEASE=1 ;;
	-h | --help)
		sed -n '2,40p' "${BASH_SOURCE[0]}" | sed 's/^# \?//'
		exit 0
		;;
	*)
		echo "package.sh: unknown argument: $arg" >&2
		exit 2
		;;
	esac
done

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

[ "$RELEASE" -eq 1 ] || exit 0

# ------------------------------------------------------------------ release --

TAG="v$VERSION"

command -v gh >/dev/null || {
	echo "package.sh: --release needs the gh CLI (not found on PATH)" >&2
	exit 1
}
gh auth status >/dev/null 2>&1 || {
	echo "package.sh: gh is not authenticated — run 'gh auth login' first" >&2
	exit 1
}

# A release is a promise that the download matches a commit anyone can fetch.
# Both halves of that are checked here rather than trusted.
if [ -n "$(git status --porcelain)" ]; then
	echo "package.sh: the working tree is dirty — commit first, or the zip matches no commit" >&2
	git status --short >&2
	exit 1
fi

# The GitHub repo is derived from whichever remote points at github.com, so this
# keeps working if the remote is renamed, and fails loudly if there isn't one.
GH_REMOTE=""
for r in $(git remote); do
	case "$(git remote get-url "$r")" in
	*github.com*) GH_REMOTE="$r" && break ;;
	esac
done
[ -n "$GH_REMOTE" ] || {
	echo "package.sh: no remote points at github.com — nothing to release to" >&2
	exit 1
}
GH_SLUG="$(git remote get-url "$GH_REMOTE" | sed -E 's#.*github\.com[:/]##; s#\.git$##')"

# The commit has to be on both hosts before the release names it. Codeberg is
# canonical, so a release pointing at something only GitHub has would make the
# mirror the source of truth by accident.
HEAD_SHA="$(git rev-parse HEAD)"
for r in origin "$GH_REMOTE"; do
	git fetch -q "$r" 2>/dev/null || true
	if ! git branch -r --contains "$HEAD_SHA" 2>/dev/null | grep -q "^  $r/"; then
		echo "package.sh: HEAD is not on $r yet — push before releasing" >&2
		exit 1
	fi
done

# Release notes come from the CHANGELOG section for this version. A version with
# no section is a version nobody wrote down, which is worth stopping for.
NOTES="$(mktemp)"
trap 'rm -f "$NOTES"' EXIT
awk -v tag="## [$VERSION]" '
	index($0, tag) == 1 { inside = 1; next }
	inside && /^## / { exit }
	inside { print }
' CHANGELOG.md >"$NOTES"
if [ ! -s "$NOTES" ]; then
	echo "package.sh: CHANGELOG.md has no '## [$VERSION]' section to release from" >&2
	exit 1
fi

if gh release view "$TAG" --repo "$GH_SLUG" >/dev/null 2>&1; then
	echo "package.sh: $TAG is already released at $GH_SLUG" >&2
	exit 1
fi

echo
echo "==> tagging $TAG"
git rev-parse -q --verify "refs/tags/$TAG" >/dev/null ||
	git tag -a "$TAG" -m "contextexif $VERSION"
# The tag goes to both hosts: it is part of the history, and the history is the
# same in both places even though only one of them gets a release.
for r in origin "$GH_REMOTE"; do
	echo "==> pushing $TAG to $r"
	git push -q "$r" "$TAG"
done

echo "==> publishing $TAG to $GH_SLUG"
gh release create "$TAG" "$ZIP" \
	--repo "$GH_SLUG" \
	--title "ContextEXIF $VERSION" \
	--notes-file "$NOTES"
