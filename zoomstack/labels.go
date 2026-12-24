package zoomstack

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/golang/freetype/truetype"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/labelblocks"
	"go-uk-maps/makeimage"
	"go-uk-maps/webtile"
)

// LabelNamespace is the name Zoomstack's label blocks are stored under.
const LabelNamespace = "zoomstack"

// Text layout as MapLibre lays out Road's labels, where the stylesheet does
// not say otherwise: names wrap at 10 ems, lines are 1.2 ems apart, and a
// label keeps 2 pixels clear of the next.
const (
	maxWidthEms  = 10
	lineHeight   = 1.2
	textPadding  = 2.0
	pointCellPx  = 200.0 // copies of one name, one per cell (see makeimage)
	lineCellPx   = 250.0 // copies of one road name or number at the least
	fontNameBase = "zoomstack-"
)

// labelFonts are Road's faces, registered once in draw2d's font cache under
// fontNameBase and their stylesheet names, and kept for measuring text.
var (
	labelFonts     map[string]*truetype.Font
	errLabelFonts  error
	labelFontsOnce sync.Once
)

func loadLabelFonts() (map[string]*truetype.Font, error) {
	labelFontsOnce.Do(func() {
		labelFonts, errLabelFonts = Fonts()
		if errLabelFonts != nil {
			return
		}

		cache := draw2d.GetGlobalFontCache()
		for name, f := range labelFonts {
			cache.Store(draw2d.FontData{Name: fontNameBase + name}, f)
		}
	})

	return labelFonts, errLabelFonts
}

// LabelZoom is the zoom Zoomstack's labels for web zoom z are decided at: a
// 1x tile's render zoom (see webtile.Tile.RenderZoom). Each web zoom has its
// own labels, as Road's sizes and classes change zoom by zoom.
func LabelZoom(z int) float64 {
	return webtile.Tile{Z: z, Scale: 1}.RenderZoom()
}

// webZoom is the web zoom whose labels are decided at a label zoom.
func webZoom(labelZoom float64) int {
	for z := 0; z <= webtile.MaxWebZoom; z++ {
		if math.Abs(LabelZoom(z)-labelZoom) < 1e-9*labelZoom {
			return z
		}
	}

	return -1
}

// region is the area a label block is decided over: its top left corner in
// global pixels, its size in pixels, and metres per pixel.
type region struct {
	x0, y0, size, mpp float64
}

func (g region) box() [4]float64 {
	west, north := g.x0*g.mpp, -g.y0*g.mpp

	return [4]float64{west, north - g.size*g.mpp, west + g.size*g.mpp, north}
}

// toPixels turns National Grid metres into region pixels.
func (g region) toPixels(e, n float64) (float64, float64) {
	return e/g.mpp - g.x0, -n/g.mpp - g.y0
}

// decideBlock decides the labels of a label block (see labelblocks): Road's
// label layers' candidates from the data within the block's margin, placed by
// the placement engine, keeping those anchored in the block.
func (r *Renderer) decideBlock(k labelblocks.Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error) {
	z := webZoom(k.Zoom)
	if z < 0 {
		return nil, fmt.Errorf("label zoom %v is no web zoom's", k.Zoom)
	}

	g := region{
		x0:   float64(k.BX*labelblocks.BlockPixels - labelblocks.MarginPixels),
		y0:   float64(k.BY*labelblocks.BlockPixels - labelblocks.MarginPixels),
		size: float64(labelblocks.BlockPixels + 2*labelblocks.MarginPixels),
		mpp:  10 / k.Zoom,
	}

	candidates, obstacles, err := r.labelCandidates(z, g)
	if err != nil {
		return nil, err
	}

	keep := func(mapX, mapY float64) bool {
		return math.Floor(mapX/g.mpp/labelblocks.BlockPixels) == float64(k.BX) &&
			math.Floor(-mapY/g.mpp/labelblocks.BlockPixels) == float64(k.BY)
	}

	return makeimage.PlaceCandidates(candidates, obstacles, prior, keep, g.x0, g.y0, g.mpp), nil
}

