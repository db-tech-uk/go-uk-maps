# Spec Delta

## Purpose

Defines how the tile server draws OS Open Zoomstack as a basemap: OS's
multi-scale map of Great Britain, from the whole country to the street, in
OS's Road style, with labels chosen for each zoom.

## ADDED Requirements

### Requirement: Zoomstack is a basemap source
The tile server SHALL accept the product `zoomstack` for a basemap source and
draw its tiles at zooms 5 to 17 from Zoomstack's tables in the database.

#### Scenario: Whole country at zoom 5
- **WHEN** a Zoomstack tile covering Great Britain is requested at zoom 5
- **THEN** the tile shows land, sea and the country's largest place names

#### Scenario: Zoomstack as an overlay
- **WHEN** a source has the product `zoomstack` and the role overlay
- **THEN** the server exits at startup with an error naming the source

### Requirement: First in the example sources
The example source configuration SHALL list Zoomstack first, so a viewer that
opens on the first basemap opens on Zoomstack; District and OpenMap Local
SHALL follow it.

#### Scenario: Viewer opening
- **WHEN** the viewer loads with the example sources and no basemap chosen
- **THEN** it shows Zoomstack, and lists District and OpenMap Local as the
  other basemaps

### Requirement: Drawn in OS's Road style
Zoomstack's features SHALL be drawn as OS's Road stylesheet draws them: the
same colours, casings, line widths, text sizes and draw order, at each zoom.

#### Scenario: Motorway widths by zoom
- **WHEN** the same motorway is drawn at zoom 8 and at zoom 16
- **THEN** each is drawn at the width Road gives motorways at that zoom, in
  Road's motorway colour and casing

#### Scenario: Credit
- **WHEN** the Zoomstack source is listed
- **THEN** its attribution credits OS's data, as every source's does

### Requirement: Tables at their zooms
Each Zoomstack table SHALL be drawn only at the zooms Road draws it at:
national tables when zoomed out, more detailed tables further in.

#### Scenario: Urban areas give way to buildings
- **WHEN** a town is drawn at zoom 10, then at zoom 16
- **THEN** at zoom 10 it shows as an urban area, and at zoom 16 as building
  outlines with no urban area tint

#### Scenario: Local roads
- **WHEN** a tile at zoom 10 covers streets
- **THEN** local roads are not drawn; at zoom 15 they are

### Requirement: Areas join without seams
An area stored in pieces SHALL be drawn so that its pieces meet without
visible lines where they were cut.

#### Scenario: Sea across squares
- **WHEN** a tile covers sea stored in several square pieces
- **THEN** the sea is one even colour, with no lines along the squares'
  edges

### Requirement: Labels chosen for each zoom
Zoomstack tiles SHALL carry labels chosen for their zoom: place names graded
by importance (the largest when zoomed out, smaller places further in), road
names and numbers along their roads, station and airport names, and contour
heights, kept clear of each other.

#### Scenario: Place names by zoom
- **WHEN** a tile over Greater Manchester is drawn at zoom 7, then zoom 12
- **THEN** at zoom 7 it names cities such as Manchester, and at zoom 12 it
  also names towns and villages

#### Scenario: Road names along roads
- **WHEN** a tile at zoom 16 includes a named street
- **THEN** its name is drawn along the street

#### Scenario: Labels across a tile edge
- **WHEN** a label crosses the edge between two Zoomstack tiles of one zoom
- **THEN** both tiles draw the same label in the same place

### Requirement: Labels stored apart
Zoomstack's labels SHALL be stored apart from other basemaps' labels, and
decided for each zoom separately.

#### Scenario: Clearing Zoomstack's labels
- **WHEN** Zoomstack's stored labels are cleared
- **THEN** District's and OpenMap Local's stored labels and tiles are
  unchanged
