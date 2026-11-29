// SPDX-License-Identifier: MPL-2.0
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build ignore

// make_icon.go generates cmd/contextexif/icon.syso — the Windows resource
// object that gives the .exe its icon and its Properties → Details tab. It is
// not part of any build (the ignore tag); run it by hand from the repo root
// after the artwork or the version changes:
//
//	go run cmd/contextexif/make_icon.go
//	go run cmd/contextexif/make_icon.go -check dist/contextexif-0.10.0.exe
//
// It picks up every PNG matching docs/icon*.png and orders them by size, so
// adding a size is dropping the file in and re-running — there is no list to
// keep in step, and no way to ship a quietly worse icon by forgetting one.
//
// Why a generator rather than a tool. Go can only embed a Windows resource as a
// .syso COFF object sitting beside the main package, and it has no way to make
// one — which normally means adding goversioninfo or rsrc. This repo has two
// dependencies and means to keep it that way, and a committed .syso produced by
// a tool nobody has installed is an opaque blob: you cannot see what is in it,
// change the icon, or re-cut it after a version bump without first going and
// finding the tool. So the object is written here, from formats that have not
// changed since the 1990s, and `-check` reads the resources back out of a built
// .exe so the round trip is verifiable without a Windows box.
//
// What it produces, all under language 0x0409 (en-US):
//
//   - RT_ICON 1, 2       — the 16x16 and 32x32 images as 32-bit BMP/DIB
//   - RT_GROUP_ICON 1    — the directory tying them together; Explorer shows
//     the *lowest-numbered* group as the file's icon,
//     which is what `<exe>,0` in the registry names
//   - RT_VERSION 1       — company, description, version, copyright
//
// Only windows/amd64 is emitted, which is the only Windows build this project
// ships (see package.sh).
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/draw"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The strings that end up in the .exe's Properties → Details tab. They are
// gathered here rather than buried below because they are the part anyone would
// want to change; the version is not among them, being read from main.go, which
// is the single source (CLAUDE.md, "Versioning").
const (
	companyName     = "iso3200.net"
	productName     = "ContextEXIF"
	fileDescription = "Copy a photo's film metadata to the clipboard"
	legalCopyright  = "Copyright © Neven Falica · MPL-2.0"
	internalName    = "contextexif"
	exeFileName     = "contextexif.exe"
)

// Windows resource type IDs and the language every resource here is filed
// under. 0x0409 is en-US; a neutral 0 also works, but every tool and every
// example uses en-US and nothing reads these strings by language anyway.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	langEnUS    = 0x0409
)

func main() {
	var (
		out    = flag.String("o", "cmd/contextexif/icon.syso", "the .syso to write")
		mainGo = flag.String("main", "cmd/contextexif/main.go", "source of the version constant")
		icons  = flag.String("icons", "docs/icon*.png", "glob matching the icon PNGs")
		check  = flag.String("check", "", "instead of generating, list the resources in this .exe")
	)
	flag.Var(&iconFiles, "icon", "one PNG to include, repeatable; overrides -icons entirely")
	flag.Parse()

	if *check != "" {
		if err := checkExe(*check); err != nil {
			fatal(err)
		}
		return
	}
	// The glob is the normal path; -icon is for trying one out without moving
	// files around. Either way loadIcons sorts what it gets, so the order the
	// shell or the command line happens to produce never decides anything.
	files := []string(iconFiles)
	if len(files) == 0 {
		var err error
		if files, err = filepath.Glob(*icons); err != nil {
			fatal(fmt.Errorf("bad -icons pattern %q: %w", *icons, err))
		}
		if len(files) == 0 {
			fatal(fmt.Errorf("no icons matched %s — run this from the repo root", *icons))
		}
	}

	version, err := readVersion(*mainGo)
	if err != nil {
		fatal(err)
	}
	images, err := loadIcons(files)
	if err != nil {
		fatal(err)
	}

	// Icon images are numbered from 1, and the group that references them is
	// also id 1 — they live in different resource *types*, so the ids do not
	// collide, and a group of 1 is what makes this the exe's icon.
	res := []resource{}
	for i, im := range images {
		res = append(res, resource{typ: rtIcon, id: uint32(i + 1), data: im.dib})
	}
	res = append(res,
		resource{typ: rtGroupIcon, id: 1, data: groupIcon(images, 1)},
		resource{typ: rtVersion, id: 1, data: versionInfo(version)},
	)

	obj, err := buildCOFF(res)
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(*out, obj, 0o644); err != nil {
		fatal(err)
	}

	fmt.Printf("%s: %d bytes\n", *out, len(obj))
	for _, im := range images {
		fmt.Printf("  icon %dx%d from %s (%d bytes)\n", im.w, im.h, im.path, len(im.dib))
	}
	fmt.Printf("  version %s\n", version)
}

