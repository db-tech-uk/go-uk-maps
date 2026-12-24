# Design

## Context

See proposal.md for why. The facts this design rests on:

- **Zoomstack's GeoPackage** (4.3 GB, one GB-wide download, British National
  Grid) holds 21 tables: airports, boundaries, contours, district_buildings,
  etl, foreshore, greenspace, land, local_buildings, names, national_parks,
  rail, railway_stations, roads_local, roads_national, roads_regional, sites,
  surfacewater, urban_areas, waterlines and woodland. Features are classed by
  a `type` field (and roads by `level`); labels come from `name`, `name1` and
  `number`. Several themes are split by scale: roads into national, regional
  and local tables; surface water, waterlines, woodland and urban areas by a
  `type` of National, Regional or Local.
- **OS publishes the Road style** (Open Government Licence v3) as a Mapbox GL
  stylesheet, 87 style layers over 18 data layers, with widths, colours and
  text sizes as functions of zoom; and as an SLD per GeoPackage table, giving
  each table's classes and zoom range. Road draws, for example, national
  parks to zoom 13, urban areas to zoom 12, local roads from zoom 12, local
  buildings from zoom 15.
- **The District renderer** (makeimage, used through basemap profiles) styles
  by feature code, scales every line and text with the map from one scale,
  and decides labels once at that scale (labelblocks, LabelZoom) for every
  zoom. Its label placement (makeimage.placeLabels) and label blocks are
  general: blocks are keyed by zoom, and Prewarm takes a list of zooms.
- **The importer** stores products whole per 10 km sub-square, as clipped
  outlines (Boundary-Line) or as whole polygons per 100 km square; it reads
  shapefiles only. go-sqlite3 is already a dependency.
- **The viewer** opens on the first basemap the server lists, at zoom 13 over
  Rochdale, and clamps the zoom to a basemap's range when switching.

## Goals / Non-Goals

**Goals:**
- Zoomstack looks like OS's Road style at every zoom from 5 to 17.
- District's and OpenMap Local's tiles and stored labels stay byte for byte as
  they are.
- Whole-country tiles draw in a few seconds at most.

**Non-Goals:**
- OS's other Zoomstack styles (Outdoor, Light, Night and the colour vision
  styles); the style table can take them later.
- Zoom 18 and beyond, and zooms below 5.
- The 3D building extrusion in OS's Mapbox style; buildings are flat, as in
  OS's GeoPackage styles.
- A combined basemap switching product by zoom.

## Decisions

### D1. Importing the GeoPackage

The importer gains the product `zoomstack`:

- **Download:** the OS downloads API's GeoPackage download for GB (MD5
  checked), through the generic product download.
- **Reading:** a GeoPackage is a SQLite database. A reader opens it with
  go-sqlite3, lists each table's columns, and decodes geometries from the
  GeoPackage binary header plus WKB, so no SpatiaLite is needed. Tables whose
  coordinate system is not British National Grid are refused.
- **Layers:** each table becomes `zoomstack_<table>`, with the columns the
  renderer needs (`type`, `level`, `name`, `name1`, `number`, and so on).

### D2. Storage by table

Each table is stored the way it is drawn:

| Storage | Tables | How |
|---|---|---|
| Whole | airports, railway_stations, names, local_buildings, district_buildings, sites, greenspace, etl, foreshore | as District: whole, per 10 km sub-square touched |
| Lines | roads (3 tables), rail, waterlines, boundaries, contours | clipped to squares, as Boundary-Line's outlines |
| Areas (new) | land, national_parks, urban_areas, surfacewater, woodland | clipped to squares, stored as the filled piece in each |

- **Areas** is a new storage: each polygon is clipped to each square it
  touches and the piece stored, filled, with the original id and the square.
- **Square size by zoom:** tables drawn when zoomed out (land, national
  parks, urban areas, national roads, and the National `type` of water and
  woodland) are clipped to 100 km squares, so a zoom 5 tile reads tens of
  pieces rather than thousands; the rest to 10 km sub-squares, as now.

- **Rejected: storing large areas whole.** Land and sea would be copied into
  every sub-square they touch: Boundary-Line showed this is far too big.

### D3. A style-driven Zoomstack renderer

