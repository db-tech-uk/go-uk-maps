package webtile

import (
	"image"
	"image/color"
	"math"
	"testing"
)

// Bury, Greater Manchester, about 53.593 N 2.297 W.
var bury = Tile{Z: 14, X: 8087, Y: 5292, Scale: 1}

func TestParse(t *testing.T) {
	const row1 = "1.png"

	tests := []struct {
		z, x, y string
		want    Tile
		wantErr bool
	}{
		{"14", "8087", "5332.png", Tile{14, 8087, 5332, 1}, false},
		{"14", "8087", "5332@2x.png", Tile{14, 8087, 5332, 2}, false},
		{"14", "8087", "5332.jpg", Tile{}, true},
		{"14", "8087", "5332", Tile{}, true},
		{"11", "1010", "666.png", Tile{11, 1010, 666, 1}, false}, // below District's zooms: the source decides
		{"22", "1", row1, Tile{22, 1, 1, 1}, false},              // MaxWebZoom
		{"23", "1", row1, Tile{}, true},                          // above MaxWebZoom
		{"-1", "0", "0.png", Tile{}, true},                       // below zoom 0
		{"14", "16384", row1, Tile{}, true},                      // off the map
		{"14", "-1", row1, Tile{}, true},                         // off the map
		{"x", "1", row1, Tile{}, true},                           // not a number
		{"14", "1", "1@3x.png", Tile{}, true},                    // not a scale we serve
		{"14", "1", "@2x.png", Tile{}, true},                     // no row
		{"14", "1", "1.5.png", Tile{}, true},                     // not a whole number
		{"14", "1", "1.png.png", Tile{}, true},                   // junk
		{"12", "2024", "1330.png", Tile{12, 2024, 1330, 1}, false},
	}

	for _, tt := range tests {
		got, err := Parse(tt.z, tt.x, tt.y)
		if (err != nil) != tt.wantErr {
			t.Errorf("Parse(%q, %q, %q) error = %v, want error %v", tt.z, tt.x, tt.y, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && got != tt.want {
			t.Errorf("Parse(%q, %q, %q) = %+v, want %+v", tt.z, tt.x, tt.y, got, tt.want)
		}
	}
}

// Every zoom level served must draw within the tile server's zoom limits
// (types.MinZoom 0.25 to types.MaxZoom 30), at 1x and @2x.
func TestRenderZoomWithinTileServerLimits(t *testing.T) {
	for z := MinZoom; z <= MaxZoom; z++ {
		for _, scale := range []int{1, 2} {
			got := Tile{Z: z, Scale: scale}.RenderZoom()
			if got < 0.25 || got > 30 {
				t.Errorf("z%d @%dx: render zoom %v outside 0.25-30", z, scale, got)
			}
		}
	}

	// each zoom level doubles the scale; @2x doubles it too
	z14 := Tile{Z: 14, Scale: 1}.RenderZoom()
	if got := (Tile{Z: 15, Scale: 1}).RenderZoom(); math.Abs(got-2*z14) > 1e-9 {
		t.Errorf("z15 render zoom %v, want twice z14's %v", got, z14)
	}
	if got := (Tile{Z: 14, Scale: 2}).RenderZoom(); math.Abs(got-2*z14) > 1e-9 {
		t.Errorf("z14 @2x render zoom %v, want twice z14's %v", got, z14)
	}
}

// Bury's tile is in the National Grid where the town is, about SD 80 10.
func TestPlanCoversTheTile(t *testing.T) {
	p := NewPlan(bury)
	e, n := p.Centre()

	if math.Abs(e-380300) > 3000 || math.Abs(n-410500) > 3000 {
		t.Errorf("Bury tile centre at %.0f, %.0f; want near 380300, 410500", e, n)
	}

	// the source image covers the tile with sourcePadding pixels to spare
	for _, c := range [][2]float64{{0, 0}, {Size, 0}, {0, Size}, {Size, Size}} {
		sx, sy := p.sourcePoint(c[0], c[1])
		if sx < sourcePadding-1e-6 || sy < sourcePadding-1e-6 ||
			sx > float64(p.Width-sourcePadding)+1e-6 || sy > float64(p.Height-sourcePadding)+1e-6 {
			t.Errorf("tile corner %v at source pixel %.2f, %.2f, outside %dx%d less padding",
				c, sx, sy, p.Width, p.Height)
		}
	}

	// about a tile's size: at 53.6 N a tile is a little more ground than 256
	// pixels at the 54 N render scale, plus the padding and the rotation
	if p.Width < Size || p.Width > Size+16 || p.Height < Size || p.Height > Size+16 {
		t.Errorf("source image %dx%d, want a little over %d square", p.Width, p.Height, Size)
	}
}

// The source image's corner is a whole number of pixels from the National
// Grid origin, so all tiles at a zoom level share one pixel grid.
func TestPlanSourceOnSharedPixelGrid(t *testing.T) {
	for _, tile := range []Tile{bury, {Z: 14, X: 8088, Y: 5292, Scale: 1}, {Z: 17, X: 64700, Y: 42660, Scale: 2}} {
		p := NewPlan(tile)
		for _, v := range []float64{p.West, p.North} {
			k := v / p.MetresPerPixel
			if math.Abs(k-math.Round(k)) > 1e-6 {
				t.Errorf("%+v: corner %v is %v pixels from the origin, want a whole number", tile, v, k)
			}
		}
	}
}

// Points on an edge two tiles share are at the same place on the ground in
// both, so the tiles meet without a step.
func TestNeighboursShareEdges(t *testing.T) {
	right := Tile{Z: bury.Z, X: bury.X + 1, Y: bury.Y, Scale: 1}
	below := Tile{Z: bury.Z, X: bury.X, Y: bury.Y + 1, Scale: 1}
	a, r, b := NewPlan(bury), NewPlan(right), NewPlan(below)

	ground := func(p Plan, px, py float64) (float64, float64) {
		sx, sy := p.sourcePoint(px, py)
		return p.West + sx*p.MetresPerPixel, p.North - sy*p.MetresPerPixel
	}

	for k := 0.0; k <= Size; k += 0.5 {
		ae, an := ground(a, Size, k)
		re, rn := ground(r, 0, k)
		if math.Abs(ae-re) > 1e-6 || math.Abs(an-rn) > 1e-6 {
			t.Fatalf("right edge at %v: %.6f, %.6f vs neighbour's %.6f, %.6f", k, ae, an, re, rn)
		}

		ae, an = ground(a, k, Size)
		be, bn := ground(b, k, 0)
		if math.Abs(ae-be) > 1e-6 || math.Abs(an-bn) > 1e-6 {
			t.Fatalf("bottom edge at %v: %.6f, %.6f vs neighbour's %.6f, %.6f", k, ae, an, be, bn)
		}
	}
}

// Interpolating between grid points instead of converting every pixel is out
// by well under a hundredth of a pixel.
func TestInterpolationAccuracy(t *testing.T) {
	for _, tile := range []Tile{{Z: 12, X: 2021, Y: 1333, Scale: 2}, bury} {
		p := NewPlan(tile)
		worst := 0.0

		for _, py := range []float64{0.5, 7.5, 100.25, 255.5, 300.5} {
			for _, px := range []float64{0.5, 9.5, 128.75, 250.5, 400.5} {
				if px > float64(tile.Pixels()) || py > float64(tile.Pixels()) {
					continue
				}
				sx, sy := p.sourcePoint(px, py)
				e, n := toNationalGrid(tile.lonLat(px, py))
				ex, ey := (e-p.West)/p.MetresPerPixel, (p.North-n)/p.MetresPerPixel
				worst = math.Max(worst, math.Hypot(sx-ex, sy-ey))
			}
		}

		if worst > 0.01 {
			t.Errorf("%+v: interpolated source point out by %.4f px", tile, worst)
		}
	}
}

// Each tile pixel takes the colour of the source pixels at its place on the
// ground: a source image split into colours by easting comes out split at
// the same eastings.
func TestResample(t *testing.T) {
	p := NewPlan(bury)
	src := image.NewRGBA(image.Rect(0, 0, p.Width, p.Height))

	// west of the split red, east of it blue
	split := p.Width / 2
	for y := range p.Height {
		for x := range p.Width {
			c := color.RGBA{0xFF, 0, 0, 0xFF}
			if x >= split {
				c = color.RGBA{0, 0, 0xFF, 0xFF}
			}
			src.SetRGBA(x, y, c)
		}
	}

	dst := p.Resample(src)
	if dst.Bounds().Dx() != Size || dst.Bounds().Dy() != Size {
		t.Fatalf("tile %v, want %dx%d", dst.Bounds(), Size, Size)
	}

	splitEast := p.West + float64(split)*p.MetresPerPixel

	for py := 0; py < Size; py += 17 {
		for px := 0; px < Size; px += 3 {
			sx, _ := p.sourcePoint(float64(px)+0.5, float64(py)+0.5)
			e := p.West + sx*p.MetresPerPixel
			c := dst.RGBAAt(px, py)

			// more than a pixel from the split: one colour only
			switch {
			case e < splitEast-p.MetresPerPixel && c != (color.RGBA{0xFF, 0, 0, 0xFF}):
				t.Errorf("pixel %d,%d west of the split is %v, want red", px, py, c)
			case e > splitEast+p.MetresPerPixel && c != (color.RGBA{0, 0, 0xFF, 0xFF}):
				t.Errorf("pixel %d,%d east of the split is %v, want blue", px, py, c)
			}
		}
	}
}

// Reprojecting keeps a transparent overlay transparent and an opaque basemap
// opaque, pixel for pixel.
func TestResampleKeepsAlpha(t *testing.T) {
	for _, tile := range []Tile{bury, {Z: 12, X: 2022, Y: 1321, Scale: 2}} {
		plan := NewPlan(tile)

		blank := image.NewRGBA(image.Rect(0, 0, plan.Width, plan.Height))

		opaque := image.NewRGBA(blank.Bounds())
		for i := 3; i < len(opaque.Pix); i += 4 {
			opaque.Pix[i] = 255
		}

		for name, tt := range map[string]struct {
			src  *image.RGBA
			want uint8
		}{"transparent": {blank, 0}, "opaque": {opaque, 255}} {
			dst := plan.Resample(tt.src)
			for i := 3; i < len(dst.Pix); i += 4 {
				if dst.Pix[i] != tt.want {
					t.Fatalf("%+v %s: alpha %d at pixel %d, want %d", tile, name, dst.Pix[i], i/4, tt.want)
				}
			}
		}
	}
}
