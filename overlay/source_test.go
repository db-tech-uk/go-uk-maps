package overlay

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/twpayne/go-geos"

	"go-uk-maps/webtile"
)

// fakeDB is an in-memory SQLite database standing in for the imported
// overlay layers: a table per layer and 100 km square, the geometry as WKT,
// and its bounding box in plain columns for BoxFilter.
type fakeDB struct {
	db *sqlx.DB
}

func (e fakeDB) Connect() error                       { return nil }
func (e fakeDB) Stop()                                { e.db.Close() }
func (e fakeDB) GetGeomFn() string                    { return "" }
func (e fakeDB) GetWKBFn() string                     { return "" }
func (e fakeDB) GetDB(string) *sqlx.DB                { return e.db }
func (e fakeDB) GetTableName(layer, sq string) string { return layer + "_" + sq }

func (e fakeDB) BoxFilter(minX, minY, maxX, maxY float64) (string, []any, bool) {
	return "maxx >= ? AND minx <= ? AND maxy >= ? AND miny <= ?", []any{minX, maxX, minY, maxY}, true
}

// newFakeDB makes empty tables for every layer of every overlay product in
// every 100 km square, as the importer does.
func newFakeDB(t *testing.T) fakeDB {
	t.Helper()

	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	e := fakeDB{db}

	for _, p := range Products {
		for _, s := range p.Styles {
			for sq := range nationalgrid.NationalGridSquares {
				db.MustExec(fmt.Sprintf("CREATE TABLE %s (id TEXT, gridref INTEGER, ogc_geom TEXT, form TEXT, fictitious TEXT, "+
					"minx REAL, miny REAL, maxx REAL, maxy REAL)", e.GetTableName(p.ID+"_"+s.Layer, toLower(sq))))
			}
		}
	}

	return e
}

func toLower(s string) string {
	b := []byte(s)
	for i := range b {
		b[i] |= 0x20
	}

	return string(b)
}

// add stores a feature in each 100 km square its bounding box touches.
func (e fakeDB) add(t *testing.T, layer, id, wkt, form, fictitious string) {
	t.Helper()

	g, err := geos.NewGeomFromWKT(wkt)
	if err != nil {
		t.Fatal(err)
	}

	b := g.Bounds()
	for sq := range nationalgrid.GetSubSquares(b) {
		e.db.MustExec(fmt.Sprintf("INSERT INTO %s VALUES (?, -1, ?, ?, ?, ?, ?, ?, ?)", e.GetTableName(layer, sq)),
			id, wkt, form, fictitious, b.MinX, b.MinY, b.MaxX, b.MaxY)
	}
}

// Rochdale, zoom 14, at twice the size so lines are several pixels wide.
var rochdale = webtile.Tile{Z: 14, X: 8093, Y: 5290, Scale: 2}

// across is a horizontal line through the middle of the tile's ground,
// offset north by dn metres.
func across(tile webtile.Tile, dn float64) string {
	e, n := webtile.NewPlan(tile).Centre()

	return fmt.Sprintf("LINESTRING(%f %f, %f %f)", e-5000, n+dn, e+5000, n+dn)
}

// atZoom is the tile over the middle of rochdale at zoom z, at twice the
// size.
func atZoom(z int) webtile.Tile {
	tile := webtile.Tile{Z: z, Scale: 2}

	switch {
	case z < rochdale.Z:
		tile.X, tile.Y = rochdale.X>>(rochdale.Z-z), rochdale.Y>>(rochdale.Z-z)
	default:
		tile.X, tile.Y = rochdale.X<<(z-rochdale.Z), rochdale.Y<<(z-rochdale.Z)
	}

	return tile
}

func draw(t *testing.T, s *Source, tile webtile.Tile) *image.RGBA {
	t.Helper()

	img, err := s.Draw(tile)
	if err != nil {
		t.Fatal(err)
	}

	if b := img.Bounds(); b.Dx() != tile.Pixels() || b.Dy() != tile.Pixels() {
		t.Fatalf("tile %v, want %d square", b, tile.Pixels())
	}

	return img
}

