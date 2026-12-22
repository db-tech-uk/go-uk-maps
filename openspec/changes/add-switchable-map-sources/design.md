# Design

## Context

See proposal.md for why. This design depends on these facts about the current
system:

- **How tiles are drawn.** The tile server draws each Web Mercator tile in two
  steps: `webtile.NewPlan` works out a British National Grid image covering
  the tile, at a whole number of pixels from the grid origin, and
  `Plan.Resample` reprojects that image into the 256 or 512 pixel tile.
  `makeTileWithLabels` fills the National Grid image from the database, with
  labels decided once per block by `labelblocks` and stored in `map_labels`.
- **How data is stored.** Every database engine (MySQL, PostgreSQL, SQLite)
  holds each District layer as a database or schema named after the layer,
  with one table per 100 km square (`road.sd`), each with a spatial index.
  `layerdata.fetchInto` queries each square a tile touches and drops
  duplicate features by id.
- **How the importer names layers.** It derives names from District's file
  names: `SD_Road.shp` becomes layer `road`, square `sd`. Boundary-Line and
  Open Rivers are supplied as GB-wide files, with no square in the name.
- **The OS rasters.** Both are 8-bit palette, LZW-compressed GeoTIFFs in
  EPSG:27700, 4000 by 4000 pixels per sheet:
  - District raster: 10 km sheets at 2.5 m per pixel, sharpest around web
    zoom 15. During the OS comparison work it was found about 2.5 m (one pixel)
    out of position north–south: the comparisons shifted the OS crops 2.5 m
    north to line up. The sign of the configured offset is confirmed when
    the source is built (task 4.4).
  - 1:250 000: 100 km sheets at 25 m per pixel, sharpest around web zoom 12.
- **The viewer.** It uses pigeon-maps 0.21, which takes one tile provider but
  allows a custom tile component. A tile there carries its URL, not its zoom,
  x and y. The webpack dev server proxies only `/tiles/256/{z}/{x}/{y}` to the
  tile server.

## Goals / Non-Goals

**Goals:**
- Adding a source of an existing kind is a configuration change, not a code
  change.
- The District map, its URLs, its labels and its stored data are unchanged.
- Every source's tiles line up with every other source's at the same zoom, x
  and y.

**Non-Goals:**
- Labels on overlays, and avoiding clashes between overlay and basemap
  labels.
- Drawing vector products as basemaps other than District, such as OpenMap
  Local or Zoomstack. Each is a follow-on change with its own styles.
- A server-side tile cache. Caching stays in the browser.
- Search and lookup data, such as Open Names and Code-Point Open.
- Moving the existing District layers to product-prefixed names.

## Decisions

### D1. Server-drawn layers, stacked in the browser

Each source is drawn by the tile server into its own tile, and the viewer
stacks the basemap and the enabled overlays.

- **Rejected: compositing all layers into one image on the server.** Every
  overlay combination becomes a different image, so the browser cache reuses
  little, and toggling an overlay reloads everything.
- **Rejected: browser-drawn vector tiles (MapLibre).** It would replace the
  viewer and abandon the Go renderer, its OS styling and its label placement.
- **Accepted cost:** overlays cannot avoid basemap labels. The first release
  has no overlay labels, so nothing clashes.

### D2. A source registry, configured in JSON

Vector sources are limited to zooms 12 to 17, the range `webtile` and the
renderer's label and line-width limits support; widening it is part of the
raster and overlay work. A `-sources <file>` startup option names a JSON file listing the sources in
menu order. JSON is used because it needs no new dependency. Without the
option, the server builds a single `district` source, so existing deployments
behave as before.

```json
[
  {"id": "district", "name": "OS VectorMap District", "role": "basemap",
   "kind": "vector", "product": "district", "zoom": [12, 17], "version": 19,
   "attribution": "Contains OS data © Crown copyright and database right 2026"},
  {"id": "district-raster", "name": "OS District raster", "role": "basemap",
   "kind": "raster", "folder": "/data/rasters/district", "zoom": [12, 17],
   "offset": {"east": -1.25, "north": -2.25}, "version": 1, "attribution": "…"},
  {"id": "raster-250k", "name": "OS 1:250 000", "role": "basemap",
   "kind": "raster", "folder": "/data/rasters/250k", "zoom": [7, 12],
   "version": 1, "attribution": "…"},
  {"id": "os-raster", "name": "OS raster", "role": "basemap", "kind": "blend",
   "parts": [{"source": "raster-250k", "zoom": [7, 12]},
             {"source": "district-raster", "zoom": [13, 17]}],
   "version": 1},
  {"id": "boundaries", "name": "Boundaries", "role": "overlay",
   "kind": "vector", "product": "boundaryline", "zoom": [12, 17],
   "version": 1, "attribution": "…"},
  {"id": "rivers", "name": "Rivers", "role": "overlay", "kind": "vector",
   "product": "openrivers", "zoom": [12, 17], "version": 1,
   "attribution": "…"}
]
```

