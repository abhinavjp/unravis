//go:build ignore

// Renders the Unravis mark (three bars on a dark tile, as in web/src/brand BrandMark) and writes
// an .ico plus a Windows resource object (.syso) that gives a program that icon.
// Run from the repo root: go run tools/icon/main.go <dir-for-ico> [-manifest=FILE] [-noicon] <syso-out> [<syso-out> ...]
// -manifest adds FILE as the application manifest (RT_MANIFEST 1) to the outputs that follow; -noicon leaves the icons out of them.
// The outputs are committed, so a normal build needs no extra step. The programs that are started as administrator carry
// tools/icon/asinvoker.manifest, so Windows never reads a <program>.exe.manifest planted beside them:
//
//	go run tools/icon/main.go <tmp> cmd/audit-explorer/rsrc_windows_amd64.syso -manifest=tools/icon/asinvoker.manifest cmd/unravis-setup/rsrc_windows_amd64.syso
//	go run tools/icon/main.go <tmp> -noicon -manifest=tools/icon/asinvoker.manifest cmd/unravis-blackbox/rsrc_windows_amd64.syso
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

var (
	tile   = color.NRGBA{0x10, 0x17, 0x14, 0xff}
	edge   = color.NRGBA{0x1a, 0x26, 0x21, 0xff}
	accent = color.NRGBA{0x3f, 0xd6, 0xb0, 0xff}
)