func source(t *testing.T, db fakeDB, product string, layers ...string) *Source {
	t.Helper()

	s, err := NewSource(db, product, layers)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

// near says whether c is clearly visible and, unpremultiplied, close to
// want: thin antialiased lines leave few wholly opaque pixels.
func near(c, want color.RGBA) bool {
	if c.A < 160 {
		return false
	}

	d := func(v, w uint8) int { return int(v)*255/int(c.A) - int(w) }

	return abs(d(c.R, want.R))+abs(d(c.G, want.G))+abs(d(c.B, want.B)) < 30
}

func abs(v int) int {
	if v < 0 {
		return -v
	}

	return v
}

// count is how many pixels are close to want.
func count(img *image.RGBA, want color.RGBA) int {
	n := 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if near(img.RGBAAt(x, y), want) {
				n++
			}
		}
	}

	return n
}

func TestEmptyOverlayIsTransparent(t *testing.T) {
	img := draw(t, source(t, newFakeDB(t), "boundaryline"), rochdale)

	for p := 3; p < len(img.Pix); p += 4 {
		if img.Pix[p] != 0 {
			t.Fatalf("pixel %d has alpha %d, want a transparent tile", p/4, img.Pix[p])
		}
	}
}

// A district boundary that is also a ward boundary shows the district's
// style alone, dash gaps included.
func TestHigherBoundaryHidesLower(t *testing.T) {
	db := newFakeDB(t)
	line := across(rochdale, 0)

	db.add(t, "boundaryline_district_borough_unitary", "1", line, "", "")
	db.add(t, "boundaryline_district_borough_unitary_ward", "2", line, "", "")

	img := draw(t, source(t, db, "boundaryline"), rochdale)

	if n := count(img, purple4); n != 0 {
		t.Errorf("%d pixels in the ward colour along the shared line, want none", n)
	}

	if n := count(img, purple3); n < rochdale.Pixels() {
		t.Errorf("%d pixels in the district colour, want its dashed line across the tile", n)
	}

	// a ward boundary of its own still shows
	db.add(t, "boundaryline_district_borough_unitary_ward", "3", across(rochdale, 300), "", "")

	if n := count(draw(t, source(t, db, "boundaryline"), rochdale), purple4); n == 0 {
		t.Error("a ward boundary on its own line is not drawn")
	}
}

// Wards are drawn from zoom 12: at zoom 9 the county and district show, but
// no ward.
func TestLayerZoomRanges(t *testing.T) {
	db := newFakeDB(t)
	z9 := atZoom(9)

	db.add(t, "boundaryline_county", "1", across(z9, 0), "", "")
	db.add(t, "boundaryline_district_borough_unitary", "2", across(z9, 15000), "", "")
	db.add(t, "boundaryline_district_borough_unitary_ward", "3", across(z9, -15000), "", "")

	img := draw(t, source(t, db, "boundaryline"), z9)

	if c, d := count(img, purple2), count(img, purple3); c == 0 || d == 0 {
		t.Errorf("county %d and district %d pixels at zoom 9, want both drawn", c, d)
	}

	if n := count(img, purple4); n != 0 {
		t.Errorf("%d ward pixels at zoom 9, want none", n)
	}
}

func TestOnlyConfiguredLayers(t *testing.T) {
	db := newFakeDB(t)
	db.add(t, "boundaryline_parish", "1", across(rochdale, 0), "", "")

	if n := count(draw(t, source(t, db, "boundaryline", "county", "district_borough_unitary"), rochdale), purple5); n != 0 {
		t.Errorf("%d parish pixels with parish not configured, want none", n)
	}

	if n := count(draw(t, source(t, db, "boundaryline", "parish"), rochdale), purple5); n == 0 {
		t.Error("parish not drawn when configured")
	}
}

func TestUnknownLayerOrProduct(t *testing.T) {
	if _, err := NewSource(newFakeDB(t), "boundaryline", []string{"county", "zones"}); !errors.Is(err, ErrUnknownLayer) {
		t.Errorf("unknown layer: %v, want ErrUnknownLayer", err)
	}

	if _, err := NewSource(newFakeDB(t), "district", nil); !errors.Is(err, ErrUnknownProduct) {
		t.Errorf("unknown product: %v, want ErrUnknownProduct", err)
	}
}

// thickness is how many rows of the tile's middle column the line covers.
func thickness(img *image.RGBA) int {
	n := 0
	x := img.Rect.Dx() / 2

	for y := range img.Rect.Dy() {
		if img.RGBAAt(x, y).A > 127 {
			n++
		}
	}

	return n
}

