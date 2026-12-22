package raster

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"

	"go-uk-maps/webtile"
)

var (
	red   = color.RGBA{R: 255, A: 255}
	green = color.RGBA{G: 255, A: 255}
	blue  = color.RGBA{B: 255, A: 255}
	white = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

// rochdale16 is a zoom 16 tile over Rochdale.
var rochdale16 = webtile.Tile{Z: 16, X: 32386, Y: 21164, Scale: 1}

// tileCentre is the tile's middle on the ground, rounded to grid metres.
func tileCentre(tile webtile.Tile, grid float64) (float64, float64) {
	e, n := webtile.NewPlan(tile).Centre()

	return math.Round(e/grid) * grid, math.Round(n/grid) * grid
}

// solidSheet is a sheet of one colour, of 2.5 m pixels like the District
// raster's.
func solidSheet(w, h int, west, north float64, c color.RGBA) testSheet {
	return testSheet{
		width: w, height: h, west: west, north: north, pixelSize: 2.5,
		pixel: func(int, int) uint8 { return 1 }, palette: map[uint8]color.RGBA{1: c},
	}
}

func drawTile(t *testing.T, dir string, tile webtile.Tile, offE, offN float64) *image.RGBA {
	t.Helper()

	idx, skipped, err := BuildIndex(dir)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("BuildIndex: %v, skipped %v", err, skipped)
	}

	img, err := NewSource(idx, NewCache(1<<30), offE, offN).Draw(tile)
	if err != nil {
		t.Fatal(err)
	}

	if b := img.Bounds(); b.Dx() != tile.Pixels() || b.Dy() != tile.Pixels() {
		t.Fatalf("tile is %dx%d, want %d square", b.Dx(), b.Dy(), tile.Pixels())
	}

	return img
}

func rgbaAt(img *image.RGBA, x, y int) color.RGBA {
	return img.RGBAAt(x, y)
}

// pixelsWhere calls fn for each tile pixel with its centre on the ground.
func pixelsWhere(tile webtile.Tile, fn func(px, py int, e, n float64)) {
	plan := webtile.NewPlan(tile)
	for py := range tile.Pixels() {
		for px := range tile.Pixels() {
			e, n := plan.Ground(float64(px)+0.5, float64(py)+0.5)
			fn(px, py, e, n)
		}
	}
}

// Four sheets of one colour meeting under the tile draw it all in that colour:
// no line of background or transparency where they join.
func TestDrawNoSeams(t *testing.T) {
	dir := t.TempDir()
	ce, cn := tileCentre(rochdale16, 10)

	for _, c := range [][2]float64{{-1000, 0}, {0, 0}, {-1000, 1000}, {0, 1000}} {
		writeTestSheet(t, dir, fmt.Sprintf("%g_%g.tif", c[0], c[1]),
			solidSheet(400, 400, ce+c[0], cn+c[1], white))
	}

	for _, tile := range []webtile.Tile{rochdale16, {Z: 17, X: 2 * rochdale16.X, Y: 2 * rochdale16.Y, Scale: 2}} {
		img := drawTile(t, dir, tile, 0, 0)

		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				if got := rgbaAt(img, x, y); got != white {
					t.Fatalf("%+v pixel (%d, %d) is %v, want white like every sheet", tile, x, y, got)
				}
			}
		}
	}
}

// Each part of a tile over four sheets comes from the sheet under it.
func TestDrawQuadrants(t *testing.T) {
	dir := t.TempDir()
	ce, cn := tileCentre(rochdale16, 10)

	colours := map[string]color.RGBA{"sw": red, "se": green, "nw": blue, "ne": white}
	corners := map[string][2]float64{"sw": {-1000, 0}, "se": {0, 0}, "nw": {-1000, 1000}, "ne": {0, 1000}}

	for name, c := range corners {
		writeTestSheet(t, dir, name+".tif", solidSheet(400, 400, ce+c[0], cn+c[1], colours[name]))
	}

	img := drawTile(t, dir, rochdale16, 0, 0)

	seen := map[string]int{}

	// pixels more than a raster pixel from the joins show their own sheet
	pixelsWhere(rochdale16, func(px, py int, e, n float64) {
		if math.Abs(e-ce) < 3 || math.Abs(n-cn) < 3 {
			return
		}

		name := map[bool]string{true: "n", false: "s"}[n > cn] + map[bool]string{true: "e", false: "w"}[e > ce]
		if got := rgbaAt(img, px, py); got != colours[name] {
			t.Fatalf("pixel (%d, %d) at %.1f, %.1f is %v, want %s's %v", px, py, e, n, got, name, colours[name])
		}
		seen[name]++
	})

	for name := range colours {
		if seen[name] < 100*100 {
			t.Errorf("%d pixels from %s, want the tile's quarter", seen[name], name)
		}
	}
}

