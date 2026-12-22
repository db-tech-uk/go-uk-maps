// Package sources holds the map sources the tile server offers: basemaps and
// overlays, each drawn from the database (vector), from OS GeoTIFF sheets
// (raster) or from other basemaps by zoom (blend). They are read from a JSON
// file named at startup (see Load) or, without one, are the District map alone
// (see Default).
package sources

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go-uk-maps/webtile"
)

// Role is what a source is to a viewer: one basemap is shown at a time, and
// any number of overlays over it.
type Role string

const (
	Basemap Role = "basemap"
	Overlay Role = "overlay"
)

// Kind is how a source is drawn.
type Kind string

const (
	// Vector sources are drawn from a product's layers in the database.
	Vector Kind = "vector"
	// Raster sources are drawn from a folder of OS GeoTIFF sheets.
	Raster Kind = "raster"
	// Blend sources take each zoom from one of a list of other basemaps.
	Blend Kind = "blend"
)

// The vector products the tile server can draw.
const (
	ProductDistrict     = "district"
	ProductBoundaryLine = "boundaryline"
	ProductOpenRivers   = "openrivers"
)

var products = []string{ProductDistrict, ProductBoundaryLine, ProductOpenRivers}

// DefaultID is the id of the District map's source, the one served without a
// configuration file.
const DefaultID = "district"

// MaxZoom is the highest zoom a source may be configured for, the deepest a
// tile URL may ask for.
const MaxZoom = webtile.MaxWebZoom

// OSAttribution is the credit OS OpenData asks for.
const OSAttribution = "Contains OS data © Crown copyright and database right 2026"

// ErrInvalid is wrapped by every error in a source configuration.
var ErrInvalid = errors.New("invalid map sources")

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ZoomRange is the web map zooms a source serves, from Min to Max inclusive.
// In JSON it is a pair, [min, max].
type ZoomRange struct {
	Min, Max int
}

// Has says whether the range includes zoom z.
func (r ZoomRange) Has(z int) bool {
	return z >= r.Min && z <= r.Max
}

func (r ZoomRange) String() string {
	return fmt.Sprintf("%d to %d", r.Min, r.Max)
}

// MarshalJSON writes the range as [min, max].
func (r ZoomRange) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]int{r.Min, r.Max})
}

// UnmarshalJSON reads the range from [min, max].
func (r *ZoomRange) UnmarshalJSON(b []byte) error {
	var pair []int
	if err := json.Unmarshal(b, &pair); err != nil {
		return err
	}

	if len(pair) != 2 {
		return fmt.Errorf("zoom is [min, max], not %s", b)
	}

	r.Min, r.Max = pair[0], pair[1]

	return nil
}

// Offset moves a raster source's sheets, in metres, to correct a product drawn
// out of position.
type Offset struct {
	East  float64 `json:"east"`
	North float64 `json:"north"`
}

// Part is one source in a blend and the zooms it serves there.
type Part struct {
	Source string     `json:"source"`
	Zoom   *ZoomRange `json:"zoom"`
}

// Def is one source as configured.
type Def struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
	Kind Kind   `json:"kind"`

	// Zoom is set in the configuration for vector and raster sources, and
	// worked out from the parts for a blend.
	Zoom *ZoomRange `json:"zoom,omitempty"`

	// Version names how the source looks: change it whenever its tiles
	// change, so viewers stop reusing tiles drawn before.
	Version int `json:"version"`

	// Attribution is the credit shown with the source. A blend without one
	// credits its parts.
	Attribution string `json:"attribution,omitempty"`

	// Product is the vector product to draw, one of the Product constants.
	Product string `json:"product,omitempty"`

	// Folder holds a raster source's GeoTIFF sheets, searched recursively.
	Folder string `json:"folder,omitempty"`

	// Offset corrects a raster source's position.
	Offset *Offset `json:"offset,omitempty"`

	// Parts are a blend's sources, each with the zooms it serves.
	Parts []Part `json:"parts,omitempty"`

	// Layers are the layers a vector overlay draws, such as "county"; with
	// none listed, its product's default layers.
	Layers []string `json:"layers,omitempty"`
}

