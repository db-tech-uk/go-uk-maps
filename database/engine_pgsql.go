//nolint:dupl
package database

import (
	"fmt"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

type PgSQL struct {
	config Config
	DB     *sqlx.DB

	// spatial is set at Connect when every layer table has an SRID-tagged,
	// spatially indexed ogc_geom column (see detectSpatialSchema).
	spatial bool
}

func (e *PgSQL) Connect() error {
	logger.Log(
		logger.LVL_APP,
		"Connecting to database\n",
	)

	// Configure DSN
	dsn := fmt.Sprintf("user=%v password=%v host=%v port=%v dbname=%v connect_timeout=%v sslmode=disable",
		e.config.User,
		e.config.Pass,
		e.config.Host,
		e.config.Port,
		e.config.Schema,
		e.config.Timeout,
	)

	// Connect
	db, err := sqlx.Connect("postgres", dsn)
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
	e.spatial = detectSpatialSchema(db, "PgSQL", pgsqlSpatialSchemaQuery, e.config.spatialLayers())

	return nil
}

func (e PgSQL) Stop() {
	e.DB.Close()
}

func (e PgSQL) GetDB(layerType string) *sqlx.DB {
	return e.DB
}

func (e PgSQL) GetTableName(layerName, square string) string {
	return fmt.Sprintf("%s.%s", layerName, square)
}

func (e PgSQL) GetGeomFn() string {
	return "ST_AsText"
}

// GetWKBFn is the SQL function giving a geometry as WKB.
func (e PgSQL) GetWKBFn() string {
	return "ST_AsBinary"
}

// BoxFilter uses the && bounding-box operator, which PostGIS answers from the
// GiST index.
func (e PgSQL) BoxFilter(minX, minY, maxX, maxY float64) (string, []any, bool) {
	if !e.spatial {
		return "", nil, false
	}

	cond := fmt.Sprintf("ogc_geom && ST_MakeEnvelope(?, ?, ?, ?, %d)", SRID)

	return cond, []any{minX, minY, maxX, maxY}, true
}
