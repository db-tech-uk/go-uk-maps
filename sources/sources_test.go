package sources

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go-uk-maps/webtile"
)

const examplePath = "../resources/sources.example.json"

// Source ids as error messages quote them.
const (
	quotedRivers   = `"rivers"`
	quotedOSRaster = `"os-raster"`

	idDistrictRaster = "district-raster"
	idOSRaster       = "os-raster"
	idRaster250k     = "raster-250k"
)

var wantOrder = []string{DefaultID, idDistrictRaster, idRaster250k, idOSRaster, "boundaries", "rivers"}

func ids(defs []Def) []string {
	out := make([]string, 0, len(defs))
	for _, d := range defs {
		out = append(out, d.ID)
	}

	return out
}

// exampleWithFolders is the example configuration with its raster folders
// moved to dir, each holding a GeoTIFF sheet as OS unpacks them.
func exampleWithFolders(t *testing.T, dir string) string {
	t.Helper()

	b, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatal(err)
	}

	s := string(b)
	for _, name := range []string{"district", "250k"} {
		folder := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Join(folder, "data"), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(folder, "data", "SD08.TIF"), nil, 0o600); err != nil {
			t.Fatal(err)
		}

		s = strings.ReplaceAll(s, `"/data/rasters/`+name+`"`, `"`+filepath.ToSlash(folder)+`"`)
	}

	path := filepath.Join(dir, "sources.json")
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil { //nolint:gosec // path is in the test's own t.TempDir()
		t.Fatal(err)
	}

	return path
}

func TestLoad(t *testing.T) {
	defs, err := Load(exampleWithFolders(t, t.TempDir()))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := strings.Join(ids(defs), ","); got != strings.Join(wantOrder, ",") {
		t.Fatalf("sources %s, want %s in that order", got, strings.Join(wantOrder, ","))
	}

	tests := []struct {
		id      string
		role    Role
		kind    Kind
		zoom    ZoomRange
		version int
	}{
		{DefaultID, Basemap, Vector, ZoomRange{12, 17}, 19},
		{idDistrictRaster, Basemap, Raster, ZoomRange{12, 17}, 1},
		{idRaster250k, Basemap, Raster, ZoomRange{7, 12}, 1},
		{idOSRaster, Basemap, Blend, ZoomRange{7, 17}, 1}, // the span of its parts
		{"boundaries", Overlay, Vector, ZoomRange{7, 17}, 1},
		{"rivers", Overlay, Vector, ZoomRange{9, 17}, 1},
	}

	for i, tt := range tests {
		d := defs[i]
		if d.Role != tt.role || d.Kind != tt.kind || d.Zoom == nil || *d.Zoom != tt.zoom || d.Version != tt.version {
			t.Errorf("%s: got %s %s zoom %v version %d, want %s %s zoom %v version %d",
				tt.id, d.Role, d.Kind, d.Zoom, d.Version, tt.role, tt.kind, tt.zoom, tt.version)
		}

		if d.Attribution != OSAttribution {
			t.Errorf("%s: attribution %q, want %q", tt.id, d.Attribution, OSAttribution)
		}
	}

	if o := defs[1].Offset; o == nil || o.East != -1.25 || o.North != -2.25 {
		t.Errorf("district-raster offset %+v, want 1.25 m west and 2.25 m south", o)
	}
}

