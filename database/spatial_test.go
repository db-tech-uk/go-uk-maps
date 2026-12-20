package database

import (
	"reflect"
	"testing"
)

func TestBoxWKT(t *testing.T) {
	want := "POLYGON((389121 412615,390321 412615,390321 413815,389121 413815,389121 412615))"
	if got := boxWKT(389121, 412615, 390321, 413815); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBoxFilter(t *testing.T) {
	tests := map[string]struct {
		engine StorageEngine
		cond   string
		args   []any
		ok     bool
	}{
		"mysql spatial": {
			&MySQL{spatial: true},
			"MBRIntersects(ogc_geom, ST_GeomFromText(?, 27700))",
			[]any{"POLYGON((1 2,3 2,3 4,1 4,1 2))"},
			true,
		},
		"mysql old schema": {&MySQL{}, "", nil, false},
		"pgsql spatial": {
			&PgSQL{spatial: true},
			"ogc_geom && ST_MakeEnvelope(?, ?, ?, ?, 27700)",
			[]any{1.0, 2.0, 3.0, 4.0},
			true,
		},
		"pgsql old schema": {&PgSQL{}, "", nil, false},
		"sqlite":           {&SQLite{}, "", nil, false},
	}

	for name, tt := range tests {
		cond, args, ok := tt.engine.BoxFilter(1, 2, 3, 4)
		if cond != tt.cond || ok != tt.ok || !reflect.DeepEqual(args, tt.args) {
			t.Errorf("%s: got (%q, %v, %v), want (%q, %v, %v)", name, cond, args, ok, tt.cond, tt.args, tt.ok)
		}
	}
}
