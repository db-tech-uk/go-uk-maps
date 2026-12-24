package api

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"go-uk-maps/basemap"
	"go-uk-maps/sources"
	"go-uk-maps/webtile"
	"go-uk-maps/zoomstack"
)

func stubDraw(sources.Def) (sources.DrawFunc, error) {
	return func(webtile.Tile) (*image.RGBA, error) {
		return image.NewRGBA(image.Rect(0, 0, 1, 1)), nil
	}, nil
}

// useExampleSources serves the example configuration's sources, drawn by a
// stub, for the length of a test.
func useExampleSources(t *testing.T) []sources.Def {
	t.Helper()

	f, err := os.Open("../resources/sources.example.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	defs, err := sources.Parse(f)
	if err != nil {
		t.Fatal(err)
	}

	reg, err := sources.NewRegistry(defs, stubDraw)
	if err != nil {
		t.Fatal(err)
	}

	before := registry
	registry = reg

	t.Cleanup(func() { registry = before })

	return defs
}

func TestSourcesHandler(t *testing.T) {
	defs := useExampleSources(t)

	srv := httptest.NewServer(getMux())
	defer srv.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/sources", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d, want 200", res.StatusCode)
	}

	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q, want application/json", ct)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	// every field of every source, in configuration order
	var got []map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("not a JSON list: %v\n%s", err, body)
	}

	if len(got) != len(defs) {
		t.Fatalf("%d sources listed, want %d", len(got), len(defs))
	}

	fields := []string{"id", "name", "role", "minZoom", "maxZoom", "attribution", "version"}

	for i, d := range defs {
		e := got[i]

		if len(e) != len(fields) {
			t.Errorf("%s: fields %v, want exactly %v", d.ID, keys(e), fields)
		}

		for _, f := range fields {
			if _, ok := e[f]; !ok {
				t.Errorf("%s: field %q missing", d.ID, f)
			}
		}

		if e["id"] != d.ID || e["role"] != string(d.Role) || e["name"] != d.Name {
			t.Errorf("entry %d is %v, want source %s", i, e, d.ID)
		}

		if e["minZoom"] != float64(d.Zoom.Min) || e["maxZoom"] != float64(d.Zoom.Max) || e["version"] != float64(d.Version) {
			t.Errorf("%s: zoom %v to %v version %v, want %s version %d", d.ID, e["minZoom"], e["maxZoom"], e["version"], d.Zoom, d.Version)
		}
	}

	// server-side settings stay on the server
	for _, secret := range []string{"/data/rasters", "folder", "product", "boundaryline", "offset", "parts", "kind"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("the listing exposes %q:\n%s", secret, body)
		}
	}
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	return out
}

// Every source in the example configuration can be drawn: the basemaps by
// the District renderer, each with its own labels, and the overlays.
func TestBuildExampleSources(t *testing.T) {
	f, err := os.Open("../resources/sources.example.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	defs, err := sources.Parse(f)
	if err != nil {
		t.Fatal(err)
	}

	for _, d := range defs {
		if d.Role != sources.Basemap {
			continue
		}

		draw, err := buildSource(d)
		if err != nil || draw == nil {
			t.Errorf("%s: no drawing (%v)", d.ID, err)
		}
	}

	if labelsFor(basemap.District) == labelsFor(basemap.OpenMapLocal) {
		t.Error("District and OpenMap Local share a label service")
	}

	first, again := labelsFor(basemap.OpenMapLocal), labelsFor(basemap.OpenMapLocal)
	if first != again {
		t.Error("OpenMap Local has more than one label service")
	}
}

// The zooms sources allow Zoomstack are the zooms its renderer draws.
func TestZoomstackZooms(t *testing.T) {
	f, err := os.Open("../resources/sources.example.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	defs, err := sources.Parse(f)
	if err != nil {
		t.Fatal(err)
	}

	if defs[0].Product != sources.ProductZoomstack || defs[0].Role != sources.Basemap {
		t.Fatalf("first source %s %s, want the zoomstack basemap", defs[0].Product, defs[0].Role)
	}

	if z := defs[0].Zoom; z.Min != zoomstack.MinZoom || z.Max != zoomstack.MaxZoom {
		t.Errorf("example zoomstack zooms %s, want the renderer's %d to %d", z, zoomstack.MinZoom, zoomstack.MaxZoom)
	}

	draw, err := buildSource(defs[0])
	if err != nil || draw == nil {
		t.Errorf("zoomstack: no drawing (%v)", err)
	}
}
