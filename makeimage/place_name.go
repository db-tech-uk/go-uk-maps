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

// placeNameAlongLine decides where a road name is written along its line, in
// tile pixels, so that every letter lies inside the tile.
//
// Names are drawn letter by letter along the line, and a neighbouring tile
// places its own copy from its own part of the road, so a name that crossed the
// tile edge would be cut off and would not join up with the neighbour's. So a
// name is only placed if it fits wholly inside its tile: the line is clipped to
// the tile (inset by the font height), and the name is centred on the longest
// clipped piece, at the first of several positions along it where the letters
// fit inside the tile and avoid() does not reject them (road numbers are drawn
// first, and avoid reports overlapping one). Returns the glyphs to draw and the
// area they cover (the convex hull of every glyph's box), or ok=false if the
// name cannot be placed.
func placeNameAlongLine(gc *draw2dimg.GraphicContext, label string, line, tile *geos.Geom, tf fonts.TypeFace, avoid func(footprint *geos.Geom) bool) ([]text.TextGlyph, *geos.Geom, bool) {
	fm := fonts.GetFaceMetrics(tf)

	tb := tile.Bounds()
	inset := fm.Height
	if tb.MaxX-tb.MinX <= 2*inset || tb.MaxY-tb.MinY <= 2*inset {
		return nil, nil, false
	}
	area := geos.NewGeomFromBounds(tb.MinX+inset, tb.MinY+inset, tb.MaxX-inset, tb.MaxY-inset)

	piece := longestLine(line.Intersection(area))
	if piece == nil {
		return nil, nil, false
	}

	coords := readingOrder(piece.CoordSeq().ToCoords())
	pieceLength := lineLength(coords)
	textWidth := labelWidth(label, tf)

	if pieceLength < textWidth {
		return nil, nil, false
	}

	// Candidate positions for the middle of the name, as fractions along the
	// piece: centred first, then spread out so the name can move clear of a
	// road number. Finally the start of the piece, which leaves the most room
	// if the letters will not go round the bends elsewhere.
	slack := pieceLength - textWidth
	starts := make([]float64, 0, 8)
	for _, at := range []float64{0.5, 0.25, 0.75, 0.375, 0.625, 0.125, 0.875} {
		starts = append(starts, math.Min(math.Max(at*pieceLength-textWidth/2, 0), slack))
	}
	starts = append(starts, 0)

	for _, start := range starts {
		glyphs, err := text.TextAlongLine(gc, label, lineFrom(coords, start), tf)
		if err != nil || len(glyphs) == 0 {
			continue
		}

		footprint, err := glyphFootprint(glyphs, tf, fm)
		if err != nil {
			continue
		}

		// curves can still swing a letter past the inset; check what is drawn
		if !footprint.Within(tile) || (avoid != nil && avoid(footprint)) {
			continue
		}

		return glyphs, footprint, true
	}

	return nil, nil, false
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
