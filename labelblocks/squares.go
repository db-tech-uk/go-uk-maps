package labelblocks

import (
	"context"
	"strings"

	"github.com/db-tech-uk/go-nationalgrid"

	"go-uk-maps/basemap"
	"go-uk-maps/database"
)

// DataSquares returns a filter including only areas that meet a 100km
// National Grid square with the basemap's map data (a road table), so
// prewarming the whole grid skips the open sea. It returns nil, including
// everything, if the squares cannot be listed.
func DataSquares(db database.StorageEngine, profile basemap.Profile) func(minE, minN, maxE, maxN float64) bool {
	return DataSquaresIn(db, profile.Table(basemap.LayerRoad))
}

// DataSquaresIn returns a filter including only areas that meet a 100km
// National Grid square with a table in the layer database schema, or nil if
// the squares cannot be listed.
func DataSquaresIn(db database.StorageEngine, schema string) func(minE, minN, maxE, maxN float64) bool {
	m, ok := db.(*database.MySQL)
	if !ok || m.DB == nil {
		return nil
	}

	var tables []string
	if err := m.DB.SelectContext(context.Background(), &tables,
		"SELECT table_name FROM information_schema.tables WHERE table_schema = ?", schema); err != nil || len(tables) == 0 {
		return nil
	}

	type box struct{ minE, minN, maxE, maxN float64 }
	var squares []box

	for _, t := range tables {
		xy, ok := nationalgrid.NationalGridSquares[strings.ToUpper(t)]
		if !ok || len(xy) < 2 {
			continue
		}
		e, n := xy[0]*nationalgrid.SquareSize, xy[1]*nationalgrid.SquareSize
		squares = append(squares, box{e, n, e + nationalgrid.SquareSize, n + nationalgrid.SquareSize})
	}

	return func(minE, minN, maxE, maxN float64) bool {
		for _, s := range squares {
			if minE < s.maxE && maxE > s.minE && minN < s.maxN && maxN > s.minN {
				return true
			}
		}

		return false
	}
}
