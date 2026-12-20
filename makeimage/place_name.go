package makeimage

import (
	"fmt"
	"math"
	"strings"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/db-tech-uk/go-text/text"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"
)

// nameRepeatPixels is how close (in pixels) a road name may come to a placed
// copy of the same name before it is left out.
const nameRepeatPixels = 200.0

// placeRoadNameAt lays a road name out along chain (a road, in map
// coordinates), centred on anchor (a point on it), in tile pixels. It returns
// the glyphs and the area they cover (the convex hull of every glyph's box), or
// ok=false if the name does not fit along the road.
//
// The layout depends only on the road near the anchor, never on the tile: the
// name is centred on the anchor, written left to right, and moved back along
// the road only if the road ends within half a name's width. Neighbouring tiles
// differ only by a translation, so every tile puts each letter at the same map
// position, and a name crossing a tile edge is drawn in part by each tile and
// joins up.
func placeRoadNameAt(gc *draw2dimg.GraphicContext, label string, chain, anchor *geos.Geom, scale func(x, y float64) (float64, float64), tf fonts.TypeFace) ([]text.TextGlyph, *geos.Geom, bool) {
	scaled, err := scaleLines(chain, scale)
	if err != nil {
		return nil, nil, false
	}

	part := longestLine(scaled)
	if part == nil {
		return nil, nil, false
	}

	coords := readingOrder(part.CoordSeq().ToCoords())
	length := lineLength(coords)
	width := labelWidth(label, tf)

	if length < width {
		return nil, nil, false
	}

	line, err := lineString(coords)
	if err != nil {
		return nil, nil, false
	}

	ax, ay := scale(anchor.X(), anchor.Y())
	point, err := geos.NewGeomFromWKT(fmt.Sprintf("POINT(%v %v)", ax, ay))
	if err != nil {
		return nil, nil, false
	}

	start := math.Min(math.Max(line.Project(point)-width/2, 0), length-width)

	glyphs, err := text.TextAlongLine(gc, label, lineFrom(coords, start), tf)
	if err != nil || len(glyphs) == 0 {
		return nil, nil, false
	}

	footprint, err := glyphFootprint(glyphs, tf, fonts.GetFaceMetrics(tf))
	if err != nil {
		return nil, nil, false
	}

	return glyphs, footprint, true
}

// roadChains joins road features sharing a name into continuous lines (map
// coordinates). OS splits a road at every junction and wherever its
// attributes change, so a single feature is usually far too short for its name.
func roadChains(features []*geos.Geom) []*geos.Geom {
	if len(features) == 0 {
		return nil
	}

	// clones: NewCollection takes ownership of what it is given
	lines := make([]*geos.Geom, len(features))
	for i, g := range features {
		lines[i] = g.Clone()
	}

	merged := gctx.NewCollection(geos.TypeIDGeometryCollection, lines).UnaryUnion().LineMerge()

	var chains []*geos.Geom
	var collect func(g *geos.Geom)
	collect = func(g *geos.Geom) {
		switch g.TypeID() {
		case geos.TypeIDLineString:
			chains = append(chains, g)
		case geos.TypeIDMultiLineString, geos.TypeIDGeometryCollection:
			for i := 0; i < g.NumGeometries(); i++ {
				collect(g.Geometry(i))
			}
		case geos.TypeIDPoint, geos.TypeIDLinearRing, geos.TypeIDPolygon, geos.TypeIDMultiPoint, geos.TypeIDMultiPolygon:
		}
	}
	collect(merged)

	return chains
}

// midpoint is the point halfway along a feature's longest part.
func midpoint(g *geos.Geom) *geos.Geom {
	part := longestLine(g)
	if part == nil {
		return nil
	}

	return part.Interpolate(part.Length() / 2)
}

// nearest returns the chain closest to p.
func nearest(chains []*geos.Geom, p *geos.Geom) *geos.Geom {
	var best *geos.Geom
	bestDistance := math.Inf(1)

	for _, c := range chains {
		if d := c.Distance(p); d < bestDistance {
			best, bestDistance = c, d
		}
	}

	return best
}

func lineString(coords [][]float64) (*geos.Geom, error) {
	points := make([]string, len(coords))
	for i, c := range coords {
		points[i] = fmt.Sprintf("%v %v", c[0], c[1])
	}

	return geos.NewGeomFromWKT("LINESTRING(" + strings.Join(points, ",") + ")")
}

// repeatsName reports whether footprint comes within nameRepeatPixels of an
// already placed copy of the same name.
func repeatsName(placed []*geos.Geom, footprint *geos.Geom) bool {
	for _, other := range placed {
		if footprint.Distance(other) < nameRepeatPixels {
			return true
		}
	}

	return false
}

