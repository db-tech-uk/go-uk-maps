package zoomstack

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/database"
	"go-uk-maps/labelblocks"
	"go-uk-maps/makeimage"
	"go-uk-maps/webtile"
)

// fillExtrusion is the style layer type of OS's 3D buildings, drawn flat.
const fillExtrusion = "fill-extrusion"

// marginPixels is how far beyond the tile features are fetched, in CSS
// pixels: wide road casings and symbols reach in from outside.
const marginPixels = 40

// Renderer draws Zoomstack tiles from the database.
type Renderer struct {
	db      database.StorageEngine
	style   *Style
	sprites map[int]*sprites // by tile scale
	labels  *labelblocks.Service
}

// New makes a renderer over db.
func New(db database.StorageEngine) (*Renderer, error) {
	style, err := LoadRoad()
	if err != nil {
		return nil, err
	}

	r := &Renderer{db: db, style: style, sprites: map[int]*sprites{}}

	for scale, name := range map[int]string{1: "sprites", 2: "sprites@2x"} {
		s, err := loadSprites(name)
		if err != nil {
			return nil, err
		}

		r.sprites[scale] = s
	}

	if _, err := loadLabelFonts(); err != nil {
		return nil, err
	}

	r.labels = labelblocks.NewWith(db, LabelNamespace, r.decideBlock)

	return r, nil
}

// Labels is the service deciding and storing Zoomstack's labels, block by
// block at each zoom (see LabelZoom).
func (r *Renderer) Labels() *labelblocks.Service {
	return r.labels
}

// feature is a fetched feature: its properties, as the style reads them,
// and its geometry clipped to the area drawn and simplified to the pixel.
type feature struct {
	id    string
	props Props
	geom  *geos.Geom
}

// key names the feature's properties: the style's expressions read only
// these, so features with the same key are styled alike.
func (f feature) key() string {
	return fmt.Sprint(f.props[propType], "|", f.props[propLevel])
}

// tileDrawing is the state of one tile being drawn.
type tileDrawing struct {
	r        *Renderer
	tile     webtile.Tile
	plan     webtile.Plan
	zoom     float64 // the style's zoom: OS's styles are for 512 pixel tiles
	scale    float64 // source pixels per CSS pixel
	box      [4]float64
	features map[string][]feature // by data layer, fetched when first drawn
	img      *image.RGBA
	gc       *draw2dimg.GraphicContext
}

// Draw draws a tile, at web zooms MinZoom to MaxZoom.
func (r *Renderer) Draw(tile webtile.Tile) (*image.RGBA, error) {
	if tile.Z < MinZoom || tile.Z > MaxZoom {
		return nil, fmt.Errorf("zoom %d: Zoomstack is drawn at zooms %d to %d", tile.Z, MinZoom, MaxZoom)
	}

	plan := webtile.NewPlan(tile)
	mpp := plan.MetresPerPixel
	scale := float64(tile.Scale)
	margin := marginPixels * scale * mpp

	d := &tileDrawing{
		r: r, tile: tile, plan: plan,
		zoom:  float64(tile.Z) - 1,
		scale: scale,
		box: [4]float64{
			plan.West - margin, plan.North - float64(plan.Height)*mpp - margin,
			plan.West + float64(plan.Width)*mpp + margin, plan.North + margin,
		},
		features: map[string][]feature{},
		img:      image.NewRGBA(image.Rect(0, 0, plan.Width, plan.Height)),
	}

	d.gc = draw2dimg.NewGraphicContext(d.img)
	d.gc.SetDPI(72) // font sizes in pixels, as the style gives them

	for _, l := range r.style.Layers {
		if !l.Shown(d.zoom) {
			continue
		}

		var err error

		switch l.Type {
		case "background":
			err = d.background(l)
		case "fill", fillExtrusion:
			err = d.fill(l)
		case "line":
			err = d.line(l)
		case "symbol":
			err = d.icons(l)
		}

		if err != nil {
			return nil, fmt.Errorf("layer %q: %w", l.ID, err)
		}
	}

	if err := d.drawLabels(); err != nil {
		return nil, err
	}

	return plan.Resample(d.img), nil
}

