# Status

*Last updated: 2026-11-29*

| Field | Value |
|:--|:--|
| Phase | building |
| Version | v0.4.0 |
| Build | passing (linux; `go vet` clean for windows/amd64) |
| Tests | passing |
| Deployed | n/a (library) |
| Blocker | none |

## Notes

**v0.4.0 (2026-11-29):** package `myapi`, a client for iso3200-geardb's `/my/api/`
(`MY-API.md`): `Me`, `Lenses`, `ErrUnauthorized`, `RateLimited`, `SaveKey` / `LoadKey`.
Tested against a stand-in server. Used by kmd-exif 0.10.0 (`kmd-exif login`); contextexif
later. Package `names` is unchanged and still never touches the network.

**v0.3.0 (2026-11-29):** reads `records[].lens_types` — `Record.LensTypes`, and
`Index.LensesByID(system, value)` for kmd-exif (A-mount LensType numbers, `MinoltaA`),
default first. Test data regenerated from the master (catalogue release
`20261129-101251`): all fixtures pass, plus lens-ID tests. Additive; v0.2.0 readers
are unaffected by the new field.

Reader complete against name index v1: all fixtures pass, and a one-off 26,952-query
comparison with the Python reference differed only on Arabic-digit input (see
`CLAUDE.md`). Published. Next: adopt in contextexif (`go:embed` the index) and roll.

Home is GitHub; every push to `origin` also goes to the Codeberg mirror. The v0.1.x tags
carry the old Codeberg module path, so import v0.2.0 or later.
