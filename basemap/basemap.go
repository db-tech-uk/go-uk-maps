// Package basemap describes the products drawn by the District renderer: what
// differs between them, so the one renderer and its styles draw each.
//
// District is the renderer's own product. Another product with District's
// layers and fields, such as OS OpenMap Local, is stored under prefixed layer
// names and has its own feature codes; its Profile says how to read it as
// District, so the rest of the renderer sees District's layer names and codes.
package basemap

import "slices"

// Profile is what the District renderer needs to know to draw a product.
type Profile struct {
	// ID is the product, as sources name it.
	ID string

	// Name is the product as people know it, for messages.
	Name string

	// Prefix comes before a layer's name in the database: "" for District,
	// whose layers are unprefixed, "openmaplocal_" for OpenMap Local.
	Prefix string

	// Layers are the layers drawn when a request names none, in drawing
	// order, by District's names.
	Layers []string

	// Available are the layers a request may name, by District's names.
	Available []string

	// MinZoom is the least web map zoom a layer is drawn at, for layers not
	// drawn at every zoom. nil draws every layer at every zoom.
	MinZoom map[string]int

	// StyleCode turns a feature's code, in a layer, into the District code
	// its style is found by. nil leaves codes as they are, as District's are.
	StyleCode func(layer string, featCode int) int

	// LabelNamespace keeps the product's stored labels apart from other
	// products': "" for District, whose stored labels predate namespaces.
	LabelNamespace string
}

// Table is the database name of one of the product's layers.
func (p Profile) Table(layer string) string {
	return p.Prefix + layer
}

// Has says whether a request may name the layer.
func (p Profile) Has(layer string) bool {
	return slices.Contains(p.Available, layer)
}

// LayersAt is the layers drawn at a web map zoom: nil, meaning Layers, when
// every layer is drawn at every zoom.
func (p Profile) LayersAt(zoom int) []string {
	if len(p.MinZoom) == 0 {
		return nil
	}

	layers := make([]string, 0, len(p.Layers))

	for _, l := range p.Layers {
		if least, ok := p.MinZoom[l]; !ok || zoom >= least {
			layers = append(layers, l)
		}
	}

	return layers
}

// Code is the District code a feature of the layer is styled by.
func (p Profile) Code(layer string, featCode int) int {
	if p.StyleCode == nil {
		return featCode
	}

	return p.StyleCode(layer, featCode)
}

// District's layers, as the database names them.
const (
	LayerAdministrativeBoundary      = "administrative_boundary"
	LayerBuilding                    = "building"
	LayerElectricityTransmissionLine = "electricity_transmission_line"
	LayerForeshore                   = "foreshore"
	LayerFunctionalSite              = "functional_site"
	LayerGlasshouse                  = "glasshouse"
	LayerMotorwayJunction            = "motorway_junction"
	LayerNamedPlace                  = "named_place"
	LayerOrnament                    = "ornament"
	LayerRailwayStation              = "railway_station"
	LayerRailwayTrack                = "railway_track"
	LayerRailwayTunnel               = "railway_tunnel"
	LayerRoad                        = "road"
	LayerRoadTunnel                  = "road_tunnel"
	LayerRoundabout                  = "roundabout"
	LayerSpotHeight                  = "spot_height"
	LayerSurfaceWaterArea            = "surface_water_area"
	LayerSurfaceWaterLine            = "surface_water_line"
	LayerTidalBoundary               = "tidal_boundary"
	LayerTidalWater                  = "tidal_water"
	LayerWoodland                    = "woodland"
)

// District is VectorMap District, drawn as the renderer always has.
var District = Profile{
	ID:   "district",
	Name: "District",

	// in drawing order: areas first, then lines, points and names
	Layers: []string{
		LayerAdministrativeBoundary,

		LayerWoodland,

		LayerSurfaceWaterArea,
		LayerSurfaceWaterLine,

		LayerTidalWater,
		LayerForeshore,
		LayerTidalBoundary,

		LayerBuilding,

		LayerElectricityTransmissionLine,
		LayerGlasshouse,
		LayerOrnament,
		LayerRailwayTrack,
		LayerRailwayTunnel,

		LayerRoundabout,
		LayerRoadTunnel,
		LayerRoad,
		LayerMotorwayJunction,

		LayerRailwayStation,

		LayerNamedPlace,

		LayerSpotHeight,
	},

	// every layer District has, functional sites included: they are not
	// drawn unless asked for
	Available: []string{
		LayerAdministrativeBoundary,
		LayerBuilding,
		LayerElectricityTransmissionLine,
		LayerForeshore,
		LayerFunctionalSite,
		LayerGlasshouse,
		LayerMotorwayJunction,
		LayerNamedPlace,
		LayerOrnament,
		LayerRailwayStation,
		LayerRailwayTrack,
		LayerRailwayTunnel,
		LayerRoad,
		LayerRoadTunnel,
		LayerRoundabout,
		LayerSpotHeight,
		LayerSurfaceWaterArea,
		LayerSurfaceWaterLine,
		LayerTidalBoundary,
		LayerTidalWater,
		LayerWoodland,
	},
}

// Profiles are the products the District renderer draws, by ID.
var Profiles = map[string]Profile{
	District.ID:     District,
	OpenMapLocal.ID: OpenMapLocal,
}

// Tables are every basemap's layers, as the database names them.
func Tables() []string {
	var tables []string

	for _, p := range Profiles {
		for _, l := range p.Available {
			tables = append(tables, p.Table(l))
		}
	}

	slices.Sort(tables)

	return tables
}