// Default is the source served without a configuration file: the District
// map, at the zooms and version it had before sources existed.
func Default() []Def {
	return []Def{{
		ID:          DefaultID,
		Name:        "OS VectorMap District",
		Role:        Basemap,
		Kind:        Vector,
		Zoom:        &ZoomRange{Min: webtile.MinZoom, Max: webtile.MaxZoom},
		Version:     19, // the viewer's tile version when sources were added
		Attribution: OSAttribution,
		Product:     ProductDistrict,
	}}
}

// Load reads and checks a source configuration file: its contents (see Parse)
// and the files it names (see CheckFiles).
func Load(path string) ([]Def, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	defs, err := Parse(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}

	if err := CheckFiles(defs); err != nil {
		return nil, err
	}

	return defs, nil
}

// Parse reads a source configuration, a JSON list of sources in menu order,
// and checks it, reporting every problem found. It fills in each blend's zoom
// range and, when not given, its attribution.
func Parse(r io.Reader) ([]Def, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()

	var defs []Def
	if err := dec.Decode(&defs); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	if err := validate(defs); err != nil {
		return nil, err
	}

	fillBlends(defs)

	return defs, nil
}

// CheckFiles checks that each raster source's folder holds GeoTIFF sheets.
func CheckFiles(defs []Def) error {
	var errs []error

	for _, d := range defs {
		if d.Kind != Raster {
			continue
		}

		if err := hasGeoTIFFs(d.Folder); err != nil {
			errs = append(errs, invalid(d.ID, "folder %s: %v", d.Folder, err))
		}
	}

	return errors.Join(errs...)
}

var (
	errNoGeoTIFFs = errors.New("holds no GeoTIFF files (.tif or .tiff)")
	errNotFolder  = errors.New("not a folder")
)

// errFound stops the folder walk at the first GeoTIFF.
var errFound = errors.New("found")

func hasGeoTIFFs(folder string) error {
	info, err := os.Stat(folder)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return errNotFolder
	}

	err = filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		ext := strings.ToLower(filepath.Ext(path))
		if !e.IsDir() && (ext == ".tif" || ext == ".tiff") {
			return errFound
		}

		return nil
	})

	switch {
	case errors.Is(err, errFound):
		return nil
	case err != nil:
		return err
	default:
		return errNoGeoTIFFs
	}
}

func invalid(id, format string, args ...any) error {
	return fmt.Errorf("%w: source %q: %s", ErrInvalid, id, fmt.Sprintf(format, args...))
}

// validate checks the configuration, returning every problem found.
func validate(defs []Def) error {
	var errs []error

	if len(defs) == 0 {
		return fmt.Errorf("%w: no sources listed", ErrInvalid)
	}

	byID := make(map[string]Def, len(defs))

	for _, d := range defs {
		if _, dup := byID[d.ID]; dup {
			errs = append(errs, invalid(d.ID, "duplicate id"))

			continue
		}

		byID[d.ID] = d

		errs = append(errs, validateDef(d)...)
	}

	for _, d := range defs {
		if d.Kind == Blend {
			errs = append(errs, validateParts(d, byID)...)
		}
	}

	return errors.Join(errs...)
}

