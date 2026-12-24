package layerdata

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/twpayne/go-geos"

	"go-uk-maps/basemap"
)

// fakeEngine is an in-memory SQLite StorageEngine. With an empty geometry
// function the generated "(ogc_geom) AS wkt" just selects the column, so the
// test tables store plain WKT text. SQLite has no spatial functions, so each
// table also stores the geometry's bounding box in plain columns, and when
// spatial is set BoxFilter compares against those, standing in for the
// MBRIntersects / && conditions the real engines use.
type fakeEngine struct {
	db      *sqlx.DB
	spatial bool
}

func (e fakeEngine) Connect() error                       { return nil }
func (e fakeEngine) Stop()                                { e.db.Close() }
func (e fakeEngine) GetGeomFn() string                    { return "" }
func (e fakeEngine) GetWKBFn() string                     { return "" }
func (e fakeEngine) GetDB(string) *sqlx.DB                { return e.db }
func (e fakeEngine) GetTableName(layer, sq string) string { return layer + "_" + sq }

func (e fakeEngine) BoxFilter(minX, minY, maxX, maxY float64) (string, []any, bool) {
	if !e.spatial {
		return "", nil, false
	}

	return "maxx >= ? AND minx <= ? AND maxy >= ? AND miny <= ?", []any{minX, maxX, minY, maxY}, true
}

const (
	// buildingLayer is the layer every test reads; buildingSD and buildingSE
	// are its tables for grid squares "sd" and "se" (fakeEngine.GetTableName
	// joins layer and square with "_").
	buildingLayer = "building"
	buildingSD    = buildingLayer + "_sd"
	buildingSE    = buildingLayer + "_se"

	// inViewSquare lies wholly inside the test tile (see tileGeom).
	inViewSquare = "POLYGON((10 10,20 10,20 20,10 20,10 10))"
)

func newFakeEngine(t *testing.T, rows map[string][][2]string) fakeEngine {
	t.Helper()

	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	// one connection, so every query sees the same in-memory database
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	e := fakeEngine{db: db}

	for table, data := range rows {
		e.createTable(table)
		for _, r := range data {
			e.insert(t, table, r[0], 1, r[1], nil)
		}
	}

	return e
}

func (e fakeEngine) createTable(table string) {
	// every column any layer's query selects (see getDBParams), so the same
	// fake works for all layers
	e.db.MustExec(fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s "+
		"(id TEXT, gridref INTEGER, featcode INTEGER, ogc_geom TEXT, "+
		"distname TEXT, htmlname TEXT, classifica TEXT, fontheight TEXT, orientatio REAL DEFAULT 0, "+
		"height TEXT, junctnum TEXT, roadnumber TEXT, drawlevel TEXT, override TEXT, "+
		"minx REAL, miny REAL, maxx REAL, maxy REAL)", table))
}

// insert adds a row. The stored bounding box is the geometry's own unless
// bbox overrides it, which lets a test tell which filter selected a row.
func (e fakeEngine) insert(t *testing.T, table, id string, gridRef int, wkt string, bbox *geos.Box2D) {
	t.Helper()

	e.insertFeature(t, table, id, gridRef, 25014, wkt, bbox)
}

// insertFeature is insert with a chosen FEATCODE.
func (e fakeEngine) insertFeature(t *testing.T, table, id string, gridRef, featCode int, wkt string, bbox *geos.Box2D) {
	t.Helper()

	if bbox == nil {
		bbox = geos.NewBox2DEmpty()
		if g, err := geos.NewGeomFromWKT(wkt); err == nil {
			bbox = g.Bounds()
		}
	}

	e.db.MustExec(
		fmt.Sprintf("INSERT INTO %s (id, gridref, featcode, ogc_geom, minx, miny, maxx, maxy) VALUES (?, ?, ?, ?, ?, ?, ?, ?)", table),
		id, gridRef, featCode, wkt, bbox.MinX, bbox.MinY, bbox.MaxX, bbox.MaxY,
	)
}

