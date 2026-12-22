package raster

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// testSheet describes a small uncompressed 8-bit palette GeoTIFF to write.
type testSheet struct {
	width, height int
	west, north   float64
	pixelSize     float64

	// keys is the GeoKey directory; nil for National Grid, pixel is area.
	keys []uint16

	// pixel is the palette index of each pixel; nil for all 0.
	pixel func(x, y int) uint8

	// palette colours; unset entries are black.
	palette map[uint8]color.RGBA

	bigEndian bool

	// noTiepoint leaves the tie point out.
	noTiepoint bool
}

// nationalGridKeys is a GeoKey directory for the National Grid, pixel is area,
// as OS sheets have.
var nationalGridKeys = []uint16{1, 1, 0, 2, keyRasterType, 0, 1, 1, keyProjectedCSType, 0, 1, NationalGrid}

type tiffTag struct {
	tag, typ uint16
	count    uint32
	data     []byte // the values, in the file's byte order
}

// writeTestSheet writes s as a GeoTIFF in dir, named name.
func writeTestSheet(t *testing.T, dir, name string, s testSheet) string {
	t.Helper()

	var order binary.ByteOrder = binary.LittleEndian

	marker := littleEndianMarker
	if s.bigEndian {
		order, marker = binary.BigEndian, bigEndianMarker
	}

	shorts := func(v ...uint16) []byte {
		b := make([]byte, 2*len(v))
		for k, x := range v {
			order.PutUint16(b[k*2:], x)
		}

		return b
	}

	longs := func(v ...uint32) []byte {
		b := make([]byte, 4*len(v))
		for k, x := range v {
			order.PutUint32(b[k*4:], x)
		}

		return b
	}

	doubles := func(v ...float64) []byte {
		b := make([]byte, 8*len(v))
		for k, x := range v {
			order.PutUint64(b[k*8:], math.Float64bits(x))
		}

		return b
	}

	pixels := make([]byte, s.width*s.height)
	if s.pixel != nil {
		for y := range s.height {
			for x := range s.width {
				pixels[y*s.width+x] = s.pixel(x, y)
			}
		}
	}

	cmap := make([]uint16, 3*256)
	for i, c := range s.palette {
		cmap[i], cmap[256+int(i)], cmap[512+int(i)] = uint16(c.R)*257, uint16(c.G)*257, uint16(c.B)*257
	}

	keys := s.keys
	if keys == nil {
		keys = nationalGridKeys
	}

	tags := []tiffTag{
		{tagImageWidth, typeLong, 1, longs(u32(s.width))},
		{tagImageLength, typeLong, 1, longs(u32(s.height))},
		{258, typeShort, 1, shorts(8)},                    // bits per sample
		{259, typeShort, 1, shorts(1)},                    // no compression
		{262, typeShort, 1, shorts(3)},                    // palette
		{273, typeLong, 1, nil},                           // strip offset, set below
		{277, typeShort, 1, shorts(1)},                    // samples per pixel
		{278, typeLong, 1, longs(u32(s.height))},          // rows per strip
		{279, typeLong, 1, longs(u32(len(pixels)))},       // strip bytes
		{320, typeShort, u32(len(cmap)), shorts(cmap...)}, // colour map
		{tagModelPixelScale, typeDouble, 3, doubles(s.pixelSize, s.pixelSize, 0)},
		{tagGeoKeyDirectory, typeShort, u32(len(keys)), shorts(keys...)},
	}

	if !s.noTiepoint {
		tags = append(tags, tiffTag{tagModelTiepoint, typeDouble, 6, doubles(0, 0, 0, s.west, s.north, 0)})
	}

	sort.Slice(tags, func(i, j int) bool { return tags[i].tag < tags[j].tag })

	// header, directory, then values that don't fit in an entry, then pixels
	dirSize := 2 + len(tags)*tiffEntrySize + 4
	extra := tiffHeaderSize + dirSize

	var values bytes.Buffer

	offsets := make([]uint32, len(tags))

	for k, tg := range tags {
		if len(tg.data) > 4 {
			offsets[k] = u32(extra + values.Len())
			values.Write(tg.data)
		}
	}

	pixelOffset := u32(extra + values.Len())

	var out bytes.Buffer

	out.WriteString(marker)
	out.Write(shorts(tiffMagic))
	out.Write(longs(tiffHeaderSize))
	out.Write(shorts(uint16(len(tags) & 0xffff)))

	for k, tg := range tags {
		if tg.tag == 273 {
			tg.data = longs(pixelOffset)
		}

		out.Write(shorts(tg.tag, tg.typ))
		out.Write(longs(tg.count))

		if len(tg.data) > 4 {
			out.Write(longs(offsets[k]))
		} else {
			field := make([]byte, 4)
			copy(field, tg.data)
			out.Write(field)
		}
	}

	out.Write(longs(0)) // no next directory
	out.Write(values.Bytes())
	out.Write(pixels)

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// u32 is a test sheet's small, non-negative size or offset as a TIFF LONG.
func u32(v int) uint32 {
	return uint32(v) //nolint:gosec // test sheets are a few megabytes at most
}
