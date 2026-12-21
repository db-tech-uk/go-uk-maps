package makeimage

import (
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"
	"golang.org/x/image/draw"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/layerdata"
	"go-uk-maps/makeimage/types"
)

// prepareLayer turns a layer's data into geometries and label candidates (in
// tile pixels), and returns them with the icons drawn for it. Labels are
// placed afterwards for all layers together (placeLabels).
func prepareLayer(r apitypes.TileRequest, m draw.Image, gc *draw2dimg.GraphicContext, zoom float64, layerType string, layerData []layerdata.LayerData, featCodeOrder *[]types.FeatCode, scale func(x, y float64) (float64, float64)) (*types.ImageLayer, types.AssetsAdded, error) {
	imageLayer := types.ImageLayer{
		LayerType: layerType,
		Zoom:      zoom,
		Geometries: types.MapLayerGeometries{
			Points:   make(map[types.DataType][]types.MapGeom),
			Lines:    make(map[types.DataType][]types.MapGeom),
			Polygons: make(map[types.DataType][]types.MapGeom),
			Multi:    make(map[types.DataType][]types.MapGeom),
		},
		Labels: types.MapLayerLabels{
			LabelsOrder:  make(map[types.FeatCode][]string),
			Labels:       make(map[types.FeatCode]map[string]types.MapLabel),
			PointsOrder:  make(map[types.FeatCode][]string),
			Points:       make(map[types.FeatCode]map[string]types.MapLabel),
			NamesOrder:   make(map[types.FeatCode][]string),
			Names:        make(map[types.FeatCode]map[string]types.MapLabel),
			NumbersOrder: make(map[types.FeatCode][]string),
			Numbers:      make(map[types.FeatCode]map[string]types.MapLabel),
		},
	}

	bounds, err := r.BoundsGeom()
	if err != nil {
		return nil, nil, err
	}

	assetsAdded, err := prepareLayerArtifacts(gc, m, &imageLayer, layerData, featCodeOrder, bounds.Bounds(), scale)
	if err != nil {
		return nil, nil, err
	}

	return &imageLayer, assetsAdded, nil
}

// iconBoxes returns the boxes (tile pixels) of the icons in assets.
func iconBoxes(assets types.AssetsAdded) []*geos.Geom {
	var boxes []*geos.Geom

	for _, byType := range assets {
		for _, asset := range byType[types.LABEL_ICON] {
			boxes = append(boxes, asset.Geometry)
		}
	}

	return boxes
}
