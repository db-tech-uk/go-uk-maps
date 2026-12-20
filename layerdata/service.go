package layerdata

import (
	"database/sql"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/db-tech-uk/go-utils/sliceutils"
	"github.com/jmoiron/sqlx"
	"github.com/twpayne/go-geos"

	"go-uk-maps/api/types"
	"go-uk-maps/database"
)

var (
	filter    = true
	filterLvl = 0.0001
	reduce    = false
	simplify  = false
	gctx      = geos.NewContext()
)

func GetLayerData(db database.StorageEngine, r types.TileRequest) ([]string, map[string][]LayerData, error) {
	var targetTileGeom *geos.Geom
	var squares map[string][]int
	var layersToLoad []string
	var records map[string][]LayerData

	logger.Log(
		logger.LVL_DEBUG,
		fmt.Sprintf("tileRequest %+v\n", r),
	)

	tileWidth, tileHeight := r.Dims()

	logger.Log(
		logger.LVL_DEBUG,
		fmt.Sprintf("tileWidth %+v\n", tileWidth),
	)

	logger.Log(
		logger.LVL_DEBUG,
		fmt.Sprintf("tileHeight %+v\n", tileHeight),
	)

	if len(r.Layers) == 0 || reflect.DeepEqual(r.Layers, []string{"all"}) {
		layersToLoad = defaultLayers
	} else {
		for _, q := range r.Layers {
			for _, t := range database.LayerTypes {
				if q == t {
					layersToLoad = append(layersToLoad, t)
				}
			}
		}
	}

	logger.Log(
		logger.LVL_DEBUG,
		fmt.Sprintf("layersToLoad %+v\n", layersToLoad),
	)

	envelope := r.Envelope()

	logger.Log(
		logger.LVL_DEBUG,
		fmt.Sprintf("tile envelope %+v\n", envelope),
	)

	// Get the sectors relevant to the requested tile
	squares = nationalgrid.GetSubSquares(envelope)
	logger.Log(
		logger.LVL_DEBUG,
		fmt.Sprintf("squares %+v\n", squares),
	)

	targetTileGeom, err := r.BoundsGeom()
	if err != nil {
		return layersToLoad, records, err
	}

	logger.Log(
		logger.LVL_INTERNAL,
		fmt.Sprintf("targetTileGeom %+v\n", targetTileGeom),
	)

	logger.Log(
		logger.LVL_INTERNAL,
		"getting records ...",
	)

	// Get the records relevant to the squares
	records, err = getRecords(db, squares, targetTileGeom, layersToLoad)
	if err != nil {
		return layersToLoad, records, err
	}

	return layersToLoad, records, nil
}

func getRecords(db database.StorageEngine, subSquaresMap map[string][]int, targetTileGeom *geos.Geom, layersToLoad []string) (map[string][]LayerData, error) {
	records := make(map[string][]LayerData)

	// Prefer the spatial index: fetch only rows whose bounding box meets the
	// tile, rather than every row in each 10km sub-square the tile touches.
	box := targetTileGeom.Bounds()
	boxCond, boxArgs, useBox := db.BoxFilter(box.MinX, box.MinY, box.MaxX, box.MaxY)

	for _, layerName := range layersToLoad {
		items := []LayerData{}

		// The importer stores a feature once per 10km sub-square it touches
		// (and once per 100km square table), so the same feature can come back
		// several times; keep the first copy only.
		seen := make(map[string]struct{})

		logger.Log(
			logger.LVL_INTERNAL,
			fmt.Sprintf("layer %+v\n", layerName),
		)

		fields, orderBy := getDBParams(layerName, db.GetGeomFn())

		for square, subSquares := range subSquaresMap {
			var where string
			var args []any

			if useBox {
				where = "WHERE " + boxCond
				args = boxArgs
			} else {
				where = gridRefWhere(subSquares)
			}

			conn := db.GetDB(layerName)
			q := conn.Rebind(fmt.Sprintf("SELECT %s FROM %s %s %s", fields, db.GetTableName(layerName, square), where, orderBy))

			logger.Log(
				logger.LVL_INTERNAL,
				fmt.Sprintf("sql %+v %v\n", q, args),
			)

			squareItems, err := queryLayerSquare(conn, layerName, q, args, targetTileGeom)
			if err != nil {
				return records, fmt.Errorf("layer %s square %s: %w", layerName, square, err)
			}

			for _, item := range squareItems {
				if _, dup := seen[item.ID]; dup {
					continue
				}
				seen[item.ID] = struct{}{}
				items = append(items, item)
			}
		}

		records[layerName] = items
	}

	logger.Log(
		logger.LVL_INTERNAL,
		fmt.Sprintf("finished loading records %v\n", len(records)),
	)

	return records, nil
}

