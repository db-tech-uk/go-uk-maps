package database

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

// The engines name an overlay product's tables as they name District's, so
// its prefixed layers are read without change.
func TestOverlayTableNames(t *testing.T) {
	const layer = "boundaryline_district_borough_unitary_ward"

	for name, tt := range map[string]struct {
		e    StorageEngine
		want string
	}{
		"mysql":  {&MySQL{}, layer + ".sd"},
		"pgsql":  {&PgSQL{}, layer + ".sd"},
		"sqlite": {&SQLite{}, "sd"}, // a database file per layer
	} {
		if got := tt.e.GetTableName(layer, "sd"); got != tt.want {
			t.Errorf("%s: %s, want %s", name, got, tt.want)
		}
	}
}

// The SQLite engine opens other products' layer files, beside District's.
func TestSQLiteOpensOverlayLayers(t *testing.T) {
	dir := t.TempDir()

	for _, layer := range append(append([]string{}, LayerTypes...), "boundaryline_county", "openrivers_watercourse_link") {
		db, err := sqlx.Open("sqlite3", filepath.Join(dir, layer+".db"))
		if err != nil {
			t.Fatal(err)
		}

		db.MustExec("CREATE TABLE sd (id TEXT)")
		db.MustExec("INSERT INTO sd VALUES ('" + layer + "')")
		db.Close()
	}

	// a file that is not a layer database is not opened
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	e := &SQLite{config: Config{StorageFolder: dir}}
	if err := e.Connect(); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()

	for _, layer := range []string{"boundaryline_county", "openrivers_watercourse_link", "road"} {
		db := e.GetDB(layer)
		if db == nil {
			t.Fatalf("%s not opened", layer)
		}

		var id string
		if err := db.Get(&id, "SELECT id FROM "+e.GetTableName(layer, "sd")); err != nil || id != layer {
			t.Errorf("%s: read %q, %v", layer, id, err)
		}
	}
}
