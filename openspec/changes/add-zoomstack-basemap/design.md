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

### D2. Storage by table, split by zoom

Profiling the GeoPackage showed no geometry over 0.5 MB, but land cut by OS
into 47,699 pieces (75 MB), and detailed tables of millions of features
(local buildings 15.3 million, local roads 3.3 million, waterlines 2.6
million, contours 1 million). OS's SLD stylesheets give each class's zoom
range, so each table is split into layers by the zooms its classes are
drawn at, and each layer stored for those zooms:

| Layer | Drawn | Storage |
|---|---|---|
| land_low | z5-10 | land joined into one area per 100 km square, simplified to 100 m |
| land | z11+ | areas, clipped to 10 km sub-squares |
| roads_national_low | z7-10 | lines merged per 100 km square by class, number and level, simplified to 50 m |
| roads_national, roads_regional, roads_local, rail, contours | z10+ | lines, clipped to 10 km sub-squares |
| surfacewater, woodland, urban_areas: National | zoomed out | areas per 100 km square, simplified to 50 m |
| surfacewater, woodland, urban_areas: Regional, Local | further in | areas, clipped to 10 km sub-squares |
| waterlines: National and Regional / District / Local, MHW, MLW | z9-10 / z11-13 / z14+ | lines: 100 km squares, simplified to 25 m / 10 km / 10 km |
| names_major (country, capital, city, town, national park) / names | z7+ / z11+ | whole points |
| national_parks, boundaries | all their zooms | areas and lines per 100 km square (39 and 29 features); boundaries_low, simplified to 50 m, for z10 and out |
| buildings, greenspace, sites, etl, airports, stations | z11+ | whole, per 10 km sub-square, as District |
| foreshore | z11+ | areas, clipped to 10 km sub-squares |

- **Areas** is a new storage: each polygon is clipped to each square it
  covers and the filled piece stored, with the feature's id and the square.
- **Coarse** layers are clipped to whole 100 km squares (GRIDREF -1).
- **Dissolve** joins the pieces in a square of features with the same
  values: land_low into one area per square, roads_national_low into lines
  merged end to end by class, number and level. The first renders showed
  OS's National classes still at full detail (757,000 points for 754 urban
  areas) and the low roads as 124,000 short pieces, taking 4 to 15 seconds a
  zoomed-out tile; simplified and merged they take one to two.
- A table split by class is read once per layer, each with its condition;
  between them they take every row once.

- **Rejected: storing large areas whole.** Areas would be copied into every
  sub-square their bounding box touches: Boundary-Line showed this is far
  too big.
- **Rejected: one layer per table.** A zoom 5 tile would read all 47,699
  land pieces and every name.

### D3. A style-driven Zoomstack renderer

A new package (`zoomstack`) draws Zoomstack tiles from OS's Road style:

- **The style table is OS's stylesheet itself.** The Mapbox GL Road style is
  embedded as OS publishes it (with its Open Government Licence), and a small
  evaluator reads the expressions it uses: `interpolate` (linear, over
  zoom, of numbers and colours), `match`, `get`, `all`, `==`, and hex and
  `hsl` colours. Porting it by hand into Go would be 87 layers to copy and
  check; read directly it stays exactly OS's, and is checked against OS's own
  renderer.
- **Zoom and size:** OS's styles are written for 512 pixel tiles, so a web
  tile at zoom z is drawn with the style at zoom z - 1; @2x tiles double
  every width.
- **Data layers:** each vector tile data layer is drawn from the imported
  layers that stand for it at the tile's zoom (D2); the GeoPackage holds land
  where the tiles hold sea, so the tile is filled with the sea colour and
  land drawn over it in the background colour. OS's 3D buildings are drawn
  flat in their colour.
- **Drawing** fetches each data layer once per tile through the spatial
  index, clips it to the tile and simplifies it to half a pixel, then draws
  each style layer in Road's order with the existing drawing library
  (draw2d): fills grouped by colour, lines grouped by colour, width and
  dashes and stroked as one path, symbols from OS's sprites. Filters and
  paint are evaluated once per class and level, which is all they read.