A new package draws Zoomstack tiles from a style table:

- **The style table** is OS's Road style ported into Go data: for each table
  and class, in Road's draw order, its zoom range, fill or line colour,
  casing, width at each zoom (interpolated between Road's stops as Road
  does), dashes, and label rule. Its source and licence are credited in the
  package and the README.
- **Drawing** fetches each table the tile's zoom shows, through the spatial
  index, and draws it with the existing drawing primitives: areas, then
  casings, then line fills, then symbols, as Road orders them.
- **Seamless areas:** a tile's pieces of one area style are joined (unary
  union) before filling, so no antialiased seam shows where squares meet.
- **Text and symbols:** Source Sans 3 (an open font close to OS's) for labels;
  OS's open Zoomstack symbols for airports and stations.

District's renderer is not changed by this package.

- **Rejected: drawing Zoomstack through the District renderer.** It scales
  one scale's styles and labels to every zoom; Road changes widths and labels
  zoom by zoom. Bending it would touch every part and risk District's tiles.

### D4. Labels at every zoom

Zoomstack's labels are decided per zoom, with the existing label blocks and
placement:

- **Candidates:** the renderer turns features into label candidates, with
  Road's text size, colour, halo and priority at the zoom: place names by
  `type` (country, capital, city, town, village, hamlet and the landscape
  classes), road names and numbers along roads, station and airport names,
  contour heights along index contours.
- **Placement:** the candidates go to the existing placement engine
  (makeimage), so collisions, repeats and road names along lines work as for
  District. Its input is generalised from District's feature styles to
  candidates; District's path through it is unchanged, checked by District's
  tile comparison.
- **Blocks per zoom:** Zoomstack's label service decides a block at the
  tile's own zoom (District's maps every zoom to LabelZoom), stored under the
  namespace `zoomstack`, so a label crossing a tile edge is drawn alike by
  both tiles of that zoom.
- **Prewarm:** zooms 5 to 15 in advance (`-labels-source zoomstack`); zooms 16
  and 17, which would add over 500,000 blocks, are decided when first viewed.

### D5. The source, and the example order

- `sources` accepts `zoomstack` as a basemap only, drawn by the Zoomstack
  renderer at the zooms its source names, within 5 to 17.
- The example sources list Zoomstack, District, OpenMap Local, Boundaries and
  Rivers, so viewers open on Zoomstack. Without `-sources` the server still
  offers District alone, as before.
- The spatial index check covers Zoomstack's tables too.
- The viewer needs no change: it opens on the first basemap, and switching
  from Zoomstack below zoom 12 to District or OpenMap Local moves to zoom 12.

## Risks / Trade-offs

- **Porting the style.** [Risk] 87 style layers, roads above all, with zoom
  functions to match. → Port table by table, compare sample tiles at zooms
  5, 8, 11, 14 and 17 with OS's own rendering of the same places.
- **Whole-country tiles.** [Risk] Zoom 5 to 8 tiles cover hundreds of
  kilometres. → National tables are clipped to 100 km squares and are
  generalised by OS; tiles are measured at those zooms.
- **The placement engine's input.** [Risk] Generalising it could change
  District's labels. → District's path stays as it is; District's stored
  labels and the tile comparison prove it.
- **Label volume.** [Trade-off] Labels per zoom are many more blocks than
  District's one scale. → Prewarm to zoom 15; zooms 16 and 17 on demand.
- **Seams.** [Risk] Union per tile costs time on busy areas. → Only area
  pieces of one style are joined, and only within the tile.
- **Data size.** [Risk] Unknown until imported. → A test import measures it
  before the import on the Mac.

## Migration Plan

1. **Importer.** Release v1.5.0 with `zoomstack`; import it into the maps
   instance. Other products are untouched.
2. **Tile server.** Release v1.5.0. Without Zoomstack in its sources it draws
   exactly as v1.4.0.
3. **Labels.** Prewarm Zoomstack's labels for zooms 5 to 15.
4. **Turn it on.** Put Zoomstack first in the test server's sources.

**Rollback:** remove Zoomstack from the sources (or restore v1.4.0's file);
the viewer opens on District again. Zoomstack's databases and labels can
stay, unused, or be dropped (`-labels-clear -labels-source zoomstack`).
