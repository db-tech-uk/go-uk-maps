package makeimage

import (
	"image"
	"testing"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-nationalgrid"

	apitypes "go-uk-maps/api/types"
)

// blankRequest is a tile with no features, over a 1 km grid line so a basemap
// tile draws one.
func blankRequest(t *testing.T, overlay bool) apitypes.TileRequest {
	t.Helper()

	r := apitypes.TileRequest{
		Location: nationalgrid.Location{
			Type:   nationalgrid.OSGB36.String(),
			LatLon: nationalgrid.LatLon{Lat: 389000, Lon: 413000},
		},
		TileWidth:  256,
		TileHeight: 256,
		Zoom:       4,
		Overlay:    overlay,
	}

	g, err := geom.BoundsGeom(0, r.TileWidth, 0, r.TileHeight)
	if err != nil {
		t.Fatal(err)
	}

	r.TileGeom = g

	return r
}

// alphas counts the tile's pixels by alpha: fully transparent, fully opaque
// and in between.
func alphas(img image.Image) (transparent, opaque, partial int) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			switch _, _, _, a := img.At(x, y).RGBA(); a {
			case 0:
				transparent++
			case 0xffff:
				opaque++
			default:
				partial++
			}
		}
	}

	return transparent, opaque, partial
}

func TestOverlayWithNoFeaturesIsTransparent(t *testing.T) {
	img, err := DrawImageWithLabels(blankRequest(t, true), nil, nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	if transparent, opaque, partial := alphas(*img); opaque+partial != 0 {
		t.Errorf("overlay tile: %d transparent, %d opaque, %d partly transparent pixels, want all transparent", transparent, opaque, partial)
	}
}

func TestBasemapIsOpaque(t *testing.T) {
	img, err := DrawImageWithLabels(blankRequest(t, false), nil, nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	if transparent, opaque, partial := alphas(*img); transparent+partial != 0 {
		t.Errorf("basemap tile: %d transparent, %d opaque, %d partly transparent pixels, want all opaque", transparent, opaque, partial)
	}
}
