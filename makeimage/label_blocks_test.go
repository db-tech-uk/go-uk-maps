package makeimage

import (
	"fmt"
	"image"
	"testing"

	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/makeimage/types"
)

// medium is OS's Medium text size class for named places.
const (
	medium  = "Medium"
	milnrow = "Milnrow"
	westPt  = "POINT(110 100)"
)

// decideWith decides labels with prior labels placed before and an optional
// keep filter (on map coordinates), returning the footprints placed.
func decideWith(t *testing.T, labels []testLabel, prior []placedLabel, keep func(c labelCandidate) bool) []placedLabel {
	t.Helper()

	gc, tf := testTypeFace(t)
	scale := tileScale(0)
	layer, order := testLayer(t, tf, labels, scale)

	return decideLabels(gc, []*types.ImageLayer{layer}, order, nil, prior, keep, scale, 1)
}

// A label placed before (by a neighbouring block) is an obstacle, and counts
// for the repeat rules of the labels decided after it.
func TestDecideLabelsPrior(t *testing.T) {
	place := testLabel{"p", milnrow, westPt, types.LABEL_POINT, types.FEAT_POPULATED_PLACE, medium}
	number := testLabel{"n", "B6222", "LINESTRING(80 300,120 300)", types.LABEL_NUMBER, types.FEAT_A_ROAD, ""}

	alone := decideWith(t, []testLabel{place, number}, nil, nil)
	if len(alone) != 2 {
		t.Fatalf("%d placed alone, want 2", len(alone))
	}

	// a prior label over the place name: the name is left out
	over := placedLabel{footprint: alone[0].footprint}
	if got := decideWith(t, []testLabel{place, number}, []placedLabel{over}, nil); len(got) != 1 {
		t.Errorf("with a prior label over one: %d placed, want 1", len(got))
	}

	// a prior copy of the number in its repeat cell, far from it: still left out
	copyRules := []repeatRule{sameLabel("number:B6222", roadNumberCellPixels), {key: "numbers", minDistance: roadNumberSpacingPixels}}
	prior := placedLabel{
		footprint: tileFootprint(250, 280, 290, 310),
		repeats:   copyRules,
		mapX:      270, mapY: 300,
	}
	got := decideWith(t, []testLabel{number}, []placedLabel{prior}, nil)
	if len(got) != 0 {
		t.Errorf("with a prior copy of the number in its cell: %d placed, want 0", len(got))
	}
}

func tileFootprint(minX, minY, maxX, maxY float64) *geos.Geom {
	return gctx.NewPolygon([][][]float64{{{minX, minY}, {maxX, minY}, {maxX, maxY}, {minX, maxY}, {minX, minY}}})
}

// Only candidates keep keeps are decided (a block decides its own labels).
func TestDecideLabelsKeep(t *testing.T) {
	west := testLabel{"w", milnrow, westPt, types.LABEL_POINT, types.FEAT_POPULATED_PLACE, medium}
	east := testLabel{"e", "Heywood", "POINT(600 100)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, medium}

	got := decideWith(t, []testLabel{west, east}, nil, func(c labelCandidate) bool { return c.mapX < 300 })
	if len(got) != 1 || got[0].mapX != 110 {
		t.Errorf("kept the west only: got %d labels %+v", len(got), got)
	}
}

// Stored labels are placed labels moved to global pixels: moving them back
// gives the same label, which draws exactly as the label placed in the tile.
func TestStoredLabelRoundTrip(t *testing.T) {
	labels := []testLabel{
		{"p", milnrow, westPt, types.LABEL_POINT, types.FEAT_POPULATED_PLACE, medium},
		{"n", "B6222", "LINESTRING(80 300,120 300)", types.LABEL_NUMBER, types.FEAT_A_ROAD, ""},
		{"r", "King Street", "MULTILINESTRING((20 200,400 220))", types.LABEL_NAME, types.FEAT_LOCAL_STREET, ""},
	}
	placed := decideWith(t, labels, nil, nil)
	if len(placed) != 3 {
		t.Fatalf("%d placed, want 3", len(placed))
	}

	const ox, oy = 381234, -411876 // a tile's corner in global pixels

	for _, p := range placed {
		back := p.stored(ox, oy).placed(-ox, -oy)

		if !back.footprint.Equals(p.footprint) && back.footprint.Distance(p.footprint) > 1e-6 {
			t.Errorf("footprint %v came back as %v", p.footprint.Bounds(), back.footprint.Bounds())
		}
		if back.mapX != p.mapX || back.mapY != p.mapY || fmt.Sprint(back.repeats) != fmt.Sprint(p.repeats) {
			t.Errorf("repeat data changed: %+v -> %+v", p, back)
		}

		a, b := render(t, p.drawing), render(t, back.drawing)
		if string(a.Pix) != string(b.Pix) {
			t.Errorf("label %v draws differently after storing", p.footprint.Bounds())
		}
	}
}

func render(t *testing.T, d LabelDrawing) *image.RGBA {
	t.Helper()

	m := image.NewRGBA(image.Rect(0, 0, 512, 512))
	gc := draw2dimg.NewGraphicContext(m)
	gc.SetDPI(72)
	if err := d.draw(gc); err != nil {
		t.Fatal(err)
	}

	return m
}

// A place name that does not fit on its point (an icon or dot there) is
// placed beside it; one that fits is placed on its point; and a name is
// placed once at most.
func TestPlaceNameMovesOffObstacle(t *testing.T) {
	place := testLabel{"r", "ROCHDALE", "POINT(300 300)", types.LABEL_POINT, types.FEAT_POPULATED_PLACE, medium}

	gc, tf := testTypeFace(t)
	scale := tileScale(0)
	layer, order := testLayer(t, tf, []testLabel{place}, scale)

	centred := decideLabels(gc, []*types.ImageLayer{layer}, order, nil, nil, nil, scale, 1)
	if len(centred) != 1 {
		t.Fatalf("alone: %d placed, want 1", len(centred))
	}
	onPoint := centred[0].footprint.Bounds()

	// a station's dot just right of the point, under the middle of the name
	dot := geos.NewGeomFromBounds(310, 292, 326, 308)
	layer, order = testLayer(t, tf, []testLabel{place}, scale)
	moved := decideLabels(gc, []*types.ImageLayer{layer}, order, []*geos.Geom{dot}, nil, nil, scale, 1)

	if len(moved) != 1 {
		t.Fatalf("with a dot under it: %d placed, want 1 (moved beside the dot)", len(moved))
	}
	if moved[0].footprint.Intersects(dot) {
		t.Errorf("moved name %v still covers the dot", moved[0].footprint.Bounds())
	}
	if b := moved[0].footprint.Bounds(); b.MinY >= onPoint.MinY && b.MinX == onPoint.MinX {
		t.Errorf("name not moved: %v, on its point %v", b, onPoint)
	}
}
