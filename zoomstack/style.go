// Package zoomstack draws OS Open Zoomstack in OS's Road style.
//
// The style is OS's own Road stylesheet for Zoomstack (style/road.json,
// from github.com/OrdnanceSurvey/OS-Open-Zoomstack-Stylesheets, Open
// Government Licence v3: style/LICENSE-OGL.txt), read as it is published.
// It is written for OS's vector tiles, which merge Zoomstack's tables into
// data layers; the layers drawn from the GeoPackage tables imported by
// go-uk-maps-import stand in for them (see sources.go).
package zoomstack

import (
	"embed"
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
)

//go:embed style/road.json style/sprites.json style/sprites.png style/sprites@2x.json style/sprites@2x.png
var styleFiles embed.FS

// The feature properties the Road style reads.
const (
	propType   = "type"
	propLevel  = "level"
	propName   = "name"
	propName1  = "name1"
	propNumber = "number"
	propHeight = "height"
)

// StyleLayer is one layer of the stylesheet: how to draw one data layer, or
// the background. Its fields are named as OS's stylesheet names them.
//
//nolint:tagliatelle // the Mapbox GL style's own field names
type StyleLayer struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	SourceLayer string         `json:"source-layer"`
	Filter      any            `json:"filter"`
	MinZoom     float64        `json:"minzoom"`
	MaxZoom     *float64       `json:"maxzoom"`
	Paint       map[string]any `json:"paint"`
	Layout      map[string]any `json:"layout"`
}

// Shown says whether the layer is drawn at a style zoom.
func (l StyleLayer) Shown(zoom float64) bool {
	return zoom >= l.MinZoom && (l.MaxZoom == nil || zoom < *l.MaxZoom)
}

// Style is the Road stylesheet's layers, in drawing order.
type Style struct {
	Layers []StyleLayer `json:"layers"`
}

// LoadRoad reads OS's Road stylesheet.
func LoadRoad() (*Style, error) {
	data, err := styleFiles.ReadFile("style/road.json")
	if err != nil {
		return nil, err
	}

	var s Style
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("road.json: %w", err)
	}

	return &s, nil
}

// Layer is the stylesheet layer with an id.
func (s *Style) Layer(id string) (StyleLayer, bool) {
	for _, l := range s.Layers {
		if l.ID == id {
			return l, true
		}
	}

	return StyleLayer{}, false
}

// Props are a feature's properties, as the stylesheet's expressions read
// them.
type Props map[string]any

// Eval evaluates a stylesheet expression at a style zoom for a feature. It
// handles the expressions the Road style uses: literals, zoom, get,
// interpolate (linear, over zoom, of numbers or colours), match, ==, all,
// literal and to-string.
func Eval(e any, zoom float64, p Props) any {
	list, ok := e.([]any)
	if !ok || len(list) == 0 {
		return e
	}

	op, ok := list[0].(string)
	if !ok {
		return e // an array value, such as a dash pattern
	}

	args := list[1:]

	switch op {
	case "zoom":
		return zoom
	case "get":
		return p[asString(Eval(args[0], zoom, p))]
	case "literal":
		return args[0]
	case "to-string":
		v := Eval(args[0], zoom, p)
		if v == nil {
			return ""
		}

		return asString(v)
	case "==":
		return equal(Eval(args[0], zoom, p), Eval(args[1], zoom, p))
	case "all":
		for _, a := range args {
			if b, _ := Eval(a, zoom, p).(bool); !b {
				return false
			}
		}

		return true
	case "match":
		return match(args, zoom, p)
	case "interpolate":
		return interpolate(args, zoom, p)
	}

	return e // not an expression: an array of strings
}

func match(args []any, zoom float64, p Props) any {
	input := Eval(args[0], zoom, p)
	cases := args[1:]

	for i := 0; i+1 < len(cases); i += 2 {
		labels, ok := cases[i].([]any)
		if !ok {
			labels = []any{cases[i]}
		}

		for _, label := range labels {
			if equal(input, label) {
				return Eval(cases[i+1], zoom, p)
			}
		}
	}

	return Eval(cases[len(cases)-1], zoom, p)
}

