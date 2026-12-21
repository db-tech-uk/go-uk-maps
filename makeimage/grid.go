package makeimage

import (
	"math"

	"github.com/llgcode/draw2d/draw2dimg"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/colours"
	"go-uk-maps/makeimage/types"
)

// gridSpacing is the distance between National Grid lines, in metres: OS's
// VectorMap District raster draws the 1 km grid. Unlike the rest of the map
// the lines do not scale with it: they stay thin (gridMinPixels to
// gridMaxPixels wide), so the grid crosshatches the map at every zoom, as it
// does on OS's raster at any size, rather than fading out zoomed out or
// thickening zoomed in.
const (
	gridSpacing   = 1000.0
	gridWidth     = 0.25 // in units like LineThickness: 1 pixel at Zoom 4
	gridMinPixels = 1.25
	gridMaxPixels = 3.0
)

// drawGrid draws the National Grid lines crossing the tile, as OS's raster
// does, over the map and under its labels.
func drawGrid(r apitypes.TileRequest, gc *draw2dimg.GraphicContext, zoom float64, scale func(x, y float64) (float64, float64)) {
	w, h := r.Dims()
	o := r.Origin().LatLon
	minE, minN, maxE, maxN := o.Lat, o.Lon, o.Lat+w, o.Lon+h

	gc.SetStrokeColor(colours.OsGridLine)
	gc.SetLineWidth(min(max(gridWidth*types.LineScale(zoom), gridMinPixels), gridMaxPixels))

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
