package raster

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/image/tiff"
)

// fakeSheets decodes any path as a w by h palette image whose pixels are all
// palette index 1, counting decodes per path.
type fakeSheets struct {
	w, h  int
	delay time.Duration
	fail  atomic.Int64 // decodes left to fail

	mu    sync.Mutex
	count map[string]int
}

var errDecode = errors.New("cannot decode")

func (f *fakeSheets) decode(path string) (image.Image, error) {
	f.mu.Lock()
	if f.count == nil {
		f.count = map[string]int{}
	}
	f.count[path]++
	f.mu.Unlock()

	time.Sleep(f.delay)

	if f.fail.Add(-1) >= 0 {
		return nil, errDecode
	}

	m := image.NewPaletted(image.Rect(0, 0, f.w, f.h), color.Palette{color.Black, color.White})
	for i := range m.Pix {
		m.Pix[i] = 1
	}

	return m, nil
}

func (f *fakeSheets) decodes(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.count[path]
}

// sheetBytes is what a w by h palette sheet holds: its indices and colours.
func sheetBytes(w, h int) int64 {
	return int64(w*h) + 256*4
}

func TestCacheEvictsLeastRecentlyUsed(t *testing.T) {
	f := &fakeSheets{w: 100, h: 100}
	c := newCache(2*sheetBytes(100, 100), f.decode) // room for two sheets

	for _, p := range []string{"a", "b", "a", "c"} { // b is now the least recent
		if _, err := c.Get(p); err != nil {
			t.Fatal(err)
		}
	}

	if !c.Holds("a") || c.Holds("b") || !c.Holds("c") {
		t.Errorf("holds a %v, b %v, c %v; want a and c", c.Holds("a"), c.Holds("b"), c.Holds("c"))
	}

	if c.Used() != 2*sheetBytes(100, 100) {
		t.Errorf("used %d bytes, want %d", c.Used(), 2*sheetBytes(100, 100))
	}

	if _, err := c.Get("b"); err != nil || f.decodes("b") != 2 {
		t.Errorf("b decoded %d times, want 2 after being forgotten", f.decodes("b"))
	}

	if f.decodes("a") != 1 {
		t.Errorf("a decoded %d times, want 1", f.decodes("a"))
	}
}

func TestCacheKeepsNewestOverLimit(t *testing.T) {
	f := &fakeSheets{w: 100, h: 100}
	c := newCache(10, f.decode) // smaller than any sheet

	for _, p := range []string{"a", "b"} {
		if _, err := c.Get(p); err != nil {
			t.Fatal(err)
		}
	}

	if c.Holds("a") || !c.Holds("b") {
		t.Errorf("holds a %v, b %v; want only the newest, b", c.Holds("a"), c.Holds("b"))
	}
}

func TestCacheSharesDecodes(t *testing.T) {
	f := &fakeSheets{w: 50, h: 50, delay: 50 * time.Millisecond}
	c := newCache(1<<20, f.decode)

	const requests = 8

	got := make([]*Decoded, requests)

	var wg sync.WaitGroup

	for k := range requests {
		wg.Go(func() {
			d, err := c.Get("sheet")
			if err != nil {
				t.Error(err)
			}

			got[k] = d
		})
	}

	wg.Wait()

	if n := f.decodes("sheet"); n != 1 {
		t.Errorf("decoded %d times for %d requests at once, want 1", n, requests)
	}

	for k := range got {
		if got[k] != got[0] {
			t.Fatal("requests got different copies of the sheet")
		}
	}
}

func TestCacheDoesNotKeepFailures(t *testing.T) {
	f := &fakeSheets{w: 10, h: 10}
	f.fail.Store(1)
	c := newCache(1<<20, f.decode)

	if _, err := c.Get("sheet"); !errors.Is(err, errDecode) {
		t.Fatalf("error %v, want the decode error", err)
	}

	if _, err := c.Get("sheet"); err != nil || f.decodes("sheet") != 2 {
		t.Fatalf("error %v after %d decodes, want a retry that succeeds", err, f.decodes("sheet"))
	}
}

func TestOverviewAverages(t *testing.T) {
	// a 4 by 4 sheet, alpha 255, red = 10 * (x + 4y)
	m := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			m.SetRGBA(x, y, color.RGBA{R: uint8(10 * (x + 4*y) & 0xff), A: 255})
		}
	}

	c := newCache(1<<20, func(string) (image.Image, error) { return m, nil })

	d, err := c.Get("sheet")
	if err != nil {
		t.Fatal(err)
	}

	l1 := d.Level(1)
	if l1.W != 2 || l1.H != 2 {
		t.Fatalf("level 1 is %dx%d, want 2x2", l1.W, l1.H)
	}

	// top-left: the average of 0, 10, 40, 50
	if got := l1.At(0, 0); got != [4]uint8{25, 0, 0, 255} {
		t.Errorf("level 1 (0, 0) = %v, want red 25", got)
	}

	// bottom-right: the average of 100, 110, 140, 150
	if got := l1.At(1, 1); got != [4]uint8{125, 0, 0, 255} {
		t.Errorf("level 1 (1, 1) = %v, want red 125", got)
	}

	// the whole sheet: the average of 0 to 150
	if got := d.Level(2).At(0, 0); got != [4]uint8{75, 0, 0, 255} {
		t.Errorf("level 2 = %v, want red 75", got)
	}

	if want := int64(4*4*4 + 2*2*4 + 1*1*4); c.Used() != want {
		t.Errorf("used %d bytes with two overviews, want %d", c.Used(), want)
	}
}

