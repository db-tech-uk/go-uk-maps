package api

import (
	"fmt"
	"net/http"

	"github.com/db-tech-uk/go-logger/logger"

	"go-uk-maps/database"
	"go-uk-maps/httpserver"
	"go-uk-maps/labelblocks"
	"go-uk-maps/sources"
)

var (
	HttpPort    string = "8080"
	db          database.StorageEngine
	labelBlocks *labelblocks.Service
	registry    *sources.Registry
)

// Start serves the map sources defs, which must have been checked (see
// sources.Load and sources.Default).
func Start(dbcn database.StorageEngine, defs []sources.Def) error {
	// Assign db to local var
	db = dbcn
	labelBlocks = labelblocks.New(db)

	reg, err := sources.NewRegistry(defs, buildSource)
	if err != nil {
		return err
	}

	registry = reg

	for _, d := range defs {
		logger.Log(logger.LVL_APP, fmt.Sprintf("map source %q: %s %s, zoom %s, version %d", d.ID, d.Role, d.Kind, d.Zoom, d.Version))
	}

	// Whats happening?
	logger.Log(
		logger.LVL_APP,
		"starting api",
	)

	// Apache style logging
	loggingHandler := httpserver.NewLoggingHandler(getMux())

	// Start http
	httpserver.Start(HttpPort, loggingHandler)

	return nil
}

func Stop() {
	// Whats happening?
	logger.Log(
		logger.LVL_APP,
		"shutting down api",
	)

	// Stop http
	httpserver.Stop()
}

func getMux() *http.ServeMux {
	// Set up http handler
	mux := http.NewServeMux()

	// Favicon
	mux.Handle("/favicon.ico", http.HandlerFunc(faviconHandler))
	mux.Handle("/", http.HandlerFunc(tileHandler))

	// The map sources, for viewers to build their layer menus from
	mux.Handle("GET /sources", http.HandlerFunc(sourcesHandler))

	// A source's Web Mercator tiles: /tiles/{source}/{z}/{x}/{y}.png and @2x.png
	mux.Handle("GET /tiles/{source}/{z}/{x}/{y}", http.HandlerFunc(sourceTileHandler))

	// Web Mercator tiles for web maps: /{z}/{x}/{y}.png and /{z}/{x}/{y}@2x.png,
	// the district source
	mux.Handle("GET /{z}/{x}/{y}", http.HandlerFunc(webTileHandler))

	return mux
}
