package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/http"
	"time"

	"github.com/db-tech-uk/go-logger/logger"

	"go-uk-maps/overlay"
	"go-uk-maps/raster"
	"go-uk-maps/sources"
	"go-uk-maps/webtile"
)

// errNotDrawable is returned for a configured source of a kind this server
// cannot draw yet.
var errNotDrawable = errors.New("this server cannot draw the source yet")

// RasterCacheBytes is the memory raster sources may keep decoded sheets in,
// together.
var RasterCacheBytes int64 = 1 << 30

// rasterCache holds the raster sources' decoded sheets.
var rasterCache *raster.Cache

// buildSource makes a source's drawing function. District and raster sources
// are drawn so far; others are listed but cannot be drawn.
func buildSource(d sources.Def) (sources.DrawFunc, error) {
	switch {
	case d.Kind == sources.Vector && d.Product == sources.ProductDistrict:
		return drawDistrict, nil
	case d.Kind == sources.Raster:
		return buildRaster(d)
	case d.Kind == sources.Vector:
		return buildOverlay(d)
	}

	what := string(d.Kind)
	if d.Product != "" {
		what += " " + d.Product
	}

	logger.Log(logger.LVL_WARN, fmt.Sprintf("map source %q: %s sources cannot be drawn yet", d.ID, what))

	return func(webtile.Tile) (*image.RGBA, error) {
		return nil, fmt.Errorf("%w: %q", errNotDrawable, d.ID)
	}, nil
}

// buildOverlay draws a vector overlay product's layers from the database.
func buildOverlay(d sources.Def) (sources.DrawFunc, error) {
	o, err := overlay.NewSource(db, d.Product, d.Layers)
	if err != nil {
		return nil, err
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("map source %q: %s layers %v", d.ID, d.Product, o.Layers()))

	return o.Draw, nil
}

// buildRaster indexes a raster source's sheets, reporting any it cannot use.
func buildRaster(d sources.Def) (sources.DrawFunc, error) {
	if rasterCache == nil {
		rasterCache = raster.NewCache(RasterCacheBytes)
	}

	start := time.Now()

	idx, skipped, err := raster.BuildIndex(d.Folder)
	for _, e := range skipped {
		logger.Log(logger.LVL_WARN, fmt.Sprintf("map source %q: sheet not used: %v", d.ID, e))
	}

	if err != nil {
		return nil, err
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("map source %q: %d sheets of %g m pixels indexed in %v", d.ID, idx.Sheets(), idx.PixelSize(), time.Since(start).Round(time.Millisecond)))

	var east, north float64
	if d.Offset != nil {
		east, north = d.Offset.East, d.Offset.North
	}

	return raster.NewSource(idx, rasterCache, east, north).Draw, nil
}

// sourcesHandler lists the map sources, GET /sources: for each, what a viewer
// needs to offer it, and nothing about how the server draws it.
func sourcesHandler(w http.ResponseWriter, _ *http.Request) {
	body, err := json.Marshal(registry.Catalogue())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(body)
}