// iconFiles collects repeated -icon flags.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

var iconFiles stringList

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "make_icon:", err)
	os.Exit(1)
}

// readVersion pulls the version out of main.go rather than taking a flag, for
// the same reason package.sh and wine-check.sh do: there is one source of truth
// for the version, and a resource claiming a different one would be a lie told
// by the Properties dialog.
var versionRe = regexp.MustCompile(`(?m)^const version = "([^"]+)"$`)

func readVersion(path string) (string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	m := versionRe.FindSubmatch(src)
	if m == nil {
		return "", fmt.Errorf("no `const version = \"...\"` line in %s", path)
	}
	return string(m[1]), nil
}

// ---------------------------------------------------------------- the icons --

type iconImage struct {
	path string
	w, h int
	dib  []byte
}

// loadIcons reads every PNG given and returns them smallest first — the order
// an icon directory is conventionally written in, and one that has to be
// decided here rather than left to the caller: a glob returns files in
// lexical order, where "icon256x256.png" sorts before "icon32x32.png".
//
// Two images of the same size is an error rather than a warning. Windows would
// take one of them and never say which, so the icon you get would depend on
// which file the glob happened to reach first.
func loadIcons(paths []string) ([]iconImage, error) {
	var out []iconImage
	for _, p := range paths {
		im, err := loadIcon(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		out = append(out, im)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].w != out[j].w {
			return out[i].w < out[j].w
		}
		return out[i].h < out[j].h
	})
	for i := 1; i < len(out); i++ {
		if out[i].w == out[i-1].w && out[i].h == out[i-1].h {
			return nil, fmt.Errorf("%s and %s are both %dx%d — Windows would pick one and not say which",
				out[i-1].path, out[i].path, out[i].w, out[i].h)
		}
	}
	return out, nil
}

// loadIcon reads a PNG and re-encodes it the way an .ico stores an image: a
// BITMAPINFOHEADER whose height is *doubled*, then the pixels bottom-up as
// 32-bit BGRA, then a 1-bit AND mask. The doubled height and the mask are
// vestigial — they date from when an icon was a colour bitmap plus a stencil,
// and a 32-bit icon's alpha channel does the same job better — but the header
// is still read that way, and an icon without the mask is rejected.
func loadIcon(path string) (iconImage, error) {
	f, err := os.Open(path)
	if err != nil {
		return iconImage{}, err
	}
	defer f.Close()

	src, format, err := image.Decode(f)
	if err != nil {
		return iconImage{}, err
	}
	if format != "png" {
		return iconImage{}, fmt.Errorf("want a PNG, got %s", format)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 || w > 256 || h > 256 {
		return iconImage{}, fmt.Errorf("%dx%d is not an icon size", w, h)
	}

	// NRGBA, not RGBA: an .ico stores straight alpha, and drawing into an RGBA
	// would premultiply it — which darkens every semi-transparent edge pixel
	// against black, exactly where an icon's antialiasing lives.
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), src, b.Min, draw.Src)

	var buf bytes.Buffer
	write(&buf,
		uint32(40),    // biSize
		int32(w),      // biWidth
		int32(h*2),    // biHeight — colour bitmap plus mask
		uint16(1),     // biPlanes
		uint16(32),    // biBitCount
		uint32(0),     // biCompression = BI_RGB
		uint32(w*h*4), // biSizeImage
		int32(0),      // biXPelsPerMeter
		int32(0),      // biYPelsPerMeter
		uint32(0),     // biClrUsed
		uint32(0),     // biClrImportant
	)
	for y := h - 1; y >= 0; y-- { // bottom-up
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}

	// The AND mask: one bit per pixel, set where the pixel is fully
	// transparent, rows padded to 4 bytes, bottom-up like the colour data.
	stride := ((w + 31) / 32) * 4
	for y := h - 1; y >= 0; y-- {
		row := make([]byte, stride)
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, y).A == 0 {
				row[x/8] |= 0x80 >> uint(x%8)
			}
		}
		buf.Write(row)
	}
	return iconImage{path: path, w: w, h: h, dib: buf.Bytes()}, nil
}

