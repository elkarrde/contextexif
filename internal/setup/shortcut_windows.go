// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build windows

package setup

// Writing a .lnk file. There is no Win32 call for this and no format worth
// hand-assembling: a shortcut is a COM object (CLSID_ShellLink) configured
// through IShellLinkW and written through IPersistFile. That is three
// interfaces' worth of vtable boilerplate in Go, and it is the whole reason
// this lives in a file of its own — the shape below is entirely mechanical, and
// nothing above it should have to look at a vtable.
//
// The same job in a .bat means shelling out to PowerShell for a WScript.Shell
// COM object, which is the identical mechanism with a scripting host and an
// execution policy in the way. Doing it here keeps the install one process with
// one error path.

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

// coinitApartmentThreaded is the apartment the shell objects expect. sFalse is
// what CoInitializeEx answers when this thread is already initialised, which is
// a success, not an error.
const (
	coinitApartmentThreaded = 0x2
	sFalse                  = 1
)

var (
	clsidShellLink = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// iUnknownVtbl is the head of every COM vtable below.
type iUnknownVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
}

// shellLinkVtbl is IShellLinkW. The order of these fields *is* the interface —
// they are indexes into a function table, so a missing or reordered entry calls
// the wrong method rather than failing to compile. Kept complete and in
// declaration order from shobjidl_core.h for that reason, even though only four
// of them are called.
type shellLinkVtbl struct {
	iUnknownVtbl
	GetPath             uintptr
	GetIDList           uintptr
	SetIDList           uintptr
	GetDescription      uintptr
	SetDescription      uintptr
	GetWorkingDirectory uintptr
	SetWorkingDirectory uintptr
	GetArguments        uintptr
	SetArguments        uintptr
	GetHotkey           uintptr
	SetHotkey           uintptr
	GetShowCmd          uintptr
	SetShowCmd          uintptr
	GetIconLocation     uintptr
	SetIconLocation     uintptr
	SetRelativePath     uintptr
	Resolve             uintptr
	SetPath             uintptr
}

// persistFileVtbl is IPersistFile — the interface that actually writes the file.
type persistFileVtbl struct {
	iUnknownVtbl
	GetClassID    uintptr
	IsDirty       uintptr
	Load          uintptr
	Save          uintptr
	SaveCompleted uintptr
	GetCurFile    uintptr
}

// comObject is any of the COM interfaces below seen as its vtable pointer,
// which is what every one of them starts with.
//
// The field is an unsafe.Pointer rather than a uintptr on purpose: a uintptr
// holding an address is exactly what `go vet` flags as a possible misuse (a
// uintptr does not keep what it points at alive, and the garbage collector is
// free to move an object out from under one). Nothing here is Go-allocated —
// the shell owns these objects — but the vet rule is right in general, and the
// pointer type is both honest and free.
type comObject struct{ vtbl unsafe.Pointer }

func (o *comObject) release() {
	vtbl := (*iUnknownVtbl)(o.vtbl)
	_, _, _ = syscall.SyscallN(vtbl.Release, uintptr(unsafe.Pointer(o)))
}

// shortcut is one .lnk to write: where it goes, what it runs, and what Explorer
// shows for it. An empty args is a plain launch — which for contextexif is the
// file picker.
type shortcut struct {
	path        string
	target      string
	args        string
	description string
	icon        string
}

// write creates the .lnk, replacing any existing file at s.path.
//
// The OS thread is locked for the duration: a COM apartment belongs to a
// thread, and Go is free to move a goroutine between threads at any call. The
// initialise/create/configure/save sequence has to happen on one.
func (s shortcut) write() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// S_FALSE means this thread was already in an apartment — still ours to
	// balance with CoUninitialize, still fine to use.
	initErr := windows.CoInitializeEx(0, coinitApartmentThreaded)
	if initErr == nil || initErr == syscall.Errno(sFalse) {
		defer windows.CoUninitialize()
	}

	var link *comObject
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)),
		0,
		windows.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(&iidShellLinkW)),
		uintptr(unsafe.Pointer(&link)),
	)
	if hr != 0 || link == nil {
		return fmt.Errorf("setup: cannot create a shell link object (0x%X)", hr)
	}
	defer link.release()

	vtbl := (*shellLinkVtbl)(link.vtbl)
	set := func(method uintptr, value string) error {
		if value == "" {
			return nil
		}
		p, err := windows.UTF16PtrFromString(value)
		if err != nil {
			return fmt.Errorf("setup: bad shortcut value %q: %w", value, err)
		}
		if hr, _, _ := syscall.SyscallN(method, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(p))); hr != 0 {
			return fmt.Errorf("setup: shortcut %s: 0x%X", s.path, hr)
		}
		return nil
	}
	for _, step := range []struct {
		method uintptr
		value  string
	}{
		{vtbl.SetPath, s.target},
		{vtbl.SetArguments, s.args},
		{vtbl.SetDescription, s.description},
	} {
		if err := set(step.method, step.value); err != nil {
			return err
		}
	}
	// SetIconLocation takes an index as well, so it does not fit the pattern
	// above. Index 0 is the exe's first icon resource — the same one the
	// context menu asks for, so both appear together when the icon lands.
	if s.icon != "" {
		p, err := windows.UTF16PtrFromString(s.icon)
		if err == nil {
			_, _, _ = syscall.SyscallN(vtbl.SetIconLocation, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(p)), 0)
		}
	}

	return s.save(link)
}

// save asks the link object for its IPersistFile face and writes the file.
func (s shortcut) save(link *comObject) error {
	vtbl := (*iUnknownVtbl)(link.vtbl)

	var file *comObject
	hr, _, _ := syscall.SyscallN(vtbl.QueryInterface,
		uintptr(unsafe.Pointer(link)),
		uintptr(unsafe.Pointer(&iidPersistFile)),
		uintptr(unsafe.Pointer(&file)),
	)
	if hr != 0 || file == nil {
		return fmt.Errorf("setup: shortcut %s: no IPersistFile (0x%X)", s.path, hr)
	}
	defer file.release()

	path, err := windows.UTF16PtrFromString(s.path)
	if err != nil {
		return fmt.Errorf("setup: bad shortcut path %q: %w", s.path, err)
	}
	// fRemember = TRUE: the object adopts this path as its own, which is what
	// a Save with an explicit file name is documented to want.
	if hr, _, _ := syscall.SyscallN((*persistFileVtbl)(file.vtbl).Save,
		uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(path)), 1,
	); hr != 0 {
		return fmt.Errorf("setup: write %s: 0x%X", s.path, hr)
	}
	return nil
}