func tileGeom(t *testing.T) *geos.Geom {
	t.Helper()

	g, err := geos.NewGeomFromWKT("POLYGON((0 0,100 0,100 100,0 100,0 0))")
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func TestGetRecordsFiltersToTile(t *testing.T) {
	db := newFakeEngine(t, map[string][][2]string{
		buildingSD: {
			{"in", inViewSquare},
			{"straddles", "POLYGON((90 90,110 90,110 110,90 110,90 90))"},
			{"out", "POLYGON((500 500,510 500,510 510,500 510,500 500))"},
		},
	})

	records, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 0, len(records[buildingLayer]))
	for _, r := range records[buildingLayer] {
		ids = append(ids, r.ID)
	}

	if got := strings.Join(ids, ","); got != "straddles,in" && got != "in,straddles" {
		t.Errorf("expected in-view ids [in straddles], got [%v]", got)
	}
}

func TestGetRecordsMergesSquares(t *testing.T) {
	db := newFakeEngine(t, map[string][][2]string{
		buildingSD: {{"a", "POINT(10 10)"}},
		buildingSE: {{"b", "POINT(20 20)"}},
	})

	records, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}, "se": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
	if err != nil {
		t.Fatal(err)
	}

	if n := len(records[buildingLayer]); n != 2 {
		t.Errorf("expected rows from both squares (2), got %d", n)
	}
}

// Before the fix a failed query left rows nil and "defer rows.Close()" panicked.
func TestGetRecordsMissingTableReturnsError(t *testing.T) {
	db := newFakeEngine(t, map[string][][2]string{})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("getRecords panicked: %v", r)
		}
	}()

	_, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
	if err == nil {
		t.Fatal("expected an error for a missing table, got nil")
	}

	if !strings.Contains(err.Error(), "layer building square sd") {
		t.Errorf("error should name the layer and square, got: %v", err)
	}
}

func TestGetRecordsBadWKTReturnsError(t *testing.T) {
	db := newFakeEngine(t, map[string][][2]string{
		buildingSD: {{"broken", "NOT WKT"}},
	})

	_, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
	if err == nil {
		t.Fatal("expected an error for invalid WKT, got nil")
	}

	if !strings.Contains(err.Error(), "id broken") {
		t.Errorf("error should name the bad row, got: %v", err)
	}
}

func recordIDs(records map[string][]LayerData) []string {
	ids := make([]string, 0, len(records[buildingLayer]))
	for _, r := range records[buildingLayer] {
		ids = append(ids, r.ID)
	}

	sort.Strings(ids)

	return ids
}

// With a box filter the database selects rows by bounding box, not GRIDREF.
func TestGetRecordsUsesBoxFilter(t *testing.T) {
	db := newFakeEngine(t, nil)
	db.spatial = true
	db.createTable(buildingSD)

	inView := inViewSquare
	farAway := geos.NewBox2D(500, 500, 510, 510)

	// in view, and in a sub-square the tile does not list: GRIDREF filtering
	// would drop it, a box filter keeps it
	db.insert(t, buildingSD, "other-subsquare", 7, inView, nil)
	// in view, but its stored box says otherwise: only a box filter drops it
	db.insert(t, buildingSD, "box-says-out", 1, inView, farAway)
	db.insert(t, buildingSD, "plain", 1, inView, nil)

	records, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := strings.Join(recordIDs(records), ","), "other-subsquare,plain"; got != want {
		t.Errorf("box filter: got [%s], want [%s]", got, want)
	}
}

