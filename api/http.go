package api

import (
	"net/http"

	"github.com/db-tech-uk/go-logger/logger"

	"go-uk-maps/database"
	"go-uk-maps/httpserver"
	"go-uk-maps/labelblocks"
)

var (
	HttpPort    string = "8080"
	db          database.StorageEngine
	labelBlocks *labelblocks.Service
)

func Start(dbcn database.StorageEngine) {
	// Assign db to local var
	db = dbcn
	labelBlocks = labelblocks.New(db)

	// Whats happening?
	logger.Log(
		logger.LVL_APP,
		"starting api",
	)

	// Apache style logging
	loggingHandler := httpserver.NewLoggingHandler(getMux())

	// Start http
	httpserver.Start(HttpPort, loggingHandler)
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

	// Web Mercator tiles for web maps: /{z}/{x}/{y}.png and /{z}/{x}/{y}@2x.png
	mux.Handle("GET /{z}/{x}/{y}", http.HandlerFunc(webTileHandler))

	return mux
}