- **Seamless areas:** a colour's features are filled as one path by the
  non-zero rule, outer rings one way round and holes the other. Where pieces
  clipped to squares meet, their part-covered pixels add up to full cover,
  so no seam shows, and translucent features overlapping are not darkened
  twice. This replaced joining the pieces (a union), which took seconds on
  zoomed-out tiles.
- **Text and symbols:** Source Sans 3 (Adobe's open release of Source Sans
  Pro, the font Road names) for labels; OS's Zoomstack sprites for airports
  and stations.

District's renderer is not changed by this package.

- **Rejected: drawing Zoomstack through the District renderer.** It scales
  one scale's styles and labels to every zoom; Road changes widths and labels
  zoom by zoom. Bending it would touch every part and risk District's tiles.

### D4. Labels at every zoom

Zoomstack's labels are decided per zoom, with the existing label blocks and
placement engine:

- **Candidates from the stylesheet:** each of Road's label layers is read
  from the stylesheet, as its other layers are: text field, font, size,
  colour, halo, opacity, letter spacing, upper-casing, placement (point or
  line), symbol spacing, padding, anchor and offset, all by zoom. Point
  labels (places, features) are centred and wrapped at 10 ems; station and
  airport names start right of their symbols, whose boxes are obstacles;
  road names and numbers and contour heights run along their lines. Layers
  higher in the stylesheet are placed first, as MapLibre places them.
- **Name classes by zoom:** the zoom each class of name first shows is the
  zoom OS's own vector tiles first carry it (cities from 7, towns from 8,
  villages from 10, ...), which OS's rendering shows; the GeoPackage SLD
  starts some later (cities at 8).
- **The placement engine, generalised:** District's candidate-building is
  unchanged; its decision loop is split out (`placeAll`) and exported for
  other renderers as `PlaceCandidates`, with `Candidate`, `LineCandidates`
  (District's along-the-road layout for any text) and `DrawStored`. District's
  tiles are byte for byte as before.
- **Blocks per zoom:** `labelblocks.NewWith` gives a service its own decider
  and namespace (`zoomstack`), and `LabelsAt` reads the blocks of a zoom;
  Zoomstack's blocks are keyed by each web zoom's 1x render zoom, and @2x
  tiles draw them scaled. A label crossing a tile edge is drawn alike by
  both tiles of a zoom.
- **Fetching for labels** takes only roads with a name or number, reads
  geometry as WKB in a GEOS context per fetch (not the shared one, which
  neighbouring blocks decided in parallel queued for), and font faces are
  made once per size. A block is decided in about 0.5 to 3 seconds, busiest
  at zooms 12 to 14; a tile whose labels are stored draws in under a tenth
  of a second.
- **One GEOS lesson:** a geometry from one GEOS context adopted into a
  collection of another unbalances the contexts' reference counts, freeing a
  context still in use; `LineCandidates` copies its lines into the label
  engine's context first.
- **Prewarm:** `-labels-source zoomstack -labels-prewarm` decides zooms 5 to
  15 over the 100 km squares with Zoomstack land; zooms 16 and 17 are
  decided when first viewed.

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
  kilometres. → National tables are clipped to 100 km squares, simplified,
  and the low zoom roads merged (D2); measured on the full import, zoom 5 to
  8 tiles take 0.2 to 1.1 seconds, zoom 9 to 17 tiles 0.1 to 1.1.
- **Compared with OS's own rendering.** Sample tiles at zooms 5, 8, 11, 14
  and 17, drawn by MapLibre GL from OS's vector tiles with OS's Road style,
  match ours closely from zoom 8 in. Two differences come from the data, not
  the style: [Trade-off] the GeoPackage has Great Britain's land only, so
  Ireland, land in OS's tiles (drawn as sea polygons), is sea in ours; and at
  zooms 5 and 6 ours shows urban areas, national parks and the national
  boundaries, which OS's GeoPackage styles draw there but its vector tiles
  leave out.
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
