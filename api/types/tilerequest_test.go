package types

import (
	"testing"

	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/twpayne/go-geos"
)

func TestTileRequestValidate(t *testing.T) {
	loc := nationalgrid.Location{
		LatLon: nationalgrid.LatLon{
			Lat: 1,
			Lon: 1,
		},
	}

	valid := []TileRequest{
		// what the Go frontend sends (zoom/quality/format unset)
		{Location: loc, TileWidth: 1920, TileHeight: 1080, Quality: 100},
		// what the React frontend sends
		{Location: loc, TileWidth: 600, TileHeight: 600, Zoom: 5},
		// boundaries
		{Location: loc, TileWidth: 1, TileHeight: MaxTileDimension, Zoom: MinZoom, Quality: MinQuality, Format: "png"},
		{Location: loc, TileWidth: MaxTileDimension, TileHeight: 1, Zoom: MaxZoom, Quality: MaxQuality, Format: "jpeg"},
		{Location: loc, TileWidth: 256, TileHeight: 256, Format: "jpg"},
	}

	for i, r := range valid {
		if err := r.Validate(); err != nil {
			t.Errorf("valid request %d rejected: %v", i, err)
		}
	}

	widthErr := "TileWidth must be between 1 and 4096"
	heightErr := "TileHeight must be between 1 and 4096"
	zoomErr := "Zoom must be between 0.25 and 30"
	qualityErr := "Quality must be between 1 and 100"
	formatErr := "Format must be png or jpg"

	tests := map[string]struct {
		request TileRequest
		errors  []string
	}{
		"empty": {
			TileRequest{},
			[]string{"tile location is not defined", widthErr, heightErr},
		},
		"negative width": {
			TileRequest{Location: loc, TileWidth: -1, TileHeight: 256},
			[]string{widthErr},
		},
		"oversized height": {
			TileRequest{Location: loc, TileWidth: 256, TileHeight: MaxTileDimension + 1},
			[]string{heightErr},
		},
		"zoom too small": {
			TileRequest{Location: loc, TileWidth: 256, TileHeight: 256, Zoom: 0.01},
			[]string{zoomErr},
		},
		"zoom too large": {
			TileRequest{Location: loc, TileWidth: 256, TileHeight: 256, Zoom: 1000},
			[]string{zoomErr},
		},
		"negative zoom": {
			TileRequest{Location: loc, TileWidth: 256, TileHeight: 256, Zoom: -1},
			[]string{zoomErr},
		},
		"quality too high": {
			TileRequest{Location: loc, TileWidth: 256, TileHeight: 256, Quality: 101},
			[]string{qualityErr},
		},
		"negative quality": {
			TileRequest{Location: loc, TileWidth: 256, TileHeight: 256, Quality: -5},
			[]string{qualityErr},
		},
		"unknown format": {
			TileRequest{Location: loc, TileWidth: 256, TileHeight: 256, Format: "gif"},
			[]string{formatErr},
		},
	}

	for name, tt := range tests {
		actual := tt.request.Validate()
		expected := ErrorMsg(tt.errors)

		if actual == nil || expected == nil || actual.Error() != expected.Error() {
			t.Errorf("%s: expected [%v], got [%v]", name, expected, actual)
		}
	}
}

func TestTileRequestBoundsGeom(t *testing.T) {
	tests := map[string]struct {
		tileRequest TileRequest
		boundsGeom  string
	}{
		"OSGB36 1": {
			tileRequest: TileRequest{
				Location: nationalgrid.Location{
					Type: "OSGB36",
					LatLon: nationalgrid.LatLon{
						Lat: 388874,
						Lon: 413459,
					},
				},
				TileWidth:  float64(600),
				TileHeight: float64(600),
				Zoom:       1.2,
				Quality:    100,
			},
			boundsGeom: "POLYGON ((386374.0000000000000000 410959.0000000000000000, 391374.0000000000000000 410959.0000000000000000, 391374.0000000000000000 415959.0000000000000000, 386374.0000000000000000 415959.0000000000000000, 386374.0000000000000000 410959.0000000000000000))",
		},
		"OSGB36 2": {
			tileRequest: TileRequest{
				Location: nationalgrid.Location{
					Type: "OSGB36",
					LatLon: nationalgrid.LatLon{
						Lat: 380626,
						Lon: 413800,
					},
				},
				TileWidth:  float64(600),
				TileHeight: float64(600),
				Zoom:       100,
				Quality:    100,
			},
			boundsGeom: "POLYGON ((380596.0000000000000000 413770.0000000000000000, 380656.0000000000000000 413770.0000000000000000, 380656.0000000000000000 413830.0000000000000000, 380596.0000000000000000 413830.0000000000000000, 380596.0000000000000000 413770.0000000000000000))",
		},
	}

	gctx := geos.NewContext()

	for tname, tt := range tests {
		actual, err := tt.tileRequest.BoundsGeom()
		if err != nil {
			t.Fatalf("%v: %v %v", tname, actual, err)
		}

		// round-trip expected through GEOS so both sides share the same WKT formatting
		expected, err := gctx.NewGeomFromWKT(tt.boundsGeom)
		if err != nil {
			t.Fatal(err)
		}

		if expected.String() != actual.String() {
			t.Fatalf("%v:\nexpected %+v\ngot %+v", tname, expected, actual)
		}
	}
}
