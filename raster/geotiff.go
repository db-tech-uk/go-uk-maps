// Package raster draws Web Mercator tiles from OS raster products supplied as
// GeoTIFF sheets in the British National Grid, such as the VectorMap District
// and 1:250 000 Scale Colour rasters.
package raster

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

// NationalGrid is the EPSG code of the British National Grid.
const NationalGrid = 27700

var (
	// ErrNotGeoTIFF is wrapped by errors for files that are not GeoTIFFs this
	// package can place.
	ErrNotGeoTIFF = errors.New("not a usable GeoTIFF")
	// ErrNotNationalGrid is wrapped by errors for sheets in another
	// coordinate system.
	ErrNotNationalGrid = errors.New("not in the British National Grid (EPSG:27700)")
)

// Sheet is one GeoTIFF sheet: its file, its size, and where it is.
type Sheet struct {
	Path string

	// Width and Height are in pixels.
	Width, Height int

	// West and North are the sheet's top-left corner, in National Grid metres.
	West, North float64

	// PixelSize is the ground size of a (square) pixel, in metres.
	PixelSize float64

	// EPSG is the sheet's coordinate system.
	EPSG int
}

// East is the sheet's right edge, in National Grid metres.
func (s Sheet) East() float64 {
	return s.West + float64(s.Width)*s.PixelSize
}

// South is the sheet's bottom edge, in National Grid metres.
func (s Sheet) South() float64 {
	return s.North - float64(s.Height)*s.PixelSize
}

// TIFF and GeoTIFF tags read.
const (
	tagImageWidth       = 256
	tagImageLength      = 257
	tagModelPixelScale  = 33550
	tagModelTiepoint    = 33922
	tagModelTransform   = 34264
	tagGeoKeyDirectory  = 34735
	keyRasterType       = 1025
	keyProjectedCSType  = 3072
	keyGeographicType   = 2048
	rasterPixelIsPoint  = 2
	maxTagValues        = 1 << 16 // more than any tag read here holds
	tiffHeaderSize      = 8
	tiffEntrySize       = 12
	tiffMaxEntries      = 4096
	tiepointValues      = 6
	geoKeyHeaderShorts  = 4
	geoKeyEntryShorts   = 4
	littleEndianMarker  = "II"
	bigEndianMarker     = "MM"
	tiffMagic           = 42
	typeShort, typeLong = 3, 4
	typeDouble          = 12
)

// ReadSheet reads where a GeoTIFF sheet is from its tags, without decoding its
// pixels.
func ReadSheet(path string) (Sheet, error) {
	f, err := os.Open(path) //nolint:gosec // a sheet in a folder the server is configured with
	if err != nil {
		return Sheet{}, err
	}
	defer f.Close()

	s, err := readSheet(f)
	if err != nil {
		return Sheet{}, fmt.Errorf("%s: %w", path, err)
	}

	s.Path = path

	return s, nil
}

func readSheet(r io.ReaderAt) (Sheet, error) {
	tags, err := readTags(r)
	if err != nil {
		return Sheet{}, err
	}

	var s Sheet

	width, wErr := tags.ints(tagImageWidth)
	height, hErr := tags.ints(tagImageLength)

	if wErr != nil || hErr != nil || len(width) != 1 || len(height) != 1 || width[0] <= 0 || height[0] <= 0 {
		return Sheet{}, fmt.Errorf("%w: no image size", ErrNotGeoTIFF)
	}

	s.Width, s.Height = width[0], height[0]

	scale, err := tags.doubles(tagModelPixelScale)
	if err != nil || len(scale) < 2 {
		if _, ok := tags.entries[tagModelTransform]; ok {
			return Sheet{}, fmt.Errorf("%w: placed by a transformation matrix, not a pixel scale and tie point", ErrNotGeoTIFF)
		}

		return Sheet{}, fmt.Errorf("%w: no pixel scale", ErrNotGeoTIFF)
	}

	if scale[0] <= 0 || scale[0] != scale[1] {
		return Sheet{}, fmt.Errorf("%w: pixels %g by %g m are not square", ErrNotGeoTIFF, scale[0], scale[1])
	}

	s.PixelSize = scale[0]

	tie, err := tags.doubles(tagModelTiepoint)
	if err != nil || len(tie) < tiepointValues {
		return Sheet{}, fmt.Errorf("%w: no tie point", ErrNotGeoTIFF)
	}

	// raster point (I, J) is at ground (X, Y)
	i, j, x, y := tie[0], tie[1], tie[3], tie[4]
	s.West = x - i*s.PixelSize
	s.North = y + j*s.PixelSize

	keys, err := tags.ints(tagGeoKeyDirectory)
	if err != nil {
		return Sheet{}, fmt.Errorf("%w: no GeoKey directory", ErrNotGeoTIFF)
	}

	geo := geoKeys(keys)

	// a tie point names a pixel's corner, unless pixels are points, when it
	// names the pixel's centre
	if geo[keyRasterType] == rasterPixelIsPoint {
		s.West -= s.PixelSize / 2
		s.North += s.PixelSize / 2
	}

	s.EPSG = geo[keyProjectedCSType]
	if s.EPSG == 0 {
		s.EPSG = geo[keyGeographicType]
	}

	if s.EPSG != NationalGrid {
		return s, fmt.Errorf("%w: EPSG %d", ErrNotNationalGrid, s.EPSG)
	}

	return s, nil
}

