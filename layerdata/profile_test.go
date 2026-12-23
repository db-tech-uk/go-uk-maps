package layerdata

import (
	"slices"
	"testing"

	"go-uk-maps/api/types"
	"go-uk-maps/basemap"
	"go-uk-maps/database"
)

// District's profile is the lists the renderer used before profiles: every
// layer the database has may be asked for, and the same layers are drawn, in
// the same order.
func TestDistrictProfileUnchanged(t *testing.T) {
	if !slices.Equal(sorted(basemap.District.Available), sorted(database.LayerTypes)) {
		t.Errorf("District's available layers %v, want the database's %v", basemap.District.Available, database.LayerTypes)
	}

	want := []string{
		"administrative_boundary", "woodland", "surface_water_area", "surface_water_line",
		"tidal_water", "foreshore", "tidal_boundary", "building",
		"electricity_transmission_line", "glasshouse", "ornament", "railway_track", "railway_tunnel",
		"roundabout", "road_tunnel", "road", "motorway_junction", "railway_station", "named_place", "spot_height",
	}
	if !slices.Equal(basemap.District.Layers, want) {
		t.Errorf("District draws %v, want %v", basemap.District.Layers, want)
	}

	if basemap.District.Prefix != "" || basemap.District.LabelNamespace != "" || basemap.District.Code("road", 25710) != 25710 {
		t.Error("District's layers, labels or codes are not its own")
	}
}

// A request with no profile is District's.
func TestRequestBasemap(t *testing.T) {
	if got := (types.TileRequest{}).Basemap(); got.ID != basemap.District.ID {
		t.Errorf("no profile draws %q, want district", got.ID)
	}

	other := basemap.Profile{ID: "other"}
	if got := (types.TileRequest{Profile: &other}).Basemap(); got.ID != "other" {
		t.Errorf("profile other draws %q", got.ID)
	}
}

func TestProfileHas(t *testing.T) {
	if !basemap.District.Has("functional_site") || basemap.District.Has("boundaryline_county") {
		t.Error("District's layers are not those it has")
	}

	if got := (basemap.Profile{Prefix: "openmaplocal_"}).Table("road"); got != "openmaplocal_road" {
		t.Errorf("table %s, want openmaplocal_road", got)
	}
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)

	return out
}
