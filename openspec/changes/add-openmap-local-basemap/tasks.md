# Tasks

## 1. Importer: the openmaplocal product (go-uk-maps-import)

- [x] 1.1 Add the `openmaplocal` product: OS downloads API product
  `OpenMapLocal`, shapefile downloads for every area but GB, MD5 checked, and
  `openmaplocal` accepted by `-products`
- [x] 1.2 Let a layer's source be a pattern (`*_Building.shp`), importing every
  square's matching file into the one layer, with tests on two squares
- [x] 1.3 Define OpenMap Local's layers (District's shared layers less
  administrative boundaries, ornaments and spot heights, plus
  `important_building` and `car_charging_point`) with their columns, adding
  database types for `BUILDGTHEM`, `SITETHEME`, `TYPE`, `RATEDVOLT` and
  `CHARGEMETH`; stored whole per sub-square (`products.Whole`)
- [x] 1.4 Counts: `-countsonly -products openmaplocal` reports each
  `openmaplocal_` layer's rows
- [x] 1.5 Test import of square SD into a scratch database: check row counts
  against the shapefiles' record counts and measure the size, to estimate the
  GB import

## 2. Tile server: a product profile for the vector renderer

- [x] 2.1 Add the basemap profile (layer prefix, layers drawn, feature code
  mapping, label namespace) with District's profile as the default
- [x] 2.2 Carry the profile on `TileRequest`; make `layerdata` build table names
  from it and read only its layers
- [x] 2.3 Make the District drawing in `api` the drawing of a profile, District's
  profile giving exactly today's requests
- [x] 2.4 Check District's tiles are byte for byte unchanged against the
  deployed v1.3.0 build (the 26 tile comparison used for the v1.3.0 deploy)

## 3. Tile server: OpenMap Local's styles

- [x] 3.1 Map OpenMap Local's codes for shared layers to District's (+10,000)
  in its profile, with a test per layer
- [x] 3.2 Style functional sites as a pale tint per theme (air, education,
  medical care, road and water transport), under everything; a code with no
  theme takes a generic tint (District has no area style for sites)
- [x] 3.3 Add the important building style: a darker fill than ordinary
  buildings, in District's building outline
- [x] 3.4 Add the car charging point symbol, drawn from zoom 16

## 4. Tile server: labels per source

- [x] 4.1 Make `labelblocks` take the profile: its label layers and a namespace
  in the block key, District's empty so its stored keys are unchanged
- [x] 4.2 Add `-labels-source` to `-labels-prewarm` and `-labels-clear`
  (default `district`); clearing one source leaves the other's blocks
- [x] 4.3 Test: labels crossing an OpenMap Local tile edge are drawn alike by
  both tiles; clearing OpenMap Local's labels leaves District's

## 5. Tile server: the source

- [ ] 5.1 Accept the product `openmaplocal` for basemap sources only; an
  OpenMap Local overlay is refused at startup, naming the source
- [ ] 5.2 Add OpenMap Local to `resources/sources.example.json`, after District
- [ ] 5.3 Draw sample tiles over Rochdale at zooms 12 to 17 from the SD test
  import and compare them with District's, checking the styles match and the
  new features show

## 6. Deploy and check

- [ ] 6.1 Import `openmaplocal` into the maps instance (10.0.105.2:3308) and
  check its row counts, and that every feature code in it has a style
- [ ] 6.2 Prewarm OpenMap Local's labels
- [ ] 6.3 Deploy the tile server with OpenMap Local in its sources; check
  `/sources` lists both basemaps and District's tiles are unchanged
- [ ] 6.4 Check the viewer: the basemap list appears, switching keeps the
  centre and zoom, and the overlays draw over OpenMap Local
