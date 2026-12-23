# map-sources/tile-endpoint Specification

## Purpose

Defines how clients fetch Web Mercator tiles for any named source, including
retina tiles, the zooms a source supports, transparency for overlays and the
URL that existed before sources.

## Requirements

### Requirement: Tiles are served per source
The tile server SHALL serve `GET /tiles/{source}/{z}/{x}/{y}.png` as a
256 by 256 pixel PNG Web Mercator tile drawn from the named source.

#### Scenario: Basemap tile
- **WHEN** a client requests `/tiles/district/15/16180/10582.png`
- **THEN** the response is HTTP 200, `image/png`, 256 by 256 pixels, drawn from
  the District map

### Requirement: Retina tiles
The tile server SHALL serve `GET /tiles/{source}/{z}/{x}/{y}@2x.png` as a
512 by 512 pixel tile covering the same ground as the 256 pixel tile.

#### Scenario: Retina overlay tile
- **WHEN** a client requests `/tiles/rivers/14/8096/5291@2x.png`
- **THEN** the response is a 512 by 512 pixel PNG of the same area as
  `/tiles/rivers/14/8096/5291.png`

### Requirement: Overlay tiles are transparent
Tiles from an overlay source SHALL have a fully transparent background, so
only the overlay's features cover the layers beneath.

#### Scenario: Overlay tile with no features
- **WHEN** a client requests an Open Rivers tile over an area with no
  watercourses
- **THEN** the response is a PNG in which every pixel is fully transparent

#### Scenario: Basemap tile is opaque
- **WHEN** a client requests a basemap tile within the source's coverage
- **THEN** every pixel of the tile is fully opaque

### Requirement: Unknown sources are not found
The tile server SHALL answer HTTP 404 for a tile whose source id is not
configured.

#### Scenario: Misspelt source
- **WHEN** a client requests `/tiles/rivres/14/8096/5291.png`
- **THEN** the response is HTTP 404

### Requirement: Zooms outside a source's range
For a zoom outside the source's configured range, the tile server SHALL answer
HTTP 204 with no content, and SHALL NOT draw the tile.

#### Scenario: Overlay requested below its zooms
- **WHEN** a client requests an Open Rivers tile at zoom 8, below its minimum
  zoom of 9
- **THEN** the response is HTTP 204 with an empty body

### Requirement: Existing tile URL keeps working
The tile server SHALL keep serving `GET /{z}/{x}/{y}.png` and
`GET /{z}/{x}/{y}@2x.png` exactly as before, drawn from the `district` source.

#### Scenario: Viewer not yet updated
- **WHEN** a client requests `/16/32386/21164@2x.png`
- **THEN** the response is identical to `/tiles/district/16/32386/21164@2x.png`

### Requirement: Tiles can be revalidated cheaply
Tile responses SHALL carry an ETag that changes when the source's version or
the server's drawing changes. A request with a matching `If-None-Match` SHALL
receive HTTP 304 without the tile being drawn again.

#### Scenario: Browser revalidates an unchanged tile
- **WHEN** a client repeats a tile request with the ETag from the earlier
  response in `If-None-Match`, and the source's version has not changed
- **THEN** the response is HTTP 304 with no body

#### Scenario: Source version changed
- **WHEN** a source's version changes and a client revalidates a tile with the
  earlier ETag
- **THEN** the response is HTTP 200 with the newly drawn tile and a different
  ETag