// validateDef checks what can be checked of a source on its own.
func validateDef(d Def) []error {
	var errs []error

	bad := func(format string, args ...any) {
		errs = append(errs, invalid(d.ID, format, args...))
	}

	if !idPattern.MatchString(d.ID) {
		bad("id must be lowercase letters, digits and hyphens, starting with a letter")
	}

	if strings.TrimSpace(d.Name) == "" {
		bad("name is missing")
	}

	if d.Role != Basemap && d.Role != Overlay {
		bad("role must be %q or %q, not %q", Basemap, Overlay, d.Role)
	}

	if d.Version < 1 {
		bad("version must be 1 or more")
	}

	switch d.Kind {
	case Vector:
		checkZoom(d.Zoom, bad)

		switch {
		case d.Product == "":
			bad("product is missing")
		case !slices.Contains(products, d.Product):
			bad("product %q is not one of %s", d.Product, strings.Join(products, ", "))
		case d.Product == ProductDistrict && d.Role != Basemap:
			bad("the district product is a basemap")
		}

		notFor(d, "layers", d.Product == ProductDistrict && d.Layers != nil, bad)

		notFor(d, "folder", d.Folder != "", bad)
		notFor(d, "offset", d.Offset != nil, bad)
		notFor(d, "parts", d.Parts != nil, bad)

	case Raster:
		checkZoom(d.Zoom, bad)

		if d.Folder == "" {
			bad("folder is missing")
		}

		notFor(d, "product", d.Product != "", bad)
		notFor(d, "parts", d.Parts != nil, bad)
		notFor(d, "layers", d.Layers != nil, bad)

	case Blend:
		if d.Role != Basemap {
			bad("a blend is a basemap")
		}

		if len(d.Parts) == 0 {
			bad("parts are missing")
		}

		if d.Zoom != nil {
			bad("a blend's zoom comes from its parts, so is not set")
		}

		notFor(d, "product", d.Product != "", bad)
		notFor(d, "folder", d.Folder != "", bad)
		notFor(d, "offset", d.Offset != nil, bad)
		notFor(d, "layers", d.Layers != nil, bad)

	default:
		bad("kind must be %q, %q or %q, not %q", Vector, Raster, Blend, d.Kind)
	}

	if d.Kind != Blend && strings.TrimSpace(d.Attribution) == "" {
		bad("attribution is missing")
	}

	return errs
}

func checkZoom(z *ZoomRange, bad func(string, ...any)) {
	switch {
	case z == nil:
		bad("zoom is missing")
	case z.Min < 0 || z.Max > MaxZoom || z.Min > z.Max:
		bad("zoom %s must run upwards within 0 to %d", z, MaxZoom)
	}
}

func notFor(d Def, field string, set bool, bad func(string, ...any)) {
	if set {
		bad("%s is not used by a %s source", field, d.Kind)
	}
}

// validateParts checks a blend's parts against the sources they name.
func validateParts(d Def, byID map[string]Def) []error {
	var errs []error

	bad := func(format string, args ...any) {
		errs = append(errs, invalid(d.ID, format, args...))
	}

	ranges := make([]ZoomRange, 0, len(d.Parts))

	for _, p := range d.Parts {
		src, ok := byID[p.Source]

		switch {
		case !ok:
			bad("part %q is not a configured source", p.Source)

			continue
		case src.Role != Basemap:
			bad("part %q is an overlay; a blend is made of basemaps", p.Source)

			continue
		case src.Kind == Blend:
			bad("part %q is itself a blend", p.Source)

			continue
		case p.Zoom == nil:
			bad("part %q has no zoom", p.Source)

			continue
		case p.Zoom.Min > p.Zoom.Max:
			bad("part %q zoom %s must run upwards", p.Source, p.Zoom)

			continue
		case src.Zoom != nil && (!src.Zoom.Has(p.Zoom.Min) || !src.Zoom.Has(p.Zoom.Max)):
			bad("part %q is given zooms %s but serves %s", p.Source, p.Zoom, src.Zoom)
		}

		ranges = append(ranges, *p.Zoom)
	}

	sort.Slice(ranges, func(i, j int) bool { return ranges[i].Min < ranges[j].Min })

	for i := 1; i < len(ranges); i++ {
		if ranges[i].Min <= ranges[i-1].Max {
			bad("parts overlap at zoom %d", ranges[i].Min)
		}
	}

	return errs
}

// fillBlends sets each blend's zoom range to span its parts and, when it has
// no attribution, credits its parts.
func fillBlends(defs []Def) {
	byID := make(map[string]Def, len(defs))
	for _, d := range defs {
		byID[d.ID] = d
	}

	for i, d := range defs {
		if d.Kind != Blend {
			continue
		}

		span := ZoomRange{Min: MaxZoom, Max: 0}

		var credits []string

		for _, p := range d.Parts {
			span.Min = min(span.Min, p.Zoom.Min)
			span.Max = max(span.Max, p.Zoom.Max)

			if c := byID[p.Source].Attribution; !slices.Contains(credits, c) {
				credits = append(credits, c)
			}
		}

		defs[i].Zoom = &span

		if strings.TrimSpace(d.Attribution) == "" {
			defs[i].Attribution = strings.Join(credits, "; ")
		}
	}
}
