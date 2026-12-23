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

The District map is limited to zooms 12 to 17, the range its renderer's
label and line-width limits support; overlays set their own (D7). A
`-sources <file>` startup option names a JSON file listing the sources in
menu order. JSON is used because it needs no new dependency. Without the
option, the server builds a single `district` source, so existing deployments
behave as before.

```json
[
  {"id": "district", "name": "OS VectorMap District", "role": "basemap",
   "kind": "vector", "product": "district", "zoom": [12, 17], "version": 19,
   "attribution": "Contains OS data © Crown copyright and database right 2026"},
  {"id": "boundaries", "name": "Boundaries", "role": "overlay",
   "kind": "vector", "product": "boundaryline", "layers": ["county", "parish"],
   "zoom": [7, 17], "version": 1, "attribution": "…"},
  {"id": "rivers", "name": "Rivers", "role": "overlay", "kind": "vector",
   "product": "openrivers", "zoom": [9, 17], "version": 1,
   "attribution": "…"}
]
```

- **Startup checks.** The registry validates the configuration at startup, as
  the source-catalogue spec requires: unique ids that are safe in URLs, known
  products and kinds, and zoom ranges that run upwards. The server fails fast
  rather than serving broken tiles.
- **Code shape.** Each source draws through one function type: given a
  `webtile.Tile`, it returns the tile image. The HTTP layer knows nothing
  about how a source draws, so a new kind of source touches the registry's
  builder alone.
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

### D4, D5. Raster sources and blends (removed)

OS's District and 1:250 000 rasters were drawn as basemaps (D4: GeoTIFF sheets
indexed from their tags, decoded a strip at a time, reprojected from the
National Grid with overviews when zoomed out, and moved by a measured offset),
with a blended "OS raster" basemap switching between them by zoom (D5). Both
were built, tested against the real sheets, and merged (task groups 3 and 4),
then removed at the user's request: they added no benefit to the app over the
District map. Sources are vector alone again; a raster kind could return as
its own change.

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
  - its download format;
  - its folder;
  - for vector products, its layers to import, with field mappings;
  - its layer naming.
- **District unchanged.** The District definition wraps today's code path
  unchanged.
- **Downloads.** Each product uses the downloads API already called for
  District: it picks the GB-wide download in the product's format and checks
  the MD5 the API publishes. (Raster products, unpacked for raster sources,
  were removed with them.)
- **Kept apart.** The database engines create, clear down and count only
  the layers of the products named (`types.Active`), so `-cleardown` or an
  import of one product never touches another's.
- **Row counts.** `-countsonly` is fixed so it no longer needs shapefiles
  present, and reports totals per product.

### D9. Viewer

- **Catalogue.** On load, the viewer fetches `/sources`. The basemap menu is a
  radio list, shown only when there is more than one basemap, and the
  overlays are checkboxes. Choices are kept in the URL's query string.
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

- **Overlay detail at low zooms.** [Risk] Overlays drawn from full-detail
  geometry are slow when zoomed out, e.g. every ward in view. → Per-layer zoom
  ranges, and the existing simplification by metres per pixel in `layerdata`.
- **Duplicated rows.** [Risk] Features stored in several squares inflate row
  counts. → Counts report rows as stored. Boundary-Line and Open Rivers are
  small next to District.
- **Viewer ownership.** [Risk] The viewer repository belonged to `rockwell-uk`
  when planned, so its changes were to be handed over as a patch; it is now
  `db-tech-uk/go-uk-maps-frontend-react`. The server's fallback and the kept
  legacy URL mean the server can ship first either way.
- **Overlay labels.** [Trade-off] Overlays carry no labels in this release.
  Adding them later needs basemap-aware label placement.

## Migration Plan

1. **Tile server.** Ship with no `-sources` option. Behaviour is identical,
   with the same District tiles, URL and labels.
2. **Data.** Import Boundary-Line and Open Rivers into the maps instance on
   10.0.105.2. This does not touch the District data.
3. **Turn sources on.** Start the tile server with `-sources` naming the
   configuration of District, Boundaries and Rivers.
4. **Viewer.** Apply the viewer changes. It reads `/sources` and offers the
   new layers.

**Rollback:** restart the server without `-sources`. The extra databases can
stay, unused, or be dropped without affecting District.
