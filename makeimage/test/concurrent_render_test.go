package makeimage_test

import (
	"database/sql"
	"fmt"
	"sync"
	"testing"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-nationalgrid"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/layerdata"
	"go-uk-maps/makeimage"
	"go-uk-maps/makeimage/types"
)

// TestDrawImageConcurrent renders the same tile from several goroutines at
// once, as the HTTP server does for simultaneous requests, and checks every
// render succeeds. It is a smoke test for shared render state, best run with
// -race. Note it did not reproduce the old package-level featCodeOrder race:
// that slice was only written the first time each feature code was seen, and
// the shared GEOS context's mutex orders goroutines enough to hide that window.
func TestDrawImageConcurrent(t *testing.T) {
	const (
		cx, cy  = 388874.0, 413459.0
		workers = 8
	)

	r := apitypes.TileRequest{
		Location: nationalgrid.Location{
			Type:   nationalgrid.OSGB36.String(),
			LatLon: nationalgrid.LatLon{Lat: cx, Lon: cy},
		},
		TileWidth:  256,
		TileHeight: 256,
		Zoom:       1,
	}

	tileGeom, err := geom.BoundsGeom(0, r.TileWidth, 0, r.TileHeight)
	if err != nil {
		t.Fatal(err)
	}
	r.TileGeom = tileGeom

	nullStr := func(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

	var buildings, roads, heights []layerdata.LayerData
	for i := 0; i < 10; i++ {
		x := cx - 800 + float64(i)*160
		y := cy - 800 + float64(i)*160

		buildings = append(buildings, layerdata.LayerData{
			ID:       fmt.Sprintf("b%d", i),
			FEATCODE: int(types.FEAT_BUILDING),
			WKT:      nullStr(fmt.Sprintf("POLYGON((%[1]v %[2]v,%[3]v %[2]v,%[3]v %[4]v,%[1]v %[4]v,%[1]v %[2]v))", x, y, x+40, y+40)),
		})

		roads = append(roads, layerdata.LayerData{
			ID:         fmt.Sprintf("r%d", i),
			FEATCODE:   int(types.FEAT_A_ROAD),
			DISTNAME:   nullStr(fmt.Sprintf("Test Road %d", i)),
			ROADNUMBER: nullStr(fmt.Sprintf("A%d", 600+i)),
			WKT:        nullStr(fmt.Sprintf("LINESTRING(%v %v,%v %v)", cx-1200, y, cx+1200, y)),
		})

		heights = append(heights, layerdata.LayerData{
			ID:       fmt.Sprintf("h%d", i),
			FEATCODE: int(types.FEAT_HEIGHTED_POINT), //nolint:misspell
			HEIGHT:   nullStr(fmt.Sprintf("%d", 100+i)),
			WKT:      nullStr(fmt.Sprintf("POINT(%v %v)", x+20, y+80)),
		})
	}

	const (
		buildingLayer = "building"
		roadLayer     = "road"
		heightLayer   = "spot_height"
	)

	layerOrder := []string{buildingLayer, roadLayer, heightLayer}
	layerData := map[string][]layerdata.LayerData{
		buildingLayer: buildings,
		roadLayer:     roads,
		heightLayer:   heights,
	}

	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := makeimage.DrawImage(r, layerOrder, layerData); err != nil {
				errs <- err
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}
}