// labelCandidates are the candidates of Road's label layers at web zoom z
// over a region, and the obstacles they keep clear of (station and airport
// symbols).
func (r *Renderer) labelCandidates(z int, g region) ([]makeimage.Candidate, []*geos.Geom, error) {
	fs, err := loadLabelFonts()
	if err != nil {
		return nil, nil, err
	}

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	gc := draw2dimg.NewGraphicContext(img)
	gc.SetDPI(72)

	zoom := float64(z) - 1 // the style's zoom: OS's styles are for 512 pixel tiles
	fetched := map[string][]feature{}
	faces := map[string]fonts.TypeFace{}

	var (
		candidates []makeimage.Candidate
		obstacles  []*geos.Geom
	)

	for i, l := range r.style.Layers {
		if l.Type != "symbol" || !l.Shown(zoom) || l.Layout["text-field"] == nil {
			continue
		}

		features, ok := fetched[l.SourceLayer]
		if !ok {
			features, err = r.fetch(l.SourceLayer, z, g.box(), g.mpp, true)
			if err != nil {
				return nil, nil, fmt.Errorf("layer %q: %w", l.ID, err)
			}

			fetched[l.SourceLayer] = features
		}

		// layers higher in the stylesheet are placed first, as MapLibre
		// places them
		ls := layerLabels{l: l, zoom: zoom, priority: len(r.style.Layers) - i, g: g, gc: gc, fonts: fs, faces: faces}

		var matched []feature

		for _, f := range features {
			if l.Filter == nil {
				matched = append(matched, f)
			} else if b, _ := Eval(l.Filter, zoom, f.props).(bool); b {
				matched = append(matched, f)
			}
		}

		cs, obs := ls.candidates(matched, r.sprites[1])
		candidates = append(candidates, cs...)
		obstacles = append(obstacles, obs...)
	}

	return candidates, obstacles, nil
}

// layerLabels makes one label layer's candidates.
type layerLabels struct {
	l        StyleLayer
	zoom     float64
	priority int
	g        region
	gc       *draw2dimg.GraphicContext
	fonts    map[string]*truetype.Font
	faces    map[string]fonts.TypeFace // faces by font and size: made once
}

func (ls layerLabels) candidates(features []feature, sp *sprites) ([]makeimage.Candidate, []*geos.Geom) {
	if ls.placement() == "line" {
		return ls.lineCandidates(features), nil
	}

	var (
		out       []makeimage.Candidate
		obstacles []*geos.Geom
	)

	for _, f := range features {
		if f.geom.TypeID() != geos.TypeIDPoint {
			continue
		}

		text := ls.text(f)
		if text == "" {
			continue
		}

		var icon *geos.Geom
		if v, ok := ls.l.Layout["icon-image"]; ok && sp != nil {
			icon = sp.box(asString(Eval(v, ls.zoom, f.props)), Float(ls.l.Layout, "icon-size", ls.zoom, f.props, 1), ls.g, f)
			if icon != nil {
				obstacles = append(obstacles, icon)
			}
		}

		if c, ok := ls.pointCandidate(f, text); ok {
			out = append(out, c)
		}
	}

	return out, obstacles
}

func (ls layerLabels) placement() string {
	if p, ok := ls.l.Layout["symbol-placement"].(string); ok {
		return p
	}

	return "point"
}

// text is a feature's label: the layer's text field, upper-cased if the
// layer says so.
func (ls layerLabels) text(f feature) string {
	t := strings.TrimSpace(asString(Eval(ls.l.Layout["text-field"], ls.zoom, f.props)))
	if ls.l.Layout["text-transform"] == "uppercase" {
		t = strings.ToUpper(t)
	}

	return t
}