// groupIcon builds the RT_GROUP_ICON directory: what an .ico file's header
// would be, except that each entry names a resource id instead of a file
// offset. firstID is the resource id of the first image.
func groupIcon(images []iconImage, firstID int) []byte {
	var buf bytes.Buffer
	write(&buf, uint16(0), uint16(1), uint16(len(images))) // reserved, type=icon, count
	for i, im := range images {
		// A width or height byte of 0 means 256 — which is why an icon cannot
		// be larger than that, and why the field is a byte at all.
		write(&buf,
			uint8(im.w),         // bWidth
			uint8(im.h),         // bHeight
			uint8(0),            // bColorCount — 0 for anything above 8bpp
			uint8(0),            // bReserved
			uint16(1),           // wPlanes
			uint16(32),          // wBitCount
			uint32(len(im.dib)), // dwBytesInRes
			uint16(firstID+i),   // nID
		)
	}
	return buf.Bytes()
}

// -------------------------------------------------------------- VERSIONINFO --

// versionInfo builds RT_VERSION. The format is a tree of length-prefixed
// blocks, each one 4-byte aligned, holding a fixed binary struct and then a
// nest of key/value strings — see vsBlock for the shape of a node.
func versionInfo(version string) []byte {
	a, b, c, d := versionParts(version)
	quad := fmt.Sprintf("%d.%d.%d.%d", a, b, c, d)

	var fixed bytes.Buffer
	write(&fixed,
		uint32(0xFEEF04BD),      // dwSignature
		uint32(0x00010000),      // dwStrucVersion
		uint32(a)<<16|uint32(b), // dwFileVersionMS
		uint32(c)<<16|uint32(d), // dwFileVersionLS
		uint32(a)<<16|uint32(b), // dwProductVersionMS
		uint32(c)<<16|uint32(d), // dwProductVersionLS
		uint32(0x3F),            // dwFileFlagsMask
		uint32(0),               // dwFileFlags — no debug/prerelease bits
		uint32(0x00040004),      // dwFileOS = VOS_NT_WINDOWS32
		uint32(0x00000001),      // dwFileType = VFT_APP
		uint32(0),               // dwFileSubtype
		uint32(0),               // dwFileDateMS
		uint32(0),               // dwFileDateLS
	)

	// The key of a string table is language and codepage as one hex string:
	// 0409 (en-US) and 04B0 (1200, UTF-16).
	strings := vsBlock{key: "040904B0", text: true}
	for _, kv := range [][2]string{
		{"CompanyName", companyName},
		{"FileDescription", fileDescription},
		{"FileVersion", quad},
		{"InternalName", internalName},
		{"LegalCopyright", legalCopyright},
		{"OriginalFilename", exeFileName},
		{"ProductName", productName},
		{"ProductVersion", quad},
	} {
		strings.children = append(strings.children, vsBlock{key: kv[0], str: kv[1], text: true})
	}

	var translation bytes.Buffer
	write(&translation, uint16(langEnUS), uint16(0x04B0))

	root := vsBlock{
		key: "VS_VERSION_INFO",
		bin: fixed.Bytes(),
		children: []vsBlock{
			{key: "StringFileInfo", text: true, children: []vsBlock{strings}},
			{key: "VarFileInfo", text: true, children: []vsBlock{
				{key: "Translation", bin: translation.Bytes()},
			}},
		},
	}
	return root.bytes()
}

// versionParts turns "0.8.0" into the four numbers a Windows version quad
// wants, padding the ones the project does not use with zeros.
func versionParts(v string) (a, b, c, d uint16) {
	nums := strings.SplitN(v, ".", 4)
	out := [4]uint16{}
	for i := 0; i < len(nums) && i < 4; i++ {
		n, _ := strconv.Atoi(strings.TrimFunc(nums[i], func(r rune) bool {
			return r < '0' || r > '9'
		}))
		out[i] = uint16(n)
	}
	return out[0], out[1], out[2], out[3]
}

// vsBlock is one node of the VERSIONINFO tree:
//
//	wLength wValueLength wType  szKey... pad  value... pad  children...
//
// wType says whether the value is text (1) or binary (0), and wValueLength is
// counted in *WCHARs* for text and in bytes for binary — the one asymmetry in
// the format, and the usual reason a hand-built VERSIONINFO shows up empty.
type vsBlock struct {
	key      string
	str      string // text value, when text
	bin      []byte // binary value, otherwise
	text     bool   // a node with no value still declares which kind it is
	children []vsBlock
}

