# map-sources/vector-overlays Specification

## Purpose

Defines how overlay products held in the database, starting with Boundary-Line
and Open Rivers, are drawn onto transparent tiles to be stacked over any
basemap.

## Requirements

### Requirement: Overlays draw only their own features
An overlay source SHALL draw only the features of its own product. It SHALL
NOT draw any basemap feature, background fill or label.

#### Scenario: Boundary overlay over a town
- **WHEN** a Boundary-Line tile is drawn over Rochdale town centre
- **THEN** the tile shows boundary lines on a transparent background, with no
  roads, buildings, water or place names

### Requirement: Boundary-Line styles
The Boundary-Line overlay SHALL draw the boundaries of the layers configured
for it as outlines with no fill. Each boundary type SHALL have its own line
style, with higher-level boundaries drawn wider and on top of lower-level ones.

#### Scenario: District boundary drawn over a ward boundary
- **WHEN** a district boundary and a ward boundary follow the same line
- **THEN** the district boundary's style is the one visible along that line

#### Scenario: Layers not configured are not drawn
- **WHEN** the Boundary-Line overlay is configured without the parish layer
- **THEN** no parish boundary appears on any tile

### Requirement: Detail suited to the zoom
Each overlay layer SHALL be drawn only within its configured zoom range, so
that zoomed-out tiles are not crowded with small boundaries.

#### Scenario: Wards hidden when zoomed out
- **WHEN** the ward layer is configured from zoom 12 and a tile is drawn at
  zoom 9
- **THEN** the tile shows county and district boundaries but no ward
  boundaries

### Requirement: Open Rivers styles
The Open Rivers overlay SHALL draw watercourse links as blue lines. Line width
SHALL grow with zoom, and tidal rivers SHALL be drawn wider than inland ones.

#### Scenario: River widens as the map zooms in
- **WHEN** the same watercourse is drawn at zooms 10 and 15
- **THEN** its line at zoom 15 is wider in tile pixels than at zoom 10

#### Scenario: Notional links hidden
- **WHEN** a watercourse link is marked as fictitious, or runs through a lake
  (Open Rivers' `form` lake)
- **THEN** it is not drawn

### Requirement: Features crossing tile edges join up
An overlay feature crossing a tile edge SHALL be drawn on both tiles so that
its line continues across the edge without a break or a change of width.

#### Scenario: Boundary across four tiles
- **WHEN** four neighbouring tiles each show part of one county boundary
- **THEN** the boundary line meets at each tile edge with no gap or offset
