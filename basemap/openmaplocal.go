package basemap

import (
	"slices"

	"go-uk-maps/makeimage/types"
)

// OpenMap Local's layers that District does not have.
const (
	LayerImportantBuilding = "important_building"
	LayerCarChargingPoint  = "car_charging_point"
)

// districtOffset is the difference between District's codes and OpenMap
// Local's for the same feature: District's building is 25014, OpenMap
// Local's 15014.
const districtOffset = 10000

// OpenMapLocal is OS OpenMap Local, drawn in District's style: its layers are
// District's, stored under the openmaplocal_ prefix, with codes District's
// less 10,000, and three of its own (important buildings, functional site
// areas and car charging points).
var OpenMapLocal = Profile{
	ID:     "openmaplocal",
	Name:   "OpenMap Local",
	Prefix: "openmaplocal_",

	// District's drawing order, less the layers OpenMap Local lacks
	// (administrative boundaries, ornaments and spot heights): functional
	// site areas first, under everything; important buildings over the rest.
	Layers:    openMapLocalLayers,
	Available: openMapLocalLayers,

	MinZoom: map[string]int{LayerCarChargingPoint: 16},

	StyleCode:      openMapLocalStyle,
	LabelNamespace: "openmaplocal",
}

var openMapLocalLayers = []string{
	LayerFunctionalSite,

	LayerWoodland,

	LayerSurfaceWaterArea,
	LayerSurfaceWaterLine,

	LayerTidalWater,
	LayerForeshore,
	LayerTidalBoundary,

	LayerBuilding,
	LayerImportantBuilding,

	LayerElectricityTransmissionLine,
	LayerGlasshouse,
	LayerRailwayTrack,
	LayerRailwayTunnel,

	LayerRoundabout,
	LayerRoadTunnel,
	LayerRoad,
	LayerMotorwayJunction,
	LayerCarChargingPoint,

	LayerRailwayStation,

	LayerNamedPlace,
}

// openMapLocalCodes are the OpenMap Local codes whose District code is not
// theirs plus 10,000: road classes District does not have, styled as its
// nearest.
var openMapLocalCodes = map[int]types.FeatCode{
	15761: types.FEAT_PRIVATE_ROAD,            // Local Access Road
	15762: types.FEAT_PRIVATE_ROAD,            // Restricted Local Access Road
	15797: types.FEAT_PRIVATE_ROAD,            // Guided Busway Carriageway
	15709: types.FEAT_ROUNDABOUT_PRIVATE_ROAD, // Restricted Local Access Road roundabout
}

// openMapLocalSites are the functional site themes, by OpenMap Local's code.
var openMapLocalSites = []types.FeatCode{
	types.FEAT_OML_SITE_AIR_TRANSPORT,
	types.FEAT_OML_SITE_EDUCATION,
	types.FEAT_OML_SITE_MEDICAL_CARE,
	types.FEAT_OML_SITE_ROAD_TRANSPORT,
	types.FEAT_OML_SITE_WATER_TRANSPORT,
}

// openMapLocalFallback is each layer's style for a code with none found,
// such as one only some squares have: a tile is drawn rather than refused.
var openMapLocalFallback = map[string]types.FeatCode{
	LayerBuilding:                    types.FEAT_BUILDING,
	LayerElectricityTransmissionLine: types.FEAT_ELECTRICITY_TRANSMISSION_LINE,
	LayerForeshore:                   types.FEAT_FORESHORE,
	LayerGlasshouse:                  types.FEAT_GLASSHOUSE,
	LayerMotorwayJunction:            types.FEAT_MOTORWAY_JN,
	LayerNamedPlace:                  types.FEAT_POPULATED_PLACE,
	LayerRailwayStation:              types.FEAT_RAILWAY_STATION,
	LayerRailwayTrack:                types.FEAT_MULTI_TRACK_RAILWAY,
	LayerRailwayTunnel:               types.FEAT_RAIL_TUNNEL_ALIGNMENT,
	LayerRoad:                        types.FEAT_PRIVATE_ROAD,
	LayerRoadTunnel:                  types.FEAT_ROAD_TUNNEL,
	LayerRoundabout:                  types.FEAT_ROUNDABOUT_PRIVATE_ROAD,
	LayerSurfaceWaterArea:            types.FEAT_SURFACE_WATER_AREA,
	LayerSurfaceWaterLine:            types.FEAT_SURFACE_WATER_LINE,
	LayerTidalBoundary:               types.FEAT_HIGH_WATER_MARK_LOW_WATER_MARK,
	LayerTidalWater:                  types.FEAT_HIGH_WATER_MARK,
	LayerWoodland:                    types.FEAT_WOODLAND,
}

// openMapLocalStyle is the code an OpenMap Local feature is styled by.
func openMapLocalStyle(layer string, code int) int {
	switch layer {
	case LayerImportantBuilding:
		return int(types.FEAT_OML_IMPORTANT_BUILDING)

	case LayerCarChargingPoint:
		return int(types.FEAT_OML_CAR_CHARGING_POINT)

	case LayerFunctionalSite:
		if slices.Contains(openMapLocalSites, types.FeatCode(code)) {
			return code
		}

		return int(types.FEAT_OML_SITE_OTHER)
	}

	if c, ok := openMapLocalCodes[code]; ok {
		return int(c)
	}

	if _, ok := types.ShapeTypes[types.FeatCode(code+districtOffset)]; ok {
		return code + districtOffset
	}

	if c, ok := openMapLocalFallback[layer]; ok {
		return int(c)
	}

	return code
}