// interpolate is ["interpolate", ["linear"], input, stop, value, ...].
func interpolate(args []any, zoom float64, p Props) any {
	x := asFloat(Eval(args[1], zoom, p))
	stops := args[2:]

	if x <= asFloat(stops[0]) {
		return Eval(stops[1], zoom, p)
	}

	for i := 2; i+1 < len(stops); i += 2 {
		x1 := asFloat(stops[i])
		if x > x1 {
			continue
		}

		x0 := asFloat(stops[i-2])
		t := (x - x0) / (x1 - x0)
		a, b := Eval(stops[i-1], zoom, p), Eval(stops[i+1], zoom, p)

		if ca, ok := parseColour(a); ok {
			if cb, ok := parseColour(b); ok {
				return mix(ca, cb, t)
			}
		}

		return asFloat(a) + (asFloat(b)-asFloat(a))*t
	}

	return Eval(stops[len(stops)-1], zoom, p)
}

func equal(a, b any) bool {
	if fa, ok := number(a); ok {
		if fb, ok := number(b); ok {
			return fa == fb
		}
	}

	return asString(a) == asString(b)
}

func number(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	}

	return 0, false
}

func asFloat(v any) float64 {
	f, _ := number(v)

	return f
}

func asString(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}

	return fmt.Sprint(v)
}

// Float evaluates a numeric property, or def if the layer does not set it.
func Float(props map[string]any, name string, zoom float64, p Props, def float64) float64 {
	v, ok := props[name]
	if !ok {
		return def
	}

	if f, ok := number(Eval(v, zoom, p)); ok {
		return f
	}

	return def
}

// Colour evaluates a colour property, with its opacity property applied.
func Colour(props map[string]any, name, opacityName string, zoom float64, p Props) (color.NRGBA, bool) {
	v, ok := props[name]
	if !ok {
		return color.NRGBA{}, false
	}

	c, ok := parseColour(Eval(v, zoom, p))
	if !ok {
		return color.NRGBA{}, false
	}

	if opacityName != "" {
		c.A = uint8(math.Round(float64(c.A) * Float(props, opacityName, zoom, p, 1)))
	}

	return c, true
}

// parseColour reads the colour forms the Road style uses: #rgb, #rrggbb,
// hsl(), hsla(), rgb() and rgba(); a colour already parsed is returned.
func parseColour(v any) (color.NRGBA, bool) {
	if c, ok := v.(color.NRGBA); ok {
		return c, true
	}

	s, ok := v.(string)
	if !ok {
		return color.NRGBA{}, false
	}

	s = strings.TrimSpace(s)

	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}

		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil || len(h) != 6 {
			return color.NRGBA{}, false
		}

		return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, true //nolint:gosec // bytes of a 24 bit colour
	}

	open, end := strings.Index(s, "("), strings.LastIndex(s, ")")
	if open < 0 || end < open {
		return color.NRGBA{}, false
	}

	fn := s[:open]
	parts := strings.Split(s[open+1:end], ",")
	vals := make([]float64, len(parts))

	for i, part := range parts {
		f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(part), "%"), 64)
		if err != nil {
			return color.NRGBA{}, false
		}

		vals[i] = f
	}

	alpha := 1.0
	if (fn == "hsla" || fn == "rgba") && len(vals) == 4 {
		alpha = vals[3]
	}

	var r, g, b float64

	switch {
	case (fn == "hsl" || fn == "hsla") && len(vals) >= 3:
		r, g, b = hslToRGB(vals[0], vals[1]/100, vals[2]/100)
	case (fn == "rgb" || fn == "rgba") && len(vals) >= 3:
		r, g, b = vals[0]/255, vals[1]/255, vals[2]/255
	default:
		return color.NRGBA{}, false
	}

	return color.NRGBA{byteOf(r), byteOf(g), byteOf(b), byteOf(alpha)}, true
}

func byteOf(f float64) uint8 {
	return uint8(math.Round(math.Max(0, math.Min(1, f)) * 255))
}

// hslToRGB converts a hue in degrees and saturation and lightness from 0 to
// 1, as CSS does.
func hslToRGB(h, s, l float64) (float64, float64, float64) {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 360

	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}

	p := 2*l - q
	hue := func(t float64) float64 {
		t = math.Mod(t+1, 1)

		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}

		return p
	}

	return hue(h + 1.0/3), hue(h), hue(h - 1.0/3)
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	m := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t))
	}

	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), m(a.A, b.A)}
}
