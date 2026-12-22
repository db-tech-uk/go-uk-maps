# Go UK Maps

HTTP tile server for Ordnance Survey OpenData from the OS Data Hub: the
VectorMap District map drawn to look like OS's own, OS's District and
1:250 000 rasters, and Boundary-Line and Open Rivers overlays, as map sources
a web map can switch between and stack.

First import the data with
<https://github.com/db-tech-uk/go-uk-maps-import>.

### Usage

```
go build go-uk-maps.go
./go-uk-maps -h
```

### Examples

```
./go-uk-maps -v -dbengine pgsql
./go-uk-maps -v -dbengine mysql -dbhost 127.0.0.1 -dbport 3308
./go-uk-maps -vv -dbengine sqlite -dbfolder ../go-uk-maps-import/db
```

### Web map tiles

`GET /{z}/{x}/{y}.png` and `GET /{z}/{x}/{y}@2x.png` serve Web Mercator tiles
for web maps (Leaflet, OpenLayers, pigeon-maps and so on), at zoom levels 12
to 17. `POST /` still takes a JSON tile request for a National Grid tile.

### Map sources

The server offers map sources: basemaps, one shown at a time, and overlays,
shown over a basemap. List them with `-sources`, naming a JSON file:

```
cp resources/sources.example.json sources.json
./go-uk-maps -v -dbengine mysql -dbhost 127.0.0.1 -sources sources.json
```

Without `-sources` the server offers the District map alone, as before.
`resources/sources.example.json` lists every source of the first release; its
raster sources read `/data/rasters/district` and `/data/rasters/250k`, the
folders `go-uk-maps-import -products district-raster,raster-250k -download
-rasterfolder /data/rasters` fills. Edit the folders to suit.
The file is a list in menu order; each source has:

| Field | Meaning |
|---|---|
| `id` | Used in URLs: lowercase letters, digits and hyphens, starting with a letter. |
| `name` | Shown in viewers' menus. |
| `role` | `basemap` or `overlay`. |
| `kind` | `vector` (drawn from the database), `raster` (drawn from OS GeoTIFF sheets) or `blend` (other basemaps by zoom). |
| `zoom` | `[min, max]` web zooms served. A blend's comes from its parts. |
| `version` | 1 or more. Change it whenever the source's tiles change, so viewers fetch them again. |
| `attribution` | The credit shown with the source. A blend without one credits its parts. |
| `product` | Vector only: `district`, `boundaryline` or `openrivers`. |
| `folder` | Raster only: the folder of GeoTIFF sheets, searched recursively. |
| `offset` | Raster only, optional: `{"east": m, "north": m}` moving every sheet, to correct a product drawn out of position. The District raster is drawn about one pixel north of its data; `{"east": -1.25, "north": -2.25}` lines it up with the District map, within 0.7 m in the areas measured. |
| `parts` | Blend only: `[{"source": id, "zoom": [min, max]}, …]`, basemaps that are not blends, with zooms that don't overlap. |
| `layers` | Vector overlays only, optional: the product's layers to draw, such as `["county", "parish"]`; without it, the product's default layers (see below). |

The server checks the file at startup and exits, naming each problem, if a
source is invalid: a duplicate id, a blend part that is unknown, an overlay or
outside its source's zooms, a raster folder with no GeoTIFFs, and so on.

`GET /sources` lists the sources for viewers as JSON, in menu order: each
one's `id`, `name`, `role`, `minZoom`, `maxZoom`, `attribution` and `version`.
Server-side settings such as folders and products are not listed.

`GET /tiles/{source}/{z}/{x}/{y}.png` and `@2x.png` serve a source's tiles:

- an unknown source is 404 Not Found;
- a zoom outside the source's range is 204 No Content, which web maps draw as
  nothing;
- overlay tiles have a transparent background, and no grid lines, so they can
  be stacked over any basemap.

Tiles carry a weak `ETag` and `Cache-Control: no-cache`, so browsers check back
each time; a request whose `If-None-Match` names the current tag gets 304 Not
Modified without the tile being drawn. The tag changes with the source's
`version`, the stored labels' version and the server's drawing version.

`GET /{z}/{x}/{y}.png` serves the `district` source as before, including 404
for zooms it does not draw.

Raster sources are drawn from OS GeoTIFF sheets in the British National
Grid, such as the District and 1:250 000 rasters, unpacked into the source's
folder. At startup each folder's sheets are indexed from their tags, and sheets
that cannot be used (another coordinate system, a different pixel size, off
the pixel grid) are logged and left out. Tiles are reprojected to Web
Mercator, blending the raster pixels around each tile pixel, and drawn from
halved overviews when zoomed out; where there is no sheet, the tile is
transparent. Decoded sheets are kept in memory, up to `-raster-cache-mb`
(default 1024) for all raster sources together.

