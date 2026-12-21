package makeimage

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/makeimage/types"
)

// A polygon's holes are left unpainted: a courtyard shows the ground beneath
// it, not white.
func TestDrawPolygonLeavesHolesUnpainted(t *testing.T) {
	ground := color.RGBA{0xD1, 0xF0, 0xCE, 0xFF} // woodland, say
	fill := color.RGBA{0xFB, 0xE0, 0xBF, 0xFF}
	outline := color.RGBA{0x99, 0x88, 0x78, 0xFF}

	m := image.NewRGBA(image.Rect(0, 0, 100, 100))
	draw.Draw(m, m.Bounds(), &image.Uniform{ground}, image.Point{}, draw.Src)
	gc := draw2dimg.NewGraphicContext(m)

	// a building 10-90 square with a courtyard 30-70 square
	g, err := geos.NewGeomFromWKT("POLYGON((10 10,90 10,90 90,10 90,10 10),(30 30,70 30,70 70,30 70,30 30))")
	if err != nil {
		t.Fatal(err)
	}

	mg := types.MapGeom{Geometry: g, FillCol: fill, LineCol: outline, Thickness: 1}
	noScale := func(x, y float64) (float64, float64) { return x, y }
	if err := DrawGeom(gc, mg, noScale); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		x, y int
		want color.RGBA
		what string
	}{
		{50, 50, ground, "courtyard"},
		{20, 50, fill, "building"},
		{5, 5, ground, "outside"},
	} {
		if got := m.RGBAAt(c.x, c.y); got != c.want {
			t.Errorf("%s at %d,%d is %v, want %v", c.what, c.x, c.y, got, c.want)
		}
	}

	// the courtyard's edge is outlined
	if got := m.RGBAAt(30, 50); got == ground || got == fill {
		t.Errorf("courtyard edge at 30,50 is %v, want the outline", got)
	}
}
