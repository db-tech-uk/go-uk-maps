package makeimage

import (
	"fmt"
	"math"
	"sort"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/makeimage/types"
)

// Label priorities, most important first. Every label of every layer is
// placed in this order, and a label is left out if it overlaps one already
// placed, so a more important label always wins a collision.
const (
	prioMotorwayJunction = iota
	prioPlaceLarge
	prioRoadNumber
	prioPlaceMedium
	prioRoadName
	prioOtherPoint // small place names, stations, sites and other point labels
	prioSpotHeight
)

// Repeat rules keep copies of the same label apart. They are decided per
// cell of a grid fixed to the map (cell sizes in pixels at the tile's zoom):
// at most one copy of a label per cell, so whether a copy is placed depends
// only on the candidates in its cell, which every tile overlapping the cell
// has fetched. (A rule like "not within N pixels of a placed copy" chains:
// each decision depends on earlier ones further and further away, beyond any
// margin, and neighbouring tiles disagree.) Copies in neighbouring cells are
// also kept repeatMinPixels apart, a short rule whose chains stay local.
const (
	nameCellPixels       = 600.0  // the same road name
	pointCellPixels      = 200.0  // the same point label text
	roadNumberCellPixels = 1600.0 // the same road number
	junctionCellPixels   = 300.0  // the same motorway junction number
	repeatMinPixels      = 100.0

	roadNumberSpacingPixels = 70.0 // any two road numbers

	// anchorSpacingPixels is the least distance between the anchors offered
	// for one road name.
	anchorSpacingPixels = 50.0
)

// roadNameTracking is the space added after each letter of a road name, as a
// fraction of its font size: OS's raster spaces road names out by about this.
var roadNameTracking = 0.15

// roadNameShifts are where else along the road, in name widths from the
// anchor, a road name is tried when it does not fit centred on any anchor,
// for instance because a place name sits over the middle of the road.
var roadNameShifts = []float64{-0.75, 0.75}

// repeatRule limits copies of labels sharing key: at most one per grid cell
// of cellPixels (if set), and none within minDistance pixels of another.
type repeatRule struct {
	key         string
	cellPixels  float64
	minDistance float64
}

// sameLabel is the rule for copies of one label.
func sameLabel(key string, cellPixels float64) repeatRule {
	return repeatRule{key: key, cellPixels: cellPixels, minDistance: repeatMinPixels}
}

// labelCandidate is a label that may be placed. place lays it out, returning
// the area it covers (in tile pixels) and how to draw it, or ok=false if it
// cannot be laid out.
type labelCandidate struct {
	priority int
	rank     int    // within a priority, lower first (road class, font size)
	key      string // then by key, which depends only on the feature, so the
	// order is the same in every tile whatever data each one fetched
	seq int // finally the order candidates were generated in

	// anchor, if set, is a point (tile pixels) the label is known to cover,
	// so collisions and repeat rules can be checked before laying it out.
	anchor *geos.Geom

	// mapX, mapY place the label in its repeat rule cells (map coordinates,
	// so the cells are the same in every tile).
	mapX, mapY float64
	repeats    []repeatRule
	place      func() (footprint *geos.Geom, drawing LabelDrawing, ok bool)
}

// placedLabel is a label that was placed: the area it covers and how to draw
// it (tile pixels), and what its repeat rules need to know of it.
type placedLabel struct {
	footprint  *geos.Geom
	drawing    LabelDrawing
	repeats    []repeatRule
	mapX, mapY float64
}

// placeLabels places the labels of every layer and draws those that touch the
// tile.
func placeLabels(r apitypes.TileRequest, gc *draw2dimg.GraphicContext, layers []*types.ImageLayer, featCodeOrder []types.FeatCode, obstacles []*geos.Geom, scale func(x, y float64) (float64, float64)) error {
	tileWidth, _ := r.Dims()
	metresPerPixel := tileWidth / r.TileWidth

	for _, p := range decideLabels(gc, layers, featCodeOrder, obstacles, nil, nil, scale, metresPerPixel) {
		if !p.footprint.Intersects(r.TileGeom) {
			continue
		}

		if err := p.drawing.draw(gc); err != nil {
			return err
		}
	}

	return nil
}

