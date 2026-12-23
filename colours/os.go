package colours

import (
	"image/color"
)

// Colours of the OS VectorMap District Full Colour raster (release 2026-11),
// sampled from its GeoTIFFs for grid square SD (Heywood, Rochdale, Middleton,
// Milnrow, Denshaw). The raster is OS's own cartography for this data, so
// matching it makes our tiles look like the OS map.
var (
	OsBackground = color.RGBA{0xFC, 0xFC, 0xFA, 0xFF}

	// Road fills, and casings.
	OsMotorway       = color.RGBA{0x06, 0xB1, 0xCA, 0xFF}
	OsMotorwayCasing = color.RGBA{0x00, 0x9F, 0xB8, 0xFF}
	OsPrimaryRoad    = color.RGBA{0x37, 0xC3, 0x5B, 0xFF}
	OsARoad          = color.RGBA{0xFF, 0x87, 0x9E, 0xFF}
	OsBRoad          = color.RGBA{0xFF, 0xC0, 0x73, 0xFF}
	OsMinorRoad      = color.RGBA{0xFF, 0xF3, 0xB5, 0xFF}
	OsLocalStreet    = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	OsRoadCasing     = color.RGBA{0x88, 0x88, 0x88, 0xFF}

	// Road number boxes (white text).
	OsARoadBox = color.RGBA{0xEB, 0x65, 0x80, 0xFF}
	OsBRoadBox = color.RGBA{0xF0, 0xA2, 0x43, 0xFF}

	// Road name text, by road class; other road names are OsText.
	OsPrimaryRoadName = color.RGBA{0x00, 0xA6, 0x29, 0xFF}
	OsARoadName       = color.RGBA{0xD7, 0x12, 0x36, 0xFF}
	OsBRoadName       = color.RGBA{0xD8, 0x78, 0x13, 0xFF}

	// National Grid lines, as on OS's raster.
	OsGridLine = color.RGBA{0x8E, 0xD8, 0xEA, 0xFF}

	// Building outlines, as on OS's raster (greyer than its fill's brown).
	OsBuildingOutline = color.RGBA{0x88, 0x88, 0x88, 0xFF}

	// Railways (OS's stylesheet: #646464; tunnels at 85% opacity, here
	// already blended with the background).
	OsRailway       = color.RGBA{0x64, 0x64, 0x64, 0xFF}
	OsRailwayTunnel = color.RGBA{0x7B, 0x7B, 0x7B, 0xFF}

	// Water: streams, and the outline of rivers, canals and lakes.
	OsWaterLine = color.RGBA{0x32, 0xB9, 0xD5, 0xFF}
	OsWaterName = color.RGBA{0x00, 0x9A, 0xCF, 0xFF}

	// Stations: a pink dot (railway), a yellow dot (light rapid transit,
	// e.g. Metrolink), outlined. On OS's raster Rochdale railway station
	// (25422) is pink and the Metrolink stop beside it (25420) yellow.
	OsRailwayStation = color.RGBA{0xFF, 0x3C, 0x8C, 0xFF}
	OsTramStop       = color.RGBA{0xF3, 0xF3, 0x00, 0xFF}
	OsSymbolOutline  = color.RGBA{0x18, 0x18, 0x18, 0xFF}

	// Text: place names, minor street names, station names.
	OsText       = color.RGBA{0x00, 0x00, 0x00, 0xFF}
	OsSpotHeight = color.RGBA{0x94, 0x69, 0x23, 0xFF}

	// OS OpenMap Local: important buildings, a darker building fill;
	// functional sites, pale tints by theme; car charging points.
	OsImportantBuilding = color.RGBA{0xF2, 0xC4, 0x93, 0xFF}
	OsSiteEducation     = color.RGBA{0xF6, 0xF0, 0xD4, 0xFF}
	OsSiteMedical       = color.RGBA{0xF8, 0xE4, 0xE4, 0xFF}
	OsSiteTransport     = color.RGBA{0xEA, 0xE8, 0xF0, 0xFF}
	OsSiteOther         = color.RGBA{0xEE, 0xEE, 0xE8, 0xFF}
	OsChargingPoint     = color.RGBA{0x00, 0xA8, 0x84, 0xFF}
)
