package layerdata

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/twpayne/go-geos"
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
	e.db.MustExec(fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s "+
		"(id TEXT, gridref INTEGER, featcode INTEGER, ogc_geom TEXT, "+
		"minx REAL, miny REAL, maxx REAL, maxy REAL)", table))
}

// insert adds a row. The stored bounding box is the geometry's own unless
// bbox overrides it, which lets a test tell which filter selected a row.
func (e fakeEngine) insert(t *testing.T, table, id string, gridRef int, wkt string, bbox *geos.Box2D) {
	t.Helper()

	if bbox == nil {
		bbox = geos.NewBox2DEmpty()
		if g, err := geos.NewGeomFromWKT(wkt); err == nil {
			bbox = g.Bounds()
		}
	}

	e.db.MustExec(
		fmt.Sprintf("INSERT INTO %s VALUES (?, ?, 25014, ?, ?, ?, ?, ?)", table),
		id, gridRef, wkt, bbox.MinX, bbox.MinY, bbox.MaxX, bbox.MaxY,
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

	records, err := getRecords(db, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer})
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

	records, err := getRecords(db, map[string][]int{"sd": {1}, "se": {1}}, tileGeom(t), []string{buildingLayer})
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

	_, err := getRecords(db, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer})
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

	_, err := getRecords(db, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer})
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

	records, err := getRecords(db, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer})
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

	records, err := getRecords(db, map[string][]int{"sd": {1}}, tileGeom(t), []string{buildingLayer})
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

			records, err := getRecords(db, map[string][]int{"sd": {1, 2}, "se": {1}}, tileGeom(t), []string{buildingLayer})
			if err != nil {
				t.Fatal(err)
			}

			if got, want := strings.Join(recordIDs(records), ","), "only-se,shared"; got != want {
				t.Errorf("got [%s], want [%s]", got, want)
			}
		})
	}
}
