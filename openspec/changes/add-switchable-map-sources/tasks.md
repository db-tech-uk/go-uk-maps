# Tasks

Groups 1 to 6 are in go-uk-maps (the tile server). Group 7 is in
go-uk-maps-import. Group 8 is in go-uk-maps-frontend-react: those changes are
made locally and handed over, not committed. Group 9 is deployment and
end-to-end checks. Run Go tests and lint in the `gukm-build` Docker image, as
for earlier work.

## 1. Source registry and catalogue (go-uk-maps)

- [x] 1.1 Add a `sources` package with the source definition (id, name, role,
  kind, zoom range, attribution, version, plus kind-specific settings) and a
  JSON loader for the `-sources` file. Verify with table tests that a valid
  six-source file loads in order (three sources since the rasters were removed).
- [x] 1.2 Add startup validation:
  - unique ids, matching `^[a-z][a-z0-9-]*$`;
  - blends refer only to known basemaps, with ranges that don't overlap and
    that their parts support;
  - raster folders exist and hold GeoTIFFs.

  Verify with a failing-config test for each rule, each asserting that the
  error message names the offending source.
- [x] 1.3 Define the source interface (draw a `webtile.Tile` to an image).
  Wrap today's District drawing (`makeTileWithLabels` with `labelblocks`) as
  the `district` vector basemap. When `-sources` is not given, build a
  registry holding only `district`. Verify the existing tests still pass.
- [x] 1.4 Add `GET /sources`, returning the public fields only. Verify with an
  `httptest` test: JSON content type, every field present, configuration
  order, and no folder or database names.
- [x] 1.5 Document `-sources` and the configuration format, with the
  six-source example, in README.md. Add the example as
  `resources/sources.example.json`. Verify a test loads that file.

## 2. Source tile endpoint (go-uk-maps)

- [x] 2.1 Add `GET /tiles/{source}/{z}/{x}/{y}` using `webtile.Parse`.
  - Make the zoom limit per source: `webtile.Parse` accepts zooms 0 to 22 and
    checks only that the tile is on the map. The District renderer keeps its
    12 to 17 limit as its own check.
  - Unknown source: 404.
  - Zoom outside the source's range: 204 with an empty body, without drawing.

  Verify with `httptest` tests for each case and for the `@2x` size.
- [x] 2.2 Route `GET /{z}/{x}/{y}` through the `district` source. Verify that a
  tile from each route is byte-identical to one from the build before this
  change, for 4 tiles at zooms 12 to 17.
- [x] 2.3 Add the weak ETag (renderer version constant, source id and version,
  zoom, x, y and scale) and `If-None-Match` handling.
  - A matching tag returns 304 without drawing.
  - Changing the source's version changes the tag.

  Verify both with tests, counting draw calls with a stub source.
- [x] 2.4 Make overlay tiles start from a transparent image. Verify that an
  overlay tile with no features is entirely alpha 0, and that a District tile
  is entirely alpha 255.

## 3. Raster sources (go-uk-maps): removed

Raster sources (OS District and 1:250 000 rasters from GeoTIFF sheets) were
built, tested against the real sheets and merged as tasks 3.1 to 3.5, then
removed at the user's request: they added no benefit to the app over the
District map (design D4, D5).

## 4. Blends and the raster basemaps (go-uk-maps): removed

The blended "OS raster" basemap, and the rasters' zoom ranges and offset, were
built and merged as tasks 4.1 to 4.4, then removed with the raster sources.

## 5. Vector overlays (go-uk-maps)

- [x] 5.1 Make the vector drawing path support overlays: a transparent start,
  no background, no labels or label blocks, and a per-product style table
  (colour, dash, width by zoom, order, zoom range, outline-only). Verify that
  District output is unchanged, with the byte-identical tile test from 2.2.
- [x] 5.2 Support `{product}_{layer}` layer names in `layerdata` for the
  `boundaryline` and `openrivers` products, on MySQL, PostgreSQL and SQLite.
  Verify with `getrecords` tests on each engine against fixture tables.
- [x] 5.3 Add the Boundary-Line style table:
  - outlines only, in opaque colours;
  - higher layers wider and on top;
  - configured layers only, each with its zoom range.

  Verify with rendering tests: a shared district and ward edge shows the
  district style, and wards are absent at zoom 9.
