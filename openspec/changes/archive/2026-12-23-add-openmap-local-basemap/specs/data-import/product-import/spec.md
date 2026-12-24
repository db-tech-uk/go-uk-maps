# Spec Delta

## MODIFIED Requirements

### Requirement: Products are chosen by name
The importer SHALL take a list of products to work on. It SHALL support
`district`, `boundaryline`, `openrivers` and `openmaplocal`. Without a list, it
SHALL work on `district` only, as before.

#### Scenario: Importing the two overlays
- **WHEN** the importer runs with the products `boundaryline,openrivers`
- **THEN** it imports Boundary-Line and Open Rivers and leaves the District data
  untouched

#### Scenario: Unknown product
- **WHEN** the importer runs with the product `zoomstack`, which it does not
  support
- **THEN** it exits before changing anything, listing the supported products

#### Scenario: Importing OpenMap Local
- **WHEN** the importer runs with the product `openmaplocal`
- **THEN** it downloads OpenMap Local's shapefiles for every 100 km square and
  imports them into layers starting `openmaplocal_`, leaving District's layers
  untouched
