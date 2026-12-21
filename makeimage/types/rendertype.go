package types

import (
	"fmt"
)

type RenderType struct {
	StrokeWidth   float64
	LineThickness float64
	DotRadius     float64
}

// RENDERTYPES array["StrokeWidth", "LineThickness", "DotRadius"].
//
//nolint:goconst
var RenderTypes = map[string]RenderType{
	"building":   {0.1, 0.4, 5.0},
	"glasshouse": {0.1, 0.1, 5.0},
	"woodland":   {0.1, 0.4, 5.0},
	// Water as on OS's raster: streams 1.2 pixels wide at Zoom 4, and rivers,
	// canals and lakes filled and outlined 1.3 pixels wide (LineThickness is
	// the outline's width for polygons).
	"water":      {0.1, 0.33, 5.0},
	"landform":   {0.1, 0.1, 5.0},
	"water_line": {0.0, 0.3, 5.0},
	"boundary":   {0.0, 0.1, 5.0},
	"point":      {0.0, 0.0, 5.0},
	"height":     {0.0, 0.1, 0.5},
	"label":      {0.0, 0.0, 5.0},

	// Railways, as OS's VectorMap District stylesheet draws them, at the
	// widths on OS's raster (a unit is 4 pixels at Zoom 4): multi track 1.5
	// pixels, single track 0.9, narrow gauge 1.3 with ticks across it
	// (RailTicks), tunnels 1.8 and dashed (LineDashes).
	"rline_multi":  {0.0, 0.375, 5.0},
	"rline_single": {0.0, 0.225, 5.0},
	"rline_narrow": {0.0, 0.325, 5.0},
	"rline_tunnel": {0.0, 0.45, 5.0},

	// Stations: a dot 17 pixels across at Zoom 4 with a 1.2 pixel outline, as
	// on OS's raster (DotRadius and LineThickness in units of 4 pixels there).
	"railway_station": {0.1, 0.3, 2.125},
	"lrt_station":     {0.1, 0.3, 2.125},
	"lu_station":      {0.1, 0.3, 2.125},

	// Roads, as wide as on OS's VectorMap District raster (2.5 m a pixel,
	// Zoom 4, where a unit is 4 pixels): fills of 5 pixels for A and primary
	// roads, 4.5 for B and minor roads, 4 for streets, each with a 1 pixel
	// casing either side; motorways 3.7 pixels a carriageway with a 0.8 pixel
	// casing. The casing is StrokeWidth, split between the two sides.
	"motorway":      {0.4, 0.925, 5.0},
	"primary_road":  {0.5, 1.25, 5.0},
	"a_road":        {0.5, 1.25, 5.0},
	"b_road":        {0.5, 1.125, 5.0},
	"minor_road":    {0.5, 1.125, 5.0},
	"local_street":  {0.5, 1.0, 5.0},
	"priv_road":     {0.5, 1.0, 5.0},
	"pedest_street": {0.5, 1.0, 5.0},

	// Roundabout points: a dot a little wider than the road.
	"roundabout_primary_road":  {0.1, 0.1, 0.9},
	"roundabout_a_road":        {0.1, 0.1, 0.9},
	"roundabout_b_road":        {0.1, 0.1, 0.85},
	"roundabout_minor_road":    {0.1, 0.1, 0.85},
	"roundabout_local_street":  {0.1, 0.1, 0.75},
	"roundabout_priv_road":     {0.1, 0.1, 0.75},
	"roundabout_pedest_street": {0.1, 0.1, 0.75},

	// Collapsed dual carriageways: one line for both carriageways. OS draws a
	// motorway's two carriageways side by side, split by a pale centre line
	// (CentreLines); the other roads as their single carriageway.
	"motorway_dual_carriageway":     {0.4, 2.1, 5.0},
	"primary_road_dual_carriageway": {0.5, 1.25, 5.0},
	"a_road_dual_carriageway":       {0.5, 1.25, 5.0},
	"b_road_dual_carriageway":       {0.5, 1.125, 5.0},
	"minor_road_dual_carriageway":   {0.5, 1.125, 5.0},

	"road_tunnel":       {0.1, 1.0, 5.0},
	"motorway_junction": {0.0, 0.0, 5.0},

	"electricity_transmission_line": {0.0, 0.1, 5.0},

	"high_water_mark": {0.0, 1.0, 5.0},
	"low_water_mark":  {0.0, 1.0, 5.0},

	"foreshore": {0.0, 1.0, 5.0},

	"text": {0.0, 0.0, 0.0},
}

// Dots are the render types of points drawn as a dot (DotRadius, filled and
// outlined): stations, spot heights and roundabouts. Other points are icons
// or labels only (a motorway junction's number box, a place name).
var Dots = map[string]bool{
	"railway_station":          true,
	"lrt_station":              true,
	"lu_station":               true,
	"height":                   true,
	"roundabout_primary_road":  true,
	"roundabout_a_road":        true,
	"roundabout_b_road":        true,
	"roundabout_minor_road":    true,
	"roundabout_local_street":  true,
	"roundabout_priv_road":     true,
	"roundabout_pedest_street": true,
}

// CentreLines are lines drawn down the middle of a road, in units like
// LineThickness: the pale line between a motorway's carriageways, 1 pixel on
// OS's raster.
var CentreLines = map[string]float64{
	"motorway_dual_carriageway": 0.25,
}

// MinLineZoom is the zoom below which lines stop getting thinner. Line widths
// are ground widths (a unit is 10 metres), so without it roads would be under
// a pixel wide when a pixel covers more than about 10 metres.
const MinLineZoom = 1.0

// LineScale is what to multiply LineThickness, StrokeWidth, CentreLines and
// DotRadius by for pixels at zoom.
func LineScale(zoom float64) float64 {
	return max(zoom, MinLineZoom)
}

// MinLinePixels is the narrowest, in pixels, that thin lines are drawn, so
// they stay visible when the map is zoomed out. Not water outlines: zoomed out
// they would outline every river twice and every pond, and the fill is enough.
var MinLinePixels = map[string]float64{
	"water_line":   1,
	"rline_multi":  1,
	"rline_single": 1,
	"rline_narrow": 1,
	"rline_tunnel": 1,
}

// LineDashes are dash patterns, dash and gap lengths in multiples of the
// line's width: OS's rail tunnels are dashed 4 on, 2 off at 0.75 wide.
var LineDashes = map[string][]float64{
	"rline_tunnel": {4 / 0.75, 2 / 0.75},
}

// Ticks are short lines drawn across a line at regular spacing, in units
// like LineThickness.
type Ticks struct {
	Length  float64
	Spacing float64
	Width   float64
}

// RailTicks are the ticks across narrow gauge railways, as on OS's raster:
// 5.5 pixels long every 17 pixels, 1.2 wide, at Zoom 4.
var RailTicks = map[string]Ticks{
	"rline_narrow": {Length: 1.375, Spacing: 4.25, Width: 0.3},
}

func GetRenderType(s string) (RenderType, error) {
	if _, ok := RenderTypes[s]; !ok {
		return RenderTypes[s], fmt.Errorf("RenderType not found for ShapeType: %v", s)
	}

	return RenderTypes[s], nil
}
