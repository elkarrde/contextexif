// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build windows

package setup

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// platformNote is empty on Windows: Install does the work.
const platformNote = ""

// InstallDir is where the app installs itself:
// %LOCALAPPDATA%\Programs\ContextEXIF. The known-folder API is asked first
// because it is the correct answer even on a machine whose profile has been
// redirected; the environment variable is the fallback for the rare box where
// that call fails, and is what the two agree on everywhere else.
func InstallDir() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || base == "" {
		base = os.Getenv("LOCALAPPDATA")
	}
	if base == "" {
		return "", fmt.Errorf("setup: cannot locate the local application data folder")
	}
	return filepath.Join(append([]string{base}, programsSubdir...)...), nil
}

// startMenuDir is the Start-menu folder the shortcuts go in. Same two-step: the
// known folder for Programs, then %APPDATA% plus the fixed relative path. That
// path is not localised on disk — the translated name Explorer shows comes from
// a desktop.ini, and the directory itself is "Start Menu\Programs" on every
// language of Windows since Vista.
func startMenuDir() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil || base == "" {
		appData := os.Getenv("APPDATA")
		if appData == "" {
			return "", fmt.Errorf("setup: cannot locate the Start menu folder")
		}
		base = filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs")
	}
	return filepath.Join(append([]string{base}, startMenuSubdir...)...), nil
}

// InstalledExe returns the path of the installed copy, and whether the app is
// registered at all. It reads the uninstall entry rather than looking for the
// file, because the entry is what makes the app "installed" as far as Windows
// is concerned — a stray exe in the right folder is not.
func InstalledExe() (string, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, arpKeyPath(), registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	dir, _, err := k.GetStringValue("InstallLocation")
	if err != nil || dir == "" {
		return "", true
	}
	return filepath.Join(dir, ExeName), true
}

// Install copies the running executable to InstallDir, writes the per-user
// uninstall entry, and creates the Start-menu shortcuts. It returns the path of
// the installed copy — the path every other registration must point at, and the
// reason this runs before shellmenu.InstallAt rather than after it.
//
// Re-running it is an upgrade in place: same directory, same registry key, same
// shortcuts, refreshed values.
func Install(version string) (string, error) {
	src, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("setup: cannot locate executable: %w", err)
	}
	dir, err := InstallDir()
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, ExeName)

	if err := copyExe(src, exe); err != nil {
		return "", err
	}
	if err := writeUninstallEntry(exe, dir, version); err != nil {
		return "", err
	}
	if err := writeShortcuts(exe); err != nil {
		return "", err
	}
	return exe, nil
}

// copyExe places the running binary at dst, unless it is already running from
// there (re-running -install from the installed copy, which is what the
// Start-menu shortcut and an upgrade both do).
//
// The rename is the Windows detail worth knowing: a running .exe cannot be
// overwritten or deleted, but it *can* be renamed. Moving the old copy aside
// first is therefore what lets an upgrade succeed while the previous version is
// still open in a window. The leftover is deleted on the way in — best-effort,
// since the process holding it may still be running right now, and the next
// install will get it.
func copyExe(src, dst string) error {
	if samePath(src, dst) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("setup: create %s: %w", filepath.Dir(dst), err)
	}

	old := dst + ".old"
	_ = os.Remove(old)
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, old); err != nil {
			return fmt.Errorf("setup: replace %s: %w", dst, err)
		}
	}

	if err := copyFile(src, dst); err != nil {
		// Put the previous version back rather than leaving no app at all.
		if _, statErr := os.Stat(old); statErr == nil {
			_ = os.Rename(old, dst)
		}
		return err
	}
	_ = os.Remove(old)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("setup: read %s: %w", src, err)
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("setup: write %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("setup: write %s: %w", dst, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("setup: write %s: %w", dst, err)
	}
	return nil
}

// samePath compares two paths the way Windows does: case-insensitively, after
// cleaning. Not a substitute for os.SameFile, but the question here is "is this
// the copy I would be writing over", and both sides are paths we constructed.
func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// writeUninstallEntry creates the HKCU "Add or remove programs" key. CreateKey
// opens an existing key in place, so a re-install refreshes the values (the
// version above all) rather than duplicating anything.
func writeUninstallEntry(exe, dir, version string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, arpKeyPath(), registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("setup: create %s: %w", arpKeyPath(), err)
	}
	defer k.Close()

	var size int64
	if fi, err := os.Stat(exe); err == nil {
		size = fi.Size()
	}
	now := time.Now()

	for name, value := range arpValues(exe, dir, version, installDate(now.Year(), int(now.Month()), now.Day())) {
		if err := k.SetStringValue(name, value); err != nil {
			return fmt.Errorf("setup: set %s\\%q: %w", arpKeyPath(), name, err)
		}
	}
	for name, value := range arpDWords(sizeKB(size)) {
		if err := k.SetDWordValue(name, value); err != nil {
			return fmt.Errorf("setup: set %s\\%q: %w", arpKeyPath(), name, err)
		}
	}
	return nil
}