// decideLabels decides which labels of every layer are placed.
//
// Every decision is the same in every tile, so a label crossing a tile edge
// is drawn by both tiles, each painting its own part: candidates come from the
// tile and from a margin around it (layerdata fetches labelled features from a
// margin), they are taken in a fixed order (priority, then the fixed data
// order), a label is left out if it overlaps one already placed (or an
// obstacle) or breaks a repeat rule, and placed labels are kept, and count as
// obstacles, whether or not they touch this tile.
//
// prior are labels placed before (by neighbouring label blocks, see
// DecideLabels): they are obstacles and count for the repeat rules. If keep
// is set, only the candidates it keeps are decided.
func decideLabels(gc *draw2dimg.GraphicContext, layers []*types.ImageLayer, featCodeOrder []types.FeatCode, obstacles []*geos.Geom, prior []placedLabel, keep func(labelCandidate) bool, scale func(x, y float64) (float64, float64), metresPerPixel float64) []placedLabel {
	var candidates []labelCandidate

	add := func(c labelCandidate) {
		if keep != nil && !keep(c) {
			return
		}
		c.seq = len(candidates)
		candidates = append(candidates, c)
	}

	for _, l := range layers {
		for _, f := range featCodeOrder {
			for _, key := range l.Labels.LabelsOrder[f] {
				label := l.Labels.Labels[f][key]
				add(pointCandidate(gc, label))

				// a place name that does not fit on its point (a station's
				// dot there, say) is tried beside it, after every name
				// that fits on its point
				for i, shift := range placeNameShifts {
					if c, ok := shiftedPointCandidate(gc, label, shift, i); ok {
						add(c)
					}
				}
			}

			for _, key := range l.Labels.NumbersOrder[f] {
				add(numberCandidate(gc, l.Labels.Numbers[f][key]))
			}

			for _, key := range l.Labels.PointsOrder[f] {
				add(pointCandidate(gc, l.Labels.Points[f][key]))
			}

			roadNameCandidates(gc, l.Labels.NamesOrder[f], l.Labels.Names[f], scale, add)
		}
	}

	return placeAll(candidates, obstacles, prior, metresPerPixel)
}

// placeAll places candidates in their fixed order (priority, rank, key, then
// the order they were offered in): a candidate is left out if it overlaps a
// label already placed or an obstacle, or breaks a repeat rule. prior are
// labels placed before, as obstacles and for the repeat rules.
func placeAll(candidates []labelCandidate, obstacles []*geos.Geom, prior []placedLabel, metresPerPixel float64) []placedLabel {
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.priority != b.priority {
			return a.priority < b.priority
		}
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.key != b.key {
			return a.key < b.key
		}

		return a.seq < b.seq
	})

	index := newLabelIndex(metresPerPixel)
	for _, o := range obstacles {
		index.add(o)
	}
	for _, p := range prior {
		index.add(p.footprint)
		index.recordRules(p.repeats, p.mapX, p.mapY, p.footprint)
	}

	var placed []placedLabel

	for _, c := range candidates {
		// a label covers its anchor, so an anchor that is already too close to
		// a repeat, or already inside a placed label, settles it without the
		// layout (the same decision, much cheaper)
		if c.anchor != nil && (index.repeats(c, c.anchor) || index.overlaps(c.anchor)) {
			continue
		}

		// the cells of the repeat rules depend only on the candidate, not on
		// where it is laid out
		if index.cellTaken(c) {
			continue
		}

		footprint, drawing, ok := c.place()
		if !ok || index.overlaps(footprint) || index.repeats(c, footprint) {
			continue
		}

		index.add(footprint)
		index.recordRules(c.repeats, c.mapX, c.mapY, footprint)
		placed = append(placed, placedLabel{footprint: footprint, drawing: drawing, repeats: c.repeats, mapX: c.mapX, mapY: c.mapY})
	}

	return placed
}

