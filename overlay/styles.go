// Package overlay draws overlay sources, products imported into the database
// such as Boundary-Line and Open Rivers, onto transparent Web Mercator tiles
// to be stacked over any basemap.
package overlay

import (
	"image/color"
	"math"
	"slices"

	"go-uk-maps/colours"
	"go-uk-maps/layerdata"
)

// Style is how one of a product's layers is drawn.
type Style struct {
	// Layer is the layer's name within its product, such as "county"; its
	// database is the product's id, an underscore and this.
	Layer string

	Colour color.RGBA

	// Width is the line's width in CSS pixels at zoom 12; it grows by
	// widthGrowth each zoom in, to MaxWidth, and shrinks the other way, to
	// minWidth.
	Width, MaxWidth float64

	// Dash is the dash pattern, on and off lengths in CSS pixels at Width;
	// none for a solid line.
	Dash []float64

	// Order is the drawing order: higher layers are drawn later, on top.
	Order int

	// MinZoom and MaxZoom are the web zooms the layer is drawn at.
	MinZoom, MaxZoom int

	// Default says whether the layer is drawn when the source does not list
	// its layers.
	Default bool
}

const (
	widthGrowth = 1.15
	minWidth    = 0.5
	widthZoom   = 12
)

// WidthAt is the style's line width in CSS pixels at web zoom z.
func (s Style) WidthAt(z int) float64 {
	w := s.Width * math.Pow(widthGrowth, float64(z-widthZoom))

	return min(max(w, minWidth), s.MaxWidth)
}

// Product is how an overlay product is read and drawn.
type Product struct {
	ID     string
	Styles []Style

	// Columns are fetched with each feature, besides its id and geometry.
	Columns []string

	// Skip says whether a feature is not drawn.
	Skip func(f layerdata.LayerData) bool

	// WidthFactor scales a feature's width; nil for 1.
	WidthFactor func(f layerdata.LayerData) float64
}

// Style is the product's style for layer.
func (p Product) Style(layer string) (Style, bool) {
	i := slices.IndexFunc(p.Styles, func(s Style) bool { return s.Layer == layer })
	if i < 0 {
		return Style{}, false
	}

	return p.Styles[i], true
}

// boundary colours: purples, darker for higher boundaries, as OS maps draw
// administrative boundaries; constituencies in red.
var (
	purple1 = color.RGBA{0x5E, 0x24, 0x63, 0xFF}
	purple2 = color.RGBA{0x76, 0x34, 0x7B, 0xFF}
	purple3 = color.RGBA{0x8C, 0x46, 0x90, 0xFF}
	purple4 = color.RGBA{0xA4, 0x63, 0xA7, 0xFF}
	purple5 = color.RGBA{0xB8, 0x84, 0xBA, 0xFF}
	red     = color.RGBA{0xB0, 0x3A, 0x2E, 0xFF}
	brown   = color.RGBA{0x8A, 0x6A, 0x4A, 0xFF}
)

