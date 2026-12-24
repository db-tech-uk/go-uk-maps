# Spec Delta

## MODIFIED Requirements

### Requirement: Products are chosen by name
The importer SHALL take a list of products to work on. It SHALL support
`district`, `boundaryline`, `openrivers`, `openmaplocal` and `zoomstack`.
Without a list, it SHALL work on `district` only, as before.

#### Scenario: Importing the two overlays
- **WHEN** the importer runs with the products `boundaryline,openrivers`
- **THEN** it imports Boundary-Line and Open Rivers and leaves the District data
  untouched

#### Scenario: Unknown product
- **WHEN** the importer runs with the product `openroads`, which it does not
  support
- **THEN** it exits before changing anything, listing the supported products

#### Scenario: Importing OpenMap Local
- **WHEN** the importer runs with the product `openmaplocal`
- **THEN** it downloads OpenMap Local's shapefiles for every 100 km square and
  imports them into layers starting `openmaplocal_`, leaving District's layers
  untouched

#### Scenario: Importing Zoomstack
- **WHEN** the importer runs with the product `zoomstack`
- **THEN** it downloads Zoomstack's GeoPackage and imports its tables into
  layers starting `zoomstack_`, leaving every other product's layers untouched

## ADDED Requirements

### Requirement: GeoPackage products are read directly
The importer SHALL read a product published as a GeoPackage from the
GeoPackage file itself, table by table, without converting it to shapefiles.

#### Scenario: Reading Zoomstack's tables
- **WHEN** Zoomstack is imported
- **THEN** each of its 21 tables is read from the GeoPackage, with its
  features' attributes and geometries

### Requirement: Large areas are stored as filled pieces
An area too large to store whole in every square it touches SHALL be clipped
to each square and stored as the filled piece within it, so the pieces
together make the whole area.

#### Scenario: Sea clipped to squares
- **WHEN** Zoomstack's sea, covering many squares, is imported
- **THEN** each square holds the piece of sea within it, and the pieces
  together cover the sea exactly