func TestOverviewOfPaletteSheet(t *testing.T) {
	// half transparent pixels: an edge of a sheet's coverage
	m := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.RGBA{}, color.RGBA{R: 200, A: 255}})
	m.Pix = []uint8{0, 1, 0, 1}

	c := newCache(1<<20, func(string) (image.Image, error) { return m, nil })

	d, err := c.Get("sheet")
	if err != nil {
		t.Fatal(err)
	}

	if got := d.Level(0).At(1, 0); got != [4]uint8{200, 0, 0, 255} {
		t.Errorf("level 0 (1, 0) = %v, want the palette's red", got)
	}

	if got := d.Level(1).At(0, 0); got != [4]uint8{100, 0, 0, 128} {
		t.Errorf("level 1 = %v, want half red, half transparent", got)
	}
}

func TestOverviewsCountTowardsTheLimit(t *testing.T) {
	f := &fakeSheets{w: 100, h: 100}
	c := newCache(sheetBytes(100, 100)+sheetBytes(100, 100)/2, f.decode)

	a, err := c.Get("a")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := c.Get("b"); err != nil {
		t.Fatal(err)
	}

	// over the limit with both; a, the older, went
	if c.Holds("a") {
		t.Fatal("a kept beyond the limit")
	}

	// building an overview of the forgotten a still works, and is not counted
	before := c.Used()
	if l := a.Level(1); l.W != 50 {
		t.Fatalf("level 1 is %d wide", l.W)
	}

	if c.Used() != before {
		t.Errorf("an evicted sheet's overview counted: %d bytes, want %d", c.Used(), before)
	}
}

func TestDecodeFile(t *testing.T) {
	path := writeTestSheet(t, t.TempDir(), "s.tif", testSheet{
		width: 3, height: 2, west: 0, north: 20, pixelSize: 10,
		pixel:   func(x, y int) uint8 { return uint8((x + 3*y) & 0xff) },
		palette: map[uint8]color.RGBA{4: {G: 255, A: 255}},
	})

	c := NewCache(1 << 20)

	d, err := c.Get(path)
	if err != nil {
		t.Fatal(err)
	}

	if l := d.Level(0); l.W != 3 || l.H != 2 || l.At(1, 1) != [4]uint8{0, 255, 0, 255} {
		t.Errorf("level 0: %dx%d, (1, 1) = %v; want 3x2 with green at (1, 1)", l.W, l.H, l.At(1, 1))
	}
}

func TestDecodeSD91(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes a 4000 by 4000 sheet")
	}

	c := NewCache(1 << 30)
	start := time.Now()

	d, err := c.Get(sd91)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("decoded SD91 in %v", time.Since(start))

	if l := d.Level(0); l.W != 4000 || l.H != 4000 || l.pal == nil {
		t.Fatalf("SD91 decoded to %dx%d, palette %v", l.W, l.H, l.pal != nil)
	}

	if c.Used() != sheetBytes(4000, 4000) {
		t.Errorf("SD91 holds %d bytes, want %d", c.Used(), sheetBytes(4000, 4000))
	}
}

// A copy of SD91 whose strips each end a byte early, losing LZW's end code as
// some OS sheets do: the general decoder rejects it, and decodeFile reads the
// same pixels as from the original.
func TestDecodeStripsWithoutEndCode(t *testing.T) {
	b, err := os.ReadFile(sd91)
	if err != nil {
		t.Fatal(err)
	}

	tags, err := readTags(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}

	e := tags.entries[tagStripByteCounts]
	if e.typ != typeLong {
		t.Fatalf("SD91 strip byte counts are type %d, want LONG", e.typ)
	}

	at := int(tags.order.Uint32(e.raw[:]))
	for k := range int(e.count) {
		o := at + 4*k
		tags.order.PutUint32(b[o:], tags.order.Uint32(b[o:])-1)
	}

	cut := filepath.Join(t.TempDir(), "SD91-cut.tif")
	if err := os.WriteFile(cut, b, 0o600); err != nil { //nolint:gosec // cut is in the test's own t.TempDir()
		t.Fatal(err)
	}

	if _, err := tiff.Decode(bytes.NewReader(b)); err == nil {
		t.Fatal("the general decoder read the cut sheet, so this test shows nothing")
	}

	want, err := decodeFile(sd91)
	if err != nil {
		t.Fatal(err)
	}

	got, err := decodeFile(cut)
	if err != nil {
		t.Fatalf("decoding strips with no end code: %v", err)
	}

	gp, gok := got.(*image.Paletted)
	wp, wok := want.(*image.Paletted)

	if !gok || !wok || !bytes.Equal(gp.Pix, wp.Pix) {
		t.Error("the cut sheet's pixels differ from the original's")
	}
}

// Every sheet in GUKM_TEST_RASTER_DISTRICT, a folder of District raster
// sheets, decodes, and as the general decoder does where it can.
func TestDecodeDistrictSheets(t *testing.T) {
	dir := os.Getenv("GUKM_TEST_RASTER_DISTRICT")
	if dir == "" {
		t.Skip("GUKM_TEST_RASTER_DISTRICT names no folder of sheets")
	}

	paths, err := filepath.Glob(filepath.Join(dir, "*.tif"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no sheets in %s: %v", dir, err)
	}

	general := 0

	for _, p := range paths {
		img, err := decodeFile(p)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}

		f, err := os.Open(p) //nolint:gosec // a sheet in the folder the test is given
		if err != nil {
			t.Fatal(err)
		}

		ref, err := tiff.Decode(f)
		f.Close()

		if err != nil {
			continue // only this package's decoder reads it
		}

		general++

		ip, iok := img.(*image.Paletted)
		rp, rok := ref.(*image.Paletted)

		if !iok || !rok || !bytes.Equal(ip.Pix, rp.Pix) {
			t.Errorf("%s: pixels differ from the general decoder's", filepath.Base(p))
		}
	}

	t.Logf("%d sheets decoded, %d also by the general decoder, identically", len(paths), general)
}
