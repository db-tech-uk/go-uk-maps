# Spec Delta

## Purpose

Defines how the importer handles several OS OpenData products: choosing which
to import, downloading them, and storing each product's data where the tile
server can read it without clashing with other products.

## ADDED Requirements

### Requirement: Products are chosen by name
The importer SHALL take a list of products to work on. The first release SHALL
support `district`, `boundaryline`, `openrivers`, `district-raster` and
`raster-250k`. Without a list, it SHALL work on `district` only, as before.

#### Scenario: Importing the two overlays
- **WHEN** the importer runs with the products `boundaryline,openrivers`
- **THEN** it imports Boundary-Line and Open Rivers and leaves the District data
  untouched

#### Scenario: Unknown product
- **WHEN** the importer runs with the product `zoomstack`, which it does not
  support
- **THEN** it exits before changing anything, listing the supported products

### Requirement: Products are downloaded from OS
With downloading enabled, the importer SHALL fetch each chosen product's
GB-wide OpenData download from the OS downloads API and unpack it into that
product's own folder.

#### Scenario: Download Boundary-Line
- **WHEN** the importer runs with downloading enabled and the product
  `boundaryline`
- **THEN** the latest Boundary-Line shapefile download is fetched and unpacked
  into the Boundary-Line folder
- **AND** the downloaded archive's checksum is verified against the one OS
  publishes

### Requirement: Each product's layers are kept apart
Each product's layers SHALL be stored under names starting with the product's
id. Importing one product SHALL NOT change any other product's data.

#### Scenario: Same layer name in two products
- **WHEN** Boundary-Line and District both have an administrative boundary
  layer
- **THEN** they are stored as separate layers, and re-importing Boundary-Line
  leaves District's layer unchanged

#### Scenario: District names unchanged
- **WHEN** District is imported
- **THEN** its layers keep the names they had before this change

### Requirement: Imported overlay data matches the tile server's layout
Vector products SHALL be stored in the same layout the tile server reads for
District: one table per 100 km grid square, with spatial indexes, for every
supported database engine.

#### Scenario: Boundary crossing grid squares
- **WHEN** a county boundary crosses from square SD into square SE
- **THEN** a tile in either square finds the boundary in that square's table

### Requirement: Raster products are placed, not imported
For raster products, the importer SHALL download and unpack the GeoTIFF sheets
into the configured raster folder, without loading them into the database.

#### Scenario: District raster download
- **WHEN** the importer runs with downloading enabled and the product
  `district-raster`
- **THEN** the GeoTIFF sheets are unpacked into the District raster folder and
  no database is changed

### Requirement: Counts cover every imported product
The importer's row count mode SHALL report rows per product, and SHALL NOT
require the source files to be present.

#### Scenario: Counting after importing overlays
- **WHEN** the importer runs in row count mode after importing District,
  Boundary-Line and Open Rivers
- **THEN** it reports a row total for each of the three products
- **AND** it does not ask for a shapefile folder
