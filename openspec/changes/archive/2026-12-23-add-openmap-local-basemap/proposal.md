# Proposal

## Why

The map has one basemap, OS VectorMap District, which stops at district
detail. OS OpenMap Local is OS's free street-level map: the same kinds of
feature with far more detail, notably real building outlines (768,013 in
square SD against District's 127,000). Offering it as a second basemap gives
users a more detailed map without changing the one they have.

## What Changes

- **A second basemap, OpenMap Local,** at zooms 12 to 17, listed after
  District in the tile server's sources. The viewer's basemap list, shown
  only when there is more than one basemap, appears again.
- **Drawn like District.** OpenMap Local's data uses District's layers and
  fields, and its feature codes are District's less 10,000, so it is drawn by
  District's renderer and styles. New styles are added for what District does
  not have: important buildings, functional sites (a different code scheme)
  and car charging points.
- **Labels like District's,** decided by the same label system from OpenMap
  Local's own place and road names, and stored apart from District's.
- **Importer (go-uk-maps-import):** a new product, `openmaplocal`, downloaded
  per 100 km square and imported through District's shapefile path, under
  layer names starting `openmaplocal_`.
- **Deployment:** OpenMap Local imported into the maps database and added to
  the test tile server's sources.

Nothing is removed. District, its tiles and its stored labels are unchanged.

## Capabilities

### New Capabilities

- `map-sources/openmap-local-basemap`: drawing OpenMap Local as a basemap:
  its layers, how its features take District's styles, the styles for the
  features District lacks, its labels and its zooms.

### Modified Capabilities

- `data-import/product-import`: the importer supports a fourth product,
  `openmaplocal`.

## Impact

- **go-uk-maps (tile server):**
  - the District renderer drawn for a product: its layer names, feature codes
    and label store, rather than District's alone;
  - label blocks stored per source;
  - styles for important buildings, functional sites and car charging points;
  - the `openmaplocal` product in the sources configuration.
- **go-uk-maps-import:** the `openmaplocal` product, per-square downloads and
  unpacking for a product other than District, and its layer definitions.
- **Data:** new `openmaplocal_` layer databases on the maps instance
  (10.0.105.2:3308), sized by a test import (roughly 15 to 25 GB expected; the
  instance's volume has 277 GB free).
- **go-uk-maps-frontend-react (viewer):** no change expected: its basemap list
  appears when the server lists a second basemap.

## Follow-up: OS Open Zoomstack

Decided with the user, to be its own change after this one:

- a third basemap, zooms 5 to 17, from national to street level;
- drawn in a port of OS's official "Road" stylesheet;
- imported into MySQL from OS's GeoPackage (a new importer reader), with lines
  and large areas clipped to 10 km sub-squares and areas filled without
  outlines;
- full labels: place names and road names across all its zooms.
