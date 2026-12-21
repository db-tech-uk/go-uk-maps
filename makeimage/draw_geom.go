package makeimage

import (
	"fmt"
	"image/color"
	"math"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-logger/logger"
	"github.com/llgcode/draw2d"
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

	// dots (stations, spot heights, roundabouts) on top of the layer
	for _, geoms := range mg.Points {
		for _, g := range geoms {
			if err := drawFill(gc, g, scale); err != nil {
				return err
			}
		}
	}

	return nil
}

// dotBoxes returns the boxes (tile pixels) of the dots in a layer, which
// labels keep clear of.
func dotBoxes(mg types.MapLayerGeometries, scale func(x, y float64) (float64, float64)) []*geos.Geom {
	var boxes []*geos.Geom

	for _, geoms := range mg.Points {
		for _, g := range geoms {
			x, y := scale(g.Geometry.X(), g.Geometry.Y())
			r := g.Radius + g.Thickness/2
			boxes = append(boxes, geos.NewGeomFromBounds(x-r, y-r, x+r, y+r))
		}
	}

	return boxes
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
				if len(mg.Dash) > 0 {
					gc.SetLineDash(mg.Dash, 0)
				}
				err := strokeLine(gc, g, mg.Thickness, mg.FillCol, scale)
				if len(mg.Dash) > 0 {
					gc.SetLineDash(nil, 0)
				}
				if err != nil {
					return err
				}
				if mg.TickSpacing > 0 {
					drawTicks(gc, g, mg, scale)
				}
				if mg.CentreWidth > 0 {
					if err := strokeLine(gc, g, mg.CentreWidth, mg.CentreCol, scale); err != nil {
						return err
					}
				}
			case geos.TypeIDPolygon:
				err := drawPolygon(gc, g, mg.FillCol, mg.LineCol, mg.Thickness, scale)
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

// drawTicks draws short lines across a line string, every TickSpacing pixels
// along it, starting half a spacing from its start. Spacing is measured from
// the line's own start, so every tile puts the ticks in the same places.
func drawTicks(gc *draw2dimg.GraphicContext, g *geos.Geom, mg types.MapGeom, scale func(x, y float64) (float64, float64)) {
	coords := g.CoordSeq().ToCoords()
	half := mg.TickLength / 2
	next := mg.TickSpacing / 2
	walked := 0.0

	for i := 1; i < len(coords); i++ {
		x0, y0 := scale(coords[i-1][0], coords[i-1][1])
		x1, y1 := scale(coords[i][0], coords[i][1])
		dx, dy := x1-x0, y1-y0
		length := math.Hypot(dx, dy)
		if length == 0 {
			continue
		}

		// unit vector along the segment, and across it
		ux, uy := dx/length, dy/length
		for ; next <= walked+length; next += mg.TickSpacing {
			t := next - walked
			cx, cy := x0+ux*t, y0+uy*t
			gc.MoveTo(cx-uy*half, cy+ux*half)
			gc.LineTo(cx+uy*half, cy-ux*half)
		}
		walked += length
	}

	gc.SetStrokeColor(mg.FillCol)
	gc.SetLineWidth(mg.TickWidth)
	gc.Stroke()
}

// drawPolygon fills a polygon and outlines all its rings. The exterior and
// interior rings are one path filled even-odd, so holes (islands in a lake,
// courtyards in a building) are left unpainted and show what is beneath them.
// geom.DrawPolygon instead fills each hole in white over whatever is there.
func drawPolygon(gc *draw2dimg.GraphicContext, g *geos.Geom, fillCol, lineCol color.Color, width float64, scale func(x, y float64) (float64, float64)) error {
	ring := func(r *geos.Geom) {
		coords := r.CoordSeq().ToCoords()
		if len(coords) < 3 {
			return
		}

		gc.MoveTo(scale(coords[0][0], coords[0][1]))
		for _, c := range coords[1:] {
			gc.LineTo(scale(c[0], c[1]))
		}
		gc.Close()
	}

	ring(g.ExteriorRing())
	for i := range g.NumInteriorRings() {
		ring(g.InteriorRing(i))
	}

	gc.SetFillRule(draw2d.FillRuleEvenOdd)
	gc.SetFillColor(fillCol)
	gc.SetStrokeColor(lineCol)
	gc.SetLineWidth(width)
	gc.FillStroke()

	return nil
}
