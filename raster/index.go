package raster

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// maxLevels caps the overview levels kept, each half the size of the one
// before: 2^7 = 128 raster pixels to one is beyond any configured zoom.
const maxLevels = 7

var (
	// ErrNoSheets is returned for a folder with no usable sheets.
	ErrNoSheets = errors.New("no usable GeoTIFF sheets")

	errMixedPixels = errors.New("pixel size differs from the other sheets'")
	errOffGrid     = errors.New("corner is not on the pixel grid")
)

// Index finds the sheet holding each pixel of a raster product. Sheets share
// one pixel grid: pixel (i, j) covers eastings i to i+1 and northings j to
// j+1, in pixels from the National Grid origin.
type Index struct {
	sheets    []indexed
	pixelSize float64

	// cell is the bucket size, in pixels: the largest sheet's size, so a
	// pixel's sheet is in its own bucket.
	cell    int
	buckets map[[2]int][]int

	// levels is how many overview levels every sheet has whole pixels at:
	// level k's pixels are 2^k level-0 pixels across.
	levels int
}

// indexed is a sheet and its pixel bounds: columns minI to maxI and rows minJ
// to maxJ, exclusive of the max.
type indexed struct {
	Sheet

	minI, minJ, maxI, maxJ int
}

// BuildIndex reads the tags of every GeoTIFF sheet in folder and its
// subfolders. Sheets that cannot be used are returned as skipped, each error
// naming its file; at least one sheet must be usable.
func BuildIndex(folder string) (*Index, []error, error) {
	var paths []string

	err := filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		ext := strings.ToLower(filepath.Ext(path))
		if !e.IsDir() && (ext == ".tif" || ext == ".tiff") {
			paths = append(paths, path)
		}

		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	sort.Strings(paths)

	sheets, skipped := readSheets(paths)

	idx, more := newIndex(sheets)
	skipped = append(skipped, more...)

	if idx == nil {
		return nil, skipped, fmt.Errorf("%s: %w", folder, ErrNoSheets)
	}

	return idx, skipped, nil
}

// readSheets reads the sheets' tags in parallel, keeping their order.
func readSheets(paths []string) ([]Sheet, []error) {
	sheets := make([]Sheet, len(paths))
	errs := make([]error, len(paths))

	work := make(chan int)

	var wg sync.WaitGroup

	for range min(runtime.NumCPU()*2, max(len(paths), 1)) {
		wg.Go(func() {
			for k := range work {
				sheets[k], errs[k] = ReadSheet(paths[k])
			}
		})
	}

	for k := range paths {
		work <- k
	}

	close(work)
	wg.Wait()

	var good []Sheet

	var skipped []error

	for k := range paths {
		if errs[k] != nil {
			skipped = append(skipped, errs[k])
		} else {
			good = append(good, sheets[k])
		}
	}

	return good, skipped
}

// newIndex indexes the sheets that share the first sheet's pixel size and lie
// on its pixel grid, returning nil if there are none.
func newIndex(sheets []Sheet) (*Index, []error) {
	if len(sheets) == 0 {
		return nil, nil
	}

	idx := &Index{pixelSize: sheets[0].PixelSize, buckets: map[[2]int][]int{}, levels: maxLevels}

	var skipped []error

	for _, s := range sheets {
		if s.PixelSize != idx.pixelSize {
			skipped = append(skipped, fmt.Errorf("%s: %w: %g m, not %g m", s.Path, errMixedPixels, s.PixelSize, idx.pixelSize))
			continue
		}

		minI, okW := onGrid(s.West, idx.pixelSize)
		maxJ, okN := onGrid(s.North, idx.pixelSize)

		if !okW || !okN {
			skipped = append(skipped, fmt.Errorf("%s: %w at %g, %g", s.Path, errOffGrid, s.West, s.North))
			continue
		}

		idx.sheets = append(idx.sheets, indexed{
			Sheet: s,
			minI:  minI, maxI: minI + s.Width,
			minJ: maxJ - s.Height, maxJ: maxJ,
		})

		idx.cell = max(idx.cell, s.Width, s.Height)
		idx.levels = min(idx.levels, alignedLevels(minI, maxJ, s.Width, s.Height))
	}

	if len(idx.sheets) == 0 {
		return nil, skipped
	}

	for k, s := range idx.sheets {
		for bi := floorDiv(s.minI, idx.cell); bi <= floorDiv(s.maxI-1, idx.cell); bi++ {
			for bj := floorDiv(s.minJ, idx.cell); bj <= floorDiv(s.maxJ-1, idx.cell); bj++ {
				idx.buckets[[2]int{bi, bj}] = append(idx.buckets[[2]int{bi, bj}], k)
			}
		}
	}

	return idx, skipped
}

// onGrid is how many pixels v metres is from the origin, if a whole number.
func onGrid(v, pixelSize float64) (int, bool) {
	p := v / pixelSize
	r := math.Round(p)

	return int(r), math.Abs(p-r) < 1e-6
}

// alignedLevels is how many overview levels a sheet at pixel corner (i, j), w
// by h pixels, has whole pixels at.
func alignedLevels(i, j, w, h int) int {
	k := 0
	for k < maxLevels {
		step := 1 << (k + 1)
		if i%step != 0 || j%step != 0 || w%step != 0 || h%step != 0 {
			break
		}
		k++
	}

	return k
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}

	return q
}

// Sheets is how many sheets are indexed.
func (x *Index) Sheets() int {
	return len(x.sheets)
}

// PixelSize is the product's ground size of a pixel, in metres.
func (x *Index) PixelSize() float64 {
	return x.pixelSize
}

// Levels is the deepest overview level every sheet has whole pixels at.
func (x *Index) Levels() int {
	return x.levels
}

// Lookup finds the sheet holding pixel (i, j), returning its position in the
// index, or -1 if no sheet holds it.
func (x *Index) Lookup(i, j int) int {
	for _, k := range x.buckets[[2]int{floorDiv(i, x.cell), floorDiv(j, x.cell)}] {
		s := &x.sheets[k]
		if i >= s.minI && i < s.maxI && j >= s.minJ && j < s.maxJ {
			return k
		}
	}

	return -1
}

// LookupPoint finds the sheet holding the ground point (east, north), in
// National Grid metres, or returns -1.
func (x *Index) LookupPoint(east, north float64) int {
	return x.Lookup(int(math.Floor(east/x.pixelSize)), int(math.Floor(north/x.pixelSize)))
}

// Sheet is the sheet at position k of the index.
func (x *Index) Sheet(k int) Sheet {
	return x.sheets[k].Sheet
}