func (b vsBlock) bytes() []byte {
	var buf bytes.Buffer
	buf.Write(make([]byte, 6)) // wLength, wValueLength, wType — patched below
	buf.Write(utf16z(b.key))
	pad4(&buf)

	var valueLen, typ uint16
	switch {
	case b.bin != nil:
		buf.Write(b.bin)
		valueLen = uint16(len(b.bin))
	case b.str != "":
		u := utf16z(b.str)
		buf.Write(u)
		valueLen = uint16(len(u) / 2) // WCHARs, terminator included
		typ = 1
	case b.text:
		typ = 1
	}
	pad4(&buf)

	for _, c := range b.children {
		buf.Write(c.bytes()) // every child is already a multiple of 4 long
	}

	out := buf.Bytes()
	binary.LittleEndian.PutUint16(out[0:], uint16(len(out)))
	binary.LittleEndian.PutUint16(out[2:], valueLen)
	binary.LittleEndian.PutUint16(out[4:], typ)
	return out
}

// ------------------------------------------------------- the resource tree --

type resource struct {
	typ  uint32
	id   uint32
	data []byte
}

// buildCOFF lays out the resources as a PE resource directory and wraps it in
// an object file the Go linker will pull in.
//
// The directory is three levels deep — type, then id, then language — and every
// offset in it is relative to the start of the section, *except* the one field
// that matters most: a data entry's OffsetToData is an RVA, which is only known
// once the linker has placed the section. So a relocation is attached to it.
//
// The shape of that relocation is the one thing here worth knowing, because
// getting it wrong fails silently — you get a linked .exe whose resources all
// point at the top of the section, and Explorer shows a blank icon. Go's linker
// does not resolve these the general way: for a .rsrc section it writes
// `section RVA + addend` and never looks at the relocation's symbol at all
// (cmd/link/internal/ld/pe.go, addpersrc). So the blob's offset within the
// section has to be sitting in the OffsetToData field already, as the addend,
// and the symbol is the section itself — value 0, contributing nothing. A
// linker that *does* use the symbol lands on the same answer, which is why this
// is the form akavel/rsrc emits too.
func buildCOFF(res []resource) ([]byte, error) {
	// Group by type, then by id, preserving the order given — which is already
	// ascending, as the directory requires.
	type idNode struct {
		id   uint32
		data []byte
	}
	type typeNode struct {
		typ uint32
		ids []idNode
	}
	var types []typeNode
	for _, r := range res {
		if n := len(types); n > 0 && types[n-1].typ == r.typ {
			types[n-1].ids = append(types[n-1].ids, idNode{r.id, r.data})
			continue
		}
		types = append(types, typeNode{typ: r.typ, ids: []idNode{{r.id, r.data}}})
	}
	for i := 1; i < len(types); i++ {
		if types[i].typ <= types[i-1].typ {
			return nil, fmt.Errorf("resource types must be given in ascending order")
		}
	}

	const dirSize, entrySize, dataEntrySize = 16, 8, 16

	// Pass one: offsets. Directories first, level by level, then the data
	// entries, then the blobs.
	off := uint32(dirSize + entrySize*len(types))
	typeDirOff := make([]uint32, len(types))
	for i, t := range types {
		typeDirOff[i] = off
		off += dirSize + entrySize*uint32(len(t.ids))
	}
	idDirOff := make([][]uint32, len(types))
	for i, t := range types {
		idDirOff[i] = make([]uint32, len(t.ids))
		for j := range t.ids {
			idDirOff[i][j] = off
			off += dirSize + entrySize // one language each
		}
	}
	dataEntryOff := make([][]uint32, len(types))
	for i, t := range types {
		dataEntryOff[i] = make([]uint32, len(t.ids))
		for j := range t.ids {
			dataEntryOff[i][j] = off
			off += dataEntrySize
		}
	}
	dataOff := make([][]uint32, len(types))
	for i, t := range types {
		dataOff[i] = make([]uint32, len(t.ids))
		for j, n := range t.ids {
			off = (off + 7) &^ 7 // blobs are 8-aligned, as cvtres writes them
			dataOff[i][j] = off
			off += uint32(len(n.data))
		}
	}

	// Pass two: write it.
	sec := &bytes.Buffer{}
	writeDirHeader(sec, len(types))
	for i, t := range types {
		write(sec, t.typ, typeDirOff[i]|0x80000000) // high bit: a subdirectory
	}
	for i, t := range types {
		writeDirHeader(sec, len(t.ids))
		for j, n := range t.ids {
			write(sec, n.id, idDirOff[i][j]|0x80000000)
		}
	}
	for i, t := range types {
		for j := range t.ids {
			writeDirHeader(sec, 1)
			write(sec, uint32(langEnUS), dataEntryOff[i][j]) // no high bit: a leaf
		}
	}
	var relocOffsets []uint32
	for i, t := range types {
		for j, n := range t.ids {
			relocOffsets = append(relocOffsets, uint32(sec.Len()))
			write(sec,
				dataOff[i][j],       // OffsetToData — the addend; see above
				uint32(len(n.data)), // Size
				uint32(0),           // CodePage
				uint32(0),           // Reserved
			)
		}
	}
	for i, t := range types {
		for j, n := range t.ids {
			for uint32(sec.Len()) < dataOff[i][j] {
				sec.WriteByte(0)
			}
			sec.Write(n.data)
		}
	}
	data := sec.Bytes()

	// The object file: one header, one section, the data, its relocations, and
	// a symbol table naming the section and each blob.
	const (
		machineAMD64                   = 0x8664
		relocAddr32NB                  = 0x0003 // an RVA, which is what OffsetToData holds
		scnInitData                    = 0x00000040
		scnMemRead                     = 0x40000000
		symClassStatic                 = 3
		hdrSize, secHdrSize, relocSize = 20, 40, 10
	)
	dataStart := uint32(hdrSize + secHdrSize)
	relocStart := dataStart + uint32(len(data))
	symStart := relocStart + uint32(relocSize*len(relocOffsets))

	obj := &bytes.Buffer{}
	write(obj,
		uint16(machineAMD64),
		uint16(1), // NumberOfSections
		uint32(0), // TimeDateStamp — zero keeps it reproducible
		symStart,  // PointerToSymbolTable
		uint32(1), // NumberOfSymbols — just the section; see the relocation note
		uint16(0), // SizeOfOptionalHeader
		uint16(0), // Characteristics
	)
	obj.Write(name8(".rsrc"))
	write(obj,
		uint32(0),                 // VirtualSize
		uint32(0),                 // VirtualAddress
		uint32(len(data)),         // SizeOfRawData
		dataStart,                 // PointerToRawData
		relocStart,                // PointerToRelocations
		uint32(0),                 // PointerToLinenumbers
		uint16(len(relocOffsets)), // NumberOfRelocations
		uint16(0),                 // NumberOfLinenumbers
		uint32(scnInitData|scnMemRead),
	)
	obj.Write(data)
	for _, off := range relocOffsets {
		write(obj, off, uint32(0), uint16(relocAddr32NB)) // symbol 0 = .rsrc
	}
	obj.Write(name8(".rsrc"))
	write(obj, uint32(0), int16(1), uint16(0), uint8(symClassStatic), uint8(0))
	write(obj, uint32(4)) // an empty string table is still four bytes of length

	return obj.Bytes(), nil
}

