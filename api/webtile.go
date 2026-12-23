package api

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"net/http"

	"github.com/db-tech-uk/go-nationalgrid"

	"go-uk-maps/api/types"
	"go-uk-maps/basemap"
	"go-uk-maps/labelblocks"
	"go-uk-maps/sources"
	"go-uk-maps/webtile"
)

// webTileHandler serves a Web Mercator tile of the district source,
// /{z}/{x}/{y}.png or /{z}/{x}/{y}@2x.png, as before sources existed: zooms
// it does not serve are not found.
func webTileHandler(w http.ResponseWriter, r *http.Request) {
	tile, err := webtile.Parse(r.PathValue("z"), r.PathValue("x"), r.PathValue("y"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}

	def, ok := registry.Def(sources.DefaultID)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("%w: %q", sources.ErrUnknownSource, sources.DefaultID))
		return
	}

	if !def.Zoom.Has(tile.Z) {
		writeError(w, http.StatusNotFound, fmt.Errorf("%w: zoom must be between %d and %d", errZoomNotServed, def.Zoom.Min, def.Zoom.Max))
		return
	}

	serveTile(w, r, def, tile)
}

// errBadTile is wrapped by a drawing error caused by the tile asked for, not
// by the server.
var errBadTile = errors.New("bad tile request")

// drawBasemap makes the drawing of a basemap drawn by the District renderer:
// a Web Mercator tile from the product's layers in the database, with labels
// stored by blocks. District's profile draws the district source as it
// always has.
func drawBasemap(profile basemap.Profile, blocks *labelblocks.Service) sources.DrawFunc {
	return func(tile webtile.Tile) (*image.RGBA, error) {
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
			Layers:     profile.LayersAt(tile.Z),
			Format:     "png",
			Profile:    &profile,
		}

		if tile.Z < webtile.MinZoom || tile.Z > webtile.MaxZoom {
			return nil, fmt.Errorf("%w: %w: the %s map is drawn at zooms %d to %d", errBadTile, errZoomNotServed, profile.Name, webtile.MinZoom, webtile.MaxZoom)
		}

		if err := tileRequest.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %w", errBadTile, err)
		}

		// labels decided once for the whole map (see labelblocks), so a label
		// crossing a tile edge is drawn by both tiles alike
		mpp := plan.MetresPerPixel
		minX, minY := plan.West/mpp, -plan.North/mpp

		labels, err := blocks.Labels(tile.RenderZoom(), minX, minY, minX+float64(plan.Width), minY+float64(plan.Height))
		if err != nil {
			return nil, err
		}

		source, err := makeTileWithLabels(db, tileRequest, labels)
		if err != nil {
			return nil, err
		}

		return plan.Resample(toRGBA(*source)), nil
	}
}

func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}

	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)

	return rgba
}
