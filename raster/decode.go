package raster

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"

	"golang.org/x/image/tiff"
	"golang.org/x/image/tiff/lzw"
)

// More TIFF tags, for decoding.
const (
	tagBitsPerSample   = 258
	tagCompression     = 259
	tagPhotometric     = 262
	tagStripOffsets    = 273
	tagSamplesPerPixel = 277
	tagRowsPerStrip    = 278
	tagStripByteCounts = 279
	tagPlanarConfig    = 284
	tagPredictor       = 317
	tagTileWidth       = 322
	tagColorMap        = 320

	compressionNone = 1
	compressionLZW  = 5
	photometricRGB  = 2
	photometricPal  = 3
	planarChunky    = 1
	predictorNone   = 1
)

var (
	errLayout = errors.New("TIFF layout left to the general decoder")
	errStrips = errors.New("strip offsets and byte counts do not match")
)

// decodeFile decodes a sheet. OS sheets, 8-bit palette or RGB in strips, are
// decoded here, a strip at a time, reading each only as far as its rows: some
// OS sheets end strips without LZW's end code, or with bytes after it, which
// the general TIFF decoder rejects. Other layouts use the general decoder.
func decodeFile(path string) (image.Image, error) {
	f, err := os.Open(path) //nolint:gosec // a sheet in a folder the server is configured with
	if err != nil {
		return nil, err
	}
	defer f.Close()

	img, err := decodeStrips(f)
	if errors.Is(err, errLayout) {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}

		img, err = tiff.Decode(bufio.NewReader(f))
	}

	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return img, nil
}

// one reads a tag's single value, or def if it is absent.
func (t tiffTags) one(tag uint16, def int) (int, error) {
	if _, ok := t.entries[tag]; !ok {
		return def, nil
	}

	v, err := t.ints(tag)
	if err != nil || len(v) != 1 {
		return 0, errLayout
	}

	return v[0], nil
}

func decodeStrips(f *os.File) (image.Image, error) {
	t, err := readTags(f)
	if err != nil {
		return nil, err
	}

	if _, tiled := t.entries[tagTileWidth]; tiled {
		return nil, errLayout
	}

	width, err := t.one(tagImageWidth, 0)
	if err != nil {
		return nil, err
	}

	height, err := t.one(tagImageLength, 0)
	if err != nil {
		return nil, err
	}

	compression, err := t.one(tagCompression, compressionNone)
	if err != nil {
		return nil, err
	}

	photometric, err := t.one(tagPhotometric, -1)
	if err != nil {
		return nil, err
	}

	samples, err := t.one(tagSamplesPerPixel, 1)
	if err != nil {
		return nil, err
	}

	planar, err := t.one(tagPlanarConfig, planarChunky)
	if err != nil {
		return nil, err
	}

	predictor, err := t.one(tagPredictor, predictorNone)
	if err != nil {
		return nil, err
	}

	rowsPerStrip, err := t.one(tagRowsPerStrip, height)
	if err != nil {
		return nil, err
	}

	bits, err := t.ints(tagBitsPerSample)
	if err != nil {
		return nil, errLayout
	}

	for _, b := range bits {
		if b != 8 {
			return nil, errLayout
		}
	}

	switch {
	case width <= 0 || height <= 0 || rowsPerStrip <= 0:
		return nil, errLayout
	case compression != compressionNone && compression != compressionLZW:
		return nil, errLayout
	case planar != planarChunky || predictor != predictorNone:
		return nil, errLayout
	case photometric == photometricPal && samples == 1:
	case photometric == photometricRGB && samples == 3:
	default:
		return nil, errLayout
	}

	offsets, err := t.ints(tagStripOffsets)
	if err != nil {
		return nil, errLayout
	}

	counts, err := t.ints(tagStripByteCounts)
	if err != nil {
		return nil, errLayout
	}

	strips := (height + rowsPerStrip - 1) / rowsPerStrip
	if len(offsets) != strips || len(counts) != strips {
		return nil, errStrips
	}

	rowBytes := width * samples
	pix := make([]byte, rowBytes*height)

	for k := range strips {
		rows := min(rowsPerStrip, height-k*rowsPerStrip)
		dst := pix[k*rowsPerStrip*rowBytes:][:rows*rowBytes]
		src := io.NewSectionReader(f, int64(offsets[k]), int64(counts[k]))

		if err := readStrip(src, dst, compression); err != nil {
			return nil, fmt.Errorf("strip %d: %w", k, err)
		}
	}

	rect := image.Rect(0, 0, width, height)

	if photometric == photometricRGB {
		img := image.NewRGBA(rect)
		for p := range width * height {
			copy(img.Pix[p*4:p*4+3], pix[p*3:p*3+3])
			img.Pix[p*4+3] = 0xff
		}

		return img, nil
	}

	palette, err := colorMap(t)
	if err != nil {
		return nil, err
	}

	return &image.Paletted{Pix: pix, Stride: width, Rect: rect, Palette: palette}, nil
}

// readStrip fills dst from one strip, reading no further than dst needs.
func readStrip(src io.Reader, dst []byte, compression int) error {
	if compression == compressionNone {
		_, err := io.ReadFull(src, dst)

		return err
	}

	r := lzw.NewReader(src, lzw.MSB, 8)
	defer r.Close()

	_, err := io.ReadFull(r, dst)

	return err
}

// colorMap reads an 8-bit palette: 256 reds, then greens, then blues, each
// 16 bits.
func colorMap(t tiffTags) (color.Palette, error) {
	cm, err := t.ints(tagColorMap)
	if err != nil || len(cm) != 3*256 {
		return nil, errLayout
	}

	p := make(color.Palette, 256)
	for i := range p {
		p[i] = color.RGBA{R: high8(cm[i]), G: high8(cm[256+i]), B: high8(cm[512+i]), A: 0xff}
	}

	return p, nil
}

// high8 is a 16-bit colour map value's high byte.
func high8(v int) uint8 {
	return byte8(uint32(v&0xffff) >> 8)
}
