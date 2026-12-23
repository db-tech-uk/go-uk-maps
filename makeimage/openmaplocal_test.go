package makeimage

import (
	"database/sql"
	"fmt"
	"image/color"
	"testing"

	"go-uk-maps/colours"
	"go-uk-maps/layerdata"
	"go-uk-maps/makeimage/types"
)

// OpenMap Local's own features are drawn in their styles: a site's tint,
// an important building's fill, a charging point's dot.
func TestOpenMapLocalStylesDrawn(t *testing.T) {
	r := blankRequest(t, false)

	b, err := r.BoundsGeom()
	if err != nil {
		t.Fatal(err)
	}

	box := b.Bounds()
	w := box.MaxX - box.MinX
	poly := func(x0, x1 float64) sql.NullString {
		return sql.NullString{Valid: true, String: fmt.Sprintf("POLYGON((%[1]v %[3]v,%[2]v %[3]v,%[2]v %[4]v,%[1]v %[4]v,%[1]v %[3]v))",
			box.MinX+x0*w, box.MinX+x1*w, box.MinY, box.MaxY)}
	}

	// a quarter of the way in from the east and north edges, away from the
	// 1 km grid lines through the tile's centre, which are drawn on top
	cx, cy := box.MinX+0.75*w, box.MinY+0.75*(box.MaxY-box.MinY)
	data := map[string][]layerdata.LayerData{
		"functional_site":    {{ID: "site", FEATCODE: int(types.FEAT_OML_SITE_MEDICAL_CARE), WKT: poly(0, 1)}},
		"important_building": {{ID: "ib", FEATCODE: int(types.FEAT_OML_IMPORTANT_BUILDING), WKT: poly(0, 0.3)}},
		"car_charging_point": {{ID: "cp", FEATCODE: int(types.FEAT_OML_CAR_CHARGING_POINT), WKT: sql.NullString{Valid: true, String: fmt.Sprintf("POINT(%v %v)", cx, cy)}}},
	}

	img, err := DrawImage(r, []string{"functional_site", "important_building", "car_charging_point"}, data)
	if err != nil {
		t.Fatal(err)
	}

	for _, p := range []struct {
		what string
		x, y int
		want color.RGBA
	}{
		{"site tint", 200, 200, colours.OsSiteMedical},
		{"important building", 40, 60, colours.OsImportantBuilding},
		{"charging point", 192, 64, colours.OsChargingPoint},
	} {
		got, ok := color.RGBAModel.Convert((*img).At(p.x, p.y)).(color.RGBA)
		if !ok || got != p.want {
			t.Errorf("%s at (%d, %d): %v, want %v", p.what, p.x, p.y, got, p.want)
		}
	}
}
