package api

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"go-uk-maps/sources"
	"go-uk-maps/webtile"
)

// idRivers is the example configuration's rivers overlay.
const idRivers = "rivers"

// drawCounter serves the example sources, each drawn as a blank tile of the
// right size, counting the tiles drawn.
type drawCounter struct {
	draws atomic.Int64
	defs  []sources.Def
}

func useCountingSources(t *testing.T) *drawCounter {
	t.Helper()

	f, err := os.Open("../resources/sources.example.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	c := &drawCounter{}

	if c.defs, err = sources.Parse(f); err != nil {
		t.Fatal(err)
	}

	reg, err := sources.NewRegistry(c.defs, func(sources.Def) (sources.DrawFunc, error) {
		return func(tile webtile.Tile) (*image.RGBA, error) {
			c.draws.Add(1)

			return image.NewRGBA(image.Rect(0, 0, tile.Pixels(), tile.Pixels())), nil
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	before := registry
	registry = reg

	t.Cleanup(func() { registry = before })

	return c
}

// reply is a response to a request made with get.
type reply struct {
	StatusCode int
	Header     http.Header
}

// get requests path from the tile server's routes, with any headers given as
// name, value pairs.
func get(t *testing.T, path string, headers ...string) (reply, []byte) {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}

	rec := httptest.NewRecorder()
	getMux().ServeHTTP(rec, req)

	return reply{StatusCode: rec.Code, Header: rec.Header()}, rec.Body.Bytes()
}

func TestSourceTile(t *testing.T) {
	c := useCountingSources(t)

	tests := []struct {
		name   string
		path   string
		status int
		size   int // of the PNG, or 0 for no image
		draws  int64
	}{
		{"basemap tile", "/tiles/district-raster/15/16193/10582.png", http.StatusOK, 256, 1},
		{"retina overlay tile", "/tiles/rivers/14/8096/5291@2x.png", http.StatusOK, 512, 1},
		{"low zoom of a raster", "/tiles/raster-250k/7/63/41.png", http.StatusOK, 256, 1},
		{"blend's derived zooms", "/tiles/os-raster/17/64773/42329.png", http.StatusOK, 256, 1},
		{"zoom above a blend's", "/tiles/os-raster/18/129546/84659.png", http.StatusNoContent, 0, 0},
		{"unknown source", "/tiles/rivres/14/8096/5291.png", http.StatusNotFound, 0, 0},
		{"zoom above the source's", "/tiles/raster-250k/17/64773/42329.png", http.StatusNoContent, 0, 0},
		{"zoom below the source's", "/tiles/rivers/9/252/165.png", http.StatusNoContent, 0, 0},
		{"zoom past any source's", "/tiles/rivers/23/1/1.png", http.StatusNotFound, 0, 0},
		{"off the map", "/tiles/rivers/14/16384/5291.png", http.StatusNotFound, 0, 0},
		{"not a PNG path", "/tiles/rivers/14/8096/5291.jpg", http.StatusNotFound, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := c.draws.Load()
			res, body := get(t, tt.path)

			if res.StatusCode != tt.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tt.status)
			}

			if got := c.draws.Load() - before; got != tt.draws {
				t.Errorf("%d tiles drawn, want %d", got, tt.draws)
			}

			if tt.status == http.StatusNoContent && len(body) != 0 {
				t.Errorf("204 with a %d byte body", len(body))
			}

			if tt.size == 0 {
				return
			}

			if ct := res.Header.Get("Content-Type"); ct != "image/png" {
				t.Errorf("content type %q, want image/png", ct)
			}

			img, err := png.Decode(bytes.NewReader(body))
			if err != nil {
				t.Fatalf("not a PNG: %v", err)
			}

			if b := img.Bounds(); b.Dx() != tt.size || b.Dy() != tt.size {
				t.Errorf("tile %dx%d, want %dx%d", b.Dx(), b.Dy(), tt.size, tt.size)
			}
		})
	}
}

