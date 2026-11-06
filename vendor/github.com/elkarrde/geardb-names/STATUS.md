# Status

*Last updated: 2026-11-06*

| Field | Value |
|:--|:--|
| Phase | building |
| Version | v0.2.0 |
| Build | passing (linux; `go vet` clean for windows/amd64) |
| Tests | passing |
| Deployed | n/a (library) |
| Blocker | none |

## Notes

Reader complete against name index v1: all fixtures pass, and a one-off 26,952-query
comparison with the Python reference differed only on Arabic-digit input (see
`CLAUDE.md`). Published. Next: adopt in contextexif (`go:embed` the index) and roll.

Home is GitHub; every push to `origin` also goes to the Codeberg mirror. The v0.1.x tags
carry the old Codeberg module path, so import v0.2.0 or later.
