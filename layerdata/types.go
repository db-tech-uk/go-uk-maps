package layerdata

import (
	"database/sql"

	"go-uk-maps/basemap"
)

// Layer names, as used for the database schemas (see basemap).
const (
	layerAdministrativeBoundary      = basemap.LayerAdministrativeBoundary
	layerBuilding                    = basemap.LayerBuilding
	layerElectricityTransmissionLine = basemap.LayerElectricityTransmissionLine
	layerForeshore                   = basemap.LayerForeshore
	layerFunctionalSite              = basemap.LayerFunctionalSite
	layerGlasshouse                  = basemap.LayerGlasshouse
	layerMotorwayJunction            = basemap.LayerMotorwayJunction
	layerNamedPlace                  = basemap.LayerNamedPlace
	layerOrnament                    = basemap.LayerOrnament
	layerRailwayStation              = basemap.LayerRailwayStation
	layerRailwayTrack                = basemap.LayerRailwayTrack
	layerRailwayTunnel               = basemap.LayerRailwayTunnel
	layerRoad                        = basemap.LayerRoad
	layerRoadTunnel                  = basemap.LayerRoadTunnel
	layerRoundabout                  = basemap.LayerRoundabout
	layerSpotHeight                  = basemap.LayerSpotHeight
	layerSurfaceWaterArea            = basemap.LayerSurfaceWaterArea
	layerSurfaceWaterLine            = basemap.LayerSurfaceWaterLine
	layerTidalBoundary               = basemap.LayerTidalBoundary
	layerTidalWater                  = basemap.LayerTidalWater
	layerWoodland                    = basemap.LayerWoodland

	// OpenMap Local's own (see basemap.OpenMapLocal).
	layerImportantBuilding = basemap.LayerImportantBuilding
	layerCarChargingPoint  = basemap.LayerCarChargingPoint
)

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

	// Zoomstack's classes, road levels and label text (see GetOverlayLayer)
	TYPE   sql.NullString `db:"type"`
	LEVEL  sql.NullInt64  `db:"level"`
	NAME   sql.NullString `db:"name"`
	NAME1  sql.NullString `db:"name1"`
	NUMBER sql.NullString `db:"number"`
}
