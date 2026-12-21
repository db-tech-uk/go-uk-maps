# Go UK Maps

HTTP Tile Server for VectorMapDistrict Open Source Data from the Ordnance Survey Data Hub

First import osdata using:
<https://github.com/db-tech-uk/go-uk-maps-import>

### Usage

```
go build go-uk-maps.go
./go-uk-maps -h
```

### Examples

```
./go-uk-maps -v -dbengine pgsql
./go-uk-maps -v -dbengine mysql -dbhost 127.0.0.1 -dbport 3307
./go-uk-maps -vv -dbengine sqlite -dbfolder ../go-uk-maps-import/db
```

### Web map tiles

`GET /{z}/{x}/{y}.png` and `GET /{z}/{x}/{y}@2x.png` serve Web Mercator tiles
for web maps (Leaflet, OpenLayers, pigeon-maps and so on), at zoom levels 12
to 17. `POST /` still takes a JSON tile request for a National Grid tile.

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
./go-uk-maps -v -dbengine mysql -dbhost 127.0.0.1 -dbport 3307 -labels-prewarm all -labels-workers 16
```

Labels are decided from the map data, so after importing the data again,
forget the stored labels with `-labels-clear` (then prewarm again if wanted):

```
./go-uk-maps -dbengine mysql -dbhost 127.0.0.1 -dbport 3307 -labels-clear
```

Changes to how labels are placed or styled must change `labelblocks.Version`,
so labels stored before are not used.

### Run in Docker

```
docker build -t go-uk-maps .
docker run -p 8080:8080 -v "$PWD":/app uk-maps go run go-uk-maps.go -dbhost host.docker.internal
```

### OSData Copyright

All osdata is copyright © Crown: <https://www.ordnancesurvey.co.uk/business-government/licensing-agreements/copyright-acknowledgements>

* Contains OS data © Crown copyright [and database right] [year].
* Cynnwys data OS Ⓗ Hawlfraint y Goron [a hawliau cronfa ddata] OS [flwyddyn].

## Author

This software was engineered by David Boyle @ DB Technology Solutions Limited.
<admin@db-tech.co.uk> / <david@davidboyle.co.uk>
