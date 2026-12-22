package layerdata

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/twpayne/go-geos"
)

// riversLayer is Open Rivers' layer, as the importer names it.
const riversLayer = "openrivers_watercourse_link"

// overlayTables makes tables shaped as the importer makes them for an
// overlay layer: no FEATCODE, and its own columns.
func overlayTables(t *testing.T, layer string, squares ...string) fakeEngine {
	t.Helper()

	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	e := fakeEngine{db: db, spatial: true}

	for _, sq := range squares {
		db.MustExec(fmt.Sprintf("CREATE TABLE %s (id TEXT, gridref INTEGER, ogc_geom TEXT, form TEXT, fictitious TEXT, "+
			"minx REAL, miny REAL, maxx REAL, maxy REAL)", e.GetTableName(layer, sq)))
	}

	return e
}

func (e fakeEngine) addRiver(t *testing.T, square, id, wkt, form string) {
	t.Helper()

	g, err := geos.NewGeomFromWKT(wkt)
	if err != nil {
		t.Fatal(err)
	}

	b := g.Bounds()
	e.db.MustExec(fmt.Sprintf("INSERT INTO %s VALUES (?, -1, ?, ?, 'false', ?, ?, ?, ?)", e.GetTableName(riversLayer, square)),
		id, wkt, form, b.MinX, b.MinY, b.MaxX, b.MaxY)
}

// The importer's prefixed layers are read like District's: a feature stored
// in two squares comes back once, with its own columns, in the database's
// order since overlay layers have no FEATCODE to sort by.
func TestGetOverlayLayer(t *testing.T) {
	e := overlayTables(t, riversLayer, "sd", "se")

	// a link crossing from SD (eastings to 400 km) into SE, and one in SD
	crossing := "LINESTRING(399000 410000, 401000 410000)"
	e.addRiver(t, "sd", "a", crossing, "tidalRiver")
	e.addRiver(t, "se", "a", crossing, "tidalRiver")
	e.addRiver(t, "sd", "b", "LINESTRING(399000 411000, 399500 411000)", "inlandRiver")
	e.addRiver(t, "sd", "far", "LINESTRING(350000 450000, 351000 450000)", "canal")

	got, err := GetOverlayLayer(e, riversLayer, []string{"form", "fictitious"}, 398000, 409000, 402000, 412000)
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 0, len(got))
	for _, f := range got {
		ids = append(ids, f.ID+":"+f.FORM.String+":"+f.FICTITIOUS.String)
	}

	joined := strings.Join(ids, ",")
	if strings.Count(joined, "a:") != 1 || !strings.Contains(joined, "a:tidalRiver:false") || !strings.Contains(joined, "b:inlandRiver") || strings.Contains(joined, "far") {
		t.Errorf("features %s, want a once and b, with their columns, and not the far one", joined)
	}
}

func TestGetOverlayLayerMissingTable(t *testing.T) {
	e := overlayTables(t, "boundaryline_county", "sd")

	// the box reaches square SE, whose table is missing
	if _, err := GetOverlayLayer(e, "boundaryline_county", nil, 399000, 409000, 401000, 411000); err == nil || !strings.Contains(err.Error(), "boundaryline_county") {
		t.Errorf("error %v, want one naming the layer", err)
	}
}
