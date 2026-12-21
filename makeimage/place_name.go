package makeimage

import (
	"fmt"
	"math"
	"strings"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/db-tech-uk/go-text/text"
	"github.com/twpayne/go-geos"
)

// placeRoadNameAt lays a road name out along chain (a road, in map
// coordinates), centred on anchor (a point on it), in tile pixels. It returns
// the glyphs and the area they cover (the convex hull of every glyph's box), or
// ok=false if the name does not fit along the road.
//
// The layout depends only on the road near the anchor, never on the tile: the
// name is centred on the anchor (moved along the road by shift name widths,
// forwards in reading order), written left to right, and moved back along the
// road only if the road ends within half a name's width. Neighbouring tiles
// differ only by a translation, so every tile puts each letter at the same map
// position, and a name crossing a tile edge is drawn in part by each tile and
// joins up.
func placeRoadNameAt(label string, chain, anchor *geos.Geom, shift float64, scale func(x, y float64) (float64, float64), tf fonts.TypeFace) ([]text.TextGlyph, *geos.Geom, bool) {
	road, ok := newRoadNameLine(label, chain, anchor, scale, tf)
	if !ok {
		return nil, nil, false
	}

	return road.place(label, shift, tf)
}

// roadNameLine is the part of a road a name is laid out along, in tile pixels
// in reading order, with where its anchor is: the costly part of a layout,
// worked out once and shared by every position tried at the anchor.
type roadNameLine struct {
	coords [][]float64
	length float64 // of coords
	width  float64 // of the name
	anchor float64 // distance of the anchor along coords
}

func newRoadNameLine(label string, chain, anchor *geos.Geom, scale func(x, y float64) (float64, float64), tf fonts.TypeFace) (*roadNameLine, bool) {
	scaled, err := scaleLines(chain, scale)
	if err != nil {
		return nil, false
	}

	part := longestLine(scaled)
	if part == nil {
		return nil, false
	}

	r := &roadNameLine{coords: readingOrder(part.CoordSeq().ToCoords()), width: labelWidth(label, tf)}
	r.length = lineLength(r.coords)

	if r.length < r.width {
		return nil, false
	}

	line, err := lineString(r.coords)
	if err != nil {
		return nil, false
	}

	ax, ay := scale(anchor.X(), anchor.Y())
	point, err := geos.NewGeomFromWKT(fmt.Sprintf("POINT(%v %v)", ax, ay))
	if err != nil {
		return nil, false
	}
	r.anchor = line.Project(point)

	return r, true
}

// place lays the name out centred on the anchor, moved shift name widths
// along the road and kept on it.
func (r *roadNameLine) place(label string, shift float64, tf fonts.TypeFace) ([]text.TextGlyph, *geos.Geom, bool) {
	start := math.Min(math.Max(r.anchor-r.width/2+shift*r.width, 0), r.length-r.width)

	glyphs := lettersAlongLine(label, lineFrom(r.coords, start), tf)
	if len(glyphs) == 0 {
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

// lettersAlongLine places a label's letters along a line (pixels), each its
// advance width after the one before, measured along the line, and turned to
// follow the line across its own width.
//
// text.TextAlongLine instead lays letters out segment by segment, and drops
// any segment shorter than half a letter with the distance carried over from
// the letter before it. Where a road bends, zoomed out, its vertices are a
// pixel or two apart, so the letters came out with gaps ("W hit wo rth Road").
func lettersAlongLine(label string, coords [][]float64, tf fonts.TypeFace) []text.TextGlyph {
	if len(coords) < 2 {
		return nil
	}

	// lift the baseline so the letters sit centred on the line, as
	// text.TextAlongLine does
	lift := fonts.GetFaceMetrics(tf).Height / 3

	glyphs := make([]text.TextGlyph, 0, len(label))
	along := 0.0

	for _, r := range label {
		width := fonts.GetGlyphWidth(tf, r) + tf.Spacing

		x0, y0 := pointAlong(coords, along)
		x1, y1 := pointAlong(coords, along+math.Max(width, 1))
		radians := math.Atan2(y1-y0, x1-x0)

		glyphs = append(glyphs, text.TextGlyph{
			Char:     r,
			Pos:      []float64{x0 - math.Sin(radians)*lift, y0 + math.Cos(radians)*lift},
			Rotation: radians * 180 / math.Pi,
		})

		along += width
	}

	return glyphs
}

// pointAlong is the point distance pixels along a line, or its end.
func pointAlong(coords [][]float64, distance float64) (float64, float64) {
	p := lineFrom(coords, math.Max(distance, 0))[0]

	return p[0], p[1]
}

// labelWidth is the advance of the whole label, as lettersAlongLine spaces it.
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
