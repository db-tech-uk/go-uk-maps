package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go-uk-maps/labelblocks"
	"go-uk-maps/sources"
	"go-uk-maps/webtile"
)

// errZoomNotServed is wrapped by an error for a zoom a source does not serve.
var errZoomNotServed = errors.New("zoom not served")

// sourceTileHandler serves a source's Web Mercator tile,
// /tiles/{source}/{z}/{x}/{y}.png or @2x.png. A zoom the source does not
// serve gets 204 No Content, which web maps draw as nothing, without drawing.
func sourceTileHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("source")

	def, ok := registry.Def(id)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("%w: %q", sources.ErrUnknownSource, id))
		return
	}

	tile, err := webtile.Parse(r.PathValue("z"), r.PathValue("x"), r.PathValue("y"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}

	if !def.Zoom.Has(tile.Z) {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	serveTile(w, r, def, tile)
}

// renderVersion names how this server draws tiles. Change it whenever a
// change to the drawing code changes what tiles look like, so browsers holding
// tiles drawn before fetch them again. (A source's own changes are named by its
// version, and label changes by labelblocks.Version.)
const renderVersion = "1"

// tileETag names a tile as drawn now: it changes when the server's drawing,
// the stored labels' decisions or the source's version change. It is weak,
// since the same tile is not promised to be byte for byte the same.
func tileETag(def sources.Def, tile webtile.Tile) string {
	return fmt.Sprintf(`W/"%s.%s.%s.%d.%d.%d.%d.%d"`,
		renderVersion, labelblocks.Version, def.ID, def.Version, tile.Z, tile.X, tile.Y, tile.Scale)
}

// etagMatches says whether an If-None-Match header names etag, comparing
// weakly as HTTP asks for If-None-Match.
func etagMatches(header, etag string) bool {
	want := strings.TrimPrefix(etag, "W/")

	for _, tag := range strings.Split(header, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == want {
			return true
		}
	}

	return false
}

// serveTile writes a tile of a source, drawing it only when the client does
// not already hold it.
func serveTile(w http.ResponseWriter, r *http.Request, def sources.Def, tile webtile.Tile) {
	etag := tileETag(def, tile)

	// browsers check back each time, cheaply: an unchanged tile is not drawn
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")

	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	img, err := registry.Draw(def.ID, tile)
	if err != nil {
		// an error must not be revalidated as if it were the tile
		w.Header().Del("ETag")

		status := http.StatusInternalServerError
		if errors.Is(err, errBadTile) {
			status = http.StatusBadRequest
		}

		writeError(w, status, err)

		return
	}

	writeImage(w, img, "png", 0)
}
