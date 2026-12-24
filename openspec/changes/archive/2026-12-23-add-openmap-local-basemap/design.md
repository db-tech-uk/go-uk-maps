# Design

## Context

See proposal.md for why. The facts this design rests on, checked against the
code and OS's data for square SD:

- **OpenMap Local's data matches District's.** The same per-square files
  (`SD_Road.shp`…), the same layer names and the same fields (`ID`,
  `FEATCODE`, `CLASSIFICA`, `DISTNAME`, `ROADNUMBER`…). It adds two layers,
  important buildings (`DISTNAME`, `BUILDGTHEM`, `CLASSIFICA`) and car charging
  points (`TYPE`, `RATEDVOLT`, `CHARGEMETH`), and functional sites gain
  `SITETHEME`; it has no administrative boundaries, ornaments or spot heights.
  Its archives unpack as `OS OpenMap Local (ESRI Shape File) SD/data/`.
- **Feature codes are District's less 10,000** for every shared layer
  (buildings 15014 against 25014, woodland 15999 against 25999, roads 15710…
  against 25710…). Functional sites differ: OpenMap Local's 15809… against
  District's 25250…. Important buildings (15018…) and car charging points
  (15620…) have no District counterpart.
- **The District renderer is District's alone:**
  - `api.drawDistrict` draws a tile from `layerdata.GetLayerData`, which loads
    `defaultLayers` and checks names against `database.LayerTypes`, both
    District's;
  - `makeimage` styles features by `FEATCODE` (`makeimage/types/featcode.go`);
  - `labelblocks` decides labels from `labelLayers` and stores them in
    `map_labels.label_blocks`, keyed by version, zoom and block.
- **The importer's product path** (`importer.ImportProduct`) imports a
  product's layers from named shapefiles, whole per sub-square as District is
  stored (`products.Whole`), into `{product}_{layer}` databases. It reads one
  file per layer; OpenMap Local has one per layer *per square*.

## Goals / Non-Goals

**Goals:**
- OpenMap Local looks like District and is drawn by the same code, so the two
  stay one family as either is improved.
- District's tiles, data and stored labels are unchanged, byte for byte.

**Non-Goals:**
- OS's own OpenMap Local cartography (decided with the user: District's look).
- Zoom 18. OpenMap Local is drawn at District's zooms, 12 to 17; deeper zooms
  need the renderer's zoom limits widened, a change of their own.
- OS Open Zoomstack, the follow-up change (see proposal.md).
- A combined basemap switching product by zoom.

## Decisions

### D1. A product profile for the vector renderer

A `basemap` profile names what is product-specific in drawing a District-style
map:

- its layer names: District's are unprefixed, OpenMap Local's are
  `openmaplocal_<layer>`;
- the layers it draws: District's `defaultLayers`, or OpenMap Local's set
  (District's less administrative boundaries, ornaments and spot heights, plus
  important buildings and car charging points);
- how its feature codes become style codes (D3);
- its label store namespace (D4).

`TileRequest` gains the profile, defaulting to District's. `layerdata` builds
table names from it and reads only its layers; the label and drawing code are
unchanged beyond taking the profile. `api.drawDistrict` becomes the drawing of
a profile, with District's profile giving exactly today's requests.

- **Rejected: copying the renderer for OpenMap Local.** Two renderers would
  drift apart, the opposite of the decided look.
- **Rejected: importing OpenMap Local under District's layer names in another
  schema.** The engines name databases by layer, so it would need a second
  connection per engine and change every engine.

### D2. Importing OpenMap Local

The importer gains the product `openmaplocal`:

- **Download:** the OS downloads API's shapefile downloads for every area but
  GB, as District's are, through the generic product download (MD5 checked).
- **Unpacking:** the generic unpacking keeps each archive's paths, so every
  square's files land under the product's folder.
- **Layers:** a layer's source may be a pattern, `*_Building.shp`, matching
  that layer's file in every square; each match is imported in turn into the
  same `openmaplocal_building` layer. Storage is `products.Whole`, District's.
- **Fields:** the layer definitions name each layer's columns; the new ones
  (`BUILDGTHEM`, `SITETHEME`, `TYPE`, `RATEDVOLT`, `CHARGEMETH`) gain database
  types.

