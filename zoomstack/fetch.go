package zoomstack

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/twpayne/go-geos"
)

// labelledRoads limits a road fetch to roads with a name or number, the only
// ones a label is laid along.
const labelledRoads = " AND ((name IS NOT NULL AND name <> '') OR (number IS NOT NULL AND number <> ''))"

// row is a fetched feature's id, columns and geometry (WKB).
type row struct {
	ID     string         `db:"id"`
	TYPE   sql.NullString `db:"type"`
	LEVEL  sql.NullInt64  `db:"level"`
	NAME   sql.NullString `db:"name"`
	NAME1  sql.NullString `db:"name1"`
	NUMBER sql.NullString `db:"number"`
	HEIGHT sql.NullString `db:"height"`
	WKB    []byte         `db:"wkb"`
}

// query reads an imported layer's rows whose bounding boxes meet box
// (National Grid metres), through the spatial index, each feature once:
// its id, columns and geometry, parsed in ctx. extra is added to the WHERE
// condition.
func (r *Renderer) query(ctx *geos.Context, layer string, columns []string, box [4]float64, extra string) ([]row, []*geos.Geom, error) {
	fields := "id, "
	for _, c := range columns {
		fields += c + ", "
	}

	fields += r.db.GetWKBFn() + "(ogc_geom) AS wkb"

	cond, args, spatial := r.db.BoxFilter(box[0], box[1], box[2], box[3])
	squares := nationalgrid.GetSubSquares(geos.NewBox2D(box[0], box[1], box[2], box[3]))
	seen := map[string]bool{}

	var (
		rows  []row
		geoms []*geos.Geom
	)

	for square, subs := range squares {
		where := cond
		if !spatial {
			// pieces kept per whole square (GRIDREF -1), and per sub-square
			refs := []string{"-1"}
			for _, s := range subs {
				refs = append(refs, strconv.Itoa(s))
			}

			where = "GRIDREF IN (" + strings.Join(refs, ",") + ")"
		}

		conn := r.db.GetDB(layer)
		q := conn.Rebind(fmt.Sprintf("SELECT %s FROM %s WHERE %s%s", fields, r.db.GetTableName(layer, square), where, extra))

		res, err := conn.Queryx(q, args...)
		if err != nil {
			return nil, nil, fmt.Errorf("%s square %s: %w", layer, square, err)
		}

		for res.Next() {
			var rw row
			if err := res.StructScan(&rw); err != nil {
				res.Close()

				return nil, nil, err
			}

			if seen[rw.ID] {
				continue
			}

			seen[rw.ID] = true

			g, err := ctx.NewGeomFromWKB(rw.WKB)
			if err != nil {
				res.Close()

				return nil, nil, fmt.Errorf("%s feature %s: %w", layer, rw.ID, err)
			}

			rw.WKB = nil // parsed: not kept twice
			rows = append(rows, rw)
			geoms = append(geoms, g)
		}

		err = res.Err()
		res.Close()

		if err != nil {
			return nil, nil, err
		}
	}

	return rows, geoms, nil
}