func TestLegacyTileRoute(t *testing.T) {
	c := useCountingSources(t)

	res, _ := get(t, "/16/32386/21164@2x.png")
	if res.StatusCode != http.StatusOK || c.draws.Load() != 1 {
		t.Fatalf("status %d after %d draws, want 200 drawn by the district source", res.StatusCode, c.draws.Load())
	}

	// zooms District does not draw are not found, as before sources
	for _, path := range []string{"/11/1010/666.png", "/18/129546/84659.png"} {
		if res, _ := get(t, path); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, res.StatusCode)
		}
	}

	if c.draws.Load() != 1 {
		t.Errorf("%d tiles drawn, want 1", c.draws.Load())
	}
}

func TestTileETag(t *testing.T) {
	c := useCountingSources(t)

	const path = "/tiles/rivers/14/8096/5291.png"

	res, _ := get(t, path)

	etag := res.Header.Get("ETag")
	if !strings.HasPrefix(etag, `W/"`) {
		t.Fatalf("ETag %q, want a weak tag", etag)
	}

	if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control %q, want no-cache so browsers revalidate", cc)
	}

	tests := []struct {
		name, inm string
		status    int
		draws     int64
	}{
		{"matching tag", etag, http.StatusNotModified, 0},
		{"matching strong form", strings.TrimPrefix(etag, "W/"), http.StatusNotModified, 0},
		{"tag in a list", `"other", ` + etag, http.StatusNotModified, 0},
		{"any tag", "*", http.StatusNotModified, 0},
		{"other tag", `W/"other"`, http.StatusOK, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := c.draws.Load()
			res, body := get(t, path, "If-None-Match", tt.inm)

			if res.StatusCode != tt.status {
				t.Fatalf("status %d, want %d", res.StatusCode, tt.status)
			}

			if got := c.draws.Load() - before; got != tt.draws {
				t.Errorf("%d tiles drawn, want %d", got, tt.draws)
			}

			if tt.status == http.StatusNotModified && len(body) != 0 {
				t.Errorf("304 with a %d byte body", len(body))
			}

			if got := res.Header.Get("ETag"); got != etag {
				t.Errorf("ETag %q, want %q", got, etag)
			}
		})
	}

	// the legacy route tags the same tile the same way
	if res, _ := get(t, "/14/8087/5292.png"); res.Header.Get("ETag") != tileETag(c.defs[0], c.defs[0], webtile.Tile{Z: 14, X: 8087, Y: 5292, Scale: 1}) {
		t.Errorf("legacy route ETag %q", res.Header.Get("ETag"))
	}
}

func TestTileETagChanges(t *testing.T) {
	rivers := sources.Def{ID: idRivers, Version: 1}
	tile := webtile.Tile{Z: 14, X: 8096, Y: 5291, Scale: 1}
	etag := tileETag(rivers, rivers, tile)

	changed := map[string]string{
		"source version": tileETag(sources.Def{ID: idRivers, Version: 2}, sources.Def{ID: idRivers, Version: 2}, tile),
		"source":         tileETag(sources.Def{ID: "boundaries", Version: 1}, sources.Def{ID: "boundaries", Version: 1}, tile),
		"zoom":           tileETag(rivers, rivers, webtile.Tile{Z: 15, X: 8096, Y: 5291, Scale: 1}),
		"x":              tileETag(rivers, rivers, webtile.Tile{Z: 14, X: 8097, Y: 5291, Scale: 1}),
		"y":              tileETag(rivers, rivers, webtile.Tile{Z: 14, X: 8096, Y: 5292, Scale: 1}),
		"scale":          tileETag(rivers, rivers, webtile.Tile{Z: 14, X: 8096, Y: 5291, Scale: 2}),
	}

	for what, other := range changed {
		if other == etag {
			t.Errorf("changing the %s leaves the ETag %s", what, etag)
		}
	}

	// a browser holding the old version's tile gets the new one
	if etagMatches(etag, changed["source version"]) {
		t.Error("an earlier version's ETag matches")
	}
}

