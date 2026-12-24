# Proposal

## Why

Both basemaps, District and OpenMap Local, are drawn at zooms 12 to 17 only,
so the viewer cannot zoom out beyond a town: there is no view of a county,
a region or the country. OS Open Zoomstack is OS's free basemap built for the
whole range, from Great Britain down to the street, with an official
cartographic style for it. Adding it as a third basemap, and opening the
viewer on it, lets users zoom from the whole country to their street.

## What Changes

- **A third basemap, OS Open Zoomstack,** at zooms 5 to 17, first in the
  example source list, so the viewer opens on it (at today's view) and can
  zoom out to the whole of Great Britain. District and OpenMap Local stay in
  the menu.
- **Drawn in OS's "Road" style,** ported from OS's open stylesheets into a
  style table: colours, casings, line widths and text sizes that change with
  zoom, by table and class.
- **A new, separate renderer** for Zoomstack, driven by that style table. It
  reuses the drawing primitives, source and tile handling, and the label
  placement engine; the District renderer and its tiles are untouched.
- **Labels at every zoom:** place names graded by importance (countries at
  zoom 5, towns and villages further in, hamlets close in), road names and
  numbers along roads, station and airport names and contour heights,
  decided per zoom and stored apart from other basemaps' labels.
- **Importer (go-uk-maps-import):** a new product, `zoomstack`, downloaded
  as OS's GeoPackage and read by a new GeoPackage reader, under layer names
  starting `zoomstack_`. Lines and large areas are clipped to grid squares,
  areas stored as filled pieces so their joins do not show.
- **Deployment:** Zoomstack imported into the maps database, its labels
  prewarmed for zooms 5 to 15, and the test tile server's sources led by
  Zoomstack.

Nothing is removed. District's and OpenMap Local's tiles and labels are
unchanged.

## Capabilities

### New Capabilities

- `map-sources/zoomstack-basemap`: drawing Zoomstack as a basemap: its
  tables and the zooms they show at, OS's Road style, seamless areas, its
  labels at every zoom, and its place in the source list.

### Modified Capabilities

- `data-import/product-import`: the importer supports `zoomstack`, read from
  OS's GeoPackage, with large areas clipped into filled pieces.
- `map-sources/source-catalogue`: the unknown-product example no longer names
  `zoomstack`, which becomes a known product.

## Impact

- **go-uk-maps (tile server):**
  - a Zoomstack renderer and style table, ported from OS's Road style (Open
    Government Licence v3, credited);
  - label blocks decided at each zoom for Zoomstack;
  - the `zoomstack` product in source validation and the example sources,
    first;
  - an open font close to OS's, and OS's open Zoomstack symbols.
- **go-uk-maps-import:** the `zoomstack` product: the GeoPackage download, a
  GeoPackage reader, clipped area storage and the 21 tables' definitions.
- **Data:** `zoomstack_` layer databases on the maps instance
  (10.0.105.2:3308), sized by a test import; label blocks for zooms 5 to 15.
- **go-uk-maps-frontend-react (viewer):** no change: it opens on the first
  basemap the server lists, and keeps each basemap's zoom range.
- **Releases:** go-uk-maps v1.5.0 and go-uk-maps-import v1.5.0.
