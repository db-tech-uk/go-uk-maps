package database

import (
	"fmt"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/jmoiron/sqlx"
)

// Queries counting the layers' ogc_geom columns, and how many of them are not
// declared with SRID (both take SRID, then the layer schemas for IN (?)).
//
// MySQL reports SRS_ID NULL for a column declared without an SRID, which is
// how tables written by an importer predating the spatial index look.
const (
	mysqlSpatialSchemaQuery = `SELECT COUNT(*), COALESCE(SUM(SRS_ID IS NULL OR SRS_ID <> ?), 0)
		FROM information_schema.ST_GEOMETRY_COLUMNS
		WHERE COLUMN_NAME = 'ogc_geom' AND TABLE_SCHEMA IN (?)`

	pgsqlSpatialSchemaQuery = `SELECT COUNT(*), COUNT(*) FILTER (WHERE srid <> ?)
		FROM geometry_columns
		WHERE f_geometry_column = 'ogc_geom' AND f_table_schema IN (?)`
)

// detectSpatialSchema reports whether the ogc_geom column of every table of
// the layers (every basemap's, see Config.SpatialLayers) is
// declared with SRID, which the importer only does together with creating the
// spatial index. Spatial filtering compares ogc_geom against a box tagged with
// SRID, and the database rejects mixing SRIDs, so it is only safe to enable
// when every column matches; otherwise tiles keep using GRIDREF filtering.
func detectSpatialSchema(db *sqlx.DB, engine, query string, layers []string) bool {
	q, args, err := sqlx.In(query, SRID, layers)
	if err != nil {
		logSpatialFallback(engine, fmt.Sprintf("could not build schema check: %v", err))
		return false
	}

	var total, mismatched int
	if err := db.QueryRowx(db.Rebind(q), args...).Scan(&total, &mismatched); err != nil {
		logSpatialFallback(engine, fmt.Sprintf("could not check the schema: %v", err))
		return false
	}

	switch {
	case total == 0:
		logSpatialFallback(engine, "no ogc_geom columns found")
		return false

	case mismatched > 0:
		logSpatialFallback(engine, fmt.Sprintf(
			"%d of %d ogc_geom columns are not SRID %d; re-import the data with an importer that creates the spatial index",
			mismatched, total, SRID,
		))
		return false
	}

	logger.Log(
		logger.LVL_APP,
		fmt.Sprintf("%s: spatial index queries enabled (%d tables, SRID %d)\n", engine, total, SRID),
	)

	return true
}

func logSpatialFallback(engine, reason string) {
	logger.Log(
		logger.LVL_WARN,
		fmt.Sprintf("%s: spatial index queries disabled, filtering tiles by GRIDREF: %s\n", engine, reason),
	)
}
