package makeimage

import (
	"image"
	"image/draw"

	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/layerdata"
	"go-uk-maps/makeimage/types"
)

// StoredLabel is a label decided beforehand (see DecideLabels), in global
// pixels: what it covers, how to draw it, and what the repeat rules of labels
// decided after it need to know of it.
//
// Global pixels are pixels at a zoom counted from the National Grid origin, x
// east and y south: (easting, -northing) / metres per pixel. Every request at
// a zoom whose corner is a whole number of pixels from the origin (as web
// tiles' are, see webtile.Plan) shares them, so a label stored once lands on
// the same pixels in every tile.
type StoredLabel struct {
	Footprint  [][2]float64
	Drawing    LabelDrawing
	Repeats    []StoredRepeat
	MapX, MapY float64
}

// StoredRepeat is a repeat rule of a stored label.
type StoredRepeat struct {
	Key         string
	CellPixels  float64
	MinDistance float64
}

// LabelOrigin is the request's top-left corner in global pixels, and its
// metres per pixel: request pixels plus the origin are global pixels.
func LabelOrigin(r apitypes.TileRequest) (float64, float64, float64) {
	w, h := r.Dims()
	mpp := w / r.TileWidth
	o := r.Origin().LatLon

	return o.Lat / mpp, -(o.Lon + h) / mpp, mpp
}

// DecideLabels decides the labels of a region (r, with the layers' data),
// as the tile renderer does, and returns them in global pixels.
//
// prior are labels decided before it (by neighbouring regions): they are
// obstacles and count for the repeat rules. Only candidates for which keep
// (their map coordinates) is true are decided, so a region decides the labels
// of its own block of the map, using the data around it.
func DecideLabels(r apitypes.TileRequest, layerOrder []string, layerData map[string][]layerdata.LayerData, prior []StoredLabel, keep func(mapX, mapY float64) bool) ([]StoredLabel, error) {
	scale, err := requestScale(r)
	if err != nil {
		return nil, err
	}

	ox, oy, mpp := LabelOrigin(r)

	zoom := r.Zoom
	if zoom == 0 {
		zoom = 1
	}

	// only fonts are needed of the image (and icons drawn into it are lost)
	m := image.NewRGBA(image.Rect(0, 0, 1, 1))
	gc := draw2dimg.NewGraphicContext(m)
	gc.SetDPI(72)

	featCodeOrder := []types.FeatCode{}
	var layers []*types.ImageLayer
	var obstacles []*geos.Geom

	for _, layerName := range layerOrder {
		layer, assets, err := prepareLayer(r, draw.Image(m), gc, zoom, layerName, layerData[layerName], &featCodeOrder, scale)
		if err != nil {
			return nil, err
		}

		layers = append(layers, layer)
		obstacles = append(obstacles, iconBoxes(assets)...)
		obstacles = append(obstacles, dotBoxes(layer.Geometries, scale)...)
	}

	before := make([]placedLabel, 0, len(prior))
	for _, p := range prior {
		before = append(before, p.placed(-ox, -oy))
	}

	var keepCandidate func(labelCandidate) bool
	if keep != nil {
		keepCandidate = func(c labelCandidate) bool { return keep(c.mapX, c.mapY) }
	}

	decided := decideLabels(gc, layers, featCodeOrder, obstacles, before, keepCandidate, scale, mpp)

	out := make([]StoredLabel, 0, len(decided))
	for _, p := range decided {
		out = append(out, p.stored(ox, oy))
	}

	return out, nil
}

// placed is the stored label moved by (dx, dy) pixels, as placed.
func (s StoredLabel) placed(dx, dy float64) placedLabel {
	repeats := make([]repeatRule, len(s.Repeats))
	for i, r := range s.Repeats {
		repeats[i] = repeatRule{key: r.Key, cellPixels: r.CellPixels, minDistance: r.MinDistance}
	}

	return placedLabel{
		footprint: ringPolygon(s.Footprint, dx, dy),
		drawing:   s.Drawing.translate(dx, dy),
		repeats:   repeats,
		mapX:      s.MapX,
		mapY:      s.MapY,
	}
}

// stored is the placed label moved by (dx, dy) pixels, to store.
func (p placedLabel) stored(dx, dy float64) StoredLabel {
	repeats := make([]StoredRepeat, len(p.repeats))
	for i, r := range p.repeats {
		repeats[i] = StoredRepeat{Key: r.key, CellPixels: r.cellPixels, MinDistance: r.minDistance}
	}

	ring := polygonRing(p.footprint)
	for i := range ring {
		ring[i] = [2]float64{ring[i][0] + dx, ring[i][1] + dy}
	}

	return StoredLabel{
		Footprint: ring,
		Drawing:   p.drawing.translate(dx, dy),
		Repeats:   repeats,
		MapX:      p.mapX,
		MapY:      p.mapY,
	}
}

// drawStoredLabels draws the stored labels that reach the tile. They were
// decided at labelZoom (global pixels at that zoom): the map, labels and all,
// scales by the ratio of the zooms.
func drawStoredLabels(r apitypes.TileRequest, gc *draw2dimg.GraphicContext, stored []StoredLabel, labelZoom float64) error {
	ox, oy, _ := LabelOrigin(r)
	tile := geos.NewGeomFromBounds(0, 0, r.TileWidth, r.TileHeight)

	k := 1.0
	if labelZoom > 0 && r.Zoom > 0 {
		k = r.Zoom / labelZoom
	}

	for _, s := range stored {
		if len(s.Footprint) < 4 {
			continue
		}

		ring := make([][2]float64, len(s.Footprint))
		for i, p := range s.Footprint {
			ring[i] = [2]float64{p[0] * k, p[1] * k}
		}
		if !ringPolygon(ring, -ox, -oy).Intersects(tile) {
			continue
		}

		if err := s.Drawing.scale(k).translate(-ox, -oy).draw(gc); err != nil {
			return err
		}
	}

	return nil
}