// geoKeys reads the GeoKeys held in the directory itself, by key id.
func geoKeys(dir []int) map[int]int {
	keys := map[int]int{}

	if len(dir) < geoKeyHeaderShorts {
		return keys
	}

	n := dir[3]
	for k := range n {
		o := geoKeyHeaderShorts + k*geoKeyEntryShorts
		if o+geoKeyEntryShorts > len(dir) {
			break
		}

		id, location, value := dir[o], dir[o+1], dir[o+3]
		if location == 0 { // the value is in the directory, not another tag
			keys[id] = value
		}
	}

	return keys
}

// tiffTags is the first image directory of a TIFF file.
type tiffTags struct {
	r       io.ReaderAt
	order   binary.ByteOrder
	entries map[uint16]tiffEntry
}

type tiffEntry struct {
	typ   uint16
	count uint32
	raw   [4]byte // the value, or its offset when it does not fit
}

var errBadTIFF = fmt.Errorf("%w: not a TIFF file", ErrNotGeoTIFF)

func readTags(r io.ReaderAt) (tiffTags, error) {
	t := tiffTags{r: r, entries: map[uint16]tiffEntry{}}

	head := make([]byte, tiffHeaderSize)
	if _, err := r.ReadAt(head, 0); err != nil {
		return t, errBadTIFF
	}

	switch string(head[:2]) {
	case littleEndianMarker:
		t.order = binary.LittleEndian
	case bigEndianMarker:
		t.order = binary.BigEndian
	default:
		return t, errBadTIFF
	}

	if t.order.Uint16(head[2:4]) != tiffMagic {
		return t, errBadTIFF // BigTIFF and others
	}

	ifd := int64(t.order.Uint32(head[4:8]))

	countBytes := make([]byte, 2)
	if _, err := r.ReadAt(countBytes, ifd); err != nil {
		return t, errBadTIFF
	}

	n := int(t.order.Uint16(countBytes))
	if n > tiffMaxEntries {
		return t, errBadTIFF
	}

	entries := make([]byte, n*tiffEntrySize)
	if _, err := r.ReadAt(entries, ifd+2); err != nil {
		return t, errBadTIFF
	}

	for k := range n {
		e := entries[k*tiffEntrySize:]

		var te tiffEntry

		te.typ = t.order.Uint16(e[2:4])
		te.count = t.order.Uint32(e[4:8])
		copy(te.raw[:], e[8:12])

		t.entries[t.order.Uint16(e[0:2])] = te
	}

	return t, nil
}

var errTagMissing = errors.New("tag missing")

// values reads a tag's values as bytes, size bytes each.
func (t tiffTags) values(tag uint16, size int) ([]byte, error) {
	e, ok := t.entries[tag]
	if !ok {
		return nil, errTagMissing
	}

	if e.count > maxTagValues {
		return nil, errBadTIFF
	}

	n := int(e.count) * size
	if n <= len(e.raw) {
		return e.raw[:n], nil
	}

	b := make([]byte, n)
	if _, err := t.r.ReadAt(b, int64(t.order.Uint32(e.raw[:]))); err != nil {
		return nil, errBadTIFF
	}

	return b, nil
}

// ints reads a SHORT or LONG tag.
func (t tiffTags) ints(tag uint16) ([]int, error) {
	e, ok := t.entries[tag]
	if !ok {
		return nil, errTagMissing
	}

	size := 2
	if e.typ == typeLong {
		size = 4
	} else if e.typ != typeShort {
		return nil, errBadTIFF
	}

	b, err := t.values(tag, size)
	if err != nil {
		return nil, err
	}

	out := make([]int, e.count)
	for k := range out {
		if size == 2 {
			out[k] = int(t.order.Uint16(b[k*2:]))
		} else {
			out[k] = int(t.order.Uint32(b[k*4:]))
		}
	}

	return out, nil
}

// doubles reads a DOUBLE tag.
func (t tiffTags) doubles(tag uint16) ([]float64, error) {
	e, ok := t.entries[tag]
	if !ok {
		return nil, errTagMissing
	}

	if e.typ != typeDouble {
		return nil, errBadTIFF
	}

	b, err := t.values(tag, 8)
	if err != nil {
		return nil, err
	}

	out := make([]float64, e.count)
	for k := range out {
		out[k] = math.Float64frombits(t.order.Uint64(b[k*8:]))
	}

	return out, nil
}
