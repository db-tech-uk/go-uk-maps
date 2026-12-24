package makeimage

import (
	"fmt"
	"sort"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"
)

// Candidate is a label offered to the placement engine by a renderer other
// than District's (see PlaceCandidates): its place in the order labels are
// placed in, where it is on the map, the repeat rules it keeps, and how to
// lay it out.
type Candidate struct {
	// Priority, then Rank, then Key (which must depend only on the feature,
	// so the order is the same in every tile) order the candidates: lower
	// first.
	Priority, Rank int
	Key            string

	// Anchor, if set, is a point (region pixels) the label covers, so
	// collisions and repeat rules can be checked before laying it out.
	Anchor *geos.Geom

	// MapX, MapY place the label in its repeat rules' cells (National Grid
	// metres).
	MapX, MapY float64
	Repeats    []StoredRepeat

	// Place lays the label out: the area it covers and how to draw it
	// (region pixels), or ok false if it cannot be laid out.
	Place func() (footprint *geos.Geom, drawing LabelDrawing, ok bool)
}

// PlaceCandidates decides which candidates are placed, by the rules District's
// labels are placed by (see decideLabels), for a region whose top left corner
// is (ox, oy) in global pixels: candidates and obstacles are in region pixels,
// prior labels (decided before, by neighbouring regions) and the labels
// returned in global pixels. Only candidates keep keeps (by map position) are
// decided; nil keeps all.
func PlaceCandidates(candidates []Candidate, obstacles []*geos.Geom, prior []StoredLabel, keep func(mapX, mapY float64) bool, ox, oy, metresPerPixel float64) []StoredLabel {
	cs := make([]labelCandidate, 0, len(candidates))

	for _, c := range candidates {
		if keep != nil && !keep(c.MapX, c.MapY) {
			continue
		}

		repeats := make([]repeatRule, len(c.Repeats))
		for i, r := range c.Repeats {
			repeats[i] = repeatRule{key: r.Key, cellPixels: r.CellPixels, minDistance: r.MinDistance}
		}

		cs = append(cs, labelCandidate{
			priority: c.Priority, rank: c.Rank, key: c.Key, seq: len(cs),
			anchor: c.Anchor, mapX: c.MapX, mapY: c.MapY, repeats: repeats, place: c.Place,
		})
	}

	before := make([]placedLabel, 0, len(prior))
	for _, p := range prior {
		before = append(before, p.placed(-ox, -oy))
	}

	placed := placeAll(cs, obstacles, before, metresPerPixel)

	out := make([]StoredLabel, 0, len(placed))
	for _, p := range placed {
		out = append(out, p.stored(ox, oy))
	}

	return out
}

// LineCandidates offers candidates for text laid out along lines, as District
// lays out road names (see roadNameCandidates): for each line (National Grid
// metres), centred on its midpoint along the lines sharing the text joined
// into chains, then moved along them; longest lines first, anchors at least
// anchorSpacingPixels apart. base gives the candidates' priority, rank and
// repeat rules; scale turns metres into region pixels; tf is the font, its
// Spacing the space after each letter.
func LineCandidates(gc *draw2dimg.GraphicContext, text string, ids []string, lines []*geos.Geom, tf fonts.TypeFace, base Candidate, scale func(x, y float64) (float64, float64)) []Candidate {
	type line struct {
		id   string
		geom *geos.Geom
	}

	// copied into this package's GEOS context: collections (roadChains)
	// adopt their members, and a member from another context unbalances
	// the contexts' reference counts, freeing a context still in use
	ls := make([]line, 0, len(lines))

	for i := range lines {
		g, err := gctx.NewGeomFromWKB(lines[i].ToWKB())
		if err != nil {
			continue
		}

		ls = append(ls, line{ids[i], g})
	}

	sort.SliceStable(ls, func(i, j int) bool {
		li, lj := ls[i].geom.Length(), ls[j].geom.Length()
		if li != lj {
			return li > lj
		}

		return ls[i].id < ls[j].id
	})

	geoms := make([]*geos.Geom, len(ls))
	for i, l := range ls {
		geoms[i] = l.geom
	}

	chains := roadChains(geoms)

	var (
		offered []*geos.Geom
		out     []Candidate
	)

	for _, l := range ls {
		anchor := midpoint(l.geom)
		if anchor == nil {
			continue
		}

		ax, ay := scale(anchor.X(), anchor.Y())

		point := geos.NewPointFromXY(ax, ay)
		if tooClose(offered, point, anchorSpacingPixels) {
			continue
		}

		offered = append(offered, point)

		var (
			road           *roadNameLine
			roadDone, okay bool
		)

		roadAt := func() (*roadNameLine, bool) {
			if !roadDone {
				roadDone = true
				if chain := nearest(chains, anchor); chain != nil {
					road, okay = newRoadNameLine(text, chain, anchor, scale, tf)
				}
			}

			return road, okay
		}

		length := l.geom.Length()

		candidate := func(shift float64, key string, anchorPoint *geos.Geom) Candidate {
			c := base
			c.Key, c.Anchor = key, anchorPoint
			c.MapX, c.MapY = anchor.X(), anchor.Y()
			c.Place = func() (*geos.Geom, LabelDrawing, bool) {
				road, ok := roadAt()
				if !ok {
					return nil, LabelDrawing{}, false
				}

				fonts.SetFont(gc, tf)

				glyphs, footprint, ok := road.place(gc, text, shift, tf)
				if !ok {
					return nil, LabelDrawing{}, false
				}

				drawing := LabelDrawing{Font: labelFont(tf)}
				for _, g := range glyphs {
					drawing.Texts = append(drawing.Texts, LabelText{X: g.Pos[0], Y: g.Pos[1], Rotation: g.Rotation, Text: string(g.Char)})
				}

				return footprint, drawing, true
			}

			return c
		}

		out = append(out, candidate(0, fmt.Sprintf("%s|%020.6f|%s", text, 1e12-length, l.id), point))

		for i, shift := range roadNameShifts {
			out = append(out, candidate(shift, fmt.Sprintf("%s|~%d|%020.6f|%s", text, i, 1e12-length, l.id), nil))
		}
	}

	return out
}

// DrawStored draws stored labels (global pixels, see StoredLabel) into an
// image whose top left corner is (ox, oy) in global pixels at k times the
// zoom they were decided at: those reaching the image's width by height.
func DrawStored(gc *draw2dimg.GraphicContext, stored []StoredLabel, ox, oy, k float64, width, height int) error {
	img := geos.NewGeomFromBounds(0, 0, float64(width), float64(height))

	for _, s := range stored {
		if len(s.Footprint) < 4 {
			continue
		}

		ring := make([][2]float64, len(s.Footprint))
		for i, p := range s.Footprint {
			ring[i] = [2]float64{p[0] * k, p[1] * k}
		}

		if !ringPolygon(ring, -ox, -oy).Intersects(img) {
			continue
		}

		if err := s.Drawing.scale(k).translate(-ox, -oy).draw(gc); err != nil {
			return err
		}
	}

	return nil
}