- **Startup checks.** The registry validates the configuration at startup, as
  the source-catalogue spec requires: unique ids that are safe in URLs,
  blends that refer only to known basemaps with no overlapping ranges, and
  raster folders that exist. The server fails fast rather than serving
  broken tiles.
- **Code shape.** Each kind implements one interface. Its method takes a
  `webtile.Tile` and returns the tile image. The vector, raster and blend
  kinds each implement it, and the HTTP layer knows nothing about kinds.
- **Rejected: kinds as code paths in the handler.** Every new kind would touch
  the handler.

### D3. Routes

| Route | Purpose |
|---|---|
| `GET /tiles/{source}/{z}/{x}/{y}` | Any source's tile. Parsed with `webtile.Parse`, so `.png` and `@2x.png` work as now. |
| `GET /sources` | The catalogue. |
| `GET /{z}/{x}/{y}` | Kept. Calls the `district` source. |
| `/` | The National Grid POST tile endpoint. Unchanged. |

- **No route clashes.** Go's `ServeMux` tells these apart by their number of
  segments, and `/sources` is more specific than the `/` catch-all.
- **Zooms outside a source's range.** The server answers 204 with no body.
  Browsers and pigeon-maps draw nothing for an empty response, so out-of-range
  overlays cost no work on the server.
- **ETag.** A weak ETag is built from a renderer version constant, the source
  id and version, and the tile's zoom, x, y and scale. It is compared with
  `If-None-Match` before drawing, so revalidation costs no drawing. Bump the
  renderer constant whenever drawing code changes output, as with
  `labelblocks.Version`.
- **Dev proxy.** The proxy forwards `/tiles/{source}/…` and `/sources`. It
  passes `If-None-Match` and `ETag` through and stops computing its own ETag,
  so a 304 from the tile server reaches the browser.

### D4. Raster sources

- **Indexing sheets.** At startup, the source reads only each sheet's GeoTIFF
  tags: pixel scale (tag 33550), tie point (33922) and coordinate system
  (34735, which must be EPSG:27700). From these it builds an in-memory index
  of sheet bounds. Thousands of District sheets index in seconds, without
  decoding any pixels.
- **Drawing a tile:**
  1. For each tile pixel, take its easting and northing from the plan's
     existing interpolation grid (the mapping `Plan.sourcePoint` already uses,
     exposed for this).
  2. Apply the source's offset.
  3. Sample the covering sheet bilinearly, at the overview level whose pixel
     size best matches the tile's.

  Sampling the sheets directly avoids a second resampling step. Drawing a
  National Grid image first and then reprojecting it would blur the raster
  twice.
- **Overviews.** Each decoded sheet keeps lazily built half-size overview
  levels, each pixel the average of 2×2 pixels of the level above. This
  avoids shimmering where a zoomed-out tile covers many raster pixels per tile
  pixel, as with 1:250 000 at zoom 7, about 30 raster pixels per tile pixel.
- **Decoding and caching.** The sheets are decoded a strip at a time, using
  `golang.org/x/image/tiff/lzw` for TIFF's LZW, reading each strip only as far
  as its rows. `golang.org/x/image/tiff`'s own decoder reads each strip to its
  end, and rejects 6 of the 86 District raster sheets for square SD: their
  strips end without LZW's end code, or with bytes after it, which libtiff
  accepts. Layouts other than OS's (8-bit palette or RGB, in strips) are left
  to `golang.org/x/image/tiff`. Decoded sheets are kept in a cache with a
  configured memory limit (default 1 GB), evicting the least recently used
  sheet first. A 4000×4000 palette sheet is 16 MB, plus about 5 MB of
  overviews. Concurrent requests for the same sheet share one decode.
- **Gaps.** Pixels with no sheet are transparent. The viewer's map background
  shows through, and blends and overlays still stack.
- **Rejected: cutting a full tile pyramid at import.** It needs tens of
  gigabytes for zooms 7 to 18, a slow rebuild whenever the reprojection or
  offset changes, and a second storage system. Drawing on demand from the
  sheets is fast, since it is one sample per pixel.
- **Rejected: GDAL.** It would add a C dependency alongside GEOS to the build
  image, for a job that needs only a TIFF decoder and an affine transform.

