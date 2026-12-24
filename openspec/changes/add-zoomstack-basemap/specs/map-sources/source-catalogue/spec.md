# Spec Delta

## MODIFIED Requirements

### Requirement: Invalid configuration stops startup
The tile server SHALL refuse to start, with a message naming the problem, when
the source configuration is invalid.

#### Scenario: Duplicate source id
- **WHEN** two sources in the configuration share the id `rivers`
- **THEN** the server exits at startup with an error naming the duplicate id

#### Scenario: Unknown product
- **WHEN** a source names a product the server cannot draw, such as
  `openroads`
- **THEN** the server exits at startup with an error naming the source and the
  product

#### Scenario: Kind other than vector
- **WHEN** a source has the kind `raster`
- **THEN** the server exits at startup with an error naming the source and
  saying sources are vector
