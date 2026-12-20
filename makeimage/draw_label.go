package makeimage

import (
	"fmt"
	"sort"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/makeimage/types"
)

func drawLayerLabels(r apitypes.TileRequest, assetsAdded types.AssetsAdded, featCodeOrder []types.FeatCode, gc *draw2dimg.GraphicContext, ml types.MapLayerLabels, scale func(x, y float64) (float64, float64)) error {
	// where each road name has been placed so far, by name (see drawRoadName)
	placedNames := make(map[string][]*geos.Geom)

	for _, f := range featCodeOrder {
		for _, key := range ml.LabelsOrder[f] {
			err := drawLabel(r, assetsAdded, featCodeOrder, gc, ml.Labels[f][key], scale)
			if err != nil {
				return err
			}
		}

		err := drawRoadNames(r, assetsAdded, placedNames, gc, ml.NamesOrder[f], ml.Names[f], scale)
		if err != nil {
			return err
		}

		for _, key := range ml.NumbersOrder[f] {
			err := drawLabel(r, assetsAdded, featCodeOrder, gc, ml.Numbers[f][key], scale)
			if err != nil {
				return err
			}
		}

		for _, key := range ml.PointsOrder[f] {
			err := drawLabel(r, assetsAdded, featCodeOrder, gc, ml.Points[f][key], scale)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func drawLabel(r apitypes.TileRequest, assetsAdded types.AssetsAdded, featCodeOrder []types.FeatCode, gc *draw2dimg.GraphicContext, l types.MapLabel, scale func(x, y float64) (float64, float64)) error {
	if l.TypeFace.Face == nil {
		l.TypeFace.Face = fonts.GetFace(gc, l.TypeFace.FontData, l.TypeFace.Size)
	}

	g := l.Geometry

	fonts.SetFont(gc, l.TypeFace)

	switch l.LabelType {
	case types.LABEL_POINT:

		if shouldBeAdded(r, assetsAdded, featCodeOrder, l) {
			err := geom.DrawPoint(gc, g, l.Radius, l.FillCol, l.Thickness, l.LineCol, scale)
			if err != nil {
				return err
			}
			err = l.DrawText(gc)
			if err != nil {
				return err
			}
		}

	case types.LABEL_NUMBER:

		if shouldBeAdded(r, assetsAdded, featCodeOrder, l) {
			// draw the label background
			err := l.DrawBackground(gc)
			if err != nil {
				return err
			}

			err = l.DrawText(gc)
			if err != nil {
				return err
			}
		}

	case types.LABEL_ICON:
		return nil

	case types.LABEL_NAME:
		// road names are drawn by drawRoadNames
		return nil

	default:
		return fmt.Errorf("LABEL TYPE UNKNOWN: [%+v] %+v", l.LabelType, l)
	}

	return nil
}

// drawRoadNames places the road names of one feature code and draws the parts
// of them in this tile. Every decision depends only on the roads, never on the
// tile, and each tile covering a name has fetched the roads it depends on
// (layerdata fetches named roads from a margin), so every tile makes the same
// decision and a name crossing a tile edge is completed by the neighbour:
//
//   - roads sharing a name are joined into continuous lines (roadChains);
//   - each feature of the road, longest first, offers its midpoint as an anchor,
//     and the name is laid out along the joined road centred there
//     (placeRoadNameAt), so the layout only depends on the road within half a
//     name's width of the anchor;
//   - a name is left out if it does not fit along the road there, or if it
//     would come within nameRepeatPixels of a copy of the same name already
//     placed. Placed copies are remembered even when they miss this tile, so
//     the copies kept are the same in every tile.
func drawRoadNames(r apitypes.TileRequest, assetsAdded types.AssetsAdded, placedNames map[string][]*geos.Geom, gc *draw2dimg.GraphicContext, order []string, labels map[string]types.MapLabel, scale func(x, y float64) (float64, float64)) error {
	// features by name, names in first-seen (fixed) order
	byName := make(map[string][]types.MapLabel)
	var names []string

	for _, key := range order {
		l := labels[key]
		if _, seen := byName[l.Label]; !seen {
			names = append(names, l.Label)
		}
		byName[l.Label] = append(byName[l.Label], l)
	}

	for _, name := range names {
		features := byName[name]

		// longest feature first, then by ID, so the anchors tried first are
		// the same in every tile
		sort.SliceStable(features, func(i, j int) bool {
			li, lj := features[i].Geometry.Length(), features[j].Geometry.Length()
			if li != lj {
				return li > lj
			}

			return features[i].ID < features[j].ID
		})

		geoms := make([]*geos.Geom, len(features))
		for i, l := range features {
			geoms[i] = l.Geometry
		}
		chains := roadChains(geoms)

		// road names aren't bold
		tf := features[0].TypeFace
		face := fonts.GetFace(gc, draw2d.FontData{
			Name:   tf.Name,
			Family: draw2d.FontFamilySans,
			Style:  draw2d.FontStyleNormal,
		}, tf.Size)
		tf.Face = face
		fonts.SetFont(gc, tf)

		for _, l := range features {
			anchor := midpoint(l.Geometry)
			if anchor == nil {
				continue
			}

			// A placed name covers its anchor, so if the anchor is already too
			// close to a copy of the name, the name would be too: skip the
			// layout (the same decision, much cheaper).
			ax, ay := scale(anchor.X(), anchor.Y())
			if repeatsName(placedNames[name], geos.NewPointFromXY(ax, ay)) {
				continue
			}

			chain := nearest(chains, anchor)
			if chain == nil {
				continue
			}

			glyphs, footprint, ok := placeRoadNameAt(gc, name, chain, anchor, scale, tf)
			if !ok || repeatsName(placedNames[name], footprint) {
				continue
			}
			placedNames[name] = append(placedNames[name], footprint)

			if !footprint.Intersects(r.TileGeom) {
				continue
			}

			for _, glyph := range glyphs {
				if err := geom.DrawRune(gc, glyph.Pos, face, glyph.Rotation, glyph.Char); err != nil {
					return err
				}
			}

			// so other labels (spot heights) can avoid it
			addToMap(assetsAdded, types.ImageAsset{
				ID:        l.ID,
				LayerType: l.LayerType,
				LabelType: l.LabelType,
				DataType:  l.DataType,
				FeatCode:  l.FeatCode,
				Geometry:  footprint,
				Label:     name,
			})
		}
	}

	return nil
}
