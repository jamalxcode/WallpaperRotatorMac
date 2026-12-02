// mkresources writes the Windows resources (the app icon and the manifest) as COFF
// objects that `go build` links in automatically: rsrc_windows_amd64.syso and
// rsrc_windows_arm64.syso. Run from the repository root:
//
//	go run ./tools/mkresources
//
// It needs no other tools. The icon comes from assets/icon.png and the manifest
// from winres/app.manifest.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"log"
	"os"

	xdraw "golang.org/x/image/draw"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtManifest  = 24
	langEnUS    = 0x409
)

type resource struct {
	typ, id uint32
	data    []byte
}

func main() {
	f, err := os.Open("assets/icon.png")
	if err != nil {
		log.Fatal(err)
	}
	src, err := png.Decode(f)
	f.Close()
	if err != nil {
		log.Fatal(err)
	}
	manifest, err := os.ReadFile("winres/app.manifest")
	if err != nil {
		log.Fatal(err)
	}

	// Icons: one RT_ICON per size (PNG data, fine since Windows Vista), and a
	// RT_GROUP_ICON listing them.
	var res []resource
	var group bytes.Buffer
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	le := func(v any) { _ = binary.Write(&group, binary.LittleEndian, v) }
	le(uint16(0))
	le(uint16(1))
	le(uint16(len(sizes)))
	for i, s := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, s, s))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		var b bytes.Buffer
		if err := png.Encode(&b, dst); err != nil {
			log.Fatal(err)
		}
		d := byte(s)
		if s >= 256 {
			d = 0
		}
		group.Write([]byte{d, d, 0, 0})
		le(uint16(1))
		le(uint16(32))
		le(uint32(b.Len()))
		le(uint16(i + 1))
		res = append(res, resource{rtIcon, uint32(i + 1), b.Bytes()})
	}
	res = append(res, resource{rtGroupIcon, 1, group.Bytes()}, resource{rtManifest, 1, manifest})

	for _, t := range []struct {
		file    string
		machine uint16
		reloc   uint16 // ADDR32NB: an address relative to the image base
	}{
		{"rsrc_windows_amd64.syso", 0x8664, 3},
		{"rsrc_windows_arm64.syso", 0xAA64, 2},
	} {
		if err := os.WriteFile(t.file, coff(res, t.machine, t.reloc), 0o644); err != nil {
			log.Fatal(err)
		}
		log.Print("wrote ", t.file)
	}
}

// coff builds an object file with one .rsrc section holding the resource tree.
func coff(res []resource, machine, relocType uint16) []byte {
	// Group by type (the tree is type → id → language; one language here).
	var types []uint32
	byType := map[uint32][]resource{}
	for _, r := range res {
		if _, ok := byType[r.typ]; !ok {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}
	sortU32(types)

	// Sizes: root dir, then per type a dir, then per resource a language dir.
	dirSize := func(n int) int { return 16 + 8*n }
	off := dirSize(len(types))
	typeDirOff := map[uint32]int{}
	for _, t := range types {
		typeDirOff[t] = off
		off += dirSize(len(byType[t]))
	}
	langDirOff := make([]int, 0, len(res))
	for _, t := range types {
		for range byType[t] {
			langDirOff = append(langDirOff, off)
			off += dirSize(1)
		}
	}
	dataEntryOff := off
	off += 16 * len(res)
	dataOff := make([]int, 0, len(res))
	for _, t := range types {
		for _, r := range byType[t] {
			off = (off + 7) &^ 7
			dataOff = append(dataOff, off)
			off += len(r.data)
		}
	}
	sec := make([]byte, (off+7)&^7)
	put16 := func(p int, v uint16) { binary.LittleEndian.PutUint16(sec[p:], v) }
	put32 := func(p int, v uint32) { binary.LittleEndian.PutUint32(sec[p:], v) }
	dir := func(p, ids int) { put16(p+14, uint16(ids)) }

	dir(0, len(types))
	for i, t := range types {
		put32(16+8*i, t)
		put32(16+8*i+4, 0x80000000|uint32(typeDirOff[t]))
	}
	var relocs []uint32
	k := 0
	for _, t := range types {
		p := typeDirOff[t]
		dir(p, len(byType[t]))
		for j, r := range byType[t] {
			put32(p+16+8*j, r.id)
			put32(p+16+8*j+4, 0x80000000|uint32(langDirOff[k]))
			lp := langDirOff[k]
			dir(lp, 1)
			put32(lp+16, langEnUS)
			de := dataEntryOff + 16*k
			put32(lp+20, uint32(de))      // leaf: points at the data entry
			put32(de, uint32(dataOff[k])) // relocated to an RVA by the linker
			put32(de+4, uint32(len(r.data)))
			relocs = append(relocs, uint32(de))
			copy(sec[dataOff[k]:], r.data)
			k++
		}
	}

	var out bytes.Buffer
	w := func(v any) { _ = binary.Write(&out, binary.LittleEndian, v) }
	const fileHdr, secHdr = 20, 40
	rawPtr := fileHdr + secHdr
	relocPtr := rawPtr + len(sec)
	symPtr := relocPtr + 10*len(relocs)
	// file header
	w(machine)
	w(uint16(1)) // sections
	w(uint32(0)) // timestamp
	w(uint32(symPtr))
	w(uint32(1)) // symbols
	w(uint16(0)) // optional header size
	w(uint16(0)) // characteristics
	// section header
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0)) // virtual size
	w(uint32(0)) // virtual address
	w(uint32(len(sec)))
	w(uint32(rawPtr))
	w(uint32(relocPtr))
	w(uint32(0)) // line numbers
	w(uint16(len(relocs)))
	w(uint16(0))
	w(uint32(0xC0000040)) // initialised data, read, write
	out.Write(sec)
	for _, r := range relocs {
		w(r)
		w(uint32(0)) // symbol 0: the section
		w(relocType)
	}
	// symbol table: the .rsrc section symbol
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))
	w(int16(1))  // section 1
	w(uint16(0)) // type
	w(uint8(3))  // IMAGE_SYM_CLASS_STATIC
	w(uint8(0))  // aux symbols
	w(uint32(4)) // empty string table
	return out.Bytes()
}

func sortU32(a []uint32) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
