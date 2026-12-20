package makeimage

import (
	"fmt"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/makeimage/types"
)

// labelGroup is a set of labels to draw, keyed by ID, and the order to draw
// them in.
type labelGroup struct {
	order  []string
	labels map[string]types.MapLabel
}

// mergedNames combines road-name labels that share a name into one label per
// name, whose geometry is the line-merged union of all of them.
//
// OS data splits a road into many short features (at junctions and wherever
// its attributes change), and a name is only drawn once per tile anyway, so
// placing it on the joined-up road gives it far more room than any one
// feature. The first label (in draw order) for each name is kept, so the order
// stays deterministic.
func mergedNames(order []string, labels map[string]types.MapLabel) labelGroup {
	members := make(map[string][]types.MapLabel)
	var names []string

	for _, key := range order {
		l := labels[key]
		if _, seen := members[l.Label]; !seen {
			names = append(names, l.Label)
		}
		members[l.Label] = append(members[l.Label], l)
	}

	merged := labelGroup{
		order:  make([]string, 0, len(names)),
		labels: make(map[string]types.MapLabel, len(names)),
	}

	for _, name := range names {
		group := members[name]
		first := group[0]

		if len(group) > 1 {
			// clones: NewCollection takes ownership of what it is given
			lines := make([]*geos.Geom, len(group))
			for i, l := range group {
				lines[i] = l.Geometry.Clone()
			}
			first.Geometry = gctx.NewCollection(geos.TypeIDGeometryCollection, lines).UnaryUnion().LineMerge()
		}

		merged.order = append(merged.order, first.ID)
		merged.labels[first.ID] = first
	}

	return merged
}

func drawLayerLabels(r apitypes.TileRequest, assetsAdded types.AssetsAdded, featCodeOrder []types.FeatCode, gc *draw2dimg.GraphicContext, ml types.MapLayerLabels, scale func(x, y float64) (float64, float64)) error {
	// Boxes of the road numbers drawn so far, which road names keep clear of.
	// Numbers are drawn before names so the names can see them; which numbers
	// are drawn does not depend on the names.
	var numberBoxes []*geos.Geom

	for _, f := range featCodeOrder {
		groups := []labelGroup{
			{ml.LabelsOrder[f], ml.Labels[f]},
			{ml.NumbersOrder[f], ml.Numbers[f]},
			mergedNames(ml.NamesOrder[f], ml.Names[f]),
			{ml.PointsOrder[f], ml.Points[f]},
		}

		for _, group := range groups {
			for _, key := range group.order {
				err := drawLabel(r, assetsAdded, featCodeOrder, &numberBoxes, gc, group.labels[key], scale)
				if err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func drawLabel(r apitypes.TileRequest, assetsAdded types.AssetsAdded, featCodeOrder []types.FeatCode, numberBoxes *[]*geos.Geom, gc *draw2dimg.GraphicContext, l types.MapLabel, scale func(x, y float64) (float64, float64)) error {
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

	case types.LABEL_NAME:

		g, err := geom.ScaleLine(g, scale)
		if err != nil {
			return err
		}

		// road numbers arent bold
		fontData := draw2d.FontData{
			Name:   l.TypeFace.Name,
			Family: draw2d.FontFamilySans,
			Style:  draw2d.FontStyleNormal,
		}

		face := fonts.GetFace(gc, fontData, l.TypeFace.Size)
		l.TypeFace.Face = face
		fonts.SetFont(gc, l.TypeFace)

		// Only names that fit wholly inside the tile are drawn (see
		// placeNameAlongLine); the area the letters cover is what the
		// visibility and collision checks use.
		overlapsNumber := func(footprint *geos.Geom) bool {
			for _, box := range *numberBoxes {
				if footprint.Intersects(box) {
					return true
				}
			}

			return false
		}

		glyphs, footprint, ok := placeNameAlongLine(gc, l.Label, g, r.TileGeom, l.TypeFace, overlapsNumber)
		if !ok {
			return nil
		}
		l.Dimensions.Envelope = footprint

		if shouldBeAdded(r, assetsAdded, featCodeOrder, l) {
			for _, glyph := range glyphs {
				err := geom.DrawRune(gc, glyph.Pos, face, glyph.Rotation, glyph.Char)
				if err != nil {
					return err
				}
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

			*numberBoxes = append(*numberBoxes, l.Dimensions.Envelope)
		}

	case types.LABEL_ICON:
		return nil

	default:
		return fmt.Errorf("LABEL TYPE UNKNOWN: [%+v] %+v", l.LabelType, l)
	}

	return nil
}