// Where there is no sheet, as over the sea, the tile is transparent.
func TestDrawPartlyCovered(t *testing.T) {
	dir := t.TempDir()
	ce, cn := tileCentre(rochdale16, 10)

	// sheets west of the centre only
	writeTestSheet(t, dir, "w.tif", solidSheet(200, 800, ce-500, cn+1000, red))

	img := drawTile(t, dir, rochdale16, 0, 0)

	var covered, bare int

	pixelsWhere(rochdale16, func(px, py int, e, _ float64) {
		got := rgbaAt(img, px, py)

		switch {
		case e < ce-2.5:
			if got != red {
				t.Fatalf("pixel (%d, %d), on the sheet, is %v", px, py, got)
			}
			covered++
		case e > ce+2.5:
			if got != (color.RGBA{}) {
				t.Fatalf("pixel (%d, %d), off the sheet, is %v, want transparent", px, py, got)
			}
			bare++
		}
	})

	if covered == 0 || bare == 0 {
		t.Errorf("%d covered and %d bare pixels, want both", covered, bare)
	}
}

// Zoomed in beyond the raster's detail, pixels blend smoothly rather than
// repeating as blocks: across alternating black and white columns, a row of
// the tile has many shades of grey.
func TestDrawSmoothWhenMagnified(t *testing.T) {
	dir := t.TempDir()
	tile := webtile.Tile{Z: 18, X: 4 * rochdale16.X, Y: 4 * rochdale16.Y, Scale: 2}
	ce, cn := tileCentre(tile, 100)

	writeTestSheet(t, dir, "stripes.tif", testSheet{
		width: 200, height: 200, west: ce - 250, north: cn + 250, pixelSize: 2.5,
		pixel:   func(x, _ int) uint8 { return uint8(x & 1) },
		palette: map[uint8]color.RGBA{0: {A: 255}, 1: white},
	})

	img := drawTile(t, dir, tile, 0, 0)

	shades := map[uint8]bool{}
	for x := range img.Rect.Dx() {
		shades[rgbaAt(img, x, img.Rect.Dy()/2).R] = true
	}

	if len(shades) < 20 {
		t.Errorf("a row has %d shades, want a smooth blend (repeated pixels give 2)", len(shades))
	}
}

// Zoomed out, a tile is drawn from overviews, so fine detail averages out
// instead of shimmering: a 1 pixel checkerboard of 10 m pixels draws as even
// grey in a zoom 12 tile, whose pixels are about 23 m.
func TestDrawFromOverviewsWhenZoomedOut(t *testing.T) {
	dir := t.TempDir()
	tile := webtile.Tile{Z: 12, X: rochdale16.X / 16, Y: rochdale16.Y / 16, Scale: 1}
	ce, cn := tileCentre(tile, 10000)

	for _, c := range [][2]float64{{-10000, 0}, {0, 0}, {-10000, 10000}, {0, 10000}, {-20000, 0}, {10000, 0}, {-20000, 10000}, {10000, 10000}, {-10000, -10000}, {0, -10000}, {-10000, 20000}, {0, 20000}} {
		writeTestSheet(t, dir, fmt.Sprintf("%g_%g.tif", c[0], c[1]), testSheet{
			width: 1000, height: 1000, west: ce + c[0], north: cn + c[1], pixelSize: 10,
			pixel:   func(x, y int) uint8 { return uint8((x + y) & 1) },
			palette: map[uint8]color.RGBA{0: {A: 255}, 1: white},
		})
	}

	img := drawTile(t, dir, tile, 0, 0)

	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			got := rgbaAt(img, x, y)
			if got.A == 0 {
				continue // beyond these sheets
			}

			if got.R < 120 || got.R > 136 || got.A != 255 {
				t.Fatalf("pixel (%d, %d) is %v, want even grey", x, y, got)
			}
		}
	}
}

// An offset moves the drawn sheets east and north.
func TestDrawOffset(t *testing.T) {
	dir := t.TempDir()
	ce, cn := tileCentre(rochdale16, 10)

	// red west of the centre, blue east
	writeTestSheet(t, dir, "w.tif", solidSheet(400, 800, ce-1000, cn+1000, red))
	writeTestSheet(t, dir, "e.tif", solidSheet(400, 800, ce, cn+1000, blue))

	moved := drawTile(t, dir, rochdale16, 20, 0) // 20 m east

	pixelsWhere(rochdale16, func(px, py int, e, _ float64) {
		got := rgbaAt(moved, px, py)

		switch {
		case e > ce+3 && e < ce+17:
			if got != red {
				t.Fatalf("pixel (%d, %d), %0.1f m east of the join, is %v; moved 20 m east it is red", px, py, e-ce, got)
			}
		case e > ce+23:
			if got != blue {
				t.Fatalf("pixel (%d, %d) is %v, want blue", px, py, got)
			}
		}
	})
}

// An offset north moves the drawn sheets north.
func TestDrawOffsetNorth(t *testing.T) {
	dir := t.TempDir()
	ce, cn := tileCentre(rochdale16, 10)

	// green south of the centre, white north
	writeTestSheet(t, dir, "s.tif", solidSheet(800, 400, ce-1000, cn, green))
	writeTestSheet(t, dir, "n.tif", solidSheet(800, 400, ce-1000, cn+1000, white))

	moved := drawTile(t, dir, rochdale16, 0, -20) // 20 m south

	pixelsWhere(rochdale16, func(px, py int, _, n float64) {
		got := rgbaAt(moved, px, py)

		switch {
		case n < cn-3 && n > cn-17:
			if got != white {
				t.Fatalf("pixel (%d, %d), %0.1f m south of the join, is %v; moved 20 m south it is white", px, py, cn-n, got)
			}
		case n < cn-23:
			if got != green {
				t.Fatalf("pixel (%d, %d) is %v, want green", px, py, got)
			}
		}
	})
}
