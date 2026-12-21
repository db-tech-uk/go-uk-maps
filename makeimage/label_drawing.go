package makeimage

import (
	"image/color"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"
	"github.com/twpayne/go-geos"

	"go-uk-maps/makeimage/types"
)

// LabelDrawing is how to draw a placed label, in pixels: its font, a box
// behind it (road and junction numbers), and its text, each run drawn from
// the start of its baseline turned by Rotation degrees about that point. It
// is plain data, so a label decided once can be stored and drawn by any tile
// (see LabelBlock).
type LabelDrawing struct {
	Font  LabelFont
	Box   *LabelBox `json:"box,omitempty"`
	Texts []LabelText
}

// LabelFont is a label's typeface: what fonts.SetFont needs of it.
type LabelFont struct {
	Name        string
	Family      draw2d.FontFamily
	Style       draw2d.FontStyle
	Size        float64
	Color       color.RGBA
	Stroke      *color.RGBA `json:"stroke,omitempty"` // the halo; none if nil
	StrokeWidth float64
}

// LabelBox is a filled and outlined polygon drawn behind a label's text.
type LabelBox struct {
	Ring   [][2]float64
	Fill   color.RGBA
	Stroke color.RGBA
	Width  float64
}

// LabelText is a run of text drawn from (X, Y), turned Rotation degrees.
type LabelText struct {
	X, Y     float64
	Rotation float64
	Text     string
}

func labelFont(tf fonts.TypeFace) LabelFont {
	f := LabelFont{
		Name:        tf.Name,
		Family:      tf.FontData.Family,
		Style:       tf.FontData.Style,
		Size:        tf.Size,
		Color:       tf.Color,
		StrokeWidth: tf.StrokeStyle.Width,
	}

	if tf.StrokeStyle.Color != nil {
		c := rgba(tf.StrokeStyle.Color)
		f.Stroke = &c
	}

	return f
}

func (f LabelFont) typeFace() fonts.TypeFace {
	tf := fonts.TypeFace{
		Name:     f.Name,
		Size:     f.Size,
		Color:    f.Color,
		FontData: draw2d.FontData{Name: f.Name, Family: f.Family, Style: f.Style},
		StrokeStyle: draw2d.StrokeStyle{
			Width: f.StrokeWidth,
		},
	}

	if f.Stroke != nil {
		tf.StrokeStyle.Color = *f.Stroke
	}

	return tf
}

func rgba(c color.Color) color.RGBA {
	if v, ok := c.(color.RGBA); ok {
		return v
	}

	return color.RGBAModel.Convert(c).(color.RGBA) //nolint:forcetypeassert // RGBAModel converts to RGBA
}

// mapLabelDrawing is how a laid out MapLabel is drawn (see MapLabel.DrawText
// and DrawBackground), with its background box if withBox.
func mapLabelDrawing(l types.MapLabel, withBox bool) LabelDrawing {
	d := LabelDrawing{Font: labelFont(l.TypeFace)}

	positions := l.LinePositions()
	for i, p := range positions {
		d.Texts = append(d.Texts, LabelText{X: p[0], Y: p[1], Rotation: l.Rotation, Text: l.Lines[i]})
	}

	if withBox && l.Dimensions.Envelope != nil {
		box := &LabelBox{
			Fill:  l.TypeFace.BackgroundColor,
			Width: l.TypeFace.BackgroundStrokeStyle.Width,
		}
		if l.TypeFace.BackgroundStrokeStyle.Color != nil {
			box.Stroke = rgba(l.TypeFace.BackgroundStrokeStyle.Color)
		}
		for _, c := range l.Dimensions.Envelope.ExteriorRing().CoordSeq().ToCoords() {
			box.Ring = append(box.Ring, [2]float64{c[0], c[1]})
		}
		d.Box = box
	}

	return d
}

// translate is the drawing moved by (dx, dy) pixels.
func (d LabelDrawing) translate(dx, dy float64) LabelDrawing {
	out := LabelDrawing{Font: d.Font}

	if d.Box != nil {
		box := *d.Box
		box.Ring = make([][2]float64, len(d.Box.Ring))
		for i, p := range d.Box.Ring {
			box.Ring[i] = [2]float64{p[0] + dx, p[1] + dy}
		}
		out.Box = &box
	}

	out.Texts = make([]LabelText, len(d.Texts))
	for i, t := range d.Texts {
		out.Texts[i] = LabelText{X: t.X + dx, Y: t.Y + dy, Rotation: t.Rotation, Text: t.Text}
	}

	return out
}

// scale is the drawing scaled by k about the origin: positions, text sizes
// and line widths, as the whole map scales from one zoom to another.
func (d LabelDrawing) scale(k float64) LabelDrawing {
	out := LabelDrawing{Font: d.Font}
	out.Font.Size *= k
	out.Font.StrokeWidth *= k

	if d.Box != nil {
		box := *d.Box
		box.Width *= k
		box.Ring = make([][2]float64, len(d.Box.Ring))
		for i, p := range d.Box.Ring {
			box.Ring[i] = [2]float64{p[0] * k, p[1] * k}
		}
		out.Box = &box
	}

	out.Texts = make([]LabelText, len(d.Texts))
	for i, t := range d.Texts {
		out.Texts[i] = LabelText{X: t.X * k, Y: t.Y * k, Rotation: t.Rotation, Text: t.Text}
	}

	return out
}

// draw draws the label: its box, then its text.
func (d LabelDrawing) draw(gc *draw2dimg.GraphicContext) error {
	if d.Box != nil && len(d.Box.Ring) > 2 {
		ring := make([][]float64, len(d.Box.Ring))
		for i, p := range d.Box.Ring {
			ring[i] = []float64{p[0], p[1]}
		}

		box := gctx.NewPolygon([][][]float64{ring})
		identity := func(x, y float64) (float64, float64) { return x, y }
		if err := geom.DrawPolygon(gc, box, d.Box.Fill, d.Box.Stroke, d.Box.Width, identity); err != nil {
			return err
		}
	}

	fonts.SetFont(gc, d.Font.typeFace())

	for _, t := range d.Texts {
		if err := geom.DrawString(gc, []float64{t.X, t.Y}, t.Rotation, t.Text); err != nil {
			return err
		}
	}

	return nil
}

// polygonRing is the exterior ring of a polygon, and ringPolygon the polygon
// of a ring: footprints are stored as rings.
func polygonRing(g *geos.Geom) [][2]float64 {
	if g == nil || g.TypeID() != geos.TypeIDPolygon {
		if g != nil {
			g = g.ConvexHull()
		}
		if g == nil || g.TypeID() != geos.TypeIDPolygon {
			return nil
		}
	}

	coords := g.ExteriorRing().CoordSeq().ToCoords()
	ring := make([][2]float64, len(coords))
	for i, c := range coords {
		ring[i] = [2]float64{c[0], c[1]}
	}

	return ring
}

func ringPolygon(ring [][2]float64, dx, dy float64) *geos.Geom {
	coords := make([][]float64, len(ring))
	for i, p := range ring {
		coords[i] = []float64{p[0] + dx, p[1] + dy}
	}

	return gctx.NewPolygon([][][]float64{coords})
}
