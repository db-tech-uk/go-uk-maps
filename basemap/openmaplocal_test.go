package basemap

import (
	"slices"
	"testing"

	"go-uk-maps/makeimage/types"
)

// Every code the SD and SE test import held, by layer: each must be styled.
var openMapLocalSeen = map[string][]int{
	LayerBuilding:                    {15014},
	LayerCarChargingPoint:            {15620, 15621, 15624, 15626, 15629},
	LayerElectricityTransmissionLine: {15102},
	LayerForeshore:                   {15612},
	LayerFunctionalSite:              {15809, 15810, 15811, 15812, 15813},
	LayerGlasshouse:                  {15016},
	LayerImportantBuilding:           {15018, 15019, 15020, 15021, 15022, 15023, 15024, 15025, 15026, 15027, 15028},
	LayerMotorwayJunction:            {15796},
	LayerNamedPlace:                  {15801, 15802, 15803, 15804, 15805},
	LayerRailwayStation:              {15420, 15422},
	LayerRailwayTrack:                {15300, 15301, 15302},
	LayerRailwayTunnel:               {15303},
	LayerRoad:                        {15710, 15719, 15723, 15729, 15735, 15739, 15743, 15749, 15750, 15759, 15760, 15761, 15762, 15790, 15797},
	LayerRoadTunnel:                  {15792},
	LayerRoundabout:                  {15703, 15704, 15705, 15706, 15707, 15709},
	LayerSurfaceWaterArea:            {15609},
	LayerSurfaceWaterLine:            {15600},
	LayerTidalBoundary:               {15604, 15605},
	LayerTidalWater:                  {15608},
	LayerWoodland:                    {15999},
}

func TestOpenMapLocalCodesAllStyled(t *testing.T) {
	for _, layer := range OpenMapLocal.Layers {
		codes, ok := openMapLocalSeen[layer]
		if !ok {
			t.Errorf("layer %s has no codes to test", layer)
		}

		for _, c := range codes {
			if _, ok := types.ShapeTypes[types.FeatCode(OpenMapLocal.Code(layer, c))]; !ok {
				t.Errorf("%s code %d is styled by %d, which has no style", layer, c, OpenMapLocal.Code(layer, c))
			}
		}
	}
}

// Features District has take District's style: its code is OpenMap Local's
// plus 10,000.
func TestOpenMapLocalTakesDistrictsCodes(t *testing.T) {
	for layer, codes := range openMapLocalSeen {
		switch layer {
		case LayerFunctionalSite, LayerImportantBuilding, LayerCarChargingPoint:
			continue
		}

		for _, c := range codes {
			if _, mapped := openMapLocalCodes[c]; mapped {
				continue
			}

			if got := OpenMapLocal.Code(layer, c); got != c+10000 {
				t.Errorf("%s code %d is styled by %d, want District's %d", layer, c, got, c+10000)
			}
		}
	}

	for code, want := range map[int]types.FeatCode{
		15761: types.FEAT_PRIVATE_ROAD, 15762: types.FEAT_PRIVATE_ROAD, 15797: types.FEAT_PRIVATE_ROAD,
	} {
		if got := OpenMapLocal.Code(LayerRoad, code); got != int(want) {
			t.Errorf("road %d is styled by %d, want %d", code, got, want)
		}
	}

	if got := OpenMapLocal.Code(LayerRoundabout, 15709); got != int(types.FEAT_ROUNDABOUT_PRIVATE_ROAD) {
		t.Errorf("roundabout 15709 is styled by %d", got)
	}
}

