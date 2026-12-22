# Spec Delta

## Purpose

Defines how the map viewer lets users choose a basemap and turn overlays on
and off, using the sources the tile server lists, and how it stacks and
credits the layers it shows.

## ADDED Requirements

### Requirement: Menus come from the tile server
The viewer SHALL build its basemap choices and overlay toggles from the tile
server's source list, in the listed order, using each source's name.

#### Scenario: New overlay added on the server
- **WHEN** an overlay is added to the server's configuration and the server
  restarts
- **THEN** the viewer shows a toggle for it after a page reload, without any
  viewer change

#### Scenario: Source list unavailable
- **WHEN** the source list cannot be fetched
- **THEN** the viewer shows the District basemap from the URL used before this
  change, with no layer controls

### Requirement: One basemap at a time
The viewer SHALL show exactly one basemap. Choosing another basemap SHALL
replace the one shown, keeping the map's centre and zoom.

#### Scenario: Switching basemap
- **WHEN** the user changes the basemap from District to OS raster
- **THEN** the map redraws with OS raster tiles at the same centre and zoom

### Requirement: Overlays stack over the basemap
The viewer SHALL draw each enabled overlay over the basemap, in the source
list's order, and SHALL load tiles only for overlays that are enabled.

#### Scenario: Two overlays enabled
- **WHEN** Boundary-Line and Open Rivers are both enabled
- **THEN** each map tile shows the basemap with rivers and boundaries drawn
  over it, in the listed order

#### Scenario: Overlay turned off
- **WHEN** the user turns off Open Rivers
- **THEN** river tiles are no longer shown or requested, and the basemap and
  other overlays stay as they were

### Requirement: Zoom limits follow the basemap
The viewer SHALL limit zooming to the basemap's zoom range. Overlays SHALL NOT
be requested outside their own zoom ranges.

#### Scenario: Zooming out on the District raster
- **WHEN** the District raster basemap is shown at its minimum zoom
- **THEN** the zoom-out control is disabled

### Requirement: Attribution matches the layers shown
The viewer SHALL show the attribution of the basemap and of each enabled
overlay, without repeating identical text.

#### Scenario: OS-only layers
- **WHEN** the District basemap and the Open Rivers overlay are shown, with the
  same OS attribution
- **THEN** the attribution is shown once

### Requirement: Choices survive a reload
The viewer SHALL remember the chosen basemap and enabled overlays in the page
URL, so a reload or shared link shows the same layers.

#### Scenario: Shared link
- **WHEN** a user opens a link copied while OS raster and Boundary-Line were
  shown
- **THEN** the viewer opens with OS raster and Boundary-Line shown

### Requirement: Tiles refresh when a source changes
Tile URLs SHALL include each source's version, so a version change makes the
viewer fetch new tiles.

#### Scenario: Restyled overlay
- **WHEN** the Open Rivers source's version changes on the server
- **THEN** the viewer requests new river tiles after a page reload, while
  unchanged sources are reused from the cache
