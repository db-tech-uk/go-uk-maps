//nolint:dupl
package database

import (
	"fmt"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/jmoiron/sqlx"
)

type MySQL struct {
	config Config
	DB     *sqlx.DB

	// spatial is set at Connect when every layer table has an SRID-tagged,
	// spatially indexed ogc_geom column (see detectSpatialSchema).
	spatial bool
}

func (e *MySQL) Connect() error {
	logger.Log(
		logger.LVL_APP,
		"Connecting to database\n",
	)

	// Configure DSN
	dsn := fmt.Sprintf("%v:%v@tcp(%v:%v)/%v?timeout=%vs",
		e.config.User,
		e.config.Pass,
		e.config.Host,
		e.config.Port,
		e.config.Schema,
		e.config.Timeout,
	)

	// Connect
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		return err
	}

	logger.Log(
		logger.LVL_DEBUG,
		"Connected\n",
	)

	// See "Important settings" section.
	db.SetConnMaxLifetime(time.Minute * 3)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)

	// Attach
	e.DB = db
	e.spatial = detectSpatialSchema(db, "MySQL", mysqlSpatialSchemaQuery, e.config.spatialLayers())

	return nil
}

func (e MySQL) Stop() {
	e.DB.Close()
}

func (e MySQL) GetDB(layerType string) *sqlx.DB {
	return e.DB
}

func (e MySQL) GetTableName(layerName, square string) string {
	return fmt.Sprintf("%s.%s", layerName, square)
}

func (e MySQL) GetGeomFn() string {
	return "ST_AsWKT"
}

// GetWKBFn is the SQL function giving a geometry as WKB.
func (e MySQL) GetWKBFn() string {
	return "ST_AsWKB"
}

// BoxFilter uses MBRIntersects, which MySQL answers from the SPATIAL index.
func (e MySQL) BoxFilter(minX, minY, maxX, maxY float64) (string, []any, bool) {
	if !e.spatial {
		return "", nil, false
	}

	cond := fmt.Sprintf("MBRIntersects(ogc_geom, ST_GeomFromText(?, %d))", SRID)

	return cond, []any{boxWKT(minX, minY, maxX, maxY)}, true
}
