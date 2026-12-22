package raster

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sd91 = "../resources/OSData/Tiff/SD91.tif"

// fourSheets writes four 10 by 10 pixel sheets, 10 m pixels, meeting at
// (1000, 1000), and indexes them.
func fourSheets(t *testing.T) (*Index, map[string]int) {
	t.Helper()

	dir := t.TempDir()
	corners := map[string][2]float64{"sw": {900, 1000}, "se": {1000, 1000}, "nw": {900, 1100}, "ne": {1000, 1100}}

	for name, c := range corners {
		writeTestSheet(t, dir, name+".tif", testSheet{width: 10, height: 10, west: c[0], north: c[1], pixelSize: 10})
	}

	idx, skipped, err := BuildIndex(dir)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("BuildIndex: %v, skipped %v", err, skipped)
	}

	at := map[string]int{}
	for k := range idx.Sheets() {
		at[strings.TrimSuffix(filepath.Base(idx.Sheet(k).Path), ".tif")] = k
	}

	return idx, at
}

func TestLookupAtCorners(t *testing.T) {
	idx, at := fourSheets(t)

	tests := []struct {
		e, n float64
		want string // "" for no sheet
	}{
		{1000, 1000, "ne"}, // the shared corner belongs to the sheet east and north of it
		{999.9, 1000, "nw"},
		{1000, 999.9, "se"},
		{999.9, 999.9, "sw"},
		{900, 900, "sw"},       // a sheet's own south-west corner
		{1099.9, 1099.9, "ne"}, // just inside the far corner
		{1100, 1050, ""},       // the east edge is outside
		{1050, 1100, ""},       // the north edge is outside
		{899.9, 950, ""},
		{-5000, -5000, ""},
	}

	for _, tt := range tests {
		got := idx.LookupPoint(tt.e, tt.n)

		name := ""
		if got >= 0 {
			name = strings.TrimSuffix(filepath.Base(idx.Sheet(got).Path), ".tif")
		}

		if name != tt.want {
			t.Errorf("(%g, %g): sheet %q, want %q", tt.e, tt.n, name, tt.want)
		}
	}

	if idx.Lookup(100, 100) != at["ne"] || idx.Lookup(99, 99) != at["sw"] {
		t.Error("pixel lookups disagree with point lookups")
	}
}

func TestIndexSD91(t *testing.T) {
	dir := t.TempDir()
	link(t, sd91, filepath.Join(dir, "data", "SD91.tif"))

	idx, skipped, err := BuildIndex(dir)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("BuildIndex: %v, skipped %v", err, skipped)
	}

	if idx.PixelSize() != 2.5 || idx.Levels() != 5 {
		t.Errorf("pixel size %g, levels %d; want 2.5 m and 5 (4000 = 125 x 2^5)", idx.PixelSize(), idx.Levels())
	}

	for _, p := range [][2]float64{{390000, 410000}, {399999.9, 419999.9}, {395000, 415000}} {
		if idx.LookupPoint(p[0], p[1]) != 0 {
			t.Errorf("(%g, %g) is in SD91", p[0], p[1])
		}
	}

	for _, p := range [][2]float64{{400000, 415000}, {395000, 420000}, {389999.9, 415000}, {395000, 409999.9}} {
		if idx.LookupPoint(p[0], p[1]) != -1 {
			t.Errorf("(%g, %g) is outside SD91", p[0], p[1])
		}
	}
}

func TestIndexSkips(t *testing.T) {
	dir := t.TempDir()

	writeTestSheet(t, dir, "a-good.tif", testSheet{width: 10, height: 10, west: 1000, north: 1000, pixelSize: 10})
	writeTestSheet(t, dir, "b-coarse.tif", testSheet{width: 10, height: 10, west: 2000, north: 1000, pixelSize: 20})
	writeTestSheet(t, dir, "c-off-grid.tif", testSheet{width: 10, height: 10, west: 3005, north: 1000, pixelSize: 10})
	writeTestSheet(t, dir, "d-lat-lon.tif", testSheet{width: 10, height: 10, pixelSize: 0.1,
		keys: []uint16{1, 1, 0, 1, keyGeographicType, 0, 1, 4326}})

	if err := os.WriteFile(filepath.Join(dir, "e-junk.TIFF"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("not a sheet"), 0o600); err != nil {
		t.Fatal(err)
	}

	idx, skipped, err := BuildIndex(dir)
	if err != nil {
		t.Fatal(err)
	}

	if idx.Sheets() != 1 {
		t.Errorf("%d sheets indexed, want 1", idx.Sheets())
	}

	want := map[string]error{
		"b-coarse.tif":   errMixedPixels,
		"c-off-grid.tif": errOffGrid,
		"d-lat-lon.tif":  ErrNotNationalGrid,
		"e-junk.TIFF":    ErrNotGeoTIFF,
	}

	if len(skipped) != len(want) {
		t.Fatalf("skipped %v, want %d sheets", skipped, len(want))
	}

	for _, e := range skipped {
		found := false

		for name, cause := range want {
			if strings.Contains(e.Error(), name) && errors.Is(e, cause) {
				found = true
			}
		}

		if !found {
			t.Errorf("unexpected skip: %v", e)
		}
	}
}

func TestIndexNoSheets(t *testing.T) {
	dir := t.TempDir()
	writeTestSheet(t, dir, "lat-lon.tif", testSheet{width: 4, height: 4, pixelSize: 1,
		keys: []uint16{1, 1, 0, 1, keyGeographicType, 0, 1, 4326}})

	if _, skipped, err := BuildIndex(dir); !errors.Is(err, ErrNoSheets) || len(skipped) != 1 {
		t.Fatalf("error %v, skipped %v; want ErrNoSheets with the sheet reported", err, skipped)
	}
}

// Great Britain's District raster is about 2,900 sheets; indexing reads only
// their tags, so a whole product indexes quickly.
func TestIndexSpeed(t *testing.T) {
	if testing.Short() {
		t.Skip("indexes 3,000 sheets")
	}

	dir := t.TempDir()

	const sheets = 3000
	for k := range sheets {
		link(t, sd91, filepath.Join(dir, fmt.Sprintf("%02d", k/100), fmt.Sprintf("S%04d.tif", k)))
	}

	start := time.Now()

	idx, skipped, err := BuildIndex(dir)
	if err != nil || len(skipped) != 0 || idx.Sheets() != sheets {
		t.Fatalf("BuildIndex: %v, skipped %d, indexed %d", err, len(skipped), idx.Sheets())
	}

	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("indexing %d sheets took %v, want under 10s", sheets, took)
	} else {
		t.Logf("indexed %d sheets in %v", sheets, took)
	}
}

// link makes path a hard link to (or, across file systems, a copy of) src.
func link(t *testing.T, src, path string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if os.Link(src, path) == nil {
		return
	}

	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, b, 0o600); err != nil { //nolint:gosec // path is in the test's own t.TempDir()
		t.Fatal(err)
	}
}