// gridRefWhere selects the given 10km sub-squares of a 100km square table.
// Used when the engine cannot filter by bounding box.
func gridRefWhere(subSquares []int) string {
	refs := make([]string, len(subSquares))
	for i, subSquare := range subSquares {
		refs[i] = strconv.Itoa(subSquare)
	}

	return "WHERE GRIDREF IN (" + strings.Join(refs, ",") + ")"
}

// queryLayerSquare runs one layer/square query and returns the rows that fall
// within the target tile. Any query, scan or iteration error is returned rather
// than logged and ignored, and rows are closed before returning.
func queryLayerSquare(conn *sqlx.DB, layerName, q string, args []any, targetTileGeom *geos.Geom) ([]LayerData, error) {
	rows, err := conn.Queryx(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []LayerData{}
	targetBounds := targetTileGeom.Bounds()

	for rows.Next() {
		// fresh struct per row so no field can carry over from the previous row
		var l LayerData

		if err := rows.StructScan(&l); err != nil {
			return nil, err
		}

		if filter {
			polyGeom, err := geos.NewGeomFromWKT(l.WKT.String)
			if err != nil {
				return nil, fmt.Errorf("id %s: %w", l.ID, err)
			}
			polyEnv := polyGeom.Bounds()

			if !isInView(polyEnv, targetBounds) {
				continue
			}

			if simplify && sliceutils.ContainsString(layersToSimplify, layerName) {
				l.WKT = simplifyGeom(polyGeom, filterLvl)
			}

			if reduce {
				l.WKT = reducePoly(polyGeom, targetTileGeom)
			}
		}

		items = append(items, l)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

// is the geometry fully or partially in view?
func isInView(item *geos.Box2D, target *geos.Box2D) bool {
	intersects := item.Intersects(target)
	within := item.Contains(target)

	return intersects || within
}

func simplifyGeom(polyGeom *geos.Geom, lvl float64) sql.NullString {
	newGeom := polyGeom.Simplify(lvl)
	wkt := newGeom.ToWKT()

	return sql.NullString{
		String: wkt,
		Valid:  true,
	}
}

func reducePoly(polyEnv *geos.Geom, tilePolyGeom *geos.Geom) sql.NullString {
	newGeom := tilePolyGeom.Intersection(polyEnv)
	wkt := newGeom.ToWKT()

	return sql.NullString{
		String: wkt,
		Valid:  true,
	}
}

func getDBParams(layerType, geomFn string) (string, string) {
	var fields, orderBy string

	switch layerType {
	case "administrative_boundary",
		"building",
		"electricity_transmission_line",
		"foreshore",
		"glasshouse",
		"ornament",
		"railway_tunnel",
		"road_tunnel",
		"surface_water_area",
		"surface_water_line",
		"tidal_water",
		"woodland":
		fields = fmt.Sprintf("id, featcode, %s(ogc_geom) AS wkt", geomFn)

	case "railway_track",
		"roundabout",
		"tidal_boundary":
		fields = fmt.Sprintf("id, classifica, featcode, %s(ogc_geom) AS wkt", geomFn)

	case "functional_site",
		"railway_station":
		fields = fmt.Sprintf("id, distname, classifica, featcode, %s(ogc_geom) AS wkt", geomFn)

	case "motorway_junction":
		fields = fmt.Sprintf("id, junctnum, featcode, %s(ogc_geom) AS wkt", geomFn)

	case "named_place":
		fields = fmt.Sprintf("id, distname, htmlname, classifica, fontheight, orientatio, featcode, %s(ogc_geom) AS wkt", geomFn)
		// orderBy = "ORDER BY FIELD(fontheight, 'Large', 'Medium', 'Small')"

	case "road":
		fields = fmt.Sprintf("id, distname, roadnumber, classifica, drawlevel, override, featcode, %s(ogc_geom) AS wkt", geomFn)

	case "spot_height":
		fields = fmt.Sprintf("id, height, featcode, %s(ogc_geom) AS wkt", geomFn)

	default:
		fields = "*"
	}

	orderBy = "ORDER BY FEATCODE DESC"

	return fields, orderBy
}
