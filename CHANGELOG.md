# Changelog

All notable changes to contextexif are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project aims
to adhere to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `wine-check.sh` — runs the shipped Windows `.exe` on Linux under Wine and
  asserts the Windows-only contracts that `go test` cannot reach: the argv
  contract, the editable window, the clipboard (auto-copy on open, and that
  **Copy** re-copies edits), and the HKCU registration including idempotency.
  The copied block is diffed against the host build's output, so the two builds
  of the shared parse/format core cannot drift apart unnoticed. Requires Wine
  9 or newer. It does not cover real Explorer shell integration.

## [0.0.1] — 2026-07-08

First build. Covers everything planned for v1: the cross-platform parse/format
core, the Windows HKCU context-menu registration, and the Win32 editable window
with clipboard auto-copy. Registration and the editable window are both verified
working on a real Windows box; the binary ships as a cross-compiled, dependency-free
`.exe` (`dist/contextexif-0.0.1.exe`).
