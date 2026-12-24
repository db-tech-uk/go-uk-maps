package database

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/jmoiron/sqlx"
	"github.com/mattn/go-sqlite3"
)

var (
	driverConns = map[string]*sqlite3.SQLiteConn{}
)

type SQLite struct {
	config Config
	dbs    map[string]*sqlx.DB
}

func (e *SQLite) Connect() error {
	logger.Log(
		logger.LVL_APP,
		"Connecting databases\n",
	)

	sql.Register(
		"sqlite3_with_spatialite",
		&sqlite3.SQLiteDriver{
			Extensions: []string{"mod_spatialite"},
		},
	)

	e.dbs = make(map[string]*sqlx.DB)

	for _, layerType := range LayerTypes {
		dbFilePath := fmt.Sprintf("%v/%v.db", e.config.StorageFolder, layerType)
		if _, err := os.Stat(dbFilePath); errors.Is(err, os.ErrNotExist) {
			return err
		}

		db, err := sqlx.Connect("sqlite3_with_spatialite", dbFilePath)
		if err != nil {
			panic(err)
		}
		e.dbs[layerType] = db
	}

	// other products' layers, such as boundaryline_county.db, as imported
	others, err := filepath.Glob(filepath.Join(e.config.StorageFolder, "*.db"))
	if err != nil {
		return err
	}

	for _, path := range others {
		layer := strings.TrimSuffix(filepath.Base(path), ".db")
		if _, open := e.dbs[layer]; open {
			continue
		}

		db, err := sqlx.Connect("sqlite3_with_spatialite", path)
		if err != nil {
			return fmt.Errorf("opening %v: %w", path, err)
		}

		e.dbs[layer] = db
	}

	logger.Log(
		logger.LVL_DEBUG,
		"Connected\n",
	)

	return nil
}

func (e SQLite) Stop() {
	for layerType, db := range e.dbs {
		// Delete the driver conn
		delete(driverConns, layerType)

		// Close the database
		db.Close()
	}
}

func (e SQLite) GetDB(layerType string) *sqlx.DB {
	return e.dbs[layerType]
}

func (e SQLite) GetTableName(layerName, square string) string {
	return square
}

func (e SQLite) GetGeomFn() string {
	return "AsWKT"
}

// GetWKBFn is the SQL function giving a geometry as WKB.
func (e SQLite) GetWKBFn() string {
	return "AsBinary"
}

// BoxFilter is not supported: the importer does not create SpatiaLite spatial
// indexes, so SQLite tiles keep filtering by GRIDREF.
func (e SQLite) BoxFilter(_, _, _, _ float64) (string, []any, bool) {
	return "", nil, false
}
