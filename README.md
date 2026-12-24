# Go UK Maps

HTTP tile server for Ordnance Survey OpenData from the OS Data Hub: the
VectorMap District map drawn to look like OS's own, with Boundary-Line and
Open Rivers overlays, as map sources a web map can stack.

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
`resources/sources.example.json` lists every source: Zoomstack, District,
OpenMap Local, Boundaries and Rivers; viewers open on the first basemap,
Zoomstack. The file is a list in menu order; each source has:

| Field | Meaning |
|---|---|
| `id` | Used in URLs: lowercase letters, digits and hyphens, starting with a letter. |
| `name` | Shown in viewers' menus. |
| `role` | `basemap` or `overlay`. |
| `kind` | `vector`: drawn from a product in the database. |
| `zoom` | `[min, max]` web zooms served. |
| `version` | 1 or more. Change it whenever the source's tiles change, so viewers fetch them again. |
| `attribution` | The credit shown with the source. |
| `product` | `zoomstack`, `district` or `openmaplocal` (basemaps), `boundaryline` or `openrivers` (overlays). |
| `layers` | Overlays only, optional: the product's layers to draw, such as `["county", "parish"]`; without it, the product's default layers (see below). |

The server checks the file at startup and exits, naming each problem, if a
source is invalid: a duplicate id, an unknown product or kind, a zoom range
that runs backwards, and so on.

`GET /sources` lists the sources for viewers as JSON, in menu order: each
one's `id`, `name`, `role`, `minZoom`, `maxZoom`, `attribution` and `version`.
Server-side settings such as products and layers are not listed.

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

OS Open Zoomstack (`zoomstack`, imported by
[go-uk-maps-import](https://github.com/db-tech-uk/go-uk-maps-import) with
`-products zoomstack`) is drawn at zooms 5 to 17, from the whole of Great
Britain to the street, in OS's own Road style: OS's stylesheet for Zoomstack
is embedded as OS publishes it (`zoomstack/style`, Open Government Licence)
and read by a small evaluator, so colours, widths, text and draw order are
Road's at every zoom. Its labels are read from the same stylesheet and
decided for each zoom (see Labels), set in Source Sans 3 (`zoomstack/fonts`,
SIL Open Font License), with OS's symbols for stations and airports.

OS OpenMap Local (`openmaplocal`, imported by
[go-uk-maps-import](https://github.com/db-tech-uk/go-uk-maps-import) with
`-products openmaplocal`) is a second basemap, at zooms 12 to 17. It is drawn
by District's renderer and styles: its features take District's styles, and
its own have styles to match: functional sites (school grounds, hospital
sites, stations) as a pale tint by theme, important buildings in a darker
building fill, and car charging points as a small dot from zoom 16. Its
labels are decided from its own data and stored apart from District's (see
Labels).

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

Every source is drawn: the three basemaps and the overlays.

### Requests

With the example sources, on the default port, 8080:

```
curl -s http://localhost:8080/sources
curl -s -o district.png http://localhost:8080/tiles/district/16/32386/21164@2x.png
curl -s -o boundaries.png http://localhost:8080/tiles/boundaries/12/2022/1321.png
curl -sI http://localhost:8080/tiles/rivers/10/505/330.png
```

The last shows the tile's `ETag` and `Cache-Control: no-cache`. Asking again
with that tag answers 304 Not Modified, and a zoom the source does not serve
answers 204 No Content:

```
curl -s -o /dev/null -w "%{http_code}\n" -H 'If-None-Match: W/"1.6.rivers.1.10.505.330.1"' http://localhost:8080/tiles/rivers/10/505/330.png
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/tiles/rivers/8/126/82.png
```

### Rollback

Map sources are opt in. To go back to the District map alone, restart the
server without `-sources`: `GET /sources` then lists `district` alone,
`GET /tiles/district/…` and `GET /{z}/{x}/{y}.png` serve it as before, and
every other source's tiles are 404 Not Found. Viewers that read `/sources`
show the District map alone. The other products' databases (`zoomstack_…`,
`openmaplocal_…`, `boundaryline_…`, `openrivers_…`) can stay, unused, or be
removed without affecting District. To leave a basemap out, leave it out of
the sources file; the first basemap listed is the one viewers open on.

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

Each basemap has its own labels, decided from its own data and stored apart
from the others'. `-labels-prewarm` and `-labels-clear` work on District's
unless `-labels-source` names another basemap; clearing one basemap's labels
leaves the others':

```
./go-uk-maps -v -dbengine mysql -dbhost 127.0.0.1 -dbport 3308 -labels-source openmaplocal -labels-prewarm all -labels-workers 16
./go-uk-maps -dbengine mysql -dbhost 127.0.0.1 -dbport 3308 -labels-source openmaplocal -labels-clear
```

Zoomstack's labels change zoom by zoom, so they are decided for each zoom:
`-labels-source zoomstack -labels-prewarm all` decides zooms 5 to 15, and
zooms 16 and 17 are decided when first viewed.

Changes to how labels are placed or styled must change `labelblocks.Version`,
so labels stored before are not used.

### Run in Docker

`Dockerfile` builds on Alpine, `Dockerfile.alt` on Debian trixie (the GEOS
library must be 3.12 or later). The database is set with `DB_ENGINE`,
`DB_HOST` (default 10.0.105.2) and `DB_PORT` (default 3308), and map sources
with `SOURCES`, a sources file mounted into the container:

```
docker build -t go-uk-maps .
docker run -p 8080:8080 go-uk-maps
docker run -p 8080:8080 -v "$PWD/sources.json":/app/sources.json:ro -e SOURCES=/app/sources.json go-uk-maps
```

### OSData Copyright

All osdata is copyright © Crown: <https://www.ordnancesurvey.co.uk/business-government/licensing-agreements/copyright-acknowledgements>

* Contains OS data © Crown copyright [and database right] [year].
* Cynnwys data OS Ⓗ Hawlfraint y Goron [a hawliau cronfa ddata] OS [flwyddyn].

## Author

This software was engineered by David Boyle @ DB Technology Solutions Limited.
<admin@db-tech.co.uk> / <david@davidboyle.co.uk>