- [x] 5.4 Add the Open Rivers style table: blue, width growing with zoom,
  tidal wider, fictitious links skipped. Verify with rendering tests for
  width at zooms 10 and 15 and for a fictitious link.
- [x] 5.5 Check that overlay lines continue across tile edges. Verify with a
  test comparing edge pixels of neighbouring overlay tiles for a boundary
  crossing four tiles.

## 6. Tile server release readiness (go-uk-maps)

- [x] 6.1 Run `go test -race ./...` and `golangci-lint run`. Verify all
  packages pass with 0 lint issues.
- [x] 6.2 Update the README: sources, routes, ETag behaviour and the
  rollback (start without `-sources`). Verify the documented commands run as
  written against the test server.

## 7. Importer products (go-uk-maps-import)

- [x] 7.1 Add product definitions and the `-products` option, defaulting to
  `district`. District wraps today's path unchanged. Verify that an unknown
  product exits before any change, listing the supported products, and that
  a default District run is unchanged (row counts match 16,389,258 on a
  re-import into a scratch schema, or a test equivalent).
- [x] 7.2 Generalise the download step to any product via the OS downloads
  API: pick the GB-wide download in the product's format, and check the MD5.
  Verify with a test against recorded API responses, including a checksum
  mismatch.
- [x] 7.3 Import GB-wide vector files into `{product}_{layer}` tables with
  spatial indexes, mapping fields per layer, stored per layer as design D6
  says: whole per 10 km sub-square (Open Rivers), outlines clipped per
  sub-square, or whole areas once per 100 km square (Boundary-Line). Verify
  with fixtures crossing SD and SE, so both tables hold them, and with an
  outline along grid lines, which must not be lost.
- [x] 7.4 Add the Boundary-Line definition (the configured layers and their
  fields) and the Open Rivers definition (`watercourse_link` with `form`,
  `fictitious` and `name1`). Verify by importing both into a scratch
  database, and that the counts match the source files' feature counts plus
  the duplicates expected across squares.
- 7.5 (removed) Raster products, downloading and unpacking GeoTIFF sheets
  for raster sources, were built and merged, then removed with them.
- [x] 7.6 Fix `-countsonly` so it no longer needs shapefiles, and make it
  report rows per product. Verify by running it with no data folder.
- [x] 7.7 Update the importer README for `-products`. Run `go test -race`
  and lint, and verify 0 issues.

## 8. Viewer (go-uk-maps-frontend-react)

- [x] 8.1 Make the dev proxy forward `/tiles/{source}/…` and `/sources`,
  passing `ETag` and `If-None-Match` through without computing its own ETag.
  Verify that a repeated tile request gets a 304 from the tile server.
- [x] 8.2 Fetch `/sources` on load. Add a basemap radio list and overlay
  checkboxes, and keep the choices in the URL query string. Fall back to
  today's District URL when `/sources` fails. Verify in the browser,
  including with the tile server started without `-sources`.
- [x] 8.3 Add the stacking tile component:
  - the basemap image, plus one `<img>` per enabled overlay within its zoom
    range;
  - overlay URLs made by swapping the source and version in the basemap URL;
  - `tileLoaded` called on the basemap image.

  Verify that toggling an overlay requests only that overlay's tiles, in the
  browser's network panel.
- [x] 8.4 Take `minZoom` and `maxZoom` from the basemap, and join the
  distinct attribution texts of the layers shown; with a single basemap, show
  no basemap choice. Verify that District's zoom-out stops at its minimum,
  12, and that OS attribution appears once.
- [x] 8.5 Run `npm run lint` with no errors, and hand the changes over, as a
  patch file or a pull request.

## 9. Deployment and end-to-end checks

- [ ] 9.1 Import Boundary-Line and Open Rivers into the maps instance
  (10.0.105.2:3308). Verify the per-product counts, and that District's
  counts are unchanged.
- [ ] 9.2 Deploy the tile server with the configuration of District,
  Boundaries and Rivers. Verify that `/sources` lists all three, and that
  District tiles are byte-identical to the current deployment.
- [ ] 9.3 Check District with both overlays at zooms 7, 10, 13, 15 and 17
  over Rochdale, and over a coastal area. Verify alignment, transparency and
  attribution in the viewer, and record screenshots in
  `os-comparison/sources/`.

## Workflow follow-up

- Commit the OpenSpec setup and this change on the `plan/map-sources` branch,
  and open a PR for review before implementation starts.
- Archive the change once implemented and its PRs are merged.