// writeShortcuts creates the Start-menu folder and its two .lnk files. The app
// shortcut takes no arguments, which is the file-picker launch; the uninstaller
// runs the same verb Settings → Apps does.
func writeShortcuts(exe string) error {
	dir, err := startMenuDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("setup: create %s: %w", dir, err)
	}
	shortcuts := []shortcut{
		{
			path:        filepath.Join(dir, appShortcutName()),
			target:      exe,
			description: "Copy a photo's film metadata to the clipboard",
			icon:        exe,
		},
		{
			path:        filepath.Join(dir, uninstallShortcutName()),
			target:      exe,
			args:        "-uninstall",
			description: "Remove " + AppName + " from this computer",
			icon:        exe,
		},
	}
	for _, s := range shortcuts {
		if err := s.write(); err != nil {
			return err
		}
	}
	return nil
}

// Uninstall undoes Install: the uninstall entry, the Start-menu folder, and —
// unless we are running from it — the installed copy itself. The user's
// configuration under %APPDATA%\contextexif is deliberately left alone: it is
// the one thing here they wrote themselves, and a re-install should find it
// waiting.
//
// It is idempotent and forgiving: an already-clean machine is not an error, and
// neither is a half-removed one.
//
// The installed directory is the part that cannot always be finished here. Both
// the Settings → Apps button and the Start-menu uninstaller run the installed
// exe, and Windows holds an open handle on a running image, so that last step
// belongs to RemoveSelf — called after the app has said what it has to say and
// is about to exit.
func Uninstall() error {
	if err := registry.DeleteKey(registry.CURRENT_USER, arpKeyPath()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("setup: delete %s: %w", arpKeyPath(), err)
	}
	if dir, err := startMenuDir(); err == nil {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("setup: remove %s: %w", dir, err)
		}
	}

	dir, err := InstallDir()
	if err != nil {
		return err
	}
	if runningFrom(dir) {
		return nil // RemoveSelf finishes this.
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("setup: remove %s: %w", dir, err)
	}
	return nil
}

// RemoveSelf deletes the install directory when the running exe is inside it,
// by handing the job to a detached cmd.exe that waits for this process to exit
// first. It is a no-op — and returns nil — when Uninstall already removed the
// directory, so the caller can always call it last and unconditionally.
//
// Call it immediately before exiting. The wait is a few seconds, and anything
// this process does afterwards (a modal message box, above all) is racing it.
func RemoveSelf() error {
	dir, err := InstallDir()
	if err != nil {
		return err
	}
	if !runningFrom(dir) {
		return nil
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	return scheduleRemoval(dir)
}

// runningFrom reports whether this executable lives in dir.
func runningFrom(dir string) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	return samePath(filepath.Dir(self), dir)
}

// scheduleRemoval starts a windowless cmd.exe that waits a few
// seconds and then deletes dir. The command line is set verbatim (SysProcAttr's
// CmdLine) because the redirection and the "&" are shell syntax: passed as
// exec.Command arguments they would be quoted and handed to cmd as literals.
//
// ping is the wait, not timeout: timeout reads the console, and a
// -H=windowsgui process has none, so it would exit immediately with "input
// redirection is not supported" and the delete would race the still-running exe.
//
// CREATE_NO_WINDOW alone, never with DETACHED_PROCESS: Windows ignores
// CREATE_NO_WINDOW when DETACHED_PROCESS is set, so cmd.exe then has no
// console and ping.exe, a console program, gets a new *visible* one — the
// "Pinging 127.0.0.1" window seen on Windows 11 (2026-12-05). With
// CREATE_NO_WINDOW cmd.exe gets a hidden console, which ping inherits; the
// process still outlives us (Release only drops our handle).
func scheduleRemoval(dir string) error {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CmdLine:       `cmd.exe /c ping -n 5 127.0.0.1 >nul & rd /s /q "` + dir + `"`,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("setup: schedule removal of %s: %w", dir, err)
	}
	return cmd.Process.Release()
}
