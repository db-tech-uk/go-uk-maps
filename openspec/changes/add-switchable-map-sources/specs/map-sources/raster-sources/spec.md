# Spec Delta

## Purpose

Defines how the tile server draws Web Mercator tiles from OS raster products
supplied as GeoTIFF sheets in the British National Grid, such as the
VectorMap District and 1:250 000 Scale Colour rasters.

## ADDED Requirements

### Requirement: Rasters are read from OS GeoTIFF sheets
A raster source SHALL draw from a folder of OS GeoTIFF sheets in the British
National Grid (EPSG:27700), taking each sheet's position and pixel size from
its GeoTIFF tags.

#### Scenario: District raster sheet placed correctly
- **WHEN** the District raster source draws a tile containing a known point in
  sheet SD91
- **THEN** the point's pixel in the tile matches the sheet pixel at that
  point's easting and northing, within one tile pixel

#### Scenario: Sheet in another coordinate system
- **WHEN** a sheet's GeoTIFF tags give a coordinate system other than
  EPSG:27700
- **THEN** the server reports the sheet's file name at startup and does not
  use the sheet

### Requirement: Tiles are reprojected to Web Mercator
A raster tile SHALL be reprojected from the British National Grid to Web
Mercator, so it lines up with tiles from every other source at the same zoom,
x and y.

#### Scenario: Raster and vector line up
- **WHEN** the District raster tile and the District vector tile for the same
  zoom, x and y are compared
- **THEN** a road junction drawn in both is in the same place within two tile
  pixels

### Requirement: Pixels are smoothed when scaled
When a tile's pixels are larger or smaller on the ground than the raster's, the
tile SHALL blend neighbouring raster pixels, not repeat or skip them.

#### Scenario: Zoomed in beyond the raster's detail
- **WHEN** a District raster tile is drawn at zoom 17, finer than the raster's
  2.5 m pixels
- **THEN** the tile shows no blocky edges of repeated whole pixels

### Requirement: Sheets that meet join seamlessly
A tile spanning several sheets SHALL draw every sheet it covers, with no gap or
seam where sheets meet.

#### Scenario: Tile across four sheets
- **WHEN** a tile covers the corner where four District raster sheets meet
- **THEN** all four parts are drawn and the join shows no line of background
  or transparent pixels

### Requirement: Known offsets are corrected
A raster source's configuration SHALL allow a fixed easting and northing
offset, applied to every sheet, to correct a product that is drawn out of
position.

#### Scenario: Correcting the District raster
- **WHEN** the District raster source is configured with a 2.5 m north offset
- **THEN** its features line up with the District vector data
