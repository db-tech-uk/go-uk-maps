package makeimage

import (
	"fmt"
	"image"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/makeimage/types"
)

const testTileSize = 256

func testTypeFace(t *testing.T) (*draw2dimg.GraphicContext, fonts.TypeFace) {
	t.Helper()

	gc := draw2dimg.NewGraphicContext(image.NewRGBA(image.Rect(0, 0, testTileSize, testTileSize)))
	gc.SetDPI(72)

	fontData := draw2d.FontData{Name: "regular", Family: draw2d.FontFamilySans, Style: draw2d.FontStyleNormal}

	return gc, fonts.TypeFace{
		Name:     "regular",
		Size:     9,
		FontData: fontData,
		Face:     fonts.GetFace(gc, fontData, 9),
	}
}

func mustWKT(t *testing.T, wkt string) *geos.Geom {
	t.Helper()

	g, err := gctx.NewGeomFromWKT(wkt)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

// identity: map units are pixels, y down, offset by the tile's origin
func tileScale(originX float64) func(x, y float64) (float64, float64) {
	return func(x, y float64) (float64, float64) { return x - originX, y }
}

func TestTextScale(t *testing.T) {
	tests := map[float64]float64{1: 2, 4: 4, 16: 8, 0: 2}

	for zoom, want := range tests {
		if got := types.TextScale(zoom); math.Abs(got-want) > 1e-9 {
			t.Errorf("TextScale(%v) = %v, want %v", zoom, got, want)
		}
	}
}

func TestPlaceRoadNameAtCentresOnAnchor(t *testing.T) {
	gc, tf := testTypeFace(t)
	road := mustWKT(t, "LINESTRING(0 100,400 100)")
	anchor := mustWKT(t, "POINT(200 100)")

	glyphs, footprint, ok := placeRoadNameAt(gc, "King Street", road, anchor, tileScale(0), tf)
	if !ok {
		t.Fatal("expected the name to be placed")
	}

	b := footprint.Bounds()
	if centre := (b.MinX + b.MaxX) / 2; math.Abs(centre-200) > 3 {
		t.Errorf("name centred at x=%v, want about 200 (bounds %v)", centre, b)
	}

	if glyphs[0].Pos[0] >= glyphs[len(glyphs)-1].Pos[0] {
		t.Error("name does not read left to right")
	}
}

// Near the end of a road the name moves back along it rather than running off.
func TestPlaceRoadNameAtStaysOnRoad(t *testing.T) {
	gc, tf := testTypeFace(t)
	road := mustWKT(t, "LINESTRING(0 100,150 100)")
	anchor := mustWKT(t, "POINT(145 100)")

	_, footprint, ok := placeRoadNameAt(gc, "King Street", road, anchor, tileScale(0), tf)
	if !ok {
		t.Fatal("expected the name to be placed")
	}

	if b := footprint.Bounds(); b.MaxX > 152 || b.MinX < -2 {
		t.Errorf("name runs off the road: bounds %v", b)
	}
}

func TestPlaceRoadNameAtTooShort(t *testing.T) {
	gc, tf := testTypeFace(t)

	if _, _, ok := placeRoadNameAt(gc, "Huddersfield Road", mustWKT(t, "LINESTRING(0 0,20 0)"), mustWKT(t, "POINT(10 0)"), tileScale(0), tf); ok {
		t.Error("expected no placement on a road shorter than the name")
	}
}

// Road pieces sharing a name join into one line; unconnected ones stay apart.
func TestRoadChains(t *testing.T) {
	chains := roadChains([]*geos.Geom{
		mustWKT(t, "MULTILINESTRING((0 0,10 0))"),
		mustWKT(t, "MULTILINESTRING((10 0,20 5))"),
		mustWKT(t, "MULTILINESTRING((20 5,30 5))"),
		mustWKT(t, "MULTILINESTRING((100 100,110 100))"),
	})

	lengths := make([]float64, 0, len(chains))
	for _, c := range chains {
		lengths = append(lengths, math.Round(c.Length()*1000)/1000)
	}
	sort.Float64s(lengths)

	want := []float64{10, math.Round((20+math.Hypot(10, 5))*1000) / 1000}
	if fmt.Sprint(lengths) != fmt.Sprint(want) {
		t.Errorf("chain lengths %v, want %v", lengths, want)
	}
}

// The point of drawRoadNames: two neighbouring tiles must place every name at
// exactly the same map position, so a name crossing the edge joins up.
func TestDrawRoadNamesSameAcrossTiles(t *testing.T) {
	_, tf := testTypeFace(t)

	// roads in map units (= pixels), split into short pieces as OS does,
	// several crossing x=256, the edge between the two tiles
	roads := map[string][]string{
		"Huddersfield Road": {"(100 50,180 60)", "(180 60,260 70)", "(260 70,340 60)", "(340 60,420 50)"},
		"King Street":       {"(200 150,240 150)", "(240 150,280 150)", "(280 150,320 150)"},
		"Mill Lane":         {"(30 200,120 210)", "(400 220,500 230)"},
		"Church Street":     {"(240 20,250 120)", "(250 120,262 230)"},
	}

	labels := make(map[string]types.MapLabel)
	var order []string
	for name, pieces := range roads {
		for i, p := range pieces {
			id := fmt.Sprintf("%s-%d", name, i)
			labels[id] = types.MapLabel{
				ID:        id,
				Label:     name,
				LabelType: types.LABEL_NAME,
				Geometry:  mustWKT(t, "MULTILINESTRING("+p+")"),
				TypeFace:  tf,
			}
			order = append(order, id)
		}
	}
	sort.Strings(order)

	placed := func(originX float64) map[string]string {
		gc := draw2dimg.NewGraphicContext(image.NewRGBA(image.Rect(0, 0, testTileSize, testTileSize)))
		placedNames := make(map[string][]*geos.Geom)
		r := apitypes.TileRequest{TileGeom: geos.NewGeomFromBounds(0, 0, testTileSize, testTileSize)}

		if err := drawRoadNames(r, make(types.AssetsAdded), placedNames, gc, order, labels, tileScale(originX)); err != nil {
			t.Fatal(err)
		}

		// back to map coordinates, rounded, for comparison
		out := make(map[string]string)
		for name, footprints := range placedNames {
			boxes := make([]string, 0, len(footprints))
			for _, f := range footprints {
				b := f.Bounds()
				boxes = append(boxes, fmt.Sprintf("[%.1f %.1f %.1f %.1f]", b.MinX+originX, b.MinY, b.MaxX+originX, b.MinY))
			}
			sort.Strings(boxes)
			out[name] = strings.Join(boxes, " ")
		}

		return out
	}

	left, right := placed(0), placed(testTileSize)

	if fmt.Sprint(left) != fmt.Sprint(right) {
		t.Errorf("tiles placed names differently:\nleft:  %v\nright: %v", left, right)
	}

	if len(left) == 0 {
		t.Error("no names were placed")
	}
}