// BoundaryLine draws Boundary-Line's outlines, as the importer stores them
// (boundaryline_<layer>): its six everyday layers by default, and any of the
// others when listed.
var BoundaryLine = Product{
	ID: "boundaryline",
	Styles: []Style{
		{Layer: "country", Colour: purple1, Width: 3.2, MaxWidth: 6, Order: 100, MinZoom: 7, MaxZoom: 22, Default: true},
		{Layer: "english_region", Colour: purple1, Width: 2.8, MaxWidth: 5, Dash: []float64{14, 4}, Order: 90, MinZoom: 7, MaxZoom: 22},
		{Layer: "scotland_and_wales_region", Colour: purple1, Width: 2.8, MaxWidth: 5, Dash: []float64{14, 4}, Order: 89, MinZoom: 7, MaxZoom: 22},
		{Layer: "ceremonial_counties", Colour: brown, Width: 2.4, MaxWidth: 4.5, Dash: []float64{10, 3, 2, 3}, Order: 86, MinZoom: 8, MaxZoom: 22},
		{Layer: "historic_counties", Colour: brown, Width: 2.4, MaxWidth: 4.5, Dash: []float64{4, 4}, Order: 85, MinZoom: 8, MaxZoom: 22},
		{Layer: "historic_european_region", Colour: brown, Width: 2.4, MaxWidth: 4.5, Dash: []float64{14, 4}, Order: 84, MinZoom: 7, MaxZoom: 22},
		{Layer: "county", Colour: purple2, Width: 2.6, MaxWidth: 5, Dash: []float64{12, 3, 2, 3}, Order: 80, MinZoom: 8, MaxZoom: 22, Default: true},
		{Layer: "district_borough_unitary", Colour: purple3, Width: 2.0, MaxWidth: 4, Dash: []float64{9, 3}, Order: 70, MinZoom: 9, MaxZoom: 22, Default: true},
		{Layer: "westminster_const", Colour: red, Width: 1.6, MaxWidth: 3.5, Dash: []float64{6, 2, 1, 2}, Order: 65, MinZoom: 9, MaxZoom: 22, Default: true},
		{Layer: "scotland_and_wales_const", Colour: red, Width: 1.6, MaxWidth: 3.5, Dash: []float64{6, 2, 1, 2}, Order: 64, MinZoom: 9, MaxZoom: 22},
		{Layer: "greater_london_const", Colour: red, Width: 1.4, MaxWidth: 3, Dash: []float64{6, 2}, Order: 63, MinZoom: 10, MaxZoom: 22},
		{Layer: "county_electoral_division", Colour: purple4, Width: 1.3, MaxWidth: 3, Dash: []float64{6, 3}, Order: 60, MinZoom: 11, MaxZoom: 22},
		{Layer: "unitary_electoral_division", Colour: purple4, Width: 1.3, MaxWidth: 3, Dash: []float64{6, 3}, Order: 59, MinZoom: 11, MaxZoom: 22},
		{Layer: "district_borough_unitary_ward", Colour: purple4, Width: 1.3, MaxWidth: 3, Dash: []float64{5, 3}, Order: 50, MinZoom: 12, MaxZoom: 22, Default: true},
		{Layer: "community_ward", Colour: purple5, Width: 1.1, MaxWidth: 2.5, Dash: []float64{3, 3}, Order: 45, MinZoom: 13, MaxZoom: 22},
		{Layer: "parish", Colour: purple5, Width: 1.1, MaxWidth: 2.5, Dash: []float64{2, 2}, Order: 40, MinZoom: 13, MaxZoom: 22, Default: true},
		{Layer: "polling_districts_england", Colour: purple5, Width: 0.9, MaxWidth: 2, Dash: []float64{1, 2}, Order: 30, MinZoom: 14, MaxZoom: 22},
		{Layer: "high_water", Colour: colours.OsWaterLine, Width: 1.0, MaxWidth: 2.5, Order: 10, MinZoom: 10, MaxZoom: 22},
	},
}

// Open Rivers' forms of watercourse.
const (
	formTidalRiver = "tidalRiver"
	formCanal      = "canal"
	formLake       = "lake"
)

// OpenRivers draws Open Rivers' watercourse links in the basemap's water
// blue, tidal rivers wider. Links marked fictitious are not drawn, nor are
// links through lakes: Open Rivers marks those form lake, not fictitious,
// and the basemap shows the lake itself.
var OpenRivers = Product{
	ID: "openrivers",
	Styles: []Style{
		{Layer: "watercourse_link", Colour: colours.OsWaterLine, Width: 1.1, MaxWidth: 4.5, Order: 10, MinZoom: 9, MaxZoom: 22, Default: true},
	},
	Columns: []string{"form", "fictitious"},
	Skip: func(f layerdata.LayerData) bool {
		return f.FICTITIOUS.String == "true" || f.FORM.String == formLake
	},
	WidthFactor: func(f layerdata.LayerData) float64 {
		switch f.FORM.String {
		case formTidalRiver:
			return 1.6
		case formCanal:
			return 1.2
		default:
			return 1
		}
	},
}

// Products are the overlay products, by id.
var Products = map[string]Product{
	BoundaryLine.ID: BoundaryLine,
	OpenRivers.ID:   OpenRivers,
}
