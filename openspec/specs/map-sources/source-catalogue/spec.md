# map-sources/source-catalogue Specification

## Purpose

Defines the named map sources the tile server offers, basemaps and overlays,
and how clients discover them, so a viewer can build its layer menus without
knowing the server's data.

## Requirements

### Requirement: Sources are configured, not built in
The tile server SHALL read its map sources from a configuration file named at
startup. Each source SHALL have a unique id, a display name, a role (basemap or
overlay), a kind (vector: drawn from a product in the database), a product, a
zoom range, attribution text and a version.

#### Scenario: Server starts with a source configuration
- **WHEN** the server starts with a configuration listing the District,
  Boundary-Line and Open Rivers sources
- **THEN** all three sources are available for tile requests

#### Scenario: No configuration given
- **WHEN** the server starts without a source configuration
- **THEN** it offers a single basemap source, `district`, drawn from the
  database exactly as before this change

### Requirement: Invalid configuration stops startup
The tile server SHALL refuse to start, with a message naming the problem, when
the source configuration is invalid.

#### Scenario: Duplicate source id
- **WHEN** two sources in the configuration share the id `rivers`
- **THEN** the server exits at startup with an error naming the duplicate id

#### Scenario: Unknown product
- **WHEN** a source names a product the server cannot draw, such as
  `zoomstack`
- **THEN** the server exits at startup with an error naming the source and the
  product

#### Scenario: Kind other than vector
- **WHEN** a source has the kind `raster`
- **THEN** the server exits at startup with an error naming the source and
  saying sources are vector

### Requirement: Source ids are safe URL segments
Source ids SHALL consist of lowercase letters, digits and hyphens, and SHALL
start with a letter, so they cannot be confused with the numeric segments of a
tile URL.

#### Scenario: Numeric id rejected
- **WHEN** the configuration contains a source with id `256`
- **THEN** the server exits at startup with an error naming the invalid id

### Requirement: Sources are listed for clients
The tile server SHALL answer `GET /sources` with a JSON list of every source,
in configuration order. Each entry SHALL give the id, name, role, minimum and
maximum zoom, attribution and version.

#### Scenario: Viewer reads the catalogue
- **WHEN** a client requests `GET /sources`
- **THEN** the response is HTTP 200 with content type `application/json`
- **AND** it lists every configured source with its id, name, role, zoom range,
  attribution and version

#### Scenario: Internal settings are not exposed
- **WHEN** a client requests `GET /sources`
- **THEN** the response does not include file paths, database names or other
  server-side settings

### Requirement: Version changes when a source's appearance changes
Each source's version SHALL be part of the catalogue, so clients can include it
in tile URLs and stop reusing tiles drawn before a change.

#### Scenario: Restyled overlay
- **WHEN** the Open Rivers source's version is changed in the configuration and
  the server restarts
- **THEN** `GET /sources` reports the new version for Open Rivers and the
  unchanged versions for every other source