func writeDirHeader(w *bytes.Buffer, idEntries int) {
	write(w,
		uint32(0),         // Characteristics
		uint32(0),         // TimeDateStamp
		uint16(0),         // MajorVersion
		uint16(0),         // MinorVersion
		uint16(0),         // NumberOfNamedEntries — everything here is numbered
		uint16(idEntries), // NumberOfIdEntries
	)
}

// ---------------------------------------------------------------- -check --

// checkExe reads the resources back out of a linked .exe, which is the only way
// to know the object above was right without a Windows box to look at. It walks
// the PE resource directory the same three levels down and reports what it
// finds; wine-check.sh calls it.
func checkExe(path string) error {
	f, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	rsrc, base, err := resourceSection(f)
	if err != nil {
		return err
	}

	names := map[uint32]string{rtIcon: "RT_ICON", rtGroupIcon: "RT_GROUP_ICON", rtVersion: "RT_VERSION"}
	if len(rsrc) < 16 {
		return fmt.Errorf("%s: resource section is empty", path)
	}
	nEntries := int(binary.LittleEndian.Uint16(rsrc[12:])) + int(binary.LittleEndian.Uint16(rsrc[14:]))
	if nEntries == 0 {
		return fmt.Errorf("%s: resource directory has no entries", path)
	}
	for i := 0; i < nEntries; i++ {
		e := 16 + 8*i
		if e+8 > len(rsrc) {
			return fmt.Errorf("%s: truncated resource directory", path)
		}
		id := binary.LittleEndian.Uint32(rsrc[e:])
		sub := binary.LittleEndian.Uint32(rsrc[e+4:]) &^ 0x80000000
		label := names[id]
		if label == "" {
			label = fmt.Sprintf("type %d", id)
		}
		ids, err := walkIDs(rsrc, sub, base)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", path, label, err)
		}
		fmt.Printf("%s: %s %s\n", path, label, ids)
	}
	return nil
}