// face is the layer's font at its size for a feature, with its colour and
// halo.
func (ls layerLabels) face(f feature) (fonts.TypeFace, *truetype.Font) {
	name := regularFont
	if v, ok := ls.l.Layout["text-font"].([]any); ok && len(v) > 0 {
		name = asString(v[0])
	}

	tt, ok := ls.fonts[name]
	if !ok {
		name, tt = regularFont, ls.fonts[regularFont]
	}

	size := Float(ls.l.Layout, "text-size", ls.zoom, f.props, 16)
	opacity := Float(ls.l.Paint, "text-opacity", ls.zoom, f.props, 1)

	fill, ok := Colour(ls.l.Paint, "text-color", "", ls.zoom, f.props)
	if !ok {
		fill = color.NRGBA{0, 0, 0, 255}
	}

	tf := fonts.TypeFace{
		Name:     fontNameBase + name,
		Size:     size,
		Color:    premultiplied(fill, opacity),
		FontData: draw2d.FontData{Name: fontNameBase + name},
		Face:     ls.faceOf(name, tt, size).Face,
		Spacing:  Float(ls.l.Layout, "text-letter-spacing", ls.zoom, f.props, 0) * size,
	}

	if halo, ok := Colour(ls.l.Paint, "text-halo-color", "", ls.zoom, f.props); ok {
		// the halo reaches its width beyond the glyphs: a stroke twice as wide
		if w := Float(ls.l.Paint, "text-halo-width", ls.zoom, f.props, 0); w > 0 {
			tf.StrokeStyle = draw2d.StrokeStyle{Color: premultiplied(halo, opacity), Width: 2 * w}
		}
	}

	return tf, tt
}

// faceOf is a font's face at a size, made once.
func (ls layerLabels) faceOf(name string, tt *truetype.Font, size float64) fonts.TypeFace {
	key := fmt.Sprint(name, "|", size)

	f, ok := ls.faces[key]
	if !ok {
		f = fonts.TypeFace{Face: truetype.NewFace(tt, &truetype.Options{Size: size, DPI: 72})}
		ls.faces[key] = f
	}

	return f
}

func premultiplied(c color.NRGBA, opacity float64) color.RGBA {
	a := float64(c.A) * math.Max(0, math.Min(1, opacity)) / 255
	m := func(v uint8) uint8 { return uint8(math.Round(float64(v) * a)) }

	return color.RGBA{m(c.R), m(c.G), m(c.B), uint8(math.Round(a * 255))}
}

// lineCandidates lays a layer's text along its lines: features sharing a text
// share their candidates' repeat rule, one copy per cell of the layer's
// symbol spacing.
func (ls layerLabels) lineCandidates(features []feature) []makeimage.Candidate {
	type group struct {
		ids   []string
		lines []*geos.Geom
		f     feature
	}

	groups := map[string]*group{}

	var order []string

	for _, f := range features {
		text := ls.text(f)
		if text == "" || f.geom.TypeID() == geos.TypeIDPoint {
			continue
		}

		grp, ok := groups[text]
		if !ok {
			grp = &group{f: f}
			groups[text] = grp
			order = append(order, text)
		}

		grp.ids = append(grp.ids, f.id)
		grp.lines = append(grp.lines, f.geom)
	}

	out := make([]makeimage.Candidate, 0, 3*len(order))

	for _, text := range order {
		grp := groups[text]
		tf, _ := ls.face(grp.f)
		cell := math.Max(Float(ls.l.Layout, "symbol-spacing", ls.zoom, grp.f.props, lineCellPx), lineCellPx)

		base := makeimage.Candidate{
			Priority: ls.priority,
			Repeats:  []makeimage.StoredRepeat{{Key: ls.l.ID + ":" + text, CellPixels: cell, MinDistance: 100}},
		}

		out = append(out, makeimage.LineCandidates(ls.gc, text, grp.ids, grp.lines, tf, base, ls.g.toPixels)...)
	}

	return out
}

