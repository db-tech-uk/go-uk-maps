package api

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"net/http"

	"github.com/db-tech-uk/go-nationalgrid"

	"go-uk-maps/api/types"
	"go-uk-maps/webtile"
)

// webTileHandler serves a Web Mercator tile, /{z}/{x}/{y}.png or
// /{z}/{x}/{y}@2x.png, for web maps (see package webtile).
func webTileHandler(w http.ResponseWriter, r *http.Request) {
	tile, err := webtile.Parse(r.PathValue("z"), r.PathValue("x"), r.PathValue("y"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}

	img, err := drawDistrict(tile)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errBadTile) {
			status = http.StatusBadRequest
		}

		writeError(w, status, err)

		return
	}

	writeImage(w, img, "png", 0)
}

// errBadTile is wrapped by a drawing error caused by the tile asked for, not
// by the server.
var errBadTile = errors.New("bad tile request")

// drawDistrict draws a Web Mercator tile of the District map from the
// database, with its stored labels: the district source.
func drawDistrict(tile webtile.Tile) (*image.RGBA, error) {
	plan := webtile.NewPlan(tile)
	east, north := plan.Centre()

	tileRequest := types.TileRequest{
		Location: nationalgrid.Location{
			Type:   nationalgrid.OSGB36.String(),
			LatLon: nationalgrid.LatLon{Lat: east, Lon: north},
		},
		TileWidth:  float64(plan.Width),
		TileHeight: float64(plan.Height),
		Zoom:       tile.RenderZoom(),
		Format:     "png",
	}

	if err := tileRequest.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", errBadTile, err)
	}

	// labels decided once for the whole map (see labelblocks), so a label
	// crossing a tile edge is drawn by both tiles alike
	mpp := plan.MetresPerPixel
	minX, minY := plan.West/mpp, -plan.North/mpp

	labels, err := labelBlocks.Labels(tile.RenderZoom(), minX, minY, minX+float64(plan.Width), minY+float64(plan.Height))
	if err != nil {
		return nil, err
	}

	source, err := makeTileWithLabels(db, tileRequest, labels)
	if err != nil {
		return nil, err
	}

	return plan.Resample(toRGBA(*source)), nil
}

func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}

	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)

	return rgba
}
