package sources

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"go-uk-maps/webtile"
)

const examplePath = "../resources/sources.example.json"

// Source ids as error messages quote them.
const quotedRivers = `"rivers"`

const quotedDistrict = `"district"`

var wantOrder = []string{ProductZoomstack, DefaultID, ProductOpenMapLocal, "boundaries", "rivers"}

func ids(defs []Def) []string {
	out := make([]string, 0, len(defs))
	for _, d := range defs {
		out = append(out, d.ID)
	}

	return out
}

func TestLoad(t *testing.T) {
	defs, err := Load(examplePath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := strings.Join(ids(defs), ","); got != strings.Join(wantOrder, ",") {
		t.Fatalf("sources %s, want %s in that order", got, strings.Join(wantOrder, ","))
	}

	tests := []struct {
		id      string
		role    Role
		product string
		zoom    ZoomRange
		version int
	}{
		{ProductZoomstack, Basemap, ProductZoomstack, ZoomRange{5, 17}, 1},
		{DefaultID, Basemap, ProductDistrict, ZoomRange{12, 17}, 19},
		{ProductOpenMapLocal, Basemap, ProductOpenMapLocal, ZoomRange{12, 17}, 1},
		{"boundaries", Overlay, ProductBoundaryLine, ZoomRange{7, 17}, 1},
		{"rivers", Overlay, ProductOpenRivers, ZoomRange{9, 17}, 1},
	}

	for i, tt := range tests {
		d := defs[i]
		if d.Role != tt.role || d.Kind != Vector || d.Product != tt.product || d.Zoom == nil || *d.Zoom != tt.zoom || d.Version != tt.version {
			t.Errorf("%s: got %s %s %s zoom %v version %d, want %s vector %s zoom %v version %d",
				tt.id, d.Role, d.Kind, d.Product, d.Zoom, d.Version, tt.role, tt.product, tt.zoom, tt.version)
		}

		if d.Attribution != OSAttribution {
			t.Errorf("%s: attribution %q, want %q", tt.id, d.Attribution, OSAttribution)
		}
	}

	if len(defs[3].Layers) == 0 {
		t.Error("the example's boundaries list no layers")
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("error %v, want ErrInvalid", err)
	}
}

func TestDefault(t *testing.T) {
	defs := Default()

	if err := validate(defs); err != nil {
		t.Fatalf("Default is invalid: %v", err)
	}

	if len(defs) != 1 || defs[0].ID != DefaultID || defs[0].Product != ProductDistrict {
		t.Fatalf("Default %+v, want the district source alone", defs)
	}

	if *defs[0].Zoom != (ZoomRange{webtile.MinZoom, webtile.MaxZoom}) {
		t.Errorf("Default zoom %v, want the web tile zooms %d to %d", defs[0].Zoom, webtile.MinZoom, webtile.MaxZoom)
	}
}

// Valid sources to build failing configurations from.
const (
	basemapJSON = `{"id": "district", "name": "District", "role": "basemap", "kind": "vector",
		"product": "district", "zoom": [12, 17], "version": 1, "attribution": "OS"}`
	riversJSON = `{"id": "rivers", "name": "Rivers", "role": "overlay", "kind": "vector",
		"product": "openrivers", "zoom": [9, 17], "version": 1, "attribution": "OS"}`
)

func TestParseInvalid(t *testing.T) {
	tests := []struct {
		name string
		json string
		want []string // all in the error message
	}{
		{"not a list", `{}`, []string{"cannot unmarshal"}},
		{"empty list", `[]`, []string{"no sources"}},
		{"unknown field", `[{"id": "a", "colour": "red"}]`, []string{`unknown field "colour"`}},
		{"raster settings", `[{"id": "a", "folder": "/r"}]`, []string{`unknown field "folder"`}},
		{"duplicate id", `[` + riversJSON + `,` + riversJSON + `]`, []string{quotedRivers, "duplicate id"}},
		{"numeric id", `[` + strings.Replace(riversJSON, quotedRivers, `"256"`, 1) + `]`, []string{`"256"`, "id must be"}},
		{"upper case id", `[` + strings.Replace(riversJSON, quotedRivers, `"Rivers"`, 1) + `]`, []string{`"Rivers"`, "id must be"}},
		{"no name", `[` + strings.Replace(riversJSON, `"Rivers"`, `""`, 1) + `]`, []string{quotedRivers, "name is missing"}},
		{"bad role", `[` + strings.Replace(riversJSON, `"overlay"`, `"layer"`, 1) + `]`, []string{quotedRivers, "role must be"}},
		{"raster kind", `[` + strings.Replace(riversJSON, `"vector"`, `"raster"`, 1) + `]`, []string{quotedRivers, `kind must be "vector", not "raster"`}},
		{"blend kind", `[` + strings.Replace(riversJSON, `"vector"`, `"blend"`, 1) + `]`, []string{quotedRivers, `kind must be "vector", not "blend"`}},
		{"version 0", `[` + strings.Replace(riversJSON, `"version": 1`, `"version": 0`, 1) + `]`, []string{quotedRivers, "version"}},
		{"no attribution", `[` + strings.Replace(riversJSON, `"attribution": "OS"`, `"attribution": " "`, 1) + `]`, []string{quotedRivers, "attribution is missing"}},
		{"no zoom", `[` + strings.Replace(riversJSON, `"zoom": [9, 17], `, ``, 1) + `]`, []string{quotedRivers, "zoom is missing"}},
		{"zoom backwards", `[` + strings.Replace(riversJSON, `[9, 17]`, `[17, 9]`, 1) + `]`, []string{quotedRivers, "zoom 17 to 9"}},
		{"zoom too deep", `[` + strings.Replace(riversJSON, `[9, 17]`, `[9, 23]`, 1) + `]`, []string{quotedRivers, "within 0 to 22"}},
		{"zoom not a pair", `[` + strings.Replace(riversJSON, `[9, 17]`, `[12]`, 1) + `]`, []string{"zoom is [min, max]"}},
		{"unknown product", `[` + strings.Replace(riversJSON, `"openrivers"`, `"openroads"`, 1) + `]`, []string{quotedRivers, `product "openroads"`}},
		{"no product", `[` + strings.Replace(riversJSON, `"product": "openrivers", `, ``, 1) + `]`, []string{quotedRivers, "product is missing"}},
		{"district as overlay", `[` + strings.Replace(basemapJSON, `"basemap"`, `"overlay"`, 1) + `]`, []string{quotedDistrict, "is a basemap"}},
		{"district with layers", `[` + strings.Replace(basemapJSON, `"version"`, `"layers": ["road"], "version"`, 1) + `]`, []string{quotedDistrict, "layers is not used"}},
		{"openmaplocal as overlay", `[` + strings.Replace(strings.Replace(basemapJSON, `"basemap"`, `"overlay"`, 1), `"product": "district"`, `"product": "openmaplocal"`, 1) + `]`, []string{quotedDistrict, "the openmaplocal product is a basemap"}},
		{"zoomstack as overlay", `[` + strings.Replace(strings.Replace(basemapJSON, `"basemap"`, `"overlay"`, 1), `"product": "district"`, `"product": "zoomstack"`, 1) + `]`, []string{quotedDistrict, "the zoomstack product is a basemap"}},
		{"zoomstack too far out", `[` + strings.Replace(strings.Replace(basemapJSON, `[12, 17]`, `[3, 17]`, 1), `"product": "district"`, `"product": "zoomstack"`, 1) + `]`, []string{quotedDistrict, "zoom 3 to 17 is beyond the zoomstack product's 5 to 17"}},
		{"openmaplocal with layers", `[` + strings.Replace(strings.Replace(basemapJSON, `"version"`, `"layers": ["road"], "version"`, 1), `"product": "district"`, `"product": "openmaplocal"`, 1) + `]`, []string{quotedDistrict, "layers is not used by the openmaplocal product"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.json))
			if err == nil {
				t.Fatal("Parse passed an invalid configuration")
			}

			if !errors.Is(err, ErrInvalid) {
				t.Errorf("error %v does not wrap ErrInvalid", err)
			}

			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}

func TestParseReportsEveryProblem(t *testing.T) {
	bad := `[` + strings.Replace(riversJSON, quotedRivers, `"256"`, 1) + `,` +
		strings.Replace(basemapJSON, `"product": "district", `, ``, 1) + `]`

	_, err := Parse(strings.NewReader(bad))
	if err == nil || !strings.Contains(err.Error(), `"256"`) || !strings.Contains(err.Error(), `"district"`) {
		t.Fatalf("error %v, want both sources' problems", err)
	}
}

func TestOverlayLayers(t *testing.T) {
	withLayers := `[` + strings.Replace(riversJSON, `"version"`, `"layers": ["watercourse_link"], "version"`, 1) + `]`

	defs, err := Parse(strings.NewReader(withLayers))
	if err != nil {
		t.Fatalf("an overlay listing its layers: %v", err)
	}

	if strings.Join(defs[0].Layers, ",") != "watercourse_link" {
		t.Errorf("layers %v, want those listed", defs[0].Layers)
	}
}
