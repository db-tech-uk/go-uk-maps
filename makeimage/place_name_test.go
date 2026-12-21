package makeimage

import (
	"fmt"
	"image"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/db-tech-uk/go-text/text"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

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
	tests := map[float64]float64{1: 1, 4: 4, 16: 16, 0: 1}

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

// pointLabel builds a point or number label as prepareLabel does, for a tile
// drawn with scale.
func pointLabel(t *testing.T, tf fonts.TypeFace, id, text, wkt string, labelType types.LabelType, featCode types.FeatCode, fontHeight string, scale func(x, y float64) (float64, float64)) types.MapLabel {
	t.Helper()

	l := types.MapLabel{
		ID:            id,
		Label:         text,
		LabelType:     labelType,
		FeatCode:      featCode,
		FontHeight:    fontHeight,
		Geometry:      mustWKT(t, wkt),
		TypeFace:      tf,
		ShouldSplitFn: types.ShouldSplit,
	}

	if err := l.Build(scale); err != nil {
		t.Fatal(err)
	}

	return l
}

// testLabel describes a label for testLayer.
type testLabel struct {
	id, text, wkt string
	labelType     types.LabelType
	featCode      types.FeatCode
	fontHeight    string
}

// testLayer builds one layer holding labels as prepareLayer would, for a tile
// drawn with scale, and returns it with its feature code order.
func testLayer(t *testing.T, tf fonts.TypeFace, labels []testLabel, scale func(x, y float64) (float64, float64)) (*types.ImageLayer, []types.FeatCode) {
	t.Helper()

	layer := &types.ImageLayer{Labels: types.MapLayerLabels{
		LabelsOrder:  make(map[types.FeatCode][]string),
		Labels:       make(map[types.FeatCode]map[string]types.MapLabel),
		PointsOrder:  make(map[types.FeatCode][]string),
		Points:       make(map[types.FeatCode]map[string]types.MapLabel),
		NamesOrder:   make(map[types.FeatCode][]string),
		Names:        make(map[types.FeatCode]map[string]types.MapLabel),
		NumbersOrder: make(map[types.FeatCode][]string),
		Numbers:      make(map[types.FeatCode]map[string]types.MapLabel),
	}}

	var order []types.FeatCode
	seen := make(map[types.FeatCode]bool)

	put := func(m map[types.FeatCode]map[string]types.MapLabel, o map[types.FeatCode][]string, l types.MapLabel) {
		if m[l.FeatCode] == nil {
			m[l.FeatCode] = make(map[string]types.MapLabel)
		}
		m[l.FeatCode][l.ID] = l
		o[l.FeatCode] = append(o[l.FeatCode], l.ID)
	}

	for _, tl := range labels {
		if !seen[tl.featCode] {
			seen[tl.featCode] = true
			order = append(order, tl.featCode)
		}

		switch tl.labelType { //nolint:exhaustive // icons are not labels here
		case types.LABEL_NAME:
			put(layer.Labels.Names, layer.Labels.NamesOrder, types.MapLabel{
				ID: tl.id, Label: tl.text, LabelType: types.LABEL_NAME, FeatCode: tl.featCode,
				Geometry: mustWKT(t, tl.wkt), TypeFace: tf,
			})
		case types.LABEL_NUMBER:
			put(layer.Labels.Numbers, layer.Labels.NumbersOrder, pointLabel(t, tf, tl.id, tl.text, tl.wkt, tl.labelType, tl.featCode, "", scale))
		case types.LABEL_POINT:
			l := pointLabel(t, tf, tl.id, tl.text, tl.wkt, tl.labelType, tl.featCode, tl.fontHeight, scale)
			if tl.fontHeight != "" {
				put(layer.Labels.Labels, layer.Labels.LabelsOrder, l)
			} else {
				put(layer.Labels.Points, layer.Labels.PointsOrder, l)
			}
		}
	}

	return layer, order
}

// decided returns the footprints placed for a tile with origin x=originX, as
// sorted boxes in map coordinates.
func decided(t *testing.T, labels []testLabel, obstacles []*geos.Geom, originX float64) []string {
	t.Helper()

	gc, tf := testTypeFace(t)
	scale := tileScale(originX)
	layer, order := testLayer(t, tf, labels, scale)

	placed := decideLabels(gc, []*types.ImageLayer{layer}, order, obstacles, nil, nil, scale, 1)
	boxes := make([]string, 0, len(placed))
	for _, p := range placed {
		b := p.footprint.Bounds()
		boxes = append(boxes, fmt.Sprintf("[%.1f %.1f %.1f %.1f]", b.MinX+originX, b.MinY, b.MaxX+originX, b.MaxY))
	}
	sort.Strings(boxes)

	return boxes
}

// placedCount returns how many labels are placed.
func placedCount(t *testing.T, labels []testLabel, obstacles []*geos.Geom) int {
	t.Helper()

	return len(decided(t, labels, obstacles, 0))
}

// The point of decideLabels: two neighbouring tiles must make exactly the
// same decisions about every label near their shared edge, whatever its type,
// so a label crossing the edge joins up.
func TestDecideLabelsSameAcrossTiles(t *testing.T) {
	// map units are pixels; x=256 is the edge between the two tiles
	var labels []testLabel

	roads := map[string][]string{
		"Huddersfield Road": {"(100 50,180 60)", "(180 60,260 70)", "(260 70,340 60)", "(340 60,420 50)"},
		"King Street":       {"(200 150,240 150)", "(240 150,280 150)", "(280 150,320 150)"},
		"Church Street":     {"(240 20,250 120)", "(250 120,262 230)"},
	}
	names := make([]string, 0, len(roads))
	for name := range roads {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for i, p := range roads[name] {
			labels = append(labels, testLabel{fmt.Sprintf("%s-%d", name, i), name, "MULTILINESTRING(" + p + ")", types.LABEL_NAME, types.FEAT_LOCAL_STREET, ""})
		}
	}

	labels = append(labels,
		testLabel{"heywood", "HEYWOOD", "POINT(250 100)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, "Large"},
		testLabel{"small", "Small Place", "POINT(270 108)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, "Small"},
		testLabel{"height", "376", "POINT(262 190)", types.LABEL_POINT, types.FEAT_HEIGHTED_POINT, ""}, //nolint:misspell // OS feature name
		testLabel{"a58", "A58", "LINESTRING(230 150,290 150)", types.LABEL_NUMBER, types.FEAT_A_ROAD, ""},
	)

	left, right := decided(t, labels, nil, 0), decided(t, labels, nil, testTileSize)

	if fmt.Sprint(left) != fmt.Sprint(right) {
		t.Errorf("tiles decided differently:\nleft:  %v\nright: %v", left, right)
	}

	if len(left) == 0 {
		t.Error("nothing was placed")
	}
}

// When labels collide the more important one is placed and the other left out.
func TestDecideLabelsPriority(t *testing.T) {
	large := testLabel{"large", "HEYWOOD", "POINT(100 100)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, "Large"}
	number := testLabel{"num", "A58", "LINESTRING(80 100,120 100)", types.LABEL_NUMBER, types.FEAT_A_ROAD, ""}
	roadName := testLabel{"name", "Long Street Name", "MULTILINESTRING((20 100,180 100))", types.LABEL_NAME, types.FEAT_LOCAL_STREET, ""}
	small := testLabel{"small", "Small Place", "POINT(100 102)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, "Small"}
	height := testLabel{"height", "376", "POINT(100 101)", types.LABEL_POINT, types.FEAT_HEIGHTED_POINT, ""} //nolint:misspell // OS feature name

	// each label alone is placed
	for _, l := range []testLabel{large, number, roadName, small, height} {
		if n := placedCount(t, []testLabel{l}, nil); n != 1 {
			t.Fatalf("%s alone: %d placed, want 1", l.id, n)
		}
	}

	// in each pair the first (more important) wins, whatever the input order:
	// it is placed where it would be alone, and the other is left out, or
	// (a place name, moved off its point) placed clear of it
	pairs := [][2]testLabel{{large, number}, {number, roadName}, {roadName, small}, {small, height}, {large, height}}
	for _, p := range pairs {
		want := decided(t, []testLabel{p[0]}, nil, 0)[0]

		for _, input := range [][]testLabel{{p[0], p[1]}, {p[1], p[0]}} {
			got := decided(t, input, nil, 0)

			found := false
			for _, b := range got {
				found = found || b == want
			}
			if !found {
				t.Errorf("%s vs %s: placed %v, want %s where it is alone %v", p[0].id, p[1].id, got, p[0].id, want)
			}

			if len(got) == 2 && boxesOverlap(got[0], got[1]) {
				t.Errorf("%s vs %s: placed overlapping %v", p[0].id, p[1].id, got)
			}
		}
	}
}

// boxesOverlap reports whether two boxes formatted by decided overlap.
func boxesOverlap(a, b string) bool {
	var a0, a1, a2, a3, b0, b1, b2, b3 float64
	_, errA := fmt.Sscanf(a, "[%f %f %f %f]", &a0, &a1, &a2, &a3)
	_, errB := fmt.Sscanf(b, "[%f %f %f %f]", &b0, &b1, &b2, &b3)

	return errA == nil && errB == nil && a0 < b2 && b0 < a2 && a1 < b3 && b1 < a3
}

func TestDecideLabelsRoadNumberRepeats(t *testing.T) {
	number := func(id, text string, x float64) testLabel {
		return testLabel{id, text, fmt.Sprintf("LINESTRING(%v 100,%v 100)", x-20, x+20), types.LABEL_NUMBER, types.FEAT_A_ROAD, ""}
	}

	// at 1 metre per pixel, road number cells are roadNumberCellPixels map
	// units wide
	edge := roadNumberCellPixels
	tests := map[string]struct {
		labels []testLabel
		want   int
	}{
		"same number, same cell":               {[]testLabel{number("a", "A58", 50), number("b", "A58", 250)}, 1},
		"same number, next cell":               {[]testLabel{number("a", "A58", edge-150), number("b", "A58", edge+150)}, 2},
		"same number, next cell but too close": {[]testLabel{number("a", "A58", edge-20), number("b", "A58", edge+20)}, 1},
		"different numbers too close":          {[]testLabel{number("a", "A58", 100), number("b", "B6222", 180)}, 1},
		"different numbers far enough apart":   {[]testLabel{number("a", "A58", 100), number("b", "B6222", 220)}, 2},
	}

	for name, tt := range tests {
		if got := placedCount(t, tt.labels, nil); got != tt.want {
			t.Errorf("%s: %d placed, want %d", name, got, tt.want)
		}
	}
}

// Labels keep clear of icons.
func TestDecideLabelsAvoidsIcons(t *testing.T) {
	place := testLabel{"p", "Hopwood", "POINT(100 100)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, "Medium"}

	if n := placedCount(t, []testLabel{place}, []*geos.Geom{geos.NewGeomFromBounds(95, 95, 105, 105)}); n != 0 {
		t.Errorf("label over an icon was placed")
	}

	if n := placedCount(t, []testLabel{place}, []*geos.Geom{geos.NewGeomFromBounds(300, 300, 310, 310)}); n != 1 {
		t.Errorf("label away from an icon was not placed")
	}
}

// Rotated labels are drawn turned about the start of each line, so their
// footprint must follow the turned text, not the level envelope.
func TestMapLabelFootprintRotated(t *testing.T) {
	_, tf := testTypeFace(t)

	level := pointLabel(t, tf, "a", "Middle Clough", "POINT(100 100)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, "Small", tileScale(0))

	turned := level
	turned.Rotation = 90

	lb, tb := level.Footprint().Bounds(), turned.Footprint().Bounds()

	if lw, lh := lb.MaxX-lb.MinX, lb.MaxY-lb.MinY; lw <= lh {
		t.Fatalf("level label should be wider than tall: %v", lb)
	}

	if tw, th := tb.MaxX-tb.MinX, tb.MaxY-tb.MinY; th <= tw {
		t.Errorf("label turned 90 degrees should be taller than wide: %v", tb)
	}

	// it turns about the start of its line, which it still covers
	start := level.Footprint().Bounds().MinX
	if !turned.Footprint().Intersects(geos.NewPointFromXY(start+1, 100)) && tb.MinX > start+5 {
		t.Errorf("turned footprint %v does not start near the line start x=%v", tb, start)
	}
}

// Zoomed out, a bending road's vertices are a pixel or two apart. Letters are
// still spaced by their advance along the road: text.TextAlongLine before
// go-text v1.1.1 dropped segments shorter than half a letter, leaving gaps
// ("W hit wo rth Road"), or no letters at all on a line of short segments.
func TestPlaceRoadNameAtEvenOnShortSegments(t *testing.T) {
	gc, tf := testTypeFace(t)
	label := "Whitworth Road"

	// a gentle arc of 1.5 pixel segments, the name centred on its middle
	points := make([]string, 0, 201)
	for i := 0; i <= 200; i++ {
		a := float64(i) * 0.004
		points = append(points, fmt.Sprintf("%v %v", 400*math.Sin(a), 400-400*math.Cos(a)))
	}
	road := mustWKT(t, "LINESTRING("+strings.Join(points, ",")+")")
	anchor := mustWKT(t, fmt.Sprintf("POINT(%v %v)", 400*math.Sin(0.4), 400-400*math.Cos(0.4)))

	glyphs, _, ok := placeRoadNameAt(gc, label, road, anchor, tileScale(0), tf)
	if !ok {
		t.Fatal("expected the name to be placed")
	}
	if len(glyphs) != len([]rune(label)) {
		t.Fatalf("%d glyphs for %d letters", len(glyphs), len([]rune(label)))
	}

	lift := fonts.GetFaceMetrics(tf).Height / 3
	for i := 1; i < len(glyphs); i++ {
		// back from the lifted baseline to the line, then the gap between letters
		base := func(g text.TextGlyph) (float64, float64) {
			r := g.Rotation * math.Pi / 180
			return g.Pos[0] + math.Sin(r)*lift, g.Pos[1] - math.Cos(r)*lift
		}
		x0, y0 := base(glyphs[i-1])
		x1, y1 := base(glyphs[i])
		gap := math.Hypot(x1-x0, y1-y0)
		want := fonts.GetGlyphWidth(tf, glyphs[i-1].Char) + tf.Spacing

		// a chord of the arc is a hair shorter than the distance along it
		if gap > want+0.01 || gap < want*0.99 {
			t.Errorf("%q to %q: %.2f px apart, want %.2f", glyphs[i-1].Char, glyphs[i].Char, gap, want)
		}
	}

	// and the letters turn with the arc
	if first, last := glyphs[0].Rotation, glyphs[len(glyphs)-1].Rotation; last <= first {
		t.Errorf("rotation %.1f to %.1f, want increasing along the arc", first, last)
	}
}
