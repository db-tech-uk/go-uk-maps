package overlay

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"

	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/database"
	"go-uk-maps/layerdata"
	"go-uk-maps/webtile"
)

var (
	// ErrUnknownProduct is wrapped by the error for a product with no overlay
	// styles.
	ErrUnknownProduct = errors.New("not an overlay product")
	// ErrUnknownLayer is wrapped by the error for a layer the product has no
	// style for.
	ErrUnknownLayer = errors.New("no such overlay layer")
)

// marginPixels is how far beyond the tile's own pixels features are fetched,
// so lines whose width reaches into the tile are drawn.
const marginPixels = 8

// Source draws an overlay product's layers.
type Source struct {
	db      database.StorageEngine
	product Product
	styles  []Style // in drawing order
}

// NewSource draws a product's layers from db: those listed, or with none
// listed, the product's default layers.
func NewSource(db database.StorageEngine, product string, layers []string) (*Source, error) {
	p, ok := Products[product]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownProduct, product)
	}

	var styles []Style

	if len(layers) == 0 {
		for _, s := range p.Styles {
			if s.Default {
				styles = append(styles, s)
			}
		}
	} else {
		for _, l := range layers {
			s, ok := p.Style(l)
			if !ok {
				return nil, fmt.Errorf("%w: %q in %s", ErrUnknownLayer, l, product)
			}

			styles = append(styles, s)
		}
	}

	sort.SliceStable(styles, func(i, j int) bool { return styles[i].Order < styles[j].Order })

	return &Source{db: db, product: p, styles: styles}, nil
}

// Layers is the source's layers, in drawing order.
func (s *Source) Layers() []string {
	out := make([]string, 0, len(s.styles))
	for _, st := range s.styles {
		out = append(out, st.Layer)
	}

	return out
}

// Draw draws a tile: each layer drawn at the tile's zoom, on a transparent
// background. Where layers share a line, as a district boundary that is also
// a ward boundary does, only the higher layer shows, as on OS maps: a lower
// layer is hidden wherever a higher layer's line lies, dash gaps included.
func (s *Source) Draw(tile webtile.Tile) (*image.RGBA, error) {
	plan := webtile.NewPlan(tile)
	mpp := plan.MetresPerPixel
	bounds := image.Rect(0, 0, plan.Width, plan.Height)

	out := image.NewRGBA(bounds)
	covered := image.NewRGBA(bounds) // where higher layers' lines lie, drawn solid
	layer := image.NewRGBA(bounds)

	margin := marginPixels * mpp
	minE, maxN := plan.West-margin, plan.North+margin
	maxE, minN := plan.West+float64(plan.Width)*mpp+margin, plan.North-float64(plan.Height)*mpp-margin

	toPixels := func(e, n float64) (float64, float64) {
		return (e - plan.West) / mpp, (plan.North - n) / mpp
	}

	// highest first, so each layer can be kept out of the lines above it
	for i := len(s.styles) - 1; i >= 0; i-- {
		st := s.styles[i]
		if tile.Z < st.MinZoom || tile.Z > st.MaxZoom {
			continue
		}

		features, err := layerdata.GetOverlayLayer(s.db, s.product.ID+"_"+st.Layer, s.product.Columns, minE, minN, maxE, maxN)
		if err != nil {
			return nil, err
		}

		// CSS pixels are tile.Scale source pixels: the source image is drawn
		// at the tile's own resolution (see webtile.Tile.RenderZoom)
		width := st.WidthAt(tile.Z) * float64(tile.Scale)

		var drawn []stroke

		clear(layer.Pix)
		gc := newContext(layer)

		for _, f := range features {
			if s.product.Skip != nil && s.product.Skip(f) {
				continue
			}

			w := width
			if s.product.WidthFactor != nil {
				w *= s.product.WidthFactor(f)
			}

			g, err := geos.NewGeomFromWKT(f.WKT.String)
			if err != nil {
				return nil, fmt.Errorf("%s_%s feature %s: %w", s.product.ID, st.Layer, f.ID, err)
			}

			// detail finer than half a pixel cannot be seen
			g = g.Simplify(mpp / 2)

			strokeLines(gc, g, st.Colour, w, scaledDash(st, w), toPixels)
			drawn = append(drawn, stroke{g, w})
		}

		putUnder(out, layer, covered)

		// this layer's lines, solid, now hide the layers below it
		mask := newContext(covered)
		for _, d := range drawn {
			strokeLines(mask, d.g, st.Colour, d.width, nil, toPixels)
		}
	}

	return plan.Resample(out), nil
}

type stroke struct {
	g     *geos.Geom
	width float64
}

func newContext(img *image.RGBA) *draw2dimg.GraphicContext {
	gc := draw2dimg.NewGraphicContext(img)
	gc.SetLineCap(draw2d.ButtCap)
	gc.SetLineJoin(draw2d.RoundJoin)

	return gc
}

// putUnder draws layer beneath out, which holds the higher layers, leaving
// it out where covered shows their lines lie. All are premultiplied RGBA.
func putUnder(out, layer, covered *image.RGBA) {
	for p := 0; p < len(out.Pix); p += 4 {
		if layer.Pix[p+3] == 0 {
			continue
		}

		keep := 255 - int(covered.Pix[p+3])
		room := 255 - int(out.Pix[p+3])

		for c := range 4 {
			v := int(layer.Pix[p+c]) * keep / 255
			out.Pix[p+c] = uint8(int(out.Pix[p+c]) + v*room/255) //nolint:gosec // at most 255: out + layer*(1-out alpha)
		}
	}
}

// scaledDash is the style's dash pattern for a line w source pixels wide: the
// pattern scales with the line, @2x included. Nil for a solid line.
func scaledDash(st Style, w float64) []float64 {
	if len(st.Dash) == 0 {
		return nil
	}

	dash := slices.Clone(st.Dash)
	for i := range dash {
		dash[i] *= w / st.Width
	}

	return dash
}

// strokeLines strokes g's lines, w source pixels wide, dashed if dash is set.
func strokeLines(gc *draw2dimg.GraphicContext, g *geos.Geom, c color.RGBA, w float64, dash []float64, toPixels func(e, n float64) (float64, float64)) {
	gc.SetStrokeColor(c)
	gc.SetLineWidth(w)
	gc.SetLineDash(dash, 0)

	for _, line := range lines(g) {
		coords := line.CoordSeq().ToCoords()
		if len(coords) < 2 {
			continue
		}

		gc.MoveTo(toPixels(coords[0][0], coords[0][1]))

		for _, xy := range coords[1:] {
			gc.LineTo(toPixels(xy[0], xy[1]))
		}

		gc.Stroke()
	}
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
		return nil
	default:
		return nil
	}
}
