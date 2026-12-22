package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/http"

	"github.com/db-tech-uk/go-logger/logger"

	"go-uk-maps/sources"
	"go-uk-maps/webtile"
)

// errNotDrawable is returned for a configured source of a kind this server
// cannot draw yet.
var errNotDrawable = errors.New("this server cannot draw the source yet")

// buildSource makes a source's drawing function. Only the District map is
// drawn so far; other sources are listed but cannot be drawn.
func buildSource(d sources.Def) (sources.DrawFunc, error) {
	if d.Kind == sources.Vector && d.Product == sources.ProductDistrict {
		return drawDistrict, nil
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