func TestOpenMapLocalOwnFeatures(t *testing.T) {
	for _, c := range openMapLocalSeen[LayerImportantBuilding] {
		if got := OpenMapLocal.Code(LayerImportantBuilding, c); got != int(types.FEAT_OML_IMPORTANT_BUILDING) {
			t.Errorf("important building %d is styled by %d", c, got)
		}
	}

	for _, c := range openMapLocalSeen[LayerCarChargingPoint] {
		if got := OpenMapLocal.Code(LayerCarChargingPoint, c); got != int(types.FEAT_OML_CAR_CHARGING_POINT) {
			t.Errorf("charging point %d is styled by %d", c, got)
		}
	}

	for _, c := range openMapLocalSeen[LayerFunctionalSite] {
		if got := OpenMapLocal.Code(LayerFunctionalSite, c); got != c {
			t.Errorf("functional site %d is styled by %d, want its theme's own", c, got)
		}
	}

	if got := OpenMapLocal.Code(LayerFunctionalSite, 15899); got != int(types.FEAT_OML_SITE_OTHER) {
		t.Errorf("an unknown functional site is styled by %d, want the generic tint", got)
	}

	// the important building fill is darker than an ordinary building's
	ib := types.ShapeTypes[types.FEAT_OML_IMPORTANT_BUILDING].FillCol
	b := types.ShapeTypes[types.FEAT_BUILDING].FillCol
	if int(ib.R)+int(ib.G)+int(ib.B) >= int(b.R)+int(b.G)+int(b.B) {
		t.Errorf("important building fill %v is not darker than a building's %v", ib, b)
	}
}

// A code only some squares have is drawn in its layer's fallback style, not
// refused.
func TestOpenMapLocalFallback(t *testing.T) {
	if got := OpenMapLocal.Code(LayerRoad, 15799); got != int(types.FEAT_PRIVATE_ROAD) {
		t.Errorf("an unknown road is styled by %d, want a private road", got)
	}

	for _, layer := range OpenMapLocal.Layers {
		if _, ok := types.ShapeTypes[types.FeatCode(OpenMapLocal.Code(layer, 1))]; !ok {
			t.Errorf("%s: an unknown code has no style", layer)
		}
	}
}

func TestOpenMapLocalLayers(t *testing.T) {
	for _, gone := range []string{LayerAdministrativeBoundary, LayerOrnament, LayerSpotHeight} {
		if OpenMapLocal.Has(gone) {
			t.Errorf("OpenMap Local has %s, which it lacks", gone)
		}
	}

	// sites under everything, important buildings over buildings
	if OpenMapLocal.Layers[0] != LayerFunctionalSite {
		t.Errorf("functional sites are drawn after %v", OpenMapLocal.Layers[:slices.Index(OpenMapLocal.Layers, LayerFunctionalSite)])
	}

	if slices.Index(OpenMapLocal.Layers, LayerImportantBuilding) != slices.Index(OpenMapLocal.Layers, LayerBuilding)+1 {
		t.Error("important buildings are not drawn straight over buildings")
	}

	if OpenMapLocal.Table(LayerRoad) != "openmaplocal_road" || OpenMapLocal.LabelNamespace == "" {
		t.Error("OpenMap Local's tables or labels are District's")
	}
}

// Car charging points are drawn from zoom 16; District draws every layer at
// every zoom.
func TestLayersAt(t *testing.T) {
	if got := OpenMapLocal.LayersAt(15); slices.Contains(got, LayerCarChargingPoint) || len(got) != len(OpenMapLocal.Layers)-1 {
		t.Errorf("zoom 15 draws %v", got)
	}

	for _, z := range []int{16, 17} {
		if got := OpenMapLocal.LayersAt(z); !slices.Equal(got, OpenMapLocal.Layers) {
			t.Errorf("zoom %d draws %v", z, got)
		}
	}

	if got := District.LayersAt(12); got != nil {
		t.Errorf("District at zoom 12 names layers %v, want none (its own)", got)
	}
}

// Tables are every basemap's layers, as the database names them, each once.
func TestTables(t *testing.T) {
	tables := Tables()

	for _, want := range []string{"road", "spot_height", "openmaplocal_road", "openmaplocal_car_charging_point"} {
		if !slices.Contains(tables, want) {
			t.Errorf("tables lack %s", want)
		}
	}

	if slices.Contains(tables, "openmaplocal_spot_height") {
		t.Error("tables include a layer OpenMap Local lacks")
	}

	if len(tables) != len(District.Available)+len(OpenMapLocal.Available) {
		t.Errorf("%d tables, want %d", len(tables), len(District.Available)+len(OpenMapLocal.Available))
	}
}