### D5. Blends

- **Lookup.** A blend holds its parts' zoom ranges and passes each tile to the
  part for its zoom. Its tile is that part's tile, so the blended and
  individual sources cache and compare identically.
- **ETag.** Uses the part's id and version, so moving a blend boundary changes
  only the zooms it affects. A version change on the blend itself also
  invalidates its tiles.

### D6. Vector overlays: storage

- **Layer names.** Each new product's layers are named `{product}_{layer}`,
  e.g. `boundaryline_county` and `openrivers_watercourse_link`. Each layer has
  the same per-square tables and spatial indexes as District, on all three
  engines, so `layerdata` reads them unchanged.
- **Open Rivers** is stored as District is: each watercourse link's whole
  geometry in every 10 km sub-square (`GRIDREF`) its bounding box touches,
  within each 100 km square's table. Links are short, so few are copied, and
  the renderer's drop of duplicate ids draws each once.
- **Boundary-Line can't be stored that way.** Its areas are large polygons
  with detailed edges: storing each whole in every 10 km sub-square its
  bounding box touches would take about 178 GB for the seven main layers,
  186 times their 958 MB (Scotland's outline alone spans hundreds of
  sub-squares). Whole polygons once per 100 km square would take about
  3.7 GB, but a tile over a large area would fetch and parse its whole
  polygon, up to 26.6 MB.
- **Boundary-Line is stored twice** (decided with the user):
  - **Outlines, clipped:** `boundaryline_{layer}`. Each area's outline, and
    the high water line, is clipped to each 10 km sub-square it crosses, a
    row per line piece. A piece's id is the feature's id, its square and
    sub-square, and its number there (`4523.SD36.0`), so the renderer's
    drop of duplicate ids keeps every piece. This is what the overlay draws:
    about the source's size, and a tile fetches only the pieces near it.
  - **Whole areas:** `boundaryline_{layer}_polygon`, each area once in every
    100 km square it touches (`GRIDREF` −1), for later uses that need areas,
    such as finding which ward a point is in.
- **Clipping lines, not polygons.** Clipping *polygons* to squares would draw
  false boundary lines along square edges; clipping their *outlines* does
  not, since a clipped line just ends at the edge and continues in the next
  square. GEOS's rectangle clip drops a line lying exactly on the
  rectangle's edge, which a boundary along a grid line would, so each
  rectangle is enlarged by 1 mm: such a line is kept in the squares on both
  sides, and drawing it twice is harmless. Stubs under 1 cm left where a
  line just crosses an edge are dropped.
- **Rejected: one GB-wide table per layer.** It suits MySQL's spatial index
  but breaks the shared per-square layout the SQLite engine and `layerdata`
  depend on, and would need a second query path.
- **District stays as it is.** Its layers keep their unprefixed names. A
  `district` product maps to them in code, so no migration is needed.

### D7. Vector overlays: drawing

- **A renderer of its own.** The District path is built around District's
  feature codes: what it fetches, how it sorts and how it styles. Overlay
  layers have none, so the `overlay` package draws them, reusing
  `webtile.Plan` (alignment and reprojection), `layerdata`'s per-square
  spatial queries (`GetOverlayLayer`, with no FEATCODE ordering) and draw2d.
  It starts from a transparent image and draws no background, grid or labels.
- **Style table.** Each product has a style per layer: colour, dash pattern,
  width at zoom 12 (growing 15% a zoom in, within limits), draw order, zoom
  range, and whether the layer is drawn by default. A source's `layers`
  setting lists the layers to draw; an unknown layer stops startup.
- **Boundary-Line** draws the importer's clipped outlines (D6), in opaque
  colours: purples, darker and wider for higher boundaries, constituencies in
  red. By default: country from zoom 7, county 8, district 9, Westminster
  constituency 9, ward 12, parish 13; the other 12 layers can be listed.
- **Shared lines show the higher boundary alone,** as on OS maps. Layers are
  drawn highest first, each into an image of its own, and put beneath what
  is drawn, except where a higher layer's line lies (drawn solid, so dash gaps
  count): a district boundary that is also a ward boundary shows the
  district's dashes, with no ward dashes in its gaps.
- **Open Rivers.** Watercourse links are drawn in the basemap's water blue,
  width by zoom, tidal rivers 1.6 times and canals 1.2 times as wide. Links
  marked fictitious are skipped, and so are links through lakes: in the data
  no link is marked fictitious (all 193,722 are `false`); the 24,265 through
  lakes are marked `form` lake instead. Hydro nodes are not drawn.