// scaleLines converts a (multi)line from map coordinates to tile pixels,
// keeping each part separate. geom.ScaleLine (go-geos-draw) joins every part's
// points into one line, which draws straight jumps between disconnected parts;
// a road name written along such a jump floats away from the road.
func scaleLines(g *geos.Geom, scale func(x, y float64) (float64, float64)) (*geos.Geom, error) {
	var parts []string

	var collect func(g *geos.Geom)
	collect = func(g *geos.Geom) {
		switch g.TypeID() {
		case geos.TypeIDLineString, geos.TypeIDLinearRing:
			coords := g.CoordSeq().ToCoords()
			if len(coords) < 2 {
				return
			}

			points := make([]string, len(coords))
			for i, c := range coords {
				x, y := scale(c[0], c[1])
				points[i] = fmt.Sprintf("%v %v", x, y)
			}
			parts = append(parts, "("+strings.Join(points, ",")+")")

		case geos.TypeIDMultiLineString, geos.TypeIDGeometryCollection:
			for i := 0; i < g.NumGeometries(); i++ {
				collect(g.Geometry(i))
			}

		case geos.TypeIDPoint, geos.TypeIDPolygon, geos.TypeIDMultiPoint, geos.TypeIDMultiPolygon:
			// no line to write along
		}
	}
	collect(g)

	if len(parts) == 0 {
		return geos.NewGeomFromWKT("MULTILINESTRING EMPTY")
	}

	return geos.NewGeomFromWKT("MULTILINESTRING(" + strings.Join(parts, ",") + ")")
}

// longestLine returns the longest LineString in g (which may be a LineString,
// MultiLineString or GeometryCollection), or nil if it has none.
func longestLine(g *geos.Geom) *geos.Geom {
	if g == nil || g.IsEmpty() {
		return nil
	}

	switch g.TypeID() {
	case geos.TypeIDLineString:
		return g

	case geos.TypeIDMultiLineString, geos.TypeIDGeometryCollection:
		var best *geos.Geom
		bestLength := 0.0

		for i := 0; i < g.NumGeometries(); i++ {
			if candidate := longestLine(g.Geometry(i)); candidate != nil && candidate.Length() > bestLength {
				best, bestLength = candidate, candidate.Length()
			}
		}

		return best

	case geos.TypeIDPoint, geos.TypeIDLinearRing, geos.TypeIDPolygon, geos.TypeIDMultiPoint, geos.TypeIDMultiPolygon:
		// no line to write along (clipping a line can leave just a point)
		return nil
	}

	return nil
}

// readingOrder returns the line running left to right (bottom to top if it is
// vertical), so a name written along it reads the right way up. Which way a
// line runs depends on how it was digitised and on clipping, which may reverse
// it.
func readingOrder(coords [][]float64) [][]float64 {
	if len(coords) < 2 {
		return coords
	}

	first, last := coords[0], coords[len(coords)-1]
	dx, dy := last[0]-first[0], last[1]-first[1]

	// screen y grows downwards, so "bottom to top" is dy < 0
	if dx > 0 || (dx == 0 && dy < 0) {
		return coords
	}

	reversed := make([][]float64, len(coords))
	for i, c := range coords {
		reversed[len(coords)-1-i] = c
	}

	return reversed
}

func lineLength(coords [][]float64) float64 {
	var length float64
	for i := 1; i < len(coords); i++ {
		length += math.Hypot(coords[i][0]-coords[i-1][0], coords[i][1]-coords[i-1][1])
	}

	return length
}

// lineFrom returns the part of the line that starts start pixels along it.
func lineFrom(coords [][]float64, start float64) [][]float64 {
	for i := 1; i < len(coords); i++ {
		segment := math.Hypot(coords[i][0]-coords[i-1][0], coords[i][1]-coords[i-1][1])
		if start <= segment {
			t := 0.0
			if segment > 0 {
				t = start / segment
			}
			first := []float64{
				coords[i-1][0] + t*(coords[i][0]-coords[i-1][0]),
				coords[i-1][1] + t*(coords[i][1]-coords[i-1][1]),
			}

			return append([][]float64{first}, coords[i:]...)
		}
		start -= segment
	}

	return coords[len(coords)-1:]
}

// labelWidth is the advance of the whole label, as text.TextAlongLine uses it.
func labelWidth(label string, tf fonts.TypeFace) float64 {
	var width float64
	for _, r := range label {
		width += fonts.GetGlyphWidth(tf, r) + tf.Spacing
	}

	return width
}

// glyphFootprint returns the convex hull of the glyphs' boxes. Each glyph is
// drawn from its baseline position along its rotation, so its box runs from Pos
// for its advance width along the line, and from the descent below to the
// ascent above it (screen y grows downwards).
func glyphFootprint(glyphs []text.TextGlyph, tf fonts.TypeFace, fm fonts.FaceMetrics) (*geos.Geom, error) {
	points := make([]string, 0, len(glyphs)*4)

	for _, glyph := range glyphs {
		radians := glyph.Rotation * math.Pi / 180
		alongX, alongY := math.Cos(radians), math.Sin(radians)
		upX, upY := math.Sin(radians), -math.Cos(radians)
		width := fonts.GetGlyphWidth(tf, glyph.Char) + tf.Spacing

		for _, a := range []float64{0, width} {
			for _, b := range []float64{-fm.Descent, fm.Ascent} {
				x := glyph.Pos[0] + a*alongX + b*upX
				y := glyph.Pos[1] + a*alongY + b*upY
				points = append(points, fmt.Sprintf("(%v %v)", x, y))
			}
		}
	}

	g, err := geos.NewGeomFromWKT("MULTIPOINT(" + strings.Join(points, ",") + ")")
	if err != nil {
		return nil, err
	}

	return g.ConvexHull(), nil
}
