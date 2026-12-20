package layerdata

import (
	"database/sql"
	"fmt"
	"reflect"
	"sort"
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

// labelMarginMetres is how far beyond the tile point features are fetched.
//
// Labels, dots and icons are drawn centred on their point and can run past the
// tile edge. If a tile only fetched points inside itself, a label whose point is
// in one tile would be cut off at the edge and its neighbour would draw none of
// it. Fetching a margin lets both tiles draw the same label at the same map
// position, each painting its own part. Label sizes scale with zoom exactly as
// metres-per-pixel shrinks (both by Zoom), so a label's ground size is fixed and
// the margin can be in metres. The largest place names (16px at zoom 1, about
// 10m per pixel) are well under 1km from centre to edge; the rest of the margin
// lets neighbouring tiles see mostly the same nearby labels, so their collision
// decisions agree.
const labelMarginMetres = 2000.0

// pointLayers hold point features drawn as labels, dots or icons.
var pointLayers = map[string]bool{
	layerFunctionalSite:   true,
	layerMotorwayJunction: true,
	layerNamedPlace:       true,
	layerRailwayStation:   true,
	layerRoundabout:       true,
	layerSpotHeight:       true,
}

// fetchArea is the box a layer is fetched for, with the grid squares it
// touches and the engine's filter for it.
type fetchArea struct {
	geom    *geos.Geom
	squares map[string][]int
	boxCond string
	boxArgs []any
	useBox  bool
}

func newFetchArea(db database.StorageEngine, g *geos.Geom, squares map[string][]int) fetchArea {
	box := g.Bounds()

	// Prefer the spatial index: fetch only rows whose bounding box meets the
	// area, rather than every row in each 10km sub-square it touches.
	cond, args, ok := db.BoxFilter(box.MinX, box.MinY, box.MaxX, box.MaxY)

	return fetchArea{geom: g, squares: squares, boxCond: cond, boxArgs: args, useBox: ok}
}

// expandedArea is the tile grown by labelMarginMetres on every side.
func expandedArea(db database.StorageEngine, tile *geos.Geom) fetchArea {
	b := tile.Bounds()
	grown := geos.NewBox2D(b.MinX-labelMarginMetres, b.MinY-labelMarginMetres, b.MaxX+labelMarginMetres, b.MaxY+labelMarginMetres)

	return newFetchArea(
		db,
		geos.NewGeomFromBounds(grown.MinX, grown.MinY, grown.MaxX, grown.MaxY),
		nationalgrid.GetSubSquares(grown),
	)
}

func getRecords(db database.StorageEngine, subSquaresMap map[string][]int, targetTileGeom *geos.Geom, layersToLoad []string) (map[string][]LayerData, error) {
	records := make(map[string][]LayerData)

	tileArea := newFetchArea(db, targetTileGeom, subSquaresMap)
	var pointArea *fetchArea

	for _, layerName := range layersToLoad {
		area := tileArea
		if pointLayers[layerName] {
			if pointArea == nil {
				a := expandedArea(db, targetTileGeom)
				pointArea = &a
			}
			area = *pointArea
		}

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

		for square, subSquares := range area.squares {
			var where string
			var args []any

			if area.useBox {
				where = "WHERE " + area.boxCond
				args = area.boxArgs
			} else {
				where = gridRefWhere(subSquares)
			}

			conn := db.GetDB(layerName)
			q := conn.Rebind(fmt.Sprintf("SELECT %s FROM %s %s %s", fields, db.GetTableName(layerName, square), where, orderBy))

			logger.Log(
				logger.LVL_INTERNAL,
				fmt.Sprintf("sql %+v %v\n", q, args),
			)

			squareItems, err := queryLayerSquare(conn, layerName, q, args, area.geom)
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

		sortFeatures(items)
		records[layerName] = items
	}

	logger.Log(
		logger.LVL_INTERNAL,
		fmt.Sprintf("finished loading records %v\n", len(records)),
	)

	return records, nil
}

// sortFeatures puts a layer's features in a fixed order: FEATCODE descending,
// as the queries ask for, then ID. Rows arrive in no fixed order within a
// FEATCODE, and squares are visited in map order; label collisions are settled
// first come, first served, so without a fixed order neighbouring tiles (or the
// same tile twice) could keep different labels where they overlap.
func sortFeatures(items []LayerData) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].FEATCODE != items[j].FEATCODE {
			return items[i].FEATCODE > items[j].FEATCODE
		}

		return items[i].ID < items[j].ID
	})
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
	case layerAdministrativeBoundary,
		layerBuilding,
		layerElectricityTransmissionLine,
		layerForeshore,
		layerGlasshouse,
		layerOrnament,
		layerRailwayTunnel,
		layerRoadTunnel,
		layerSurfaceWaterArea,
		layerSurfaceWaterLine,
		layerTidalWater,
		layerWoodland:
		fields = fmt.Sprintf("id, featcode, %s(ogc_geom) AS wkt", geomFn)

	case layerRailwayTrack,
		layerRoundabout,
		layerTidalBoundary:
		fields = fmt.Sprintf("id, classifica, featcode, %s(ogc_geom) AS wkt", geomFn)

	case layerFunctionalSite,
		layerRailwayStation:
		fields = fmt.Sprintf("id, distname, classifica, featcode, %s(ogc_geom) AS wkt", geomFn)

	case layerMotorwayJunction:
		fields = fmt.Sprintf("id, junctnum, featcode, %s(ogc_geom) AS wkt", geomFn)

	case layerNamedPlace:
		fields = fmt.Sprintf("id, distname, htmlname, classifica, fontheight, orientatio, featcode, %s(ogc_geom) AS wkt", geomFn)
		// orderBy = "ORDER BY FIELD(fontheight, 'Large', 'Medium', 'Small')"

	case layerRoad:
		fields = fmt.Sprintf("id, distname, roadnumber, classifica, drawlevel, override, featcode, %s(ogc_geom) AS wkt", geomFn)

	case layerSpotHeight:
		fields = fmt.Sprintf("id, height, featcode, %s(ogc_geom) AS wkt", geomFn)

	default:
		fields = "*"
	}

	orderBy = "ORDER BY FEATCODE DESC"

	return fields, orderBy
}
