# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Update `STATUS.md` as part of any change.

## What this is

The offline half of the iso3200.net name resolver, for Go programs: contextexif and
the roll CLI. Module `github.com/elkarrde/geardb-names`, package `names`, Go 1.22, to
match contextexif. Sole dependency `golang.org/x/text`.

**The reference is Python, in `../iso3200-geardb`:** `app/catalog/naming.py`,
`brands.py`, `resolver.py`, and the spec `NAME-INDEX.md`. Where this code and the
reference disagree, this code is wrong. Don't add rules here that aren't there: change
the reference first, so the server and every reader keep giving one answer.

| File | Port of |
|---|---|
| `normalise.go` | `naming.py` |
| `brands.go` | `brands.py` |
| `resolve.go` | `resolver.py` |
| `suggest.go` | Python's `difflib.get_close_matches` |
| `index.go` | `name_index.py`'s `ExportSource` |
| `lenstypes.go` | `records[].lens_types` (`NAME-INDEX.md`): a lookup, no rule of the resolver's |
| `myapi/` | a client for iso3200-geardb's `/my/api/` (`MY-API.md`); the only package that goes online, and only when called |

## Commands

```bash
go test ./...
go test -run xxx -bench . -benchmem
```

Regenerate the test data together, from `../iso3200-geardb/app`:

```bash
.venv/bin/python manage.py export_name_index \
    -o ../../geardb-names/testdata/name-index.json.gz \
    --fixtures ../../geardb-names/testdata/fixtures.json
```

The test fails if the two come from different indexes.

## Rules that are easy to break

- **RE2 isn't Python's `re`.** `\b` and `\s` are ASCII-only and there is no lookbehind.
  `shadow()` gives the regexes a same-length ASCII copy that keeps Python's word and
  space classes, so offsets index the real string. Lookaround is hand-written, and
  `substituteSoviet` retries a refused start one byte on, as a backtracking engine does.
- **`cases.Fold`, not `ToLower`,** for the exact key. A `Caser` isn't goroutine-safe,
  so make one per call.
- **Not a set where order matters.** A tier's hits keep index order and are stable-sorted
  by name, which decides the order of ambiguous candidates.
- **A blank key is never filed,** so `stripBrands` returning `""` can't match anything.
  That is the guard against matching "Nikon 50mm F1.8" on spec alone.
- **`suggest.go` is a faithful port, autojunk included.** The spec lets a port rank its
  own way, but one ranking means "did you mean" reads the same from the server.

## Known difference from the reference

Non-ASCII digits: Python's `\d` takes `٣/٥٠` and `1:٤` as numbers, here they are not. In a
comparison of 26,952 queries (every catalogue name and alias, plus mangled spellings,
Unicode spaces and dashes, and hints; every field including suggestions, 2026-11-06)
these were the only differences. No catalogue name has such digits. Rerun that
comparison after any change to `normalise.go` or `brands.go`: the fixtures alone don't
carry that much Unicode.
