package layerdata

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/twpayne/go-geos"
)

// fakeEngine is an in-memory SQLite StorageEngine. With an empty geometry
// function the generated "(ogc_geom) AS wkt" just selects the column, so the
// test tables store plain WKT text.
type fakeEngine struct {
	db *sqlx.DB
}

func (e fakeEngine) Connect() error                       { return nil }
func (e fakeEngine) Stop()                                { e.db.Close() }
func (e fakeEngine) GetGeomFn() string                    { return "" }
func (e fakeEngine) GetDB(string) *sqlx.DB                { return e.db }
func (e fakeEngine) GetTableName(layer, sq string) string { return layer + "_" + sq }

const (
	// buildingLayer is the layer every test reads; buildingSD and buildingSE
	// are its tables for grid squares "sd" and "se" (fakeEngine.GetTableName
	// joins layer and square with "_").
	buildingLayer = "building"
	buildingSD    = buildingLayer + "_sd"
	buildingSE    = buildingLayer + "_se"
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

	for table, data := range rows {
		db.MustExec(fmt.Sprintf("CREATE TABLE %s (id TEXT, gridref INTEGER, featcode INTEGER, ogc_geom TEXT)", table))
		for _, r := range data {
			db.MustExec(fmt.Sprintf("INSERT INTO %s VALUES (?, 1, 25014, ?)", table), r[0], r[1])
		}
	}

	return fakeEngine{db: db}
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
			{"in", "POLYGON((10 10,20 10,20 20,10 20,10 10))"},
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