func render(n int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	f := float64(n) / 26
	r := 4 * f
	inTile := func(x, y float64) bool {
		lo, hi := r, float64(n)-r
		cx := min(max(x, lo), hi)
		cy := min(max(y, lo), hi)
		dx, dy := x-cx, y-cy
		return dx*dx+dy*dy <= r*r
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px, py := float64(x)+.5, float64(y)+.5
			if !inTile(px, py) {
				continue
			}
			c := tile
			if !inTile(px-1.2*f, py) || !inTile(px+1.2*f, py) || !inTile(px, py-1.2*f) || !inTile(px, py+1.2*f) {
				c = edge
			}
			img.SetNRGBA(x, y, c)
		}
	}
	// Bars as in BrandMark: 26 px tile, 5 px padding, 2 px gaps, heights 7/14/10, opacity .55/1/.8.
	barW := (26 - 10 - 4) / 3.0 * f
	for i, h := range []float64{7, 14, 10} {
		x0 := 5*f + float64(i)*(barW+2*f)
		y1 := 21 * f
		c := accent
		c.A = []uint8{140, 255, 204}[i]
		draw.Draw(img, image.Rect(int(x0+.5), int(y1-h*f+.5), int(x0+barW+.5), int(y1+.5)), image.NewUniform(c), image.Point{}, draw.Over)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func le(b *bytes.Buffer, v ...any) {
	for _, x := range v {
		_ = binary.Write(b, binary.LittleEndian, x)
	}
}

func dim(s int) byte {
	if s >= 256 {
		return 0
	}
	return byte(s)
}

func icoFile(sizes []int, pngs [][]byte) []byte {
	var out bytes.Buffer
	le(&out, [3]uint16{0, 1, uint16(len(sizes))})
	off := 6 + 16*len(sizes)
	for i, s := range sizes {
		out.Write([]byte{dim(s), dim(s), 0, 0})
		le(&out, [2]uint16{1, 32}, [2]uint32{uint32(len(pngs[i])), uint32(off)})
		off += len(pngs[i])
	}
	for _, p := range pngs {
		out.Write(p)
	}
	return out.Bytes()
}

type resource struct {
	typ, id uint32
	data    []byte
}

// sysoFile builds an amd64 COFF object with one .rsrc section: RT_ICON images 1..n, RT_GROUP_ICON 1 and, when manifest is not nil,
// RT_MANIFEST 1.
func sysoFile(sizes []int, pngs [][]byte, manifest []byte) []byte {
	var res []resource // sorted by type, then id, as the resource directory requires
	if n := len(sizes); n > 0 {
		var group bytes.Buffer
		le(&group, [3]uint16{0, 1, uint16(n)})
		for i, s := range sizes {
			group.Write([]byte{dim(s), dim(s), 0, 0})
			le(&group, [2]uint16{1, 32}, uint32(len(pngs[i])), uint16(i+1))
			res = append(res, resource{3, uint32(i + 1), pngs[i]})
		}
		res = append(res, resource{14, 1, group.Bytes()})
	}
	if manifest != nil {
		res = append(res, resource{24, 1, manifest})
	}
	var types []uint32
	count := map[uint32]int{}
	for _, r := range res {
		if count[r.typ] == 0 {
			types = append(types, r.typ)
		}
		count[r.typ]++
	}

	// Layout: root dir, one dir per type, one language dir per resource, data entries, blobs.
	pos := 16 + len(types)*8
	typeDirs := map[uint32]int{}
	for _, t := range types {
		typeDirs[t] = pos
		pos += 16 + count[t]*8
	}
	langDirs := pos
	dataEntries := langDirs + len(res)*24
	offs := make([]int, len(res))
	pos = dataEntries + len(res)*16
	for i, r := range res {
		offs[i] = pos
		pos += (len(r.data) + 3) &^ 3
	}
	dir := func(b *bytes.Buffer, ids int) { le(b, [2]uint32{}, [2]uint16{}, uint16(0), uint16(ids)) }
	var sec bytes.Buffer
	dir(&sec, len(types))
	for _, t := range types {
		le(&sec, [2]uint32{t, 0x80000000 | uint32(typeDirs[t])})
	}
	i := 0
	for _, t := range types {
		dir(&sec, count[t])
		for ; i < len(res) && res[i].typ == t; i++ {
			le(&sec, [2]uint32{res[i].id, 0x80000000 | uint32(langDirs+i*24)})
		}
	}
	for i := range res {
		dir(&sec, 1)
		le(&sec, [2]uint32{0x0409, uint32(dataEntries + i*16)})
	}
	var relocs []uint32
	for i, r := range res {
		relocs = append(relocs, uint32(sec.Len()))
		le(&sec, uint32(offs[i]), uint32(len(r.data)), [2]uint32{0, 0})
	}
	for _, r := range res {
		sec.Write(r.data)
		sec.Write(make([]byte, (4-len(r.data)%4)%4))
	}

	const hdr, shdr = 20, 40
	rawAt := hdr + shdr
	relAt := rawAt + sec.Len()
	symAt := relAt + 10*len(relocs)
	var out bytes.Buffer
	le(&out, uint16(0x8664), uint16(1), uint32(0), uint32(symAt), uint32(1), uint16(0), uint16(0))
	out.Write([]byte(".rsrc\x00\x00\x00"))
	le(&out, uint32(0), uint32(0), uint32(sec.Len()), uint32(rawAt), uint32(relAt), uint32(0), uint16(len(relocs)), uint16(0), uint32(0x40000040))
	out.Write(sec.Bytes())
	for _, r := range relocs {
		le(&out, r, uint32(0), uint16(3)) // IMAGE_REL_AMD64_ADDR32NB against the .rsrc symbol
	}
	out.Write([]byte(".rsrc\x00\x00\x00"))
	le(&out, uint32(0), uint16(1), uint16(0), uint8(3), uint8(0)) // static symbol in section 1
	le(&out, uint32(4))                                           // empty string table
	return out.Bytes()
}

func main() {
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	var pngs [][]byte
	for _, s := range sizes {
		pngs = append(pngs, render(s))
	}
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(os.WriteFile(filepath.Join(os.Args[1], "unravis.ico"), icoFile(sizes, pngs), 0o644))
	must(os.WriteFile(filepath.Join(os.Args[1], "unravis-256.png"), pngs[len(pngs)-1], 0o644))
	var manifest []byte
	icons := true
	for _, p := range os.Args[2:] {
		if f, ok := strings.CutPrefix(p, "-manifest="); ok {
			b, err := os.ReadFile(f)
			must(err)
			manifest = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
			continue
		}
		if p == "-noicon" {
			icons = false
			continue
		}
		if icons {
			must(os.WriteFile(p, sysoFile(sizes, pngs, manifest), 0o644))
		} else {
			must(os.WriteFile(p, sysoFile(nil, nil, manifest), 0o644))
		}
	}
}