// pointCandidate is a label centred on a point: a place name, spot height,
// station, site and so on.
func pointCandidate(gc *draw2dimg.GraphicContext, l types.MapLabel) labelCandidate {
	priority, rank := prioOtherPoint, 0

	switch {
	case l.FeatCode == types.FEAT_HEIGHTED_POINT: //nolint:misspell
		priority = prioSpotHeight
	case l.FontHeight == "Extra Large":
		priority = prioPlaceLarge
	case l.FontHeight == "Large":
		priority, rank = prioPlaceLarge, 1
	case l.FontHeight == "Medium":
		priority = prioPlaceMedium
	}

	return labelCandidate{
		priority: priority,
		rank:     rank,
		key:      featureKey(l),
		mapX:     l.Geometry.X(),
		mapY:     l.Geometry.Y(),
		repeats:  []repeatRule{sameLabel("point:"+l.Label, pointCellPixels)},
		place: func() (*geos.Geom, LabelDrawing, bool) {
			footprint := l.Footprint()
			if footprint == nil {
				return nil, LabelDrawing{}, false
			}

			// a station's or spot height's dot is drawn with the map's
			// geometry, so it shows whether or not its name fits; the name
			// is beside it (besideDot) and keeps clear of it (dotBoxes)
			setLabelFont(gc, &l)

			return footprint, mapLabelDrawing(l, false), true
		},
	}
}

// placeNameShifts are where else a place name is tried, in multiples of its
// width and height from its point: above, below, left, right. OS sets names
// clear of the symbols beside them in the same way.
var placeNameShifts = [][2]float64{{0, -1}, {0, 1}, {-0.5, 0}, {0.5, 0}}

// shiftedPointCandidate is a place name moved off its point by shift (see
// placeNameShifts), tried after every label of its priority and rank placed
// on its point (keys starting "~" sort after feature keys). It shares
// the label's repeat rules, so a name is placed once at most. Names set at
// an angle are not moved.
func shiftedPointCandidate(gc *draw2dimg.GraphicContext, l types.MapLabel, shift [2]float64, i int) (labelCandidate, bool) {
	if l.Rotation != 0 || l.Dimensions.Center == nil || l.Dimensions.Width == nil || l.Dimensions.Height == nil {
		return labelCandidate{}, false
	}

	moved := l
	centre := *l.Dimensions.Center
	moved.SetCenter([]float64{
		centre[0] + shift[0]**l.Dimensions.Width,
		centre[1] + shift[1]**l.Dimensions.Height,
	})

	c := pointCandidate(gc, moved)
	c.key = fmt.Sprintf("~%d|%s", i, c.key)

	return c, true
}

// numberCandidate is a road number or motorway junction number in a box.
func numberCandidate(gc *draw2dimg.GraphicContext, l types.MapLabel) labelCandidate {
	c := labelCandidate{
		priority: prioRoadNumber,
		rank:     roadClassRank(l.FeatCode),
		key:      featureKey(l),
		repeats: []repeatRule{
			sameLabel("number:"+l.Label, roadNumberCellPixels),
			{key: "numbers", minDistance: roadNumberSpacingPixels},
		},
	}

	// a junction is a point; a road number sits at the middle of its road
	centre := l.Geometry.Centroid()
	c.mapX, c.mapY = centre.X(), centre.Y()

	if l.FeatCode == types.FEAT_MOTORWAY_JN {
		c.priority, c.rank = prioMotorwayJunction, 0
		c.repeats = []repeatRule{sameLabel("junction:"+l.Label, junctionCellPixels)}
	}

	c.place = func() (*geos.Geom, LabelDrawing, bool) {
		if l.Dimensions.Envelope == nil {
			return nil, LabelDrawing{}, false
		}
		setLabelFont(gc, &l)

		return l.Dimensions.Envelope, mapLabelDrawing(l, true), true
	}

	return c
}

