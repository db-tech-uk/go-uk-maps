package layerdata

import (
	"database/sql"
)

// Layer names, as used for the database schemas.
const (
	layerAdministrativeBoundary      = "administrative_boundary"
	layerBuilding                    = "building"
	layerElectricityTransmissionLine = "electricity_transmission_line"
	layerForeshore                   = "foreshore"
	layerFunctionalSite              = "functional_site"
	layerGlasshouse                  = "glasshouse"
	layerMotorwayJunction            = "motorway_junction"
	layerNamedPlace                  = "named_place"
	layerOrnament                    = "ornament"
	layerRailwayStation              = "railway_station"
	layerRailwayTrack                = "railway_track"
	layerRailwayTunnel               = "railway_tunnel"
	layerRoad                        = "road"
	layerRoadTunnel                  = "road_tunnel"
	layerRoundabout                  = "roundabout"
	layerSpotHeight                  = "spot_height"
	layerSurfaceWaterArea            = "surface_water_area"
	layerSurfaceWaterLine            = "surface_water_line"
	layerTidalBoundary               = "tidal_boundary"
	layerTidalWater                  = "tidal_water"
	layerWoodland                    = "woodland"
)

var defaultLayers = []string{
	layerAdministrativeBoundary,

	layerWoodland,

	layerSurfaceWaterArea,
	layerSurfaceWaterLine,

	layerTidalWater,
	layerForeshore,
	layerTidalBoundary,

	layerBuilding,

	layerElectricityTransmissionLine,
	layerGlasshouse,
	layerOrnament,
	layerRailwayTrack,
	layerRailwayTunnel,

	layerRoundabout,
	layerRoadTunnel,
	layerRoad,
	layerMotorwayJunction,

	layerRailwayStation,

	layerNamedPlace,

	layerSpotHeight,
}

var layersToSimplify = []string{}

type LayerData struct {
	ID         string         `db:"id"`
	HEIGHT     sql.NullString `db:"height"`
	ROADNUMBER sql.NullString `db:"roadnumber"`
	FEATCODE   int            `db:"featcode"`
	WKT        sql.NullString `db:"wkt"`
	FONTHEIGHT sql.NullString `db:"fontheight"`
	ORIENTATIO float64        `db:"orientatio"`
	CLASSIFICA sql.NullString `db:"classifica"`
	DISTNAME   sql.NullString `db:"distname"`
	HTMLNAME   sql.NullString `db:"htmlname"`
	JUNCTNUM   sql.NullString `db:"junctnum"`
	DRAWLEVEL  sql.NullString `db:"drawlevel"`
	OVERRIDE   sql.NullString `db:"override"`

	// Open Rivers' watercourse links (see GetOverlayLayer)
	FORM       sql.NullString `db:"form"`
	FICTITIOUS sql.NullString `db:"fictitious"`
}
