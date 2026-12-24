package database

import (
	"fmt"

	"github.com/jmoiron/sqlx"
)

// SRID is the spatial reference system the importer tags geometries with:
// EPSG:27700, OSGB 1936 / British National Grid. It must match the importer.
const SRID = 27700

type StorageEngine interface {
	Connect() error
	Stop()
	GetGeomFn() string

	// GetWKBFn is the SQL function giving a geometry as WKB, which is read
	// much faster than WKT.
	GetWKBFn() string
	GetDB(layerType string) *sqlx.DB
	GetTableName(layerName, square string) string

	// BoxFilter returns a WHERE condition, written with "?" placeholders, and
	// its arguments, selecting rows whose ogc_geom bounding box intersects the
	// given box (British National Grid metres) via the spatial index. ok is
	// false when the engine or the loaded schema cannot do this; callers then
	// fall back to filtering by GRIDREF.
	BoxFilter(minX, minY, maxX, maxY float64) (cond string, args []any, ok bool)
}

// boxWKT returns the box as a closed WKT polygon.
func boxWKT(minX, minY, maxX, maxY float64) string {
	return fmt.Sprintf("POLYGON((%[1]v %[2]v,%[3]v %[2]v,%[3]v %[4]v,%[1]v %[4]v,%[1]v %[2]v))", minX, minY, maxX, maxY)
}

type Config struct {
	Engine        string
	Host          string
	Port          string
	User          string
	Pass          string
	Schema        string
	StorageFolder string
	Timeout       int

	// SpatialLayers are the layer databases whose tables must all be
	// spatially indexed for tiles to be filtered by the index (see
	// detectSpatialSchema): every basemap's layers. Empty means District's
	// (LayerTypes).
	SpatialLayers []string
}

// spatialLayers is the layers the spatial index check covers.
func (c Config) spatialLayers() []string {
	if len(c.SpatialLayers) == 0 {
		return LayerTypes
	}

	return c.SpatialLayers
}

func (c Config) String() string {
	return fmt.Sprintf("\tEngine: %v\n\t"+
		"\tHost: %v\n\t"+
		"\tPort: %v\n\t"+
		"\tUser: %v\n\t"+
		"\tPass: %v\n\t"+
		"\tSchema: %v\n\t"+
		"\tTimeout: %v",
		c.Engine,
		c.Host,
		c.Port,
		c.User,
		c.Pass,
		c.Schema,
		c.Timeout,
	)
}

var LayerTypes = []string{
	"administrative_boundary",
	"building",
	"electricity_transmission_line",
	"foreshore",
	"functional_site",
	"glasshouse",
	"motorway_junction",
	"named_place",
	"ornament",
	"railway_station",
	"railway_track",
	"railway_tunnel",
	"road",
	"road_tunnel",
	"roundabout",
	"spot_height",
	"surface_water_area",
	"surface_water_line",
	"tidal_boundary",
	"tidal_water",
	"woodland",
}