- **Zooms.** Overlays are not limited to the District renderer's zooms 12 to
  17: each layer has its own range, and the source's range bounds them all.
- **Edges.** Tile-edge continuity comes from the plan's padding and its
  whole-pixel alignment, as for District, and features are fetched 8 pixels
  beyond the tile. Dashes start at each stored piece's own start, so they
  match in neighbouring tiles.

### D8. Importer: products

- **Choosing products.** A `-products` option takes a comma-separated list,
  defaulting to `district`. Each product is a definition holding:
  - its OS downloads API id;
  - its format, vector or raster;
  - its folder;
  - for vector products, its layers to import, with field mappings;
  - its layer naming.
- **District unchanged.** The District definition wraps today's code path
  unchanged.
- **Downloads.** Each product uses the downloads API already called for
  District: it picks the GB-wide download in the product's format and checks
  the MD5 the API publishes. Rasters are unpacked into the raster folder the
  tile server's configuration names, and are not loaded into the database.
- **Kept apart.** The database engines create, clear down and count only
  the layers of the products named (`types.Active`), so `-cleardown` or an
  import of one product never touches another's.
- **Row counts.** `-countsonly` is fixed so it no longer needs shapefiles
  present, and reports totals per product.

### D9. Viewer

- **Catalogue.** On load, the viewer fetches `/sources`. The basemap menu is a
  radio list and the overlays are checkboxes. Choices are kept in the URL's
  query string.
- **Tiles.** The pigeon-maps provider returns the basemap's URL,
  `/tiles/{basemap}/{z}/{x}/{y}[@2x].png?v={version}`. A custom tile
  component draws that image, then one `<img>` per enabled overlay whose zoom
  range includes the tile's. Each overlay URL is made by replacing the source
  segment and version of the basemap URL, since pigeon-maps' tile has a URL
  but no zoom, x or y. `tileLoaded` fires when the basemap image loads, so
  overlays never hold back the map's fade-in.
- **Zoom limits.** `minZoom` and `maxZoom` come from the basemap.
  Attribution joins the distinct attribution texts of the layers shown.
- **If the catalogue fails.** The viewer falls back to today's District URL,
  so an older tile server still works.

## Risks / Trade-offs

- **District raster memory.** [Risk] Panning across the country decodes many
  sheets, and memory grows. → The sheet cache has a fixed limit with LRU
  eviction, and is sized in the configuration.
- **Raster speed.** [Risk] The first tile from a newly decoded sheet is slow,
  since decoding a 4000×4000 LZW sheet takes about 225 ms, and a zoomed-out
  tile needs several sheets and their overviews (1.6 s measured for a cold
  zoom 12 District raster tile). → Shared decodes,
  and the cache keeps recently used sheets. Prewarming is possible later.
- **District raster offset.** [Risk] The raster's error varies across Great
  Britain: north is a steady 2.2 m, but east ranges from about 0.7 m (SD) to
  1.5 m (NT), so one offset cannot be exact everywhere. → East −1.25 m, north
  −2.25 m leaves at most 0.7 m (one zoom 17 tile pixel) in SD, SX and NT
  (task 4.4). The offset is set per source if a better figure is found.
- **Overlay detail at low zooms.** [Risk] Overlays drawn from full-detail
  geometry are slow when zoomed out, e.g. every ward in view. → Per-layer zoom
  ranges, and the existing simplification by metres per pixel in `layerdata`.
- **Duplicated rows.** [Risk] Features stored in several squares inflate row
  counts. → Counts report rows as stored. Boundary-Line and Open Rivers are
  small next to District.
- **Viewer ownership.** [Risk] The viewer repository belongs to `rockwell-uk`
  and is not committed to by this work. → The viewer changes are made locally
  and handed over as a patch. The server's fallback and the kept legacy URL
  mean the server can ship first.
- **Overlay labels.** [Trade-off] Overlays carry no labels in this release.
  Adding them later needs basemap-aware label placement.

## Migration Plan

1. **Tile server.** Ship with no `-sources` option. Behaviour is identical,
   with the same District tiles, URL and labels.
2. **Data.** Import Boundary-Line and Open Rivers, and download the two
   rasters, into the maps instance and the raster folder on 10.0.105.2. This
   does not touch the District data.
3. **Turn sources on.** Start the tile server with `-sources` naming the
   six-source configuration.
4. **Viewer.** Apply the viewer changes. It reads `/sources` and offers the
   new layers.

**Rollback:** restart the server without `-sources`. The extra databases and
raster files can stay, unused, or be dropped without affecting District.
