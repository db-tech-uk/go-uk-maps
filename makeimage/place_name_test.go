package makeimage

import (
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/makeimage/types"
)

const (
	testTileSize = 256
	testLabel    = "Huddersfield Road"
)

func testTypeFace(t *testing.T) (*draw2dimg.GraphicContext, fonts.TypeFace) {
	t.Helper()

	gc := draw2dimg.NewGraphicContext(image.NewRGBA(image.Rect(0, 0, testTileSize, testTileSize)))
	gc.SetDPI(72)

	fontData := draw2d.FontData{Name: "bold", Family: draw2d.FontFamilySans, Style: draw2d.FontStyleNormal}

	return gc, fonts.TypeFace{
		Name:     "bold",
		Size:     9,
		FontData: fontData,
		Face:     fonts.GetFace(gc, fontData, 9),
	}
}

func testTile() *geos.Geom {
	return geos.NewGeomFromBounds(0, 0, testTileSize, testTileSize)
}

func mustWKT(t *testing.T, wkt string) *geos.Geom {
	t.Helper()

	g, err := geos.NewGeomFromWKT(wkt)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

// A name is only placed where every letter is inside the tile, wherever the
// line runs, including lines that cross the tile edge.
func TestPlaceNameAlongLineStaysInsideTile(t *testing.T) {
	gc, tf := testTypeFace(t)
	tile := testTile()

	lines := map[string]string{
		"inside":             "LINESTRING(20 128,236 128)",
		"crosses right edge": "LINESTRING(150 100,400 100)",
		"crosses top edge":   "LINESTRING(60 200,180 -150)",
		"diagonal through":   "LINESTRING(-100 -100,356 356)",
		"bends":              "LINESTRING(-50 60,120 70,140 200,300 210)",
	}

	for name, wkt := range lines {
		glyphs, footprint, ok := placeNameAlongLine(gc, testLabel, mustWKT(t, wkt), tile, tf, nil)
		if !ok {
			t.Errorf("%s: expected the name to be placed", name)
			continue
		}

		if len(glyphs) != len(testLabel) {
			t.Errorf("%s: %d glyphs for %d letters", name, len(glyphs), len(testLabel))
		}

		if !footprint.Within(tile) {
			t.Errorf("%s: footprint %v is not inside the tile", name, footprint.Bounds())
		}
	}
}

// Before, the name was laid out from the line's first point whether or not
// that was in the tile; now a name with no room inside the tile is skipped.
func TestPlaceNameAlongLineSkipsWhenNoRoom(t *testing.T) {
	gc, tf := testTypeFace(t)
	tile := testTile()

	lines := map[string]string{
		"too short":      "LINESTRING(100 100,130 100)",
		"clips the edge": "LINESTRING(240 50,400 50)",
		"outside":        "LINESTRING(300 300,500 300)",
	}

	for name, wkt := range lines {
		if _, _, ok := placeNameAlongLine(gc, testLabel, mustWKT(t, wkt), tile, tf, nil); ok {
			t.Errorf("%s: expected no placement", name)
		}
	}
}

// Names keep clear of whatever avoid rejects (road number boxes), moving along
// the line if there is room.
func TestPlaceNameAlongLineAvoids(t *testing.T) {
	gc, tf := testTypeFace(t)
	tile := testTile()
	line := mustWKT(t, "LINESTRING(10 128,246 128)")

	// a number box in the middle of the line
	box := geos.NewGeomFromBounds(118, 120, 138, 136)
	avoid := func(footprint *geos.Geom) bool { return footprint.Intersects(box) }

	_, footprint, ok := placeNameAlongLine(gc, testLabel, line, tile, tf, avoid)
	if !ok {
		t.Fatal("expected the name to be placed beside the box")
	}

	if footprint.Intersects(box) {
		t.Errorf("footprint %v overlaps the box", footprint.Bounds())
	}

	// no room anywhere: a box along the whole line
	everywhere := func(*geos.Geom) bool { return true }
	if _, _, ok := placeNameAlongLine(gc, testLabel, line, tile, tf, everywhere); ok {
		t.Error("expected no placement when every position is rejected")
	}
}

// Names read left to right whichever way the line was digitised.
func TestPlaceNameAlongLineReadsLeftToRight(t *testing.T) {
	gc, tf := testTypeFace(t)
	tile := testTile()

	for _, wkt := range []string{"LINESTRING(20 128,236 128)", "LINESTRING(236 128,20 128)"} {
		glyphs, _, ok := placeNameAlongLine(gc, testLabel, mustWKT(t, wkt), tile, tf, nil)
		if !ok {
			t.Fatalf("%s: not placed", wkt)
		}

		if first, last := glyphs[0].Pos[0], glyphs[len(glyphs)-1].Pos[0]; first >= last {
			t.Errorf("%s: letters run right to left (%v to %v)", wkt, first, last)
		}

		if rot := math.Abs(glyphs[0].Rotation); rot > 90 {
			t.Errorf("%s: text is upside down (rotation %v)", wkt, glyphs[0].Rotation)
		}
	}
}

func TestReadingOrder(t *testing.T) {
	tests := []struct {
		in, want [][]float64
	}{
		{[][]float64{{0, 0}, {10, 5}}, [][]float64{{0, 0}, {10, 5}}},
		{[][]float64{{10, 5}, {0, 0}}, [][]float64{{0, 0}, {10, 5}}},
		// vertical: bottom to top (screen y grows downwards)
		{[][]float64{{5, 0}, {5, 10}}, [][]float64{{5, 10}, {5, 0}}},
		{[][]float64{{5, 10}, {5, 0}}, [][]float64{{5, 10}, {5, 0}}},
	}

	for _, tt := range tests {
		if got := readingOrder(tt.in); fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("readingOrder(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestLineFrom(t *testing.T) {
	coords := [][]float64{{0, 0}, {10, 0}, {10, 10}}

	tests := map[float64][][]float64{
		0:  {{0, 0}, {10, 0}, {10, 10}},
		4:  {{4, 0}, {10, 0}, {10, 10}},
		15: {{10, 5}, {10, 10}},
	}

	for start, want := range tests {
		if got := lineFrom(coords, start); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("lineFrom(%v) = %v, want %v", start, got, want)
		}
	}

	if got := lineLength(coords); got != 20 {
		t.Errorf("lineLength = %v, want 20", got)
	}
}

// Road features sharing a name are joined into one label per name, whose
// geometry is the merged line.
func TestMergedNames(t *testing.T) {
	label := func(id, name, wkt string) types.MapLabel {
		g, err := gctx.NewGeomFromWKT(wkt)
		if err != nil {
			t.Fatal(err)
		}

		return types.MapLabel{ID: id, Label: name, Geometry: g}
	}

	labels := map[string]types.MapLabel{
		"a1": label("a1", "Huddersfield Road", "MULTILINESTRING((0 0,10 0))"),
		"b1": label("b1", "Delph Road", "MULTILINESTRING((0 50,0 60))"),
		"a2": label("a2", "Huddersfield Road", "MULTILINESTRING((10 0,20 5))"),
		"a3": label("a3", "Huddersfield Road", "MULTILINESTRING((20 5,30 5))"),
	}

	got := mergedNames([]string{"a1", "b1", "a2", "a3"}, labels)

	if fmt.Sprint(got.order) != "[a1 b1]" {
		t.Fatalf("order = %v, want [a1 b1]", got.order)
	}

	merged := got.labels["a1"].Geometry
	if merged.TypeID() != geos.TypeIDLineString {
		t.Errorf("merged geometry is %v, want one LineString", merged.TypeID())
	}

	if length := merged.Length(); math.Abs(length-(10+math.Hypot(10, 5)+10)) > 1e-9 {
		t.Errorf("merged length = %v", length)
	}

	if got.labels["b1"].Geometry != labels["b1"].Geometry {
		t.Error("a name with one feature should keep its geometry")
	}
}
