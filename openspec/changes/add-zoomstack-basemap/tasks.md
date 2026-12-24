# Tasks

## 1. Importer: the zoomstack product (go-uk-maps-import)

- [x] 1.1 Add the `zoomstack` product: OS downloads API product
  `OpenZoomstack`, the GB GeoPackage download, MD5 checked, and `zoomstack`
  accepted by `-products`
- [x] 1.2 Read GeoPackages: open with go-sqlite3, list a table's columns,
  decode GeoPackage geometries (binary header and WKB), refuse a coordinate
  system other than British National Grid; with tests on a small GeoPackage
- [x] 1.3 Add Areas storage: polygons clipped to each square and stored as
  filled pieces, with tests that the pieces cover the area exactly
- [x] 1.4 Store layers by the zoom they are drawn at: 100 km squares for the
  zoomed-out classes, simplified low-zoom copies of land (dissolved) and
  national roads, 10 km sub-squares for the rest
- [x] 1.5 Define Zoomstack's 21 tables as `zoomstack_<table>[_part]` layers,
  split by class and zoom, with their columns and storage
- [x] 1.6 Counts: `-countsonly -products zoomstack` reports each layer's rows
- [x] 1.7 Test import into a scratch database: check each table's distinct ids
  against the GeoPackage, and measure size and time

## 2. Tile server: the Zoomstack renderer

- [x] 2.1 Read OS's Road stylesheet as the style table: embed it (crediting
  the Open Government Licence) with an evaluator for the expressions it
  uses, and map its data layers to the imported layers by zoom
- [x] 2.2 Draw a tile from the style table: fetch the tables shown at the
  zoom through the spatial index; areas, casings, fills and symbols in Road's
  order
- [x] 2.3 Fill a colour's area pieces as one path by the non-zero rule, with a
  test that no seam shows where squares meet
- [x] 2.4 Add Source Sans 3 and OS's open Zoomstack symbols for airports and
  stations
- [x] 2.5 Compare sample tiles at zooms 5, 8, 11, 14 and 17 with OS's own
  rendering of the same places, and measure tile times at zooms 5 to 8

## 3. Tile server: labels at every zoom

- [x] 3.1 Generalise the placement engine's input to label candidates,
  leaving District's path unchanged (District's tile comparison byte for
  byte)
- [x] 3.2 Make Zoomstack's label candidates: place names by type and zoom,
  road names and numbers along roads, station and airport names, contour
  heights, with Road's sizes, colours, halos and priorities
- [x] 3.3 Decide Zoomstack's label blocks at the tile's own zoom, stored under
  the `zoomstack` namespace
- [x] 3.4 Prewarm by zoom: `-labels-source zoomstack -labels-prewarm` decides
  zooms 5 to 15; zooms 16 and 17 are decided when viewed
- [x] 3.5 Test: labels crossing a Zoomstack tile edge are drawn alike at
  several zooms; clearing Zoomstack's labels leaves District's and OpenMap
  Local's

## 4. Tile server: the source

- [ ] 4.1 Accept `zoomstack` for basemap sources only, at zooms within 5 to
  17; refuse it as an overlay, naming the source
- [ ] 4.2 List Zoomstack first in `resources/sources.example.json`, then
  District, OpenMap Local, Boundaries and Rivers; README
- [x] 4.3 Cover Zoomstack's tables in the spatial index check
- [ ] 4.4 Check District's and OpenMap Local's tiles are byte for byte those
  of v1.4.0

## 5. Deploy and check

- [ ] 5.1 Release and deploy go-uk-maps-import v1.5.0 to the Mac; import
  `zoomstack` into the maps instance and check its row counts
- [ ] 5.2 Prewarm Zoomstack's labels for zooms 5 to 15
- [ ] 5.3 Release go-uk-maps v1.5.0 and deploy it to the test tile server with
  Zoomstack first in its sources; check District's and OpenMap Local's tiles
  are unchanged
- [ ] 5.4 Check the viewer: it opens on Zoomstack, zooms out to the whole of
  Great Britain, and switching to District or OpenMap Local moves to zoom 12