// drawLabels draws the tile's labels, decided once for the zoom (see
// decideBlock), over the map.
func (d *tileDrawing) drawLabels() error {
	mpp := d.plan.MetresPerPixel
	ox, oy := d.plan.West/mpp, -d.plan.North/mpp
	k := float64(d.tile.Scale) // labels are decided at 1x

	stored, err := d.r.labels.LabelsAt(LabelZoom(d.tile.Z), 1/k, ox, oy, ox+float64(d.plan.Width), oy+float64(d.plan.Height))
	if err != nil {
		return fmt.Errorf("labels: %w", err)
	}

	return makeimage.DrawStored(d.gc, stored, ox, oy, k, d.plan.Width, d.plan.Height)
}

// background fills the tile with the sea, as the vector tiles' sea layer is
// drawn, and the land over it in the style's background colour: the
// GeoPackage holds land, where the vector tiles hold sea.
func (d *tileDrawing) background(l StyleLayer) error {
	sea := color.NRGBA{0xd5, 0xef, 0xf8, 0xff}
	if s, ok := d.r.style.Layer("sea"); ok {
		if c, ok := Colour(s.Paint, "fill-color", "fill-opacity", d.zoom, nil); ok {
			sea = c
		}
	}

	draw.Draw(d.img, d.img.Bounds(), &image.Uniform{sea}, image.Point{}, draw.Src)

	land, ok := Colour(l.Paint, "background-color", "background-opacity", d.zoom, nil)
	if !ok {
		return nil
	}

	features, err := d.fetch("land")
	if err != nil {
		return err
	}

	d.fillAreas(features, land)

	return nil
}

// fill draws a fill layer, by colour. OS's 3D buildings (fill-extrusion)
// are drawn flat, in their colour.
func (d *tileDrawing) fill(l StyleLayer) error {
	if l.SourceLayer == "sea" {
		return nil // drawn as the background
	}

	features, err := d.matching(l)
	if err != nil {
		return err
	}

	groups := map[color.NRGBA][]feature{}

	var order []color.NRGBA

	colours := map[string]color.NRGBA{}

	for _, f := range features {
		k := f.key()

		c, ok := colours[k]
		if !ok {
			c, _ = Colour(l.Paint, colourProp(l), opacityProp(l), d.zoom, f.props)
			colours[k] = c
		}

		if c.A == 0 {
			continue
		}

		if _, seen := groups[c]; !seen {
			order = append(order, c)
		}

		groups[c] = append(groups[c], f)
	}

	for _, c := range order {
		d.fillAreas(groups[c], c)
	}

	return nil
}

// fillAreas fills features in a colour, as one path. Every outer ring runs
// one way round and every hole the other, and the path is filled by the
// non-zero rule: where pieces of an area clipped to squares meet, their
// part-covered pixels add up to full cover, so no seam shows, and where
// translucent features overlap they are not darkened twice.
func (d *tileDrawing) fillAreas(features []feature, c color.NRGBA) {
	d.gc.SetFillColor(c)
	d.gc.SetFillRule(draw2d.FillRuleWinding)

	path := false

	for _, f := range features {
		for _, poly := range polygons(f.geom) {
			if d.ring(poly.ExteriorRing(), true) {
				path = true
			}

			for i := range poly.NumInteriorRings() {
				d.ring(poly.InteriorRing(i), false)
			}
		}
	}

	if path {
		d.gc.Fill()
	}
}

// ring adds a polygon ring to the path, outer rings one way round (positive
// area in pixel space) and holes the other.
func (d *tileDrawing) ring(r *geos.Geom, outer bool) bool {
	coords := r.CoordSeq().ToCoords()
	if len(coords) < 3 {
		return false
	}

	pts := make([][2]float64, len(coords))
	area := 0.0

	for i, xy := range coords {
		pts[i][0], pts[i][1] = d.toPixels(xy)
		if i > 0 {
			area += pts[i-1][0]*pts[i][1] - pts[i][0]*pts[i-1][1]
		}
	}

	if (area > 0) != outer {
		slices.Reverse(pts)
	}

	d.gc.MoveTo(pts[0][0], pts[0][1])

	for _, p := range pts[1:] {
		d.gc.LineTo(p[0], p[1])
	}

	d.gc.Close()

	return true
}