// roadNameCandidates offers a candidate for each feature of each road name,
// anchored at the feature's midpoint and laid out along the road joined from
// every feature sharing the name (see placeRoadNameAt). Features are offered
// longest first, so the longest stretches are tried first.
func roadNameCandidates(gc *draw2dimg.GraphicContext, order []string, labels map[string]types.MapLabel, scale func(x, y float64) (float64, float64), add func(labelCandidate)) {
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

		// road names aren't bold, and are spaced out along the road a little,
		// as OS letters them
		tf := features[0].TypeFace
		tf.Spacing = roadNameTracking * tf.Size
		face := fonts.GetFace(gc, draw2d.FontData{
			Name:   tf.Name,
			Family: draw2d.FontFamilySans,
			Style:  draw2d.FontStyleNormal,
		}, tf.Size)
		tf.Face = face

		var offered []*geos.Geom

		for _, l := range features {
			anchor := midpoint(l.Geometry)
			if anchor == nil {
				continue
			}

			ax, ay := scale(anchor.X(), anchor.Y())

			// OS splits a street into many short features, so neighbouring
			// anchors are often only a few pixels apart and would give almost
			// the same layout; offer only anchors anchorSpacingPixels apart
			// (decided by the fixed feature order, so the same in every tile)
			point := geos.NewPointFromXY(ax, ay)
			if tooClose(offered, point, anchorSpacingPixels) {
				continue
			}
			offered = append(offered, point)

			length := l.Geometry.Length()

			// the road near the anchor, worked out by the first position
			// tried there and shared by the rest
			var road *roadNameLine
			var roadDone, roadOK bool
			roadAt := func() (*roadNameLine, bool) {
				if !roadDone {
					roadDone = true
					if chain := nearest(chains, anchor); chain != nil {
						road, roadOK = newRoadNameLine(name, chain, anchor, scale, tf)
					}
				}

				return road, roadOK
			}

			candidate := func(shift float64, key string, anchorPoint *geos.Geom) labelCandidate {
				return labelCandidate{
					priority: prioRoadName,
					rank:     roadClassRank(l.FeatCode),
					key:      key,
					anchor:   anchorPoint,
					mapX:     anchor.X(),
					mapY:     anchor.Y(),
					repeats:  []repeatRule{sameLabel("name:"+name, nameCellPixels)},
					place: func() (*geos.Geom, LabelDrawing, bool) {
						road, ok := roadAt()
						if !ok {
							return nil, LabelDrawing{}, false
						}

						fonts.SetFont(gc, tf)
						glyphs, footprint, ok := road.place(gc, name, shift, tf)
						if !ok {
							return nil, LabelDrawing{}, false
						}

						drawing := LabelDrawing{Font: labelFont(tf)}
						for _, glyph := range glyphs {
							drawing.Texts = append(drawing.Texts, LabelText{
								X: glyph.Pos[0], Y: glyph.Pos[1], Rotation: glyph.Rotation, Text: string(glyph.Char),
							})
						}

						return footprint, drawing, true
					},
				}
			}

			// centred on the anchor: the name, then longest feature first, as
			// offered
			add(candidate(0, fmt.Sprintf("%s|%020.6f|%s", name, 1e12-length, l.ID), point))

			// moved along the road, tried after every centred place for the
			// name ("~" sorts after the digits). A moved name need not cover
			// the anchor, so it has none to check early.
			for i, shift := range roadNameShifts {
				add(candidate(shift, fmt.Sprintf("%s|~%d|%020.6f|%s", name, i, 1e12-length, l.ID), nil))
			}
		}
	}
}

// featureKey orders labels of one priority and rank by feature, the same way
// in every tile.
func featureKey(l types.MapLabel) string {
	return fmt.Sprintf("%08d|%s", l.FeatCode, l.ID)
}

func tooClose(points []*geos.Geom, p *geos.Geom, distance float64) bool {
	for _, q := range points {
		if p.Distance(q) < distance {
			return true
		}
	}

	return false
}

func setLabelFont(gc *draw2dimg.GraphicContext, l *types.MapLabel) {
	if l.TypeFace.Face == nil {
		l.TypeFace.Face = fonts.GetFace(gc, l.TypeFace.FontData, l.TypeFace.Size)
	}

	fonts.SetFont(gc, l.TypeFace)
}

// roadClassRank orders road labels by road class, most important first.
func roadClassRank(f types.FeatCode) int {
	switch f { //nolint:exhaustive // every other feature code ranks last
	case types.FEAT_MOTORWAY, types.FEAT_MOTORWAY_COLLAPSED_DUAL_CARRIAGEWAY:
		return 0
	case types.FEAT_PRIMARY_ROAD, types.FEAT_PRIMARY_ROAD_COLLAPSED_DUAL_CARRIAGEWAY:
		return 1
	case types.FEAT_A_ROAD, types.FEAT_A_ROAD_COLLAPSED_DUAL_CARRIAGEWAY:
		return 2
	case types.FEAT_B_ROAD, types.FEAT_B_ROAD_COLLAPSED_DUAL_CARRIAGEWAY:
		return 3
	case types.FEAT_MINOR_ROAD, types.FEAT_MINOR_ROAD_COLLAPSED_DUAL_CARRIAGEWAY:
		return 4
	case types.FEAT_LOCAL_STREET:
		return 5
	case types.FEAT_PRIVATE_ROAD:
		return 6
	case types.FEAT_PEDESTRIAN_STREET:
		return 7
	}

	return 8
}

