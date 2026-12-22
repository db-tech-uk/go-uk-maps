package sources

import (
	"errors"
	"image"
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
