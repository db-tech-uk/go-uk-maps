# Spec Delta

## Purpose

Defines basemaps built from other sources by zoom level, so one basemap entry
can show a suitable map at every zoom, as with the OS raster basemap made from
the 1:250 000 and District rasters.

## ADDED Requirements

### Requirement: Each zoom comes from one listed source
A blend source SHALL list other sources, each with the zoom range it covers in
the blend. A tile request SHALL be served from the source listed for its zoom.

#### Scenario: Zoomed out on the OS raster basemap
- **WHEN** a client requests an `os-raster` tile at zoom 10, which the blend
  gives to the 1:250 000 raster
- **THEN** the tile is identical to the `raster-250k` tile at the same zoom, x
  and y

#### Scenario: Zoomed in on the OS raster basemap
- **WHEN** a client requests an `os-raster` tile at zoom 15, which the blend
  gives to the District raster
- **THEN** the tile is identical to the `district-raster` tile at the same
  zoom, x and y

### Requirement: Blend ranges must not overlap
The zoom ranges in a blend SHALL NOT overlap, and each listed source SHALL
support every zoom it is given. A blend that breaks either rule SHALL stop the
server at startup.

#### Scenario: Overlapping ranges
- **WHEN** a blend gives zoom 13 to both the 1:250 000 and the District raster
- **THEN** the server exits at startup with an error naming the blend and
  zoom 13

### Requirement: A blend is a basemap made of basemaps
A blend SHALL have the basemap role, and SHALL list only basemap sources.

#### Scenario: Overlay listed in a blend
- **WHEN** a blend lists the Boundary-Line overlay
- **THEN** the server exits at startup with an error naming the blend and the
  overlay

### Requirement: A blend's zoom range is its parts' range
A blend's zoom range in the catalogue SHALL run from the lowest to the highest
zoom of its listed ranges. Gaps between ranges SHALL be served like zooms
outside a source's range.

#### Scenario: Catalogue entry for the OS raster basemap
- **WHEN** the blend gives zooms 7 to 12 to the 1:250 000 raster and 13 to 18
  to the District raster
- **THEN** `GET /sources` lists `os-raster` with zooms 7 to 18
