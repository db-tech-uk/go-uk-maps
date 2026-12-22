package sources

import (
	"errors"
	"image"
	"strings"
	"testing"

	"go-uk-maps/webtile"
)

var errBuild = errors.New("cannot build")

// stubBuilder draws each source as an image as many pixels wide as the
// source's version, so tests can tell which source drew.
func stubBuilder(d Def) (DrawFunc, error) {
	return func(webtile.Tile) (*image.RGBA, error) {
		return image.NewRGBA(image.Rect(0, 0, d.Version, 1)), nil
	}, nil
}

func TestRegistryDraw(t *testing.T) {
	defs := []Def{
		{ID: "a", Version: 3, Zoom: &ZoomRange{12, 17}},
		{ID: "b", Version: 7, Zoom: &ZoomRange{12, 17}},
	}

	r, err := NewRegistry(defs, stubBuilder)
	if err != nil {
		t.Fatal(err)
	}

	for _, d := range defs {
		img, err := r.Draw(d.ID, webtile.Tile{Z: 14, X: 1, Y: 1, Scale: 1})
		if err != nil {
			t.Fatalf("Draw %s: %v", d.ID, err)
		}

		if got := img.Bounds().Dx(); got != d.Version {
			t.Errorf("Draw %s drew source version %d", d.ID, got)
		}
	}

	if _, err := r.Draw("c", webtile.Tile{}); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("Draw of an unknown source: %v, want ErrUnknownSource", err)
	}

	if d, ok := r.Def("b"); !ok || d.Version != 7 {
		t.Errorf("Def(b) = %+v, %v", d, ok)
	}

	if _, ok := r.Def("c"); ok {
		t.Error("Def found an unknown source")
	}
}

func TestRegistryBuildError(t *testing.T) {
	_, err := NewRegistry([]Def{{ID: "a"}}, func(Def) (DrawFunc, error) { return nil, errBuild })
	if !errors.Is(err, errBuild) {
		t.Fatalf("error %v, want the builder's", err)
	}
}

func TestCatalogue(t *testing.T) {
	defs := Default()

	r, err := NewRegistry(defs, stubBuilder)
	if err != nil {
		t.Fatal(err)
	}

	got := r.Catalogue()
	want := Entry{
		ID: DefaultID, Name: "OS VectorMap District", Role: Basemap,
		MinZoom: webtile.MinZoom, MaxZoom: webtile.MaxZoom,
		Attribution: OSAttribution, Version: 19,
	}

	if len(got) != 1 || got[0] != want {
		t.Fatalf("Catalogue %+v, want [%+v]", got, want)
	}
}

// gapBlend is a blend of two rasters that serves no part at zooms 11 and 12.
const gapBlend = `[
	{"id": "raster-250k", "name": "250k", "role": "basemap", "kind": "raster",
	 "folder": "/r", "zoom": [7, 13], "version": 3, "attribution": "OS"},
	{"id": "district-raster", "name": "District raster", "role": "basemap", "kind": "raster",
	 "folder": "/d", "zoom": [12, 18], "version": 5, "attribution": "OS"},
	{"id": "os-raster", "name": "OS raster", "role": "basemap", "kind": "blend", "version": 1,
	 "parts": [{"source": "raster-250k", "zoom": [7, 10]}, {"source": "district-raster", "zoom": [13, 18]}]}
]`

func gapRegistry(t *testing.T) *Registry {
	t.Helper()

	defs, err := Parse(strings.NewReader(gapBlend))
	if err != nil {
		t.Fatal(err)
	}

	built := map[string]bool{}

	r, err := NewRegistry(defs, func(d Def) (DrawFunc, error) {
		built[d.ID] = true

		return stubBuilder(d)
	})
	if err != nil {
		t.Fatal(err)
	}

	if built[idOSRaster] || !built[idRaster250k] || !built["district-raster"] {
		t.Fatalf("built %v: want the rasters but not the blend, which draws with them", built)
	}

	return r
}

func TestResolve(t *testing.T) {
	r := gapRegistry(t)

	tests := []struct {
		id   string
		z    int
		want string // "" for not served
	}{
		{idOSRaster, 7, idRaster250k},
		{idOSRaster, 10, idRaster250k},
		{idOSRaster, 11, ""}, // the gap
		{idOSRaster, 12, ""}, // the gap, though district-raster serves 12 on its own
		{idOSRaster, 13, "district-raster"},
		{idOSRaster, 18, "district-raster"},
		{idOSRaster, 6, ""},
		{idOSRaster, 19, ""},
		{idRaster250k, 13, idRaster250k},
		{idRaster250k, 14, ""},
		{"nope", 10, ""},
	}

	for _, tt := range tests {
		d, ok := r.Resolve(tt.id, tt.z)

		got := ""
		if ok {
			got = d.ID
		}

		if got != tt.want {
			t.Errorf("Resolve(%s, %d) = %q, want %q", tt.id, tt.z, got, tt.want)
		}
	}
}

func TestDrawBlend(t *testing.T) {
	r := gapRegistry(t)

	// the stub draws each source as wide as its version: raster-250k 3,
	// district-raster 5
	for z, want := range map[int]int{8: 3, 15: 5} {
		img, err := r.Draw(idOSRaster, webtile.Tile{Z: z, Scale: 1})
		if err != nil {
			t.Fatal(err)
		}

		if got := img.Bounds().Dx(); got != want {
			t.Errorf("zoom %d drawn by the source of version %d, want %d", z, got, want)
		}
	}

	if _, err := r.Draw(idOSRaster, webtile.Tile{Z: 11, Scale: 1}); !errors.Is(err, ErrZoomNotServed) {
		t.Errorf("drawing the gap: %v, want ErrZoomNotServed", err)
	}
}

// A blend's catalogue entry spans its parts' zooms, gaps included: viewers
// limit zooming to it, and the server answers 204 in the gaps.
func TestCatalogueBlendSpan(t *testing.T) {
	for _, e := range gapRegistry(t).Catalogue() {
		if e.ID != idOSRaster {
			continue
		}

		if e.MinZoom != 7 || e.MaxZoom != 18 {
			t.Errorf("os-raster zooms %d to %d, want 7 to 18, its parts' span", e.MinZoom, e.MaxZoom)
		}

		if e.Attribution != "OS" {
			t.Errorf("os-raster attribution %q, want its parts' %q", e.Attribution, "OS")
		}

		return
	}

	t.Fatal("os-raster is not in the catalogue")
}
