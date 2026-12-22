package layerdata

import (
	"fmt"

	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/twpayne/go-geos"

	"go-uk-maps/database"
)

// GetOverlayLayer fetches an overlay product's layer, such as
// boundaryline_county or openrivers_watercourse_link, within a box in
// National Grid metres. columns are the columns to select besides id and
// the geometry, as wkt; overlay layers have no FEATCODE, so features come in
// the database's order. A feature stored in several squares or sub-squares
// comes back once.
func GetOverlayLayer(db database.StorageEngine, layer string, columns []string, minE, minN, maxE, maxN float64) ([]LayerData, error) {
	box := geos.NewGeomFromBounds(minE, minN, maxE, maxN)

	fields := "id, "
	for _, c := range columns {
		fields += c + ", "
	}

	fields += fmt.Sprintf("%s(ogc_geom) AS wkt", db.GetGeomFn())

	area := newFetchArea(db, box, nationalgrid.GetSubSquares(box.Bounds()))
	seen := make(map[string]struct{})
	items := []LayerData{}

	if err := fetchInto(db, layer, fields, "", area, "", seen, &items); err != nil {
		return nil, fmt.Errorf("%s: %w", layer, err)
	}

	return items, nil
}
