# Proposal

## Why

The tile server draws a single map, from OS VectorMap District, and the viewer
can only show that one map. OS publishes many other free OpenData products:
thematic layers such as boundaries and rivers among them. Users want to turn
such layers on and off over the map without a separate service for each.

## What Changes

- **Map sources.** The tile server gains a list of named sources, set in its
  configuration. Each source is a basemap or an overlay, drawn from a product
  in the database.
- **Source-aware tile endpoint.** `GET /tiles/{source}/{z}/{x}/{y}.png` (and
  `@2x`) serves any source. Overlay tiles have transparent backgrounds so the
  browser can stack them. The existing `GET /{z}/{x}/{y}.png` remains, serving
  the District source.
- **Source catalogue.** `GET /sources` lists the sources with their name,
  role, zoom range, attribution and cache version. The viewer builds its menus
  from this list.
- **First-release sources:**
  - **Basemap:** District, the current vector map.
  - **Overlays:** Boundary-Line and Open Rivers, drawn as lines, without
    labels.
- **Importer (go-uk-maps-import):** imports Boundary-Line and Open Rivers as
  well as District. Each product's layers are stored apart from District's.
- **Viewer (go-uk-maps-frontend-react):** a basemap selector and overlay
  toggles, built from `GET /sources`. Tiles are stacked in the browser, and the
  attribution changes with the layers shown.

Nothing is removed. Existing tile URLs and stored data keep working
unchanged.

**Rasters dropped.** OS's District and 1:250 000 rasters were also planned as
basemaps, with a blended "OS raster" basemap switching between them by zoom.
They were built (task groups 3 and 4, and the importer's raster products) and
then removed at the user's request, as they added no benefit to the app over
the District map.

## Capabilities

### New Capabilities

- `map-sources/source-catalogue`: the configured sources (id, name, role,
  kind, zoom range, attribution, version) and the `GET /sources` listing.
- `map-sources/tile-endpoint`: serving tiles for a named source: the URL form,
  retina tiles, out-of-range and unknown-source behaviour, transparency for
  overlays, the legacy URL, and cache validation.
- `map-sources/vector-overlays`: drawing overlay products from the database
  onto transparent tiles; Boundary-Line and Open Rivers styles.
- `data-import/product-import`: the importer's handling of several OS products:
  choosing products, downloading, and storing each product's layers apart from
  the others.
- `map-viewer/layer-selection`: the viewer's basemap selector, overlay toggles,
  layer stacking and per-layer attribution.

### Modified Capabilities

None. The project has no specs yet.

## Impact

- **go-uk-maps (tile server):**
  - new source configuration and registry;
  - new routes in `api/http.go`;
  - vector overlays reuse `webtile` and `layerdata`, with per-product
    layers.
- **go-uk-maps-import:**
  - product selection and per-product download, using the OS downloads API
    already used for District;
  - new layer definitions for Boundary-Line and Open Rivers.
- **Data:**
  - new product-prefixed layer databases on the maps MySQL instance
    (10.0.105.2:3308).
- **go-uk-maps-frontend-react (viewer):**
  - the map component and the dev-server tile proxy.
  - The repository was `rockwell-uk`'s when planned; it is now
    `db-tech-uk/go-uk-maps-frontend-react`.
- **Licensing:** all products are OS OpenData under the Open Government
  Licence. Attribution reads "Contains OS data © Crown copyright and database
  right {year}", plus BGS where a BGS layer is shown (not in this release).
