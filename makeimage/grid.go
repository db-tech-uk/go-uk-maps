package makeimage

import (
	"math"

	"github.com/llgcode/draw2d/draw2dimg"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/colours"
	"go-uk-maps/makeimage/types"
)

// gridSpacing is the distance between National Grid lines, in metres, and
// gridWidth their width, in units like LineThickness (1 pixel at Zoom 4):
// OS's VectorMap District raster draws the 1 km grid.
const (
	gridSpacing = 1000.0
	gridWidth   = 0.25
)

// drawGrid draws the National Grid lines crossing the tile, as OS's raster
// does, over the map and under its labels.
func drawGrid(r apitypes.TileRequest, gc *draw2dimg.GraphicContext, zoom float64, scale func(x, y float64) (float64, float64)) {
	w, h := r.Dims()
	o := r.Origin().LatLon
	minE, minN, maxE, maxN := o.Lat, o.Lon, o.Lat+w, o.Lon+h

	gc.SetStrokeColor(colours.OsGridLine)
	gc.SetLineWidth(gridWidth * types.LineScale(zoom))

	for e := math.Ceil(minE/gridSpacing) * gridSpacing; e <= maxE; e += gridSpacing {
		gc.MoveTo(scale(e, minN))
		gc.LineTo(scale(e, maxN))
	}
	for n := math.Ceil(minN/gridSpacing) * gridSpacing; n <= maxN; n += gridSpacing {
		gc.MoveTo(scale(minE, n))
		gc.LineTo(scale(maxE, n))
	}
	gc.Stroke()
}
