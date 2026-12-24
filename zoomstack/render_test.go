package zoomstack

import (
	"image"
	"image/color"
	"testing"

	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/webtile"
)

// testDrawing is a tile drawing onto a blank image, one metre a pixel, with
// its top left at (0, 100).
func testDrawing(size int) *tileDrawing {
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	return &tileDrawing{
		plan: webtile.Plan{West: 0, North: float64(size), MetresPerPixel: 1, Width: size, Height: size},
		img:  img,
		gc:   draw2dimg.NewGraphicContext(img),
	}
}

// square is a feature from x0 to x1, and from 10 to 90 up.
func square(t *testing.T, x0, x1 float64) feature {
	t.Helper()

	g := geos.NewGeomFromBounds(x0, 10, x1, 90)

	return feature{geom: g}
}

// Two pieces of an area meeting along an edge that falls inside pixels are
// filled with no seam: every pixel along the edge is fully covered.
func TestNoSeamBetweenPieces(t *testing.T) {
	d := testDrawing(100)
	green := color.NRGBA{0x20, 0xa0, 0x40, 0xff}

	// meeting at x = 50.5, through the middle of a column of pixels
	d.fillAreas([]feature{square(t, 10, 50.5), square(t, 50.5, 90)}, green)

	for y := 15; y < 85; y++ {
		if got := d.img.RGBAAt(50, y); got != (color.RGBA{0x20, 0xa0, 0x40, 0xff}) {
			t.Fatalf("pixel (50, %d) along the join is %v, want full green", y, got)
		}
	}
}

// Overlapping translucent features of one colour are not darkened twice.
func TestTranslucentOverlapOnce(t *testing.T) {
	d := testDrawing(100)
	half := color.NRGBA{0, 0, 0xff, 0x80}

	d.fillAreas([]feature{square(t, 10, 60), square(t, 40, 90)}, half)

	if a, b := d.img.RGBAAt(20, 50), d.img.RGBAAt(50, 50); a != b {
		t.Errorf("overlap %v differs from a single feature's %v", b, a)
	}
}

// A hole is left empty.
func TestHoleLeftEmpty(t *testing.T) {
	d := testDrawing(100)

	g, err := geos.NewGeomFromWKT("POLYGON((10 10, 90 10, 90 90, 10 90, 10 10), (40 40, 60 40, 60 60, 40 60, 40 40))")
	if err != nil {
		t.Fatal(err)
	}

	d.fillAreas([]feature{{geom: g}}, color.NRGBA{0xff, 0, 0, 0xff})

	if got := d.img.RGBAAt(50, 50); got.A != 0 {
		t.Errorf("hole filled: %v", got)
	}

	if got := d.img.RGBAAt(20, 50); got.A != 0xff {
		t.Errorf("area not filled: %v", got)
	}
}

func TestFonts(t *testing.T) {
	fonts, err := Fonts()
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"Source Sans Pro Regular", "Source Sans Pro SemiBold", "Source Sans Pro Bold", "Source Sans Pro Italic"} {
		if fonts[name] == nil {
			t.Errorf("no font %q", name)
		}
	}
}

// Every symbol the Road style names for stations and airports is in OS's
// sprite sheets.
func TestSprites(t *testing.T) {
	for _, name := range []string{"sprites", "sprites@2x"} {
		s, err := loadSprites(name)
		if err != nil {
			t.Fatal(err)
		}

		for _, icon := range []string{"Airport", "RS", "UG", "LRTS", "LRTS-UG", "RS-LRTS", "RS-UG"} {
			if _, ok := s.items[icon]; !ok {
				t.Errorf("%s lacks %s", name, icon)
			}
		}
	}
}