func TestTileErrorHasNoETag(t *testing.T) {
	useCountingSources(t)

	reg, err := sources.NewRegistry(sources.Default(), func(sources.Def) (sources.DrawFunc, error) {
		return func(webtile.Tile) (*image.RGBA, error) { return nil, errBadTile }, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	registry = reg

	res, _ := get(t, "/tiles/district/14/8087/5292.png")
	if res.StatusCode != http.StatusBadRequest || res.Header.Get("ETag") != "" {
		t.Errorf("status %d with ETag %q, want 400 with none", res.StatusCode, res.Header.Get("ETag"))
	}
}

// useColouredSources serves the sources in config, each drawn as a tile of
// its own colour, so tests can tell which source drew a tile.
func useColouredSources(t *testing.T, config string) []sources.Def {
	t.Helper()

	defs, err := sources.Parse(strings.NewReader(config))
	if err != nil {
		t.Fatal(err)
	}

	reg, err := sources.NewRegistry(defs, func(d sources.Def) (sources.DrawFunc, error) {
		shade := uint8((len(d.ID) * 20) & 0xff)

		return func(tile webtile.Tile) (*image.RGBA, error) {
			img := image.NewRGBA(image.Rect(0, 0, tile.Pixels(), tile.Pixels()))
			for i := 0; i < len(img.Pix); i += 4 {
				img.Pix[i], img.Pix[i+3] = shade, 0xff
			}

			return img, nil
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	before := registry
	registry = reg

	t.Cleanup(func() { registry = before })

	return defs
}

const blendConfig = `[
	{"id": "raster-250k", "name": "250k", "role": "basemap", "kind": "raster",
	 "folder": "/r", "zoom": [7, 13], "version": 3, "attribution": "OS"},
	{"id": "district-raster", "name": "District raster", "role": "basemap", "kind": "raster",
	 "folder": "/d", "zoom": [12, 18], "version": 5, "attribution": "OS"},
	{"id": "os-raster", "name": "OS raster", "role": "basemap", "kind": "blend", "version": 1,
	 "parts": [{"source": "raster-250k", "zoom": [7, 10]}, {"source": "district-raster", "zoom": [13, 18]}]}
]`

func TestBlendTiles(t *testing.T) {
	useColouredSources(t, blendConfig)

	for _, tt := range []struct{ blend, part string }{
		{"/tiles/os-raster/10/505/330.png", "/tiles/raster-250k/10/505/330.png"},
		{"/tiles/os-raster/15/16193/10582@2x.png", "/tiles/district-raster/15/16193/10582@2x.png"},
	} {
		res, blend := get(t, tt.blend)
		_, part := get(t, tt.part)

		if res.StatusCode != http.StatusOK || !bytes.Equal(blend, part) {
			t.Errorf("%s: status %d, %d bytes; want the same tile as %s", tt.blend, res.StatusCode, len(blend), tt.part)
		}

		_, other := get(t, strings.Replace(tt.part, "raster-250k", "district-raster", 1))
		if strings.Contains(tt.part, "raster-250k") && bytes.Equal(blend, other) {
			t.Errorf("%s: the stub draws both rasters alike, so this test shows nothing", tt.blend)
		}
	}

	// zooms in the gap between the parts, and outside the blend
	for _, path := range []string{"/tiles/os-raster/11/1011/661.png", "/tiles/os-raster/12/2022/1321.png", "/tiles/os-raster/19/259093/169315.png"} {
		if res, body := get(t, path); res.StatusCode != http.StatusNoContent || len(body) != 0 {
			t.Errorf("%s: status %d with %d bytes, want 204 and no body", path, res.StatusCode, len(body))
		}
	}
}

func TestBlendETag(t *testing.T) {
	defs := useColouredSources(t, blendConfig)

	const path = "/tiles/os-raster/10/505/330.png"

	res, _ := get(t, path)
	etag := res.Header.Get("ETag")

	if !strings.Contains(etag, "os-raster.1/raster-250k.3.") {
		t.Errorf("ETag %s, want the blend's and its part's ids and versions", etag)
	}

	if res, _ := get(t, path, "If-None-Match", etag); res.StatusCode != http.StatusNotModified {
		t.Errorf("revalidating: status %d, want 304", res.StatusCode)
	}

	tile := webtile.Tile{Z: 10, X: 505, Y: 330, Scale: 1}
	blend, part := defs[2], defs[0]

	newer := blend
	newer.Version++

	newerPart := part
	newerPart.Version++

	for what, other := range map[string]string{
		"the blend's version": tileETag(newer, part, tile),
		"the part's version":  tileETag(blend, newerPart, tile),
		"the part itself":     tileETag(part, part, tile),
	} {
		if other == etag {
			t.Errorf("changing %s leaves the ETag %s", what, etag)
		}
	}
}