// Without a box filter rows are selected by the tile's GRIDREF sub-squares.
func TestGetRecordsFallsBackToGridRef(t *testing.T) {
	db := newFakeEngine(t, nil)
	db.createTable(buildingSD)

	inView := inViewSquare
	db.insert(t, buildingSD, "other-subsquare", 7, inView, nil)
	db.insert(t, buildingSD, "box-says-out", 1, inView, geos.NewBox2D(500, 500, 510, 510))
	db.insert(t, buildingSD, "plain", 1, inView, nil)

	records, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := strings.Join(recordIDs(records), ","), "box-says-out,plain"; got != want {
		t.Errorf("GRIDREF filter: got [%s], want [%s]", got, want)
	}
}

// A feature is stored once per sub-square and per 100km square it touches;
// a tile must get it once.
func TestGetRecordsDeduplicatesFeatures(t *testing.T) {
	for _, spatial := range []bool{false, true} {
		t.Run(fmt.Sprintf("spatial=%v", spatial), func(t *testing.T) {
			db := newFakeEngine(t, nil)
			db.spatial = spatial
			db.createTable(buildingSD)
			db.createTable(buildingSE)

			shared := "POLYGON((40 40,60 40,60 60,40 60,40 40))"
			db.insert(t, buildingSD, "shared", 1, shared, nil)
			db.insert(t, buildingSD, "shared", 2, shared, nil)
			db.insert(t, buildingSE, "shared", 1, shared, nil)
			db.insert(t, buildingSE, "only-se", 1, "POINT(5 5)", nil)

			records, err := getRecords(db, basemap.District, map[string][]int{"sd": {1, 2}, "se": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
			if err != nil {
				t.Fatal(err)
			}

			if got, want := strings.Join(recordIDs(records), ","), "only-se,shared"; got != want {
				t.Errorf("got [%s], want [%s]", got, want)
			}
		})
	}
}

// Point layers are fetched from a margin around the tile so labels near the
// edge are drawn by both neighbouring tiles; other layers are not.
func TestGetRecordsFetchesPointLayersWithMargin(t *testing.T) {
	const (
		namedPlaceLayer = "named_place"
		// the test tile (0-100m) and its margin are both in grid square SV,
		// sub-square 0
		namedPlaceSV = namedPlaceLayer + "_sv"
		buildingSV   = buildingLayer + "_sv"
	)

	for _, spatial := range []bool{false, true} {
		t.Run(fmt.Sprintf("spatial=%v", spatial), func(t *testing.T) {
			db := newFakeEngine(t, nil)
			db.spatial = spatial

			for _, table := range []string{namedPlaceSV, buildingSV} {
				db.createTable(table)
				db.insert(t, table, "inside", 0, "POINT(50 50)", nil)
				db.insert(t, table, "just-outside", 0, "POINT(150 50)", nil)
				db.insert(t, table, "beyond-margin", 0, fmt.Sprintf("POINT(%v 50)", 100+pointMarginMinMetres+500), nil)
			}

			records, err := getRecords(db, basemap.District, map[string][]int{"sv": {0}}, tileGeom(t), []string{namedPlaceLayer, buildingLayer}, 1, false)
			if err != nil {
				t.Fatal(err)
			}

			ids := func(layer string) string {
				out := make([]string, 0, len(records[layer]))
				for _, r := range records[layer] {
					out = append(out, r.ID)
				}
				sort.Strings(out)

				return strings.Join(out, ",")
			}

			if got, want := ids(namedPlaceLayer), "inside,just-outside"; got != want {
				t.Errorf("point layer: got [%s], want [%s]", got, want)
			}

			if got, want := ids(buildingLayer), "inside"; got != want {
				t.Errorf("other layer: got [%s], want [%s]", got, want)
			}
		})
	}
}

// Features come back in a fixed order (FEATCODE descending, then ID) whatever
// order the rows were stored in and the squares were visited in, so label
// collisions are settled the same way every time.
func TestGetRecordsSortsFeatures(t *testing.T) {
	for _, spatial := range []bool{false, true} {
		t.Run(fmt.Sprintf("spatial=%v", spatial), func(t *testing.T) {
			db := newFakeEngine(t, nil)
			db.spatial = spatial
			db.createTable(buildingSD)
			db.createTable(buildingSE)

			db.insertFeature(t, buildingSE, "c", 1, 100, "POINT(10 10)", nil)
			db.insertFeature(t, buildingSD, "a", 1, 100, "POINT(20 20)", nil)
			db.insertFeature(t, buildingSE, "z", 1, 200, "POINT(30 30)", nil)
			db.insertFeature(t, buildingSD, "b", 1, 100, "POINT(40 40)", nil)

			// squares are visited in map order, so repeat to catch any that leaks
			for range 20 {
				records, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}, "se": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
				if err != nil {
					t.Fatal(err)
				}

				got := make([]string, 0, len(records[buildingLayer]))
				for _, r := range records[buildingLayer] {
					got = append(got, r.ID)
				}

				if strings.Join(got, ",") != "z,a,b,c" {
					t.Fatalf("got order [%s], want [z,a,b,c]", strings.Join(got, ","))
				}
			}
		})
	}
}

// Named roads are also fetched from a margin around the tile, for their names;
// unnamed ones are not.
func TestGetRecordsFetchesNamedRoadsWithMargin(t *testing.T) {
	const roadSV = layerRoad + "_sv"

	for _, spatial := range []bool{false, true} {
		t.Run(fmt.Sprintf("spatial=%v", spatial), func(t *testing.T) {
			db := newFakeEngine(t, nil)
			db.spatial = spatial
			db.createTable(roadSV)

			db.insert(t, roadSV, "inside", 0, "LINESTRING(10 10,20 20)", nil)
			db.insert(t, roadSV, "named-just-outside", 0, "LINESTRING(150 10,160 20)", nil)
			db.insert(t, roadSV, "unnamed-just-outside", 0, "LINESTRING(150 30,160 40)", nil)
			db.insert(t, roadSV, "named-beyond-margin", 0, "LINESTRING(1000 10,1010 20)", nil)
			db.db.MustExec("UPDATE "+roadSV+" SET distname = ? WHERE id IN ('named-just-outside', 'named-beyond-margin')", "Mill Lane")

			// 1 metre per pixel: the road-name margin is labelMarginPixels metres
			records, err := getRecords(db, basemap.District, map[string][]int{"sv": {0}}, tileGeom(t), []string{layerRoad}, 1, false)
			if err != nil {
				t.Fatal(err)
			}

			ids := make([]string, 0, len(records[layerRoad]))
			for _, r := range records[layerRoad] {
				ids = append(ids, r.ID)
			}
			sort.Strings(ids)

			if got, want := strings.Join(ids, ","), "inside,named-just-outside"; got != want {
				t.Errorf("got [%s], want [%s]", got, want)
			}
		})
	}
}

// A profile reads another product's layers under its prefix, by District's
// layer names, and styles its features by District's codes.
func TestGetRecordsReadsProfile(t *testing.T) {
	db := newFakeEngine(t, nil)
	db.createTable("other_" + buildingSD)
	db.insertFeature(t, "other_"+buildingSD, "a", 1, 15014, inViewSquare, nil)

	profile := basemap.Profile{
		Prefix:    "other_",
		Layers:    []string{buildingLayer},
		Available: []string{buildingLayer},
		StyleCode: func(layer string, code int) int {
			if layer != buildingLayer {
				t.Errorf("styled a feature of %s", layer)
			}

			return code + 10000
		},
	}

	records, err := getRecords(db, profile, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer}, 1, false)
	if err != nil {
		t.Fatal(err)
	}

	got := records[buildingLayer]
	if len(got) != 1 || got[0].ID != "a" || got[0].FEATCODE != 25014 {
		t.Fatalf("records %+v, want building a with District's code 25014", got)
	}

	// District's own tables are not read
	if _, err := getRecords(db, basemap.District, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer}, 1, false); err == nil {
		t.Error("District read the other product's table")
	}
}