// labelIndex holds placed labels (tile pixels) for collision and repeat
// checks, bucketed on a grid so each check only looks at nearby labels.
type labelIndex struct {
	cells  map[[2]int][]int
	geoms  []*geos.Geom
	boxes  []*geos.Box2D
	placed map[string][]*geos.Geom

	// repeat rule cells taken, and the metres per pixel that size them
	taken          map[string]bool
	metresPerPixel float64
}

const labelIndexCell = 64.0

func newLabelIndex(metresPerPixel float64) *labelIndex {
	return &labelIndex{
		cells:          make(map[[2]int][]int),
		placed:         make(map[string][]*geos.Geom),
		taken:          make(map[string]bool),
		metresPerPixel: metresPerPixel,
	}
}

func cellRange(b *geos.Box2D) (int, int, int, int) {
	return int(math.Floor(b.MinX / labelIndexCell)), int(math.Floor(b.MinY / labelIndexCell)),
		int(math.Floor(b.MaxX / labelIndexCell)), int(math.Floor(b.MaxY / labelIndexCell))
}

func (ix *labelIndex) add(g *geos.Geom) {
	i := len(ix.geoms)
	b := g.Bounds()
	ix.geoms = append(ix.geoms, g)
	ix.boxes = append(ix.boxes, b)

	x0, y0, x1, y1 := cellRange(b)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			ix.cells[[2]int{x, y}] = append(ix.cells[[2]int{x, y}], i)
		}
	}
}

// overlaps reports whether g overlaps any label or obstacle in the index.
func (ix *labelIndex) overlaps(g *geos.Geom) bool {
	b := g.Bounds()
	checked := make(map[int]bool)

	x0, y0, x1, y1 := cellRange(b)
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for _, i := range ix.cells[[2]int{x, y}] {
				if checked[i] {
					continue
				}
				checked[i] = true

				if b.Intersects(ix.boxes[i]) && g.Intersects(ix.geoms[i]) {
					return true
				}
			}
		}
	}

	return false
}

// ruleCell names the grid cell (fixed to the map) of a label at mapX, mapY
// under rule.
func (ix *labelIndex) ruleCell(rule repeatRule, mapX, mapY float64) string {
	size := rule.cellPixels * ix.metresPerPixel

	return fmt.Sprintf("%s|%d|%d", rule.key, int64(math.Floor(mapX/size)), int64(math.Floor(mapY/size)))
}

// repeats reports whether placing candidate c, covering g, would break one
// of its repeat rules.
// cellTaken reports whether a cell of one of c's repeat rules already holds a
// copy of its label.
func (ix *labelIndex) cellTaken(c labelCandidate) bool {
	for _, rule := range c.repeats {
		if rule.cellPixels > 0 && ix.taken[ix.ruleCell(rule, c.mapX, c.mapY)] {
			return true
		}
	}

	return false
}

func (ix *labelIndex) repeats(c labelCandidate, g *geos.Geom) bool {
	for _, rule := range c.repeats {
		if rule.cellPixels > 0 && ix.taken[ix.ruleCell(rule, c.mapX, c.mapY)] {
			return true
		}

		if rule.minDistance > 0 {
			for _, other := range ix.placed[rule.key] {
				if g.Distance(other) < rule.minDistance {
					return true
				}
			}
		}
	}

	return false
}

// recordRules records a label placed at mapX, mapY covering g for its repeat
// rules.
func (ix *labelIndex) recordRules(rules []repeatRule, mapX, mapY float64, g *geos.Geom) {
	for _, rule := range rules {
		if rule.cellPixels > 0 {
			ix.taken[ix.ruleCell(rule, mapX, mapY)] = true
		}
		ix.placed[rule.key] = append(ix.placed[rule.key], g)
	}
}