func TestParseExample(t *testing.T) {
	f, err := os.Open(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	defs, err := Parse(f)
	if err != nil {
		t.Fatalf("the example configuration: %v", err)
	}

	if got := len(defs); got != len(wantOrder) {
		t.Fatalf("%d sources, want %d", got, len(wantOrder))
	}

	// the example's folders are placeholders, so only Load checks files
	if err := CheckFiles(defs); err == nil {
		t.Error("CheckFiles passed placeholder raster folders")
	}
}

func TestDefault(t *testing.T) {
	defs := Default()

	if err := validate(defs); err != nil {
		t.Fatalf("Default is invalid: %v", err)
	}

	if len(defs) != 1 || defs[0].ID != "district" || defs[0].Product != ProductDistrict {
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
	rasterJSON = `{"id": "raster-250k", "name": "250k", "role": "basemap", "kind": "raster",
		"folder": "/r", "zoom": [7, 13], "version": 1, "attribution": "OS"}`
	riversJSON = `{"id": "rivers", "name": "Rivers", "role": "overlay", "kind": "vector",
		"product": "openrivers", "zoom": [12, 17], "version": 1, "attribution": "OS"}`
)

func blendJSON(parts string) string {
	return `{"id": "os-raster", "name": "OS raster", "role": "basemap", "kind": "blend",
		"version": 1, "parts": [` + parts + `]}`
}

func TestParseInvalid(t *testing.T) {
	tests := []struct {
		name string
		json string
		want []string // all in the error message
	}{
		{"not a list", `{}`, []string{"cannot unmarshal"}},
		{"empty list", `[]`, []string{"no sources"}},
		{"unknown field", `[{"id": "a", "colour": "red"}]`, []string{`unknown field "colour"`}},
		{"duplicate id", `[` + riversJSON + `,` + riversJSON + `]`, []string{quotedRivers, "duplicate id"}},
		{"numeric id", `[` + strings.Replace(riversJSON, `"rivers"`, `"256"`, 1) + `]`, []string{`"256"`, "id must be"}},
		{"upper case id", `[` + strings.Replace(riversJSON, `"rivers"`, `"Rivers"`, 1) + `]`, []string{`"Rivers"`, "id must be"}},
		{"no name", `[` + strings.Replace(riversJSON, `"Rivers"`, `""`, 1) + `]`, []string{quotedRivers, "name is missing"}},
		{"bad role", `[` + strings.Replace(riversJSON, `"overlay"`, `"layer"`, 1) + `]`, []string{quotedRivers, "role must be"}},
		{"bad kind", `[` + strings.Replace(riversJSON, `"vector"`, `"tiles"`, 1) + `]`, []string{quotedRivers, "kind must be"}},
		{"version 0", `[` + strings.Replace(riversJSON, `"version": 1`, `"version": 0`, 1) + `]`, []string{quotedRivers, "version"}},
		{"no attribution", `[` + strings.Replace(riversJSON, `"attribution": "OS"`, `"attribution": " "`, 1) + `]`, []string{quotedRivers, "attribution is missing"}},
		{"no zoom", `[` + strings.Replace(riversJSON, `"zoom": [12, 17], `, ``, 1) + `]`, []string{quotedRivers, "zoom is missing"}},
		{"zoom backwards", `[` + strings.Replace(riversJSON, `[12, 17]`, `[17, 12]`, 1) + `]`, []string{quotedRivers, "zoom 17 to 12"}},
		{"zoom too deep", `[` + strings.Replace(riversJSON, `[12, 17]`, `[12, 23]`, 1) + `]`, []string{quotedRivers, "within 0 to 22"}},
		{"zoom not a pair", `[` + strings.Replace(riversJSON, `[12, 17]`, `[12]`, 1) + `]`, []string{"zoom is [min, max]"}},
		{"unknown product", `[` + strings.Replace(riversJSON, `"openrivers"`, `"zoomstack"`, 1) + `]`, []string{quotedRivers, `product "zoomstack"`}},
		{"no product", `[` + strings.Replace(riversJSON, `"product": "openrivers", `, ``, 1) + `]`, []string{quotedRivers, "product is missing"}},
		{"district as overlay", `[` + strings.Replace(basemapJSON, `"basemap"`, `"overlay"`, 1) + `]`, []string{`"district"`, "is a basemap"}},
		{"folder on vector", `[` + strings.Replace(riversJSON, `"version"`, `"folder": "/x", "version"`, 1) + `]`, []string{quotedRivers, "folder is not used by a vector source"}},
		{"raster without folder", `[` + strings.Replace(rasterJSON, `"folder": "/r", `, ``, 1) + `]`, []string{`"raster-250k"`, "folder is missing"}},
		{"product on raster", `[` + strings.Replace(rasterJSON, `"version"`, `"product": "district", "version"`, 1) + `]`, []string{`"raster-250k"`, "product is not used by a raster source"}},
		{
			"blend refers to an unknown source",
			`[` + rasterJSON + `,` + blendJSON(`{"source": "district-raster", "zoom": [13, 18]}`) + `]`,
			[]string{quotedOSRaster, `"district-raster" is not a configured source`},
		},
		{
			"blend lists an overlay",
			`[` + riversJSON + `,` + blendJSON(`{"source": "rivers", "zoom": [12, 17]}`) + `]`,
			[]string{quotedOSRaster, `"rivers" is an overlay`},
		},
		{
			"overlapping ranges",
			`[` + rasterJSON + `,` + basemapJSON + `,` + blendJSON(`{"source": "raster-250k", "zoom": [7, 13]}, {"source": "district", "zoom": [13, 17]}`) + `]`,
			[]string{quotedOSRaster, "overlap at zoom 13"},
		},
		{
			"part given zooms its source lacks",
			`[` + rasterJSON + `,` + blendJSON(`{"source": "raster-250k", "zoom": [7, 15]}`) + `]`,
			[]string{quotedOSRaster, `"raster-250k" is given zooms 7 to 15 but serves 7 to 13`},
		},
		{
			"part without zoom",
			`[` + rasterJSON + `,` + blendJSON(`{"source": "raster-250k"}`) + `]`,
			[]string{quotedOSRaster, `"raster-250k" has no zoom`},
		},
		{
			"blend of blends",
			`[` + rasterJSON + `,` + blendJSON(`{"source": "raster-250k", "zoom": [7, 12]}`) + `,` +
				strings.Replace(blendJSON(`{"source": "os-raster", "zoom": [7, 12]}`), `"os-raster"`, `"outer"`, 1) + `]`,
			[]string{`"outer"`, `"os-raster" is itself a blend`},
		},
		{
			"blend with its own zoom",
			`[` + rasterJSON + `,` + strings.Replace(blendJSON(`{"source": "raster-250k", "zoom": [7, 12]}`), `"version"`, `"zoom": [7, 12], "version"`, 1) + `]`,
			[]string{quotedOSRaster, "zoom comes from its parts"},
		},
		{
			"blend as overlay",
			`[` + rasterJSON + `,` + strings.Replace(blendJSON(`{"source": "raster-250k", "zoom": [7, 12]}`), `"basemap"`, `"overlay"`, 1) + `]`,
			[]string{quotedOSRaster, "a blend is a basemap"},
		},
		{
			"blend without parts",
			`[` + blendJSON(``) + `]`,
			[]string{quotedOSRaster, "parts are missing"},
		},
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
	bad := `[` + strings.Replace(riversJSON, `"rivers"`, `"256"`, 1) + `,` +
		strings.Replace(rasterJSON, `"folder": "/r", `, ``, 1) + `]`

	_, err := Parse(strings.NewReader(bad))
	if err == nil || !strings.Contains(err.Error(), `"256"`) || !strings.Contains(err.Error(), `"raster-250k"`) {
		t.Fatalf("error %v, want both sources' problems", err)
	}
}

func TestBlendAttribution(t *testing.T) {
	other := strings.Replace(strings.Replace(basemapJSON, `"OS"`, `"Other"`, 1), `[12, 17]`, `[13, 17]`, 1)
	defs, err := Parse(strings.NewReader(`[` + rasterJSON + `,` + other + `,` +
		blendJSON(`{"source": "raster-250k", "zoom": [7, 12]}, {"source": "district", "zoom": [13, 17]}`) + `]`))
	if err != nil {
		t.Fatal(err)
	}

	if got := defs[2].Attribution; got != "OS; Other" {
		t.Errorf("blend attribution %q, want its parts' credits, %q", got, "OS; Other")
	}

	given := strings.Replace(blendJSON(`{"source": "raster-250k", "zoom": [7, 12]}`), `"version"`, `"attribution": "Mine", "version"`, 1)

	defs, err = Parse(strings.NewReader(`[` + rasterJSON + `,` + given + `]`))
	if err != nil {
		t.Fatal(err)
	}

	if got := defs[1].Attribution; got != "Mine" {
		t.Errorf("blend attribution %q, want its own, %q", got, "Mine")
	}
}

func TestCheckFiles(t *testing.T) {
	dir := t.TempDir()

	empty := filepath.Join(dir, "empty")
	if err := os.MkdirAll(filepath.Join(empty, "data"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(empty, "data", "readme.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(dir, "file.tif")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	sheets := filepath.Join(dir, "sheets")
	if err := os.MkdirAll(filepath.Join(sheets, "data"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(sheets, "data", "SD08.tiff"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, folder string
		want         string // in the error, or "" for none
	}{
		{"missing folder", filepath.Join(dir, "missing"), "no such file"},
		{"no GeoTIFFs", empty, "holds no GeoTIFF"},
		{"a file, not a folder", file, "not a folder"},
		{"sheets in a subfolder", sheets, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckFiles([]Def{{ID: idDistrictRaster, Kind: Raster, Folder: tt.folder}})

			if tt.want == "" {
				if err != nil {
					t.Fatalf("CheckFiles: %v", err)
				}

				return
			}

			if err == nil {
				t.Fatal("CheckFiles passed")
			}

			for _, w := range []string{`"district-raster"`, tt.folder, tt.want} {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("error %v, want ErrInvalid", err)
	}
}

func TestLayersOnlyForOverlays(t *testing.T) {
	withLayers := `[` + strings.Replace(riversJSON, `"version"`, `"layers": ["watercourse_link"], "version"`, 1) + `]`
	if _, err := Parse(strings.NewReader(withLayers)); err != nil {
		t.Errorf("an overlay listing its layers: %v", err)
	}

	for name, config := range map[string]string{
		"the district basemap": strings.Replace(basemapJSON, `"version"`, `"layers": ["road"], "version"`, 1),
		"raster-250k":          strings.Replace(rasterJSON, `"version"`, `"layers": ["x"], "version"`, 1),
	} {
		_, err := Parse(strings.NewReader(`[` + config + `]`))
		if err == nil || !strings.Contains(err.Error(), "layers is not used") {
			t.Errorf("%s with layers: %v, want layers refused", name, err)
		}
	}
}