// pointCandidate is a label at a point: centred on it, or, for a layer
// anchored on the left (stations, airports), starting to the right of it by
// the layer's text offset, beside its symbol.
func (ls layerLabels) pointCandidate(f feature, text string) (makeimage.Candidate, bool) {
	tf, tt := ls.face(f)
	px, py := ls.g.toPixels(f.geom.X(), f.geom.Y())

	lines := wrap(text, tf, maxWidthEms*tf.Size)
	widths := make([]float64, len(lines))
	width := 0.0

	for i, line := range lines {
		widths[i] = advance(tf, line)
		width = math.Max(width, widths[i])
	}

	lh := lineHeight * tf.Size
	if v, ok := ls.l.Layout["text-line-height"]; ok {
		lh = asFloat(Eval(v, ls.zoom, f.props)) * tf.Size
	}

	height := lh * float64(len(lines))
	ascent := ascentOf(tt, tf.Size)

	left := ls.l.Layout["text-anchor"] == "left"

	x0, y0 := px-width/2, py-height/2
	if left {
		dx := 0.0
		if off, ok := Eval(ls.l.Layout["text-offset"], ls.zoom, f.props).([]any); ok && len(off) > 0 {
			dx = asFloat(off[0]) * tf.Size
		}

		x0 = px + dx
	}

	drawing := makeimage.LabelDrawing{Font: labelFontOf(tf)}

	for i, line := range lines {
		lx := x0 + (width-widths[i])/2
		if left {
			lx = x0
		}

		baseline := y0 + float64(i)*lh + (lh-tf.Size)/2 + ascent
		drawing.Texts = append(drawing.Texts, runs(tf, line, lx, baseline)...)
	}

	pad := Float(ls.l.Layout, "text-padding", ls.zoom, f.props, textPadding) + tf.StrokeStyle.Width/2
	footprint := geos.NewGeomFromBounds(x0-pad, y0-pad, x0+width+pad, y0+height+pad)

	return makeimage.Candidate{
		Priority: ls.priority,
		Key:      fmt.Sprintf("%s|%s", text, f.id),
		Anchor:   geos.NewPointFromXY(x0+width/2, y0+height/2),
		MapX:     f.geom.X(),
		MapY:     f.geom.Y(),
		Repeats:  []makeimage.StoredRepeat{{Key: ls.l.ID + ":" + text, CellPixels: pointCellPx, MinDistance: 100}},
		Place: func() (*geos.Geom, makeimage.LabelDrawing, bool) {
			return footprint, drawing, true
		},
	}, true
}

// labelFontOf is how a stored label records its font.
func labelFontOf(tf fonts.TypeFace) makeimage.LabelFont {
	f := makeimage.LabelFont{Name: tf.Name, Size: tf.Size, Color: tf.Color, StrokeWidth: tf.StrokeStyle.Width}

	if c, ok := tf.StrokeStyle.Color.(color.RGBA); ok {
		f.Stroke = &c
	}

	return f
}

// runs are a line of text as drawn from (x, baseline): one run, or a run a
// letter if the letters are spaced out.
func runs(tf fonts.TypeFace, line string, x, baseline float64) []makeimage.LabelText {
	if tf.Spacing == 0 {
		return []makeimage.LabelText{{X: x, Y: baseline, Text: line}}
	}

	var out []makeimage.LabelText

	for _, r := range line {
		out = append(out, makeimage.LabelText{X: x, Y: baseline, Text: string(r)})
		x += glyphAdvance(tf, r) + tf.Spacing
	}

	return out
}

// advance is a line's width, letter spacing included.
func advance(tf fonts.TypeFace, line string) float64 {
	w := 0.0
	n := 0

	for _, r := range line {
		w += glyphAdvance(tf, r)
		n++
	}

	if n > 1 {
		w += tf.Spacing * float64(n-1)
	}

	return w
}

func glyphAdvance(tf fonts.TypeFace, r rune) float64 {
	return fonts.GetGlyphWidth(tf, r)
}

func ascentOf(tt *truetype.Font, size float64) float64 {
	b := tt.Bounds(1000)

	return float64(b.Max.Y) / 1000 * size
}

// wrap breaks text into lines of at most maxWidth pixels, at spaces, as
// MapLibre wraps point labels.
func wrap(text string, tf fonts.TypeFace, maxWidth float64) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}

	lines := []string{words[0]}

	for _, w := range words[1:] {
		last := lines[len(lines)-1]
		if try := last + " " + w; advance(tf, try) <= maxWidth {
			lines[len(lines)-1] = try
		} else {
			lines = append(lines, w)
		}
	}

	return lines
}

// box is a symbol's box in region pixels, centred on the feature: an
// obstacle labels keep clear of. Nil for a symbol the sheet lacks.
func (s *sprites) box(name string, size float64, g region, f feature) *geos.Geom {
	it, ok := s.items[name]
	if !ok || size <= 0 {
		return nil
	}

	ratio := it.PixelRatio
	if ratio <= 0 {
		ratio = 1
	}

	w, h := float64(it.Width)/ratio*size, float64(it.Height)/ratio*size
	x, y := g.toPixels(f.geom.X(), f.geom.Y())

	return geos.NewGeomFromBounds(x-w/2, y-h/2, x+w/2, y+h/2)
}
