// Package sources holds the map sources the tile server offers: basemaps and
// overlays, each drawn from a product in the database. They are read from a
// JSON file named at startup (see Load) or, without one, are the District map
// alone (see Default).
package sources

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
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

// Vector sources are drawn from a product's layers in the database, the only
// kind so far.
const Vector Kind = "vector"

// The vector products the tile server can draw.
const (
	ProductDistrict     = "district"
	ProductBoundaryLine = "boundaryline"
	ProductOpenRivers   = "openrivers"
	ProductOpenMapLocal = "openmaplocal"
	ProductZoomstack    = "zoomstack"
)

var products = []string{ProductZoomstack, ProductDistrict, ProductOpenMapLocal, ProductBoundaryLine, ProductOpenRivers}

// basemapProducts are drawn whole, by the District renderer or Zoomstack's:
// always a basemap, never with a list of layers.
var basemapProducts = []string{ProductDistrict, ProductOpenMapLocal, ProductZoomstack}

// productZooms are the zooms a product can be drawn at, for products drawn
// at fewer than every zoom a source may name.
var productZooms = map[string]ZoomRange{
	ProductZoomstack: {5, 17},
}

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

// Def is one source as configured.
type Def struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
	Kind Kind   `json:"kind"`

	// Zoom is the web zooms the source serves.
	Zoom *ZoomRange `json:"zoom,omitempty"`

	// Version names how the source looks: change it whenever its tiles
	// change, so viewers stop reusing tiles drawn before.
	Version int `json:"version"`

	// Attribution is the credit shown with the source.
	Attribution string `json:"attribution,omitempty"`

	// Product is the vector product to draw, one of the Product constants.
	Product string `json:"product,omitempty"`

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

// Load reads and checks a source configuration file (see Parse).
func Load(path string) ([]Def, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	return Parse(bytes.NewReader(b))
}

// Parse reads a source configuration, a JSON list of sources in menu order,
// and checks it, reporting every problem found.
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

	return defs, nil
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

	if d.Kind != Vector {
		bad("kind must be %q, not %q", Vector, d.Kind)
	}

	checkZoom(d.Zoom, bad)

	switch {
	case d.Product == "":
		bad("product is missing")
	case !slices.Contains(products, d.Product):
		bad("product %q is not one of %s", d.Product, strings.Join(products, ", "))
	case slices.Contains(basemapProducts, d.Product) && d.Role != Basemap:
		bad("the %s product is a basemap", d.Product)
	}

	if slices.Contains(basemapProducts, d.Product) && d.Layers != nil {
		bad("layers is not used by the %s product", d.Product)
	}

	if can, ok := productZooms[d.Product]; ok && d.Zoom != nil && (d.Zoom.Min < can.Min || d.Zoom.Max > can.Max) {
		bad("zoom %s is beyond the %s product's %s", d.Zoom, d.Product, can)
	}

	if strings.TrimSpace(d.Attribution) == "" {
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