The importer's District path (`importer.Run` over `-datafolder`) is unchanged.

### D3. Feature codes and the new styles

At load time, before styling, each OpenMap Local feature's code is mapped to a
style code:

- **Shared layers:** plus 10,000, giving District's code, so District's style
  table applies unchanged.
- **Road classes District lacks:** Local Access Road (15761), Restricted Local
  Access Road (15762) and Guided Busway (15797) take District's private road
  style; the restricted roundabout (15709) its private road roundabout.
- **Functional sites:** District's are points with icons, which it does not
  draw, so it has no area style to borrow. OpenMap Local's are site areas, in
  five themes (air, education, medical care, road and water transport), each
  styled by its own code: a pale tint, with no outline, drawn first, under
  everything (decided with the user). A code with no theme takes a generic
  tint.
- **Important buildings and car charging points:** new style codes of their
  own: important buildings a darker fill than ordinary buildings, in
  District's building outline; car charging points a small dot from zoom 16,
  through the profile's least zoom per layer (`MinZoom`).
- **Fallback:** a code with no style found takes its layer's usual style, so a
  code only some squares have draws a tile rather than refusing it.

The mapping lives in the OpenMap Local profile, so District's codes and the
style table are untouched.

### D4. Labels per source

`labelblocks` takes the profile: it decides labels from the profile's label
layers, and its stored blocks carry the profile's namespace in their key.
District's namespace is empty, so its keys, and the labels stored under them,
are as before. OpenMap Local's blocks are `openmaplocal|…`.

- **Prewarming and clearing.** `-labels-prewarm` and `-labels-clear` gain
  `-labels-source`, naming the source whose labels they work on (default
  `district`); clearing one source deletes only its namespace.
- **Rejected: a table per source.** One table, one key per block, keeps the
  store as simple as it is now.

### D5. Sources and the viewer

- `sources` accepts the product `openmaplocal`, as a basemap only, like
  `district`.
- The example configuration lists District, OpenMap Local, Boundaries and
  Rivers, in that order: District stays the default.
- **The spatial index is checked on every basemap's tables.** Tiles are
  filtered by the spatial index only if every layer table has it, which the
  server checked on District's tables alone. It now checks District's and
  OpenMap Local's (`basemap.Tables`), so OpenMap Local is never queried
  through an index its tables lack; tables not yet imported are not counted.
- The viewer needs no change: its basemap list appears with a second basemap,
  and switching keeps the centre and zoom (both basemaps serve 12 to 17).

## Risks / Trade-offs

- **Import size.** [Risk] OpenMap Local is about twice District's shapefile
  size, and its 768,013 SD buildings each go into every sub-square they touch.
  → A test import of square SD measures it before the GB import; the volume
  has 277 GB free.
- **Tile speed.** [Risk] Six times as many buildings make zoom 12 to 14 tiles
  slower. → Buildings are small, so most are fetched once; if needed, buildings
  can be left out below a zoom, as District leaves out detail.
- **Label decisions.** [Risk] A new label namespace starts empty, so the first
  views of OpenMap Local decide labels on the fly, slowly at zoom 12. →
  Prewarm OpenMap Local's labels after import, as District's were.
- **Building detail at low zooms.** [Trade-off] At zooms 12 to 15 OpenMap
  Local's buildings are so small that their outlines swamp their fill, and
  built-up areas look grey where District's grouped blocks look peach. →
  Drawn as District's style draws buildings for now; thinner outlines at low
  zooms can follow.
- **Codes only some squares have.** [Risk] The code mapping was checked
  against every code in squares SD and SE. → A code with no style takes its
  layer's usual style; the GB import is checked for unstyled codes.

## Migration Plan

1. **Tile server.** Ship with District's profile as the default: District's
  tiles and labels are unchanged, and OpenMap Local is offered only once
  configured.
2. **Data.** Import `openmaplocal` into the maps instance; prewarm its labels.
3. **Turn it on.** Add OpenMap Local to the tile server's sources.

**Rollback:** remove OpenMap Local from the sources. Its databases and stored
labels can stay, unused, or be dropped (`-labels-clear -labels-source
openmaplocal`) without affecting District.
