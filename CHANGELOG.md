# Changelog

All notable changes to contextexif are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project aims
to adhere to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.0.1] — 2026-07-08

First build. Covers everything planned for v1: the cross-platform parse/format
core, the Windows HKCU context-menu registration, and the Win32 editable window
with clipboard auto-copy. Registration and the editable window are both verified
working on a real Windows box; the binary ships as a cross-compiled, dependency-free
`.exe` (`dist/contextexif-0.0.1.exe`).