// walkIDs descends the second and third levels and returns "id=size" for each
// leaf, which is enough to tell a real icon from an empty directory.
func walkIDs(rsrc []byte, dir, base uint32) (string, error) {
	if int(dir)+16 > len(rsrc) {
		return "", fmt.Errorf("subdirectory out of range")
	}
	n := int(binary.LittleEndian.Uint16(rsrc[dir+12:])) + int(binary.LittleEndian.Uint16(rsrc[dir+14:]))
	var out []string
	for i := 0; i < n; i++ {
		e := int(dir) + 16 + 8*i
		if e+8 > len(rsrc) {
			return "", fmt.Errorf("truncated")
		}
		id := binary.LittleEndian.Uint32(rsrc[e:])
		lang := binary.LittleEndian.Uint32(rsrc[e+4:]) &^ 0x80000000
		if int(lang)+24 > len(rsrc) {
			return "", fmt.Errorf("language directory out of range")
		}
		leaf := binary.LittleEndian.Uint32(rsrc[lang+16+4:]) &^ 0x80000000
		if int(leaf)+8 > len(rsrc) {
			return "", fmt.Errorf("data entry out of range")
		}
		size := binary.LittleEndian.Uint32(rsrc[leaf+4:])
		if size == 0 {
			return "", fmt.Errorf("id %d has no data", id)
		}
		out = append(out, fmt.Sprintf("%d=%dB", id, size))
	}
	if len(out) == 0 {
		return "", fmt.Errorf("no entries")
	}
	return strings.Join(out, " "), nil
}

// resourceSection finds the .rsrc section of a PE file and returns its bytes
// along with its RVA, which every offset inside it is relative to.
func resourceSection(f []byte) ([]byte, uint32, error) {
	if len(f) < 0x40 || f[0] != 'M' || f[1] != 'Z' {
		return nil, 0, fmt.Errorf("not a PE file")
	}
	pe := binary.LittleEndian.Uint32(f[0x3C:])
	if int(pe)+24 > len(f) || string(f[pe:pe+4]) != "PE\x00\x00" {
		return nil, 0, fmt.Errorf("no PE header")
	}
	nSections := int(binary.LittleEndian.Uint16(f[pe+6:]))
	optSize := int(binary.LittleEndian.Uint16(f[pe+20:]))
	secStart := int(pe) + 24 + optSize
	for i := 0; i < nSections; i++ {
		s := secStart + 40*i
		if s+40 > len(f) {
			break
		}
		if strings.TrimRight(string(f[s:s+8]), "\x00") != ".rsrc" {
			continue
		}
		rva := binary.LittleEndian.Uint32(f[s+12:])
		size := binary.LittleEndian.Uint32(f[s+16:])
		ptr := binary.LittleEndian.Uint32(f[s+20:])
		if int(ptr+size) > len(f) {
			return nil, 0, fmt.Errorf(".rsrc runs past the end of the file")
		}
		// Offsets inside the directory are relative to the section, so rebase
		// them by subtracting the section's RVA once, here.
		return f[ptr : ptr+size], rva, nil
	}
	return nil, 0, fmt.Errorf("no .rsrc section — the .syso was not linked in")
}

// ------------------------------------------------------------------ helpers --

// write appends fixed-size values little-endian, which is what every structure
// in this file is made of.
func write(w *bytes.Buffer, vals ...any) {
	for _, v := range vals {
		if err := binary.Write(w, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
}

func pad4(w *bytes.Buffer) {
	for w.Len()%4 != 0 {
		w.WriteByte(0)
	}
}

// utf16z encodes a string as NUL-terminated UTF-16, the only string form
// anything in a Windows resource uses.
func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(u)*2+2)
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return append(out, 0, 0)
}

// name8 renders a COFF symbol or section name into its fixed 8-byte field.
// Everything here is eight characters or fewer by construction ($R000000 is
// exactly eight), so the string-table escape hatch is never needed.
func name8(s string) []byte {
	if len(s) > 8 {
		panic("make_icon: name too long for a COFF field: " + s)
	}
	b := make([]byte, 8)
	copy(b, s)
	return b
}
