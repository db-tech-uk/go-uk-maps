package zoomstack

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/db-tech-uk/go-text/fonts"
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

// Each web zoom's labels are decided at its own label zoom, and found again
// from it.
func TestLabelZoom(t *testing.T) {
	for z := 0; z <= webtile.MaxWebZoom; z++ {
		if got := webZoom(LabelZoom(z)); got != z {
			t.Errorf("zoom %d: label zoom %v gives web zoom %d", z, LabelZoom(z), got)
		}
	}

	if webZoom(4.0) != -1 {
		t.Error("District's label zoom is no web zoom's")
	}
}

// Point labels wrap at spaces to their width.
func TestWrap(t *testing.T) {
	fs, err := loadLabelFonts()
	if err != nil {
		t.Fatal(err)
	}

	ls := layerLabels{fonts: fs, faces: map[string]fonts.TypeFace{}}
	tf := fonts.TypeFace{Name: "test-regular", Size: 10, Face: ls.faceOf(regularFont, fs[regularFont], 10).Face}

	if got := wrap("Rochdale", tf, 100); len(got) != 1 {
		t.Errorf("short name wrapped: %q", got)
	}

	got := wrap("Royal Manchester Children's Hospital", tf, 100)
	if len(got) < 2 {
		t.Fatalf("long name not wrapped: %q", got)
	}

	for _, line := range got {
		if w := advance(tf, line); w > 100 && strings.Contains(line, " ") {
			t.Errorf("line %q is %.0f pixels, over 100", line, w)
		}
	}
}

// Text colour and halo take the layer's opacity, premultiplied as draw2d
// wants.
func TestPremultiplied(t *testing.T) {
	if got := premultiplied(color.NRGBA{0, 0, 0, 255}, 0.45); got != (color.RGBA{0, 0, 0, 115}) {
		t.Errorf("black at 0.45: %v", got)
	}

	if got := premultiplied(color.NRGBA{0xfa, 0xfa, 0xf3, 255}, 1); got != (color.RGBA{0xfa, 0xfa, 0xf3, 255}) {
		t.Errorf("opaque halo: %v", got)
	}
}

// A station name starts to the right of its point by the layer's offset,
// clear of its symbol; a place name is centred on its point.
func TestPointLayout(t *testing.T) {
	s := road(t)
	fs, err := loadLabelFonts()
	if err != nil {
		t.Fatal(err)
	}

	g := region{x0: 0, y0: -1000, size: 1000, mpp: 1} // region pixels = metres east, 1000 - north
	pt := feature{id: "1", geom: geos.NewPointFromXY(500, 500), props: Props{propType: "Railway Station", propName: "Rochdale", propName1: "Rochdale"}}

	for id, wantLeft := range map[string]bool{"railwaystations": true, "town names": false} {
		ls := layerLabels{l: layer(t, s, id), zoom: 14, g: g, fonts: fs, faces: map[string]fonts.TypeFace{}}

		c, ok := ls.pointCandidate(pt, "Rochdale")
		if !ok {
			t.Fatalf("%s: no candidate", id)
		}

		fp, _, _ := c.Place()
		b := fp.Bounds()
		px, _ := g.toPixels(500, 500)

		if left := b.MinX > px; left != wantLeft {
			t.Errorf("%s: label from %.1f to %.1f, point at %.1f; want left anchored %v", id, b.MinX, b.MaxX, px, wantLeft)
		}

		if !wantLeft && (b.MinX >= px || b.MaxX <= px) {
			t.Errorf("%s: label from %.1f to %.1f does not centre on %.1f", id, b.MinX, b.MaxX, px)
		}
	}
}
