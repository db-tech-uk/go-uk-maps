package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/db-tech-uk/go-logger/logger"

	"go-uk-maps/basemap"
	"go-uk-maps/overlay"
	"go-uk-maps/sources"
	"go-uk-maps/zoomstack"
)

// buildSource makes a source's drawing function: a basemap drawn by the
// District renderer (District, OpenMap Local) or Zoomstack's, or a vector
// overlay product.
func buildSource(d sources.Def) (sources.DrawFunc, error) {
	if profile, ok := basemap.Profiles[d.Product]; ok {
		return drawBasemap(profile, labelsFor(profile)), nil
	}

	if d.Product == sources.ProductZoomstack {
		r, err := zoomstack.New(db)
		if err != nil {
			return nil, err
		}

		return r.Draw, nil
	}

	return buildOverlay(d)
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
