package makeimage

import (
	"fmt"
	"image/color"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-logger/logger"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/makeimage/types"
)

func drawLayerGeometries(gc *draw2dimg.GraphicContext, mg types.MapLayerGeometries, scale func(x, y float64) (float64, float64)) error {
	// Cased lines (roads) are drawn as OS draws them: every casing first, then
	// every fill, so where roads meet their fills join up instead of each
	// road's casing cutting across the roads drawn before it.
	for _, geoms := range mg.Lines {
		for _, g := range geoms {
			if err := drawCasing(gc, g, scale); err != nil {
				return err
			}
		}
	}

	for _, geoms := range mg.Multi {
		for _, g := range geoms {
			if err := drawCasing(gc, g, scale); err != nil {
				return err
			}
		}
	}

	for _, geoms := range mg.Lines {
		for _, g := range geoms {
			if err := drawFill(gc, g, scale); err != nil {
				return err
			}
		}
	}

	for _, geoms := range mg.Polygons {
		for _, g := range geoms {
			if err := drawFill(gc, g, scale); err != nil {
				return err
			}
		}
	}

	for _, geoms := range mg.Multi {
		for _, g := range geoms {
			if err := drawFill(gc, g, scale); err != nil {
				return err
			}
		}
	}

	return nil
}

// lineParts are the line strings of a line or multi line geometry.
func lineParts(g *geos.Geom) []*geos.Geom {
	switch g.TypeID() {
	case geos.TypeIDLineString, geos.TypeIDLinearRing:
		return []*geos.Geom{g}
	case geos.TypeIDMultiLineString, geos.TypeIDGeometryCollection:
		var parts []*geos.Geom
		for i := range g.NumGeometries() {
			parts = append(parts, lineParts(g.Geometry(i))...)
		}

		return parts
	case geos.TypeIDPoint, geos.TypeIDPolygon, geos.TypeIDMultiPoint, geos.TypeIDMultiPolygon:
		return nil
	default:
		return nil
	}
}

// drawCasing draws the casing beneath a cased line: the line at its full
// width (fill and casing) in the casing colour. DrawGeom then draws the fill.
func drawCasing(gc *draw2dimg.GraphicContext, mg types.MapGeom, scale func(x, y float64) (float64, float64)) error {
	if mg.StrokeWidth == 0 {
		return nil
	}

	for _, part := range lineParts(mg.Geometry) {
		if err := strokeLine(gc, part, mg.Thickness+mg.StrokeWidth, mg.LineCol, scale); err != nil {
			return err
		}
	}

	return nil
}

// strokeLine draws a line string width pixels wide in col.
func strokeLine(gc *draw2dimg.GraphicContext, g *geos.Geom, width float64, col color.Color, scale func(x, y float64) (float64, float64)) error {
	coords := g.CoordSeq().ToCoords()
	if len(coords) < 2 || width <= 0 {
		return nil
	}

	gc.SetStrokeColor(col)
	gc.SetLineWidth(width)
	gc.MoveTo(scale(coords[0][0], coords[0][1]))
	for _, c := range coords[1:] {
		gc.LineTo(scale(c[0], c[1]))
	}
	gc.Stroke()

	return nil
}

// DrawGeom draws a geometry: lines with their casing beneath them.
func DrawGeom(gc *draw2dimg.GraphicContext, mg types.MapGeom, scale func(x, y float64) (float64, float64)) error {
	if err := drawCasing(gc, mg, scale); err != nil {
		return err
	}

	return drawFill(gc, mg, scale)
}

// drawFill draws a geometry, but only the fill of a line, not its casing.
func drawFill(gc *draw2dimg.GraphicContext, mg types.MapGeom, scale func(x, y float64) (float64, float64)) error {
	var drawfn func(geoms ...*geos.Geom) error

	drawfn = func(geoms ...*geos.Geom) error {
		for _, g := range geoms {
			_type := g.TypeID()
			logger.Log(
				logger.LVL_INTERNAL,
				fmt.Sprintf("type %+v [%+v] %+v %+v\n", _type, mg.DataType, mg.FillCol, mg.Thickness),
			)
			switch _type {
			case geos.TypeIDPoint:
				err := geom.DrawPoint(gc, g, mg.Radius, mg.FillCol, mg.Thickness, mg.LineCol, scale)
				if err != nil {
					return err
				}
			case geos.TypeIDLineString, geos.TypeIDLinearRing:
				// the fill only: drawLayerGeometries drew the casing first
				if err := strokeLine(gc, g, mg.Thickness, mg.FillCol, scale); err != nil {
					return err
				}
				if mg.CentreWidth > 0 {
					if err := strokeLine(gc, g, mg.CentreWidth, mg.CentreCol, scale); err != nil {
						return err
					}
				}
			case geos.TypeIDPolygon:
				err := geom.DrawPolygon(gc, g, mg.FillCol, mg.LineCol, mg.Thickness, scale)
				if err != nil {
					return err
				}
			case geos.TypeIDMultiPoint, geos.TypeIDMultiLineString, geos.TypeIDMultiPolygon, geos.TypeIDGeometryCollection:
				n := g.NumGeometries()
				var subgeoms []*geos.Geom
				for i := 0; i < n; i++ {
					subgeoms = append(subgeoms, g.Geometry(i))
				}
				err := drawfn(subgeoms...)
				if err != nil {
					return err
				}
			default:
				logger.Log(
					logger.LVL_FATAL,
					fmt.Sprintf("unknown geometry type %v", _type),
				)
			}
		}

		return nil
	}

	return drawfn(mg.Geometry)
}