func TestRiverWidths(t *testing.T) {
	widthAt := func(z int, form string) int {
		db := newFakeDB(t)

		tile := atZoom(z)

		db.add(t, "openrivers_watercourse_link", "1", across(tile, 0), form, "false")

		return thickness(draw(t, source(t, db, "openrivers"), tile))
	}

	z10, z15 := widthAt(10, "inlandRiver"), widthAt(15, "inlandRiver")
	if z10 == 0 || z15 <= z10 {
		t.Errorf("an inland river is %d pixels wide at zoom 10 and %d at 15, want it wider zoomed in", z10, z15)
	}

	if tidal := widthAt(15, "tidalRiver"); tidal <= z15 {
		t.Errorf("a tidal river is %d pixels wide, an inland one %d, want the tidal wider", tidal, z15)
	}
}

func TestNotionalRiversHidden(t *testing.T) {
	db := newFakeDB(t)
	db.add(t, "openrivers_watercourse_link", "1", across(rochdale, 0), "lake", "false")
	db.add(t, "openrivers_watercourse_link", "2", across(rochdale, 200), "inlandRiver", "true")

	if n := thickness(draw(t, source(t, db, "openrivers"), rochdale)); n != 0 {
		t.Errorf("links through a lake or fictitious drawn, %d pixels, want none", n)
	}
}

// Boundaries crossing the edges between four tiles continue across each
// edge: the pixels either side of an edge match. Each line crosses its edges
// squarely, so neighbouring columns (or rows) of the drawing should agree.
func TestLinesJoinAcrossTileEdges(t *testing.T) {
	db := newFakeDB(t)

	// rochdale and the tiles east, south and south-east of it
	nw := rochdale
	ne, sw, se := nw, nw, nw
	ne.X++
	sw.Y++
	se.X++
	se.Y++

	plan := webtile.NewPlan(nw)
	size := float64(nw.Pixels())

	// horizontal lines across the vertical edges, 100 pixels above and
	// below the corner, and vertical lines across the horizontal edges
	e, nAbove := plan.Ground(size, size-100)
	_, nBelow := plan.Ground(size, size+100)
	eLeft, n := plan.Ground(size-100, size)
	eRight, _ := plan.Ground(size+100, size)

	for i, wkt := range []string{
		fmt.Sprintf("LINESTRING(%f %f, %f %f)", e-3000, nAbove, e+3000, nAbove),
		fmt.Sprintf("LINESTRING(%f %f, %f %f)", e-3000, nBelow, e+3000, nBelow),
		fmt.Sprintf("LINESTRING(%f %f, %f %f)", eLeft, n+3000, eLeft, n-3000),
		fmt.Sprintf("LINESTRING(%f %f, %f %f)", eRight, n+3000, eRight, n-3000),
	} {
		db.add(t, "boundaryline_country", fmt.Sprint(i), wkt, "", "")
	}

	s := source(t, db, "boundaryline", "country") // solid, so no dash ends at an edge
	tiles := map[string]*image.RGBA{"nw": draw(t, s, nw), "ne": draw(t, s, ne), "sw": draw(t, s, sw), "se": draw(t, s, se)}

	last := nw.Pixels() - 1
	edges := []struct {
		a, b     string
		vertical bool // compare a's last column with b's first, else its last row with b's first
	}{
		{"nw", "ne", true}, {"sw", "se", true}, {"nw", "sw", false}, {"ne", "se", false},
	}

	for _, ed := range edges {
		crossed := 0

		for i := range nw.Pixels() {
			var pa, pb color.RGBA
			if ed.vertical {
				pa, pb = tiles[ed.a].RGBAAt(last, i), tiles[ed.b].RGBAAt(0, i)
			} else {
				pa, pb = tiles[ed.a].RGBAAt(i, last), tiles[ed.b].RGBAAt(i, 0)
			}

			if abs(int(pa.A)-int(pb.A)) > 24 {
				t.Errorf("%s|%s edge, pixel %d: alpha %d and %d, want the line to continue", ed.a, ed.b, i, pa.A, pb.A)
			}

			if pa.A > 127 {
				crossed++
			}
		}

		if crossed == 0 {
			t.Errorf("no line crosses the %s|%s edge, so it shows nothing", ed.a, ed.b)
		}
	}
}