// line draws a line layer: features with the same colour, width and dashes
// are stroked as one path.
func (d *tileDrawing) line(l StyleLayer) error {
	features, err := d.matching(l)
	if err != nil {
		return err
	}

	type stroke struct {
		c    color.NRGBA
		w    float64
		dash string
	}

	paint := map[string]stroke{}
	dashes := map[string][]float64{}
	groups := map[stroke][]feature{}

	var order []stroke

	for _, f := range features {
		k := f.key()

		st, ok := paint[k]
		if !ok {
			c, _ := Colour(l.Paint, "line-color", "line-opacity", d.zoom, f.props)
			w := Float(l.Paint, "line-width", d.zoom, f.props, 1) * d.scale
			dash := dashOf(l.Paint, w, d.zoom, f.props)
			st = stroke{c, w, fmt.Sprint(dash)}
			paint[k], dashes[st.dash] = st, dash
		}

		if st.c.A == 0 || st.w <= 0 {
			continue
		}

		if _, seen := groups[st]; !seen {
			order = append(order, st)
		}

		groups[st] = append(groups[st], f)
	}

	d.gc.SetLineCap(capOf(l.Layout))
	d.gc.SetLineJoin(joinOf(l.Layout))

	for _, st := range order {
		d.gc.SetStrokeColor(st.c)
		d.gc.SetLineWidth(st.w)
		d.gc.SetLineDash(dashes[st.dash], 0)

		path := false

		for _, f := range groups[st] {
			for _, line := range lines(f.geom) {
				coords := line.CoordSeq().ToCoords()
				if len(coords) < 2 {
					continue
				}

				d.gc.MoveTo(d.toPixels(coords[0]))

				for _, xy := range coords[1:] {
					d.gc.LineTo(d.toPixels(xy))
				}

				path = true
			}
		}

		if path {
			d.gc.Stroke()
		}
	}

	d.gc.SetLineDash(nil, 0)

	return nil
}

// icons draws a symbol layer's icons (stations, airports); text is drawn
// with the labels.
func (d *tileDrawing) icons(l StyleLayer) error {
	if _, ok := l.Layout["icon-image"]; !ok {
		return nil
	}

	features, err := d.matching(l)
	if err != nil {
		return err
	}

	sp := d.r.sprites[d.tile.Scale]
	if sp == nil {
		sp = d.r.sprites[1]
	}

	for _, f := range features {
		name := asString(Eval(l.Layout["icon-image"], d.zoom, f.props))
		size := Float(l.Layout, "icon-size", d.zoom, f.props, 1)

		if f.geom.TypeID() != geos.TypeIDPoint {
			continue
		}

		x, y := d.toPixels([]float64{f.geom.X(), f.geom.Y()})
		sp.draw(d.img, name, x, y, size*d.scale)
	}

	return nil
}

// matching is the features of a layer's data layer that its filter keeps.
func (d *tileDrawing) matching(l StyleLayer) ([]feature, error) {
	features, err := d.fetch(l.SourceLayer)
	if err != nil || l.Filter == nil {
		return features, err
	}

	var out []feature

	keep := map[string]bool{}

	for _, f := range features {
		k := f.key()

		b, ok := keep[k]
		if !ok {
			b, _ = Eval(l.Filter, d.zoom, f.props).(bool)
			keep[k] = b
		}

		if b {
			out = append(out, f)
		}
	}

	return out, nil
}

// fetch reads a data layer's features for the tile, once.
func (d *tileDrawing) fetch(dataLayer string) ([]feature, error) {
	if fs, ok := d.features[dataLayer]; ok {
		return fs, nil
	}

	out, err := d.r.fetch(dataLayer, d.tile.Z, d.box, d.plan.MetresPerPixel, false)
	if err != nil {
		return nil, err
	}

	d.features[dataLayer] = out

	return out, nil
}