A blend's tile is its part's tile for that zoom, byte for byte, so the
blend and its parts share the browser's cache; its ETag names both the blend's
and the part's versions. Zooms in a gap between its parts answer 204. The
example's `os-raster` blend shows the 1:250 000 raster at zooms 7 to 12 and
the District raster at 13 to 17.

Vector overlays draw products imported by
[go-uk-maps-import](https://github.com/db-tech-uk/go-uk-maps-import) with
`-products boundaryline,openrivers`, on transparent tiles:

- `boundaryline` draws Boundary-Line's outlines. `layers` lists those to
  draw; without it, country (from zoom 7), county (8),
  district/borough/unitary (9), Westminster constituency (9), ward (12) and
  parish (13). The other layers can be listed too: english_region,
  scotland_and_wales_region, ceremonial_counties, historic_counties,
  historic_european_region, scotland_and_wales_const, greater_london_const,
  county_electoral_division, unitary_electoral_division, community_ward,
  polling_districts_england and high_water. Higher boundaries are darker and
  wider, and where boundaries share a line only the higher one shows.
- `openrivers` draws watercourse links in the basemap's water blue, wider as
  you zoom in and for tidal rivers; links through lakes are not drawn.

Every kind of source is now drawn: District, rasters, blends and overlays.

### Requests

With the example sources, on the default port, 8080:

```
curl -s http://localhost:8080/sources
curl -s -o district.png http://localhost:8080/tiles/district/16/32386/21164@2x.png
curl -s -o boundaries.png http://localhost:8080/tiles/boundaries/12/2022/1321.png
curl -sI http://localhost:8080/tiles/os-raster/10/505/330.png
```

The last shows the tile's `ETag` and `Cache-Control: no-cache`. Asking again
with that tag answers 304 Not Modified, and a zoom the source does not serve
answers 204 No Content:

```
curl -s -o /dev/null -w "%{http_code}\n" -H 'If-None-Match: W/"1.6.os-raster.1/raster-250k.1.10.505.330.1"' http://localhost:8080/tiles/os-raster/10/505/330.png
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/tiles/raster-250k/14/8093/5290.png
```

### Rollback

Map sources are opt in. To go back to the District map alone, restart the
server without `-sources`: `GET /sources` then lists `district` alone,
`GET /tiles/district/…` and `GET /{z}/{x}/{y}.png` serve it as before, and
every other source's tiles are 404 Not Found. Viewers that read `/sources`
show the District map alone. The other products' databases (`boundaryline_…`,
`openrivers_…`) and the raster folders can stay, unused, or be removed
without affecting District.

### Labels

Tiles are drawn to look like OS's VectorMap District raster scaled to their
zoom: text, lines and symbols all scale with the map, at the sizes OS uses at
2.5 m per pixel (render zoom 4). Labels are decided once, at that scale, for
the whole map, and every tile draws them scaled, so every zoom shows the same
labels, and a label crossing a tile edge is drawn whole by both tiles.

The map is cut into blocks, and each block's labels are decided the first time
a tile needs them and stored in the `map_labels` database (MySQL only; other
engines keep them in memory). A tile in an area no tile has asked for yet waits
for its blocks, longest at web map zoom 12, whose tiles cover many blocks.

Decide labels ahead of time with `-labels-prewarm` (National Grid metres,
`minE,minN,maxE,maxN`, or `all` for every 100km square with data), then exit:

```
./go-uk-maps -v -dbengine mysql -dbhost 127.0.0.1 -dbport 3308 -labels-prewarm all -labels-workers 16
```

Labels are decided from the map data, so after importing the data again,
forget the stored labels with `-labels-clear` (then prewarm again if wanted):

```
./go-uk-maps -dbengine mysql -dbhost 127.0.0.1 -dbport 3308 -labels-clear
```

Changes to how labels are placed or styled must change `labelblocks.Version`,
so labels stored before are not used.

### Run in Docker

`Dockerfile` builds on Alpine, `Dockerfile.alt` on Debian trixie (the GEOS
library must be 3.12 or later). The database is set with `DB_ENGINE`,
`DB_HOST` (default 10.0.105.2) and `DB_PORT` (default 3308), and map sources
with `SOURCES`, a sources file mounted into the container with the raster
folders it names:

```
docker build -t go-uk-maps .
docker run -p 8080:8080 go-uk-maps
docker run -p 8080:8080 -v "$PWD/sources.json":/app/sources.json:ro -v /data/rasters:/data/rasters:ro -e SOURCES=/app/sources.json go-uk-maps
```

### OSData Copyright

All osdata is copyright © Crown: <https://www.ordnancesurvey.co.uk/business-government/licensing-agreements/copyright-acknowledgements>

* Contains OS data © Crown copyright [and database right] [year].
* Cynnwys data OS Ⓗ Hawlfraint y Goron [a hawliau cronfa ddata] OS [flwyddyn].

## Author

This software was engineered by David Boyle @ DB Technology Solutions Limited.
<admin@db-tech.co.uk> / <david@davidboyle.co.uk>
