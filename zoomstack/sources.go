package zoomstack

import "slices"

// MinZoom and MaxZoom are the web map zooms Zoomstack is drawn at.
const (
	MinZoom = 5
	MaxZoom = 17
)

// anyZoom is a zoom no tile is drawn beyond.
const anyZoom = 99

// contours is both a data layer and the layer standing in for it.
const contours = "contours"

// source is a layer imported from the GeoPackage that stands in for one of
// the vector tiles' data layers at some web zooms, its classes (type) limited
// to those listed, if any, and the columns the style reads from it.
type source struct {
	layer    string
	min, max int
	types    []string
	columns  []string
}

// draws says whether the source is drawn at a web zoom.
func (s source) draws(z int) bool {
	return z >= s.min && z <= s.max
}

// keeps says whether a feature of a class is drawn.
func (s source) keeps(class string) bool {
	return len(s.types) == 0 || slices.Contains(s.types, class)
}

// columns the style reads.
var (
	typed = []string{propType}
	roads = []string{propType, propLevel}
)

// sources are the imported layers standing in for each vector tile data
// layer, by web zoom. The zooms are those of OS's Road SLD stylesheets for
// the GeoPackage: a class is drawn at web zoom z when its scale range
// includes z + 0.5, so each zoom shows one version of each theme. "sea" is
// drawn as the background, with land over it (see Renderer.Draw).
var sources = map[string][]source{
	"land": {
		{layer: "land_low", min: 0, max: 10},
		{layer: "land", min: 11, max: anyZoom},
	},
	"national_parks": {{layer: "national_parks", min: 0, max: 13}},
	"urban_areas": {
		{layer: "urban_areas_national", min: 0, max: 9},
		{layer: "urban_areas_regional", min: 10, max: 12},
	},
	"sites":       {{layer: "sites", min: 12, max: anyZoom, columns: typed}},
	"greenspaces": {{layer: "greenspace", min: 12, max: anyZoom, columns: typed}},
	"woodland": {
		{layer: "woodland_national", min: 8, max: 10},
		{layer: "woodland_regional", min: 11, max: 12},
		{layer: "woodland_local", min: 13, max: anyZoom},
	},
	contours: {
		{layer: contours, min: 11, max: 11, types: []string{"Index"}, columns: typed},
		{layer: contours, min: 12, max: anyZoom, columns: typed},
	},
	"surfacewater": {
		{layer: "surfacewater_national", min: 7, max: 8},
		{layer: "surfacewater_regional", min: 9, max: 13},
		{layer: "surfacewater_local", min: 14, max: anyZoom},
	},
	"foreshore": {{layer: "foreshore", min: 11, max: anyZoom}},
	"waterlines": {
		{layer: "waterlines_national", min: 9, max: 9, types: []string{"National"}, columns: typed},
		{layer: "waterlines_national", min: 10, max: 10, types: []string{"Regional"}, columns: typed},
		{layer: "waterlines_district", min: 11, max: 13, columns: typed},
		{layer: "waterlines_local", min: 14, max: anyZoom, columns: typed},
	},
	"buildings": {
		{layer: "district_buildings", min: 13, max: 14},
		{layer: "local_buildings", min: 15, max: anyZoom},
	},
	"roads": {
		{layer: "roads_national_low", min: 7, max: 10, columns: roads},
		{layer: "roads_national", min: 11, max: anyZoom, columns: roads},
		{layer: "roads_regional", min: 10, max: 12, types: []string{"A Road", "B Road"}, columns: roads},
		{layer: "roads_regional", min: 13, max: anyZoom, columns: roads},
		{layer: "roads_local", min: 12, max: 13, types: []string{"Minor"}, columns: roads},
		{layer: "roads_local", min: 14, max: anyZoom, columns: roads},
	},
	"rail": {{layer: "rail", min: 12, max: anyZoom, columns: typed}},
	"boundaries": {
		{layer: "boundaries_low", min: 0, max: 10, columns: typed},
		{layer: "boundaries", min: 11, max: anyZoom, columns: typed},
	},
	"etl":             {{layer: "etl", min: 14, max: anyZoom}},
	"railwaystations": {{layer: "railway_stations", min: 14, max: anyZoom, columns: typed}},
	"airports":        {{layer: "airports", min: 11, max: anyZoom}},
}

// Tables are the database layers Zoomstack is drawn from.
func Tables() []string {
	var tables []string

	for _, ss := range sources {
		for _, s := range ss {
			if t := "zoomstack_" + s.layer; !slices.Contains(tables, t) {
				tables = append(tables, t)
			}
		}
	}

	slices.Sort(tables)

	return tables
}
