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
var errZoomNotServed = sources.ErrZoomNotServed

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

	// the source that draws this zoom: a blend's part, or the source itself
	served, ok := registry.Resolve(id, tile.Z)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	serveTile(w, r, def, served, tile)
}

// renderVersion names how this server draws tiles. Change it whenever a
// change to the drawing code changes what tiles look like, so browsers holding
// tiles drawn before fetch them again. (A source's own changes are named by its
// version, and label changes by labelblocks.Version.)
const renderVersion = "1"

// tileETag names a tile of source asked as drawn now by source served, a
// blend's part or asked itself: it changes when the server's drawing, the
// stored labels' decisions or either source's version change. It is weak,
// since the same tile is not promised to be byte for byte the same.
func tileETag(asked, served sources.Def, tile webtile.Tile) string {
	via := ""
	if asked.ID != served.ID {
		via = fmt.Sprintf("%s.%d/", asked.ID, asked.Version)
	}

	return fmt.Sprintf(`W/"%s.%s.%s%s.%d.%d.%d.%d.%d"`,
		renderVersion, labelblocks.Version, via, served.ID, served.Version, tile.Z, tile.X, tile.Y, tile.Scale)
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

// serveTile writes a tile of source asked, drawn by source served, drawing it
// only when the client does not already hold it.
func serveTile(w http.ResponseWriter, r *http.Request, asked, served sources.Def, tile webtile.Tile) {
	etag := tileETag(asked, served, tile)

	// browsers check back each time, cheaply: an unchanged tile is not drawn
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")

	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	img, err := registry.Draw(served.ID, tile)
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