// fetch reads a data layer's features at web zoom z within box (National
// Grid metres: min east, min north, max east, max north), clipped to it and
// simplified to half a pixel of mpp metres. labelled keeps only roads with a
// name or number, for laying labels along.
func (r *Renderer) fetch(dataLayer string, z int, box [4]float64, mpp float64, labelled bool) ([]feature, error) {
	// a context of the fetch's own, so fetches for neighbouring tiles and
	// label blocks do not queue for one
	ctx := geos.NewContext()

	var out []feature

	for _, s := range sources[dataLayer] {
		if !s.draws(z) {
			continue
		}

		extra := ""
		if labelled && dataLayer == "roads" {
			extra = labelledRoads
		}

		rows, geoms, err := r.query(ctx, "zoomstack_"+s.layer, s.columns, box, extra)
		if err != nil {
			return nil, err
		}

		for i, row := range rows {
			if !s.keeps(row.TYPE.String, z) {
				continue
			}

			props := Props{propType: row.TYPE.String, propName: row.NAME.String, propName1: row.NAME1.String,
				propNumber: row.NUMBER.String, propHeight: row.HEIGHT.String}
			if row.LEVEL.Valid {
				props[propLevel] = float64(row.LEVEL.Int64)
			}

			g := geoms[i]

			if g.TypeID() != geos.TypeIDPoint {
				// detail finer than half a pixel cannot be seen
				g = g.ClipByRect(box[0], box[1], box[2], box[3])
				if g == nil || g.IsEmpty() {
					continue
				}

				g = g.Simplify(mpp / 2)
			}

			out = append(out, feature{id: row.ID, props: props, geom: g})
		}
	}

	return out, nil
}

func (d *tileDrawing) toPixels(xy []float64) (float64, float64) {
	return (xy[0] - d.plan.West) / d.plan.MetresPerPixel, (d.plan.North - xy[1]) / d.plan.MetresPerPixel
}

func colourProp(l StyleLayer) string {
	if l.Type == fillExtrusion {
		return "fill-extrusion-color"
	}

	return "fill-color"
}

func opacityProp(l StyleLayer) string {
	if l.Type == fillExtrusion {
		return "fill-extrusion-opacity"
	}

	return "fill-opacity"
}

func capOf(layout map[string]any) draw2d.LineCap {
	switch layout["line-cap"] {
	case "round":
		return draw2d.RoundCap
	case "square":
		return draw2d.SquareCap
	}

	return draw2d.ButtCap
}

func joinOf(layout map[string]any) draw2d.LineJoin {
	switch layout["line-join"] {
	case "round":
		return draw2d.RoundJoin
	case "bevel":
		return draw2d.BevelJoin
	}

	return draw2d.MiterJoin
}

// dashOf is a line's dash pattern in source pixels: the style gives it in
// line widths. Nil for a solid line.
func dashOf(paint map[string]any, w, zoom float64, p Props) []float64 {
	v, ok := paint["line-dasharray"]
	if !ok {
		return nil
	}

	arr, ok := Eval(v, zoom, p).([]any)
	if !ok {
		return nil
	}

	dash := make([]float64, 0, len(arr))
	for _, a := range arr {
		dash = append(dash, math.Max(asFloat(a)*w, 0.5))
	}

	return dash
}

// polygons is the polygons in g.
func polygons(g *geos.Geom) []*geos.Geom {
	switch g.TypeID() {
	case geos.TypeIDPolygon:
		return []*geos.Geom{g}
	case geos.TypeIDMultiPolygon, geos.TypeIDGeometryCollection:
		var out []*geos.Geom
		for i := range g.NumGeometries() {
			out = append(out, polygons(g.Geometry(i))...)
		}

		return out
	case geos.TypeIDPoint, geos.TypeIDLineString, geos.TypeIDLinearRing, geos.TypeIDMultiPoint, geos.TypeIDMultiLineString:
	}

	return nil
}

// lines is the lines in g; polygons' outlines are their rings.
func lines(g *geos.Geom) []*geos.Geom {
	switch g.TypeID() {
	case geos.TypeIDLineString, geos.TypeIDLinearRing:
		return []*geos.Geom{g}
	case geos.TypeIDPolygon:
		return lines(g.Boundary())
	case geos.TypeIDMultiLineString, geos.TypeIDMultiPolygon, geos.TypeIDGeometryCollection:
		var out []*geos.Geom
		for i := range g.NumGeometries() {
			out = append(out, lines(g.Geometry(i))...)
		}

		return out
	case geos.TypeIDPoint, geos.TypeIDMultiPoint:
	}

	return nil
}
