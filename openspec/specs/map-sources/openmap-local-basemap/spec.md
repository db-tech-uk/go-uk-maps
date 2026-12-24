# map-sources/openmap-local-basemap Specification

## Purpose

Defines how the tile server draws OS OpenMap Local as a basemap: a street-level
map in District's style, from OpenMap Local's own layers and labels, offered
beside District.

## Requirements

### Requirement: OpenMap Local is a basemap source
The tile server SHALL accept the product `openmaplocal` for a basemap source
and draw its tiles from OpenMap Local's layers in the database.

#### Scenario: Configured beside District
- **WHEN** the server starts with sources District, OpenMap Local, Boundaries
  and Rivers
- **THEN** `GET /sources` lists both basemaps, District first, and both serve
  tiles

#### Scenario: OpenMap Local as an overlay
- **WHEN** a source has the product `openmaplocal` and the role overlay
- **THEN** the server exits at startup with an error naming the source

### Requirement: Drawn in District's style
Each OpenMap Local feature that has a District counterpart SHALL be drawn with
the style District uses for that counterpart: its colours, line widths, text
and symbols, at the same zoom.

#### Scenario: Woodland
- **WHEN** an OpenMap Local tile includes woodland
- **THEN** the woodland is filled with the colour District uses for woodland

#### Scenario: A road
- **WHEN** an OpenMap Local tile includes an A road
- **THEN** it is drawn with District's A road colour, casing and width for that
  zoom

### Requirement: Building outlines
OpenMap Local's buildings SHALL be drawn as their own outlines, in District's
building style.

#### Scenario: Terraced street
- **WHEN** an OpenMap Local tile at zoom 17 covers a terraced street
- **THEN** each building in the terrace is drawn as its own outline, as
  OpenMap Local holds them

### Requirement: Features District does not have
Important buildings, functional sites and car charging points SHALL be drawn
with styles of their own that fit District's look.

#### Scenario: Important building
- **WHEN** a tile includes an important building, such as a hospital or school
- **THEN** it is drawn in a darker building fill than ordinary buildings

#### Scenario: Functional site
- **WHEN** a tile includes a functional site, such as a hospital site
- **THEN** its area is filled with a pale tint for its theme (education,
  medical care or transport), under the other features

#### Scenario: Road class District does not have
- **WHEN** a tile includes a Local Access Road, a Restricted Local Access Road
  or a Guided Busway, which District does not have
- **THEN** it is drawn in District's private road style

#### Scenario: Car charging point
- **WHEN** a tile at zoom 16 or 17 includes a car charging point
- **THEN** a charging point symbol is drawn at its position

### Requirement: Labels from OpenMap Local
OpenMap Local tiles SHALL carry labels decided as District's are, from
OpenMap Local's own place names, road names and road numbers, with the same
placement, collision rules and sizes.

#### Scenario: Place and road names
- **WHEN** an OpenMap Local tile is drawn over Rochdale at zoom 15
- **THEN** it shows place names and road names taken from OpenMap Local's
  layers

#### Scenario: Labels across a tile edge
- **WHEN** a label crosses the edge between two OpenMap Local tiles
- **THEN** both tiles draw the same label in the same place

### Requirement: Labels stored apart from District's
OpenMap Local's decided labels SHALL be stored apart from District's, so that
deciding, prewarming or clearing one source's labels never changes the
other's.

#### Scenario: Clearing OpenMap Local's labels
- **WHEN** OpenMap Local's stored labels are cleared
- **THEN** District's stored labels are unchanged, and District tiles are
  unchanged

#### Scenario: District unchanged
- **WHEN** OpenMap Local is added to the sources
- **THEN** District's tiles are byte for byte as before
