package sources

import (
	"errors"
	"fmt"
	"image"

	"go-uk-maps/webtile"
)

var (
	// ErrUnknownSource is returned for a source id that is not configured.
	ErrUnknownSource = errors.New("unknown map source")

	// ErrZoomNotServed is returned for a blend's tile at a zoom none of its
	// parts serves.
	ErrZoomNotServed = errors.New("zoom not served")
)

// DrawFunc draws one Web Mercator tile of a source.
type DrawFunc func(t webtile.Tile) (*image.RGBA, error)

// Builder makes the drawing function for a source. The tile server supplies
// it, since drawing needs the database and the label store.
type Builder func(d Def) (DrawFunc, error)

// Registry is the configured sources, in menu order, ready to draw.
type Registry struct {
	defs  []Def
	index map[string]int
	draw  []DrawFunc
}

// NewRegistry builds each source with build, except blends, which draw with
// their parts. The sources must have been checked, as Parse and Default's are.
func NewRegistry(defs []Def, build Builder) (*Registry, error) {
	r := &Registry{
		defs:  defs,
		index: make(map[string]int, len(defs)),
		draw:  make([]DrawFunc, len(defs)),
	}

	for i, d := range defs {
		r.index[d.ID] = i

		if d.Kind == Blend {
			continue
		}

		fn, err := build(d)
		if err != nil {
			return nil, fmt.Errorf("source %q: %w", d.ID, err)
		}

		r.draw[i] = fn
	}

	return r, nil
}

// Def is the configuration of source id.
func (r *Registry) Def(id string) (Def, bool) {
	i, ok := r.index[id]
	if !ok {
		return Def{}, false
	}

	return r.defs[i], true
}

// Resolve is the source that serves source id's tiles at zoom z: the source
// itself, or for a blend the part given that zoom. It is false for an unknown
// source and for a zoom the source does not serve, such as a gap between a
// blend's parts.
func (r *Registry) Resolve(id string, z int) (Def, bool) {
	i, ok := r.index[id]
	if !ok {
		return Def{}, false
	}

	d := r.defs[i]
	if d.Kind != Blend {
		return d, d.Zoom != nil && d.Zoom.Has(z)
	}

	for _, p := range d.Parts {
		if p.Zoom.Has(z) {
			return r.defs[r.index[p.Source]], true
		}
	}

	return Def{}, false
}

// Draw draws tile t of source id. A blend's tile is its part's tile for that
// zoom.
func (r *Registry) Draw(id string, t webtile.Tile) (*image.RGBA, error) {
	i, ok := r.index[id]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, id)
	}

	if r.defs[i].Kind == Blend {
		part, ok := r.Resolve(id, t.Z)
		if !ok {
			return nil, fmt.Errorf("%w: %q at zoom %d", ErrZoomNotServed, id, t.Z)
		}

		i = r.index[part.ID]
	}

	return r.draw[i](t)
}

// Entry is what clients are told about a source: no file paths, database names
// or other server-side settings.
type Entry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Role        Role   `json:"role"`
	MinZoom     int    `json:"minZoom"`
	MaxZoom     int    `json:"maxZoom"`
	Attribution string `json:"attribution"`
	Version     int    `json:"version"`
}

// Catalogue lists every source for clients, in menu order.
func (r *Registry) Catalogue() []Entry {
	entries := make([]Entry, 0, len(r.defs))

	for _, d := range r.defs {
		e := Entry{
			ID:          d.ID,
			Name:        d.Name,
			Role:        d.Role,
			Attribution: d.Attribution,
			Version:     d.Version,
		}

		if d.Zoom != nil {
			e.MinZoom, e.MaxZoom = d.Zoom.Min, d.Zoom.Max
		}

		entries = append(entries, e)
	}

	return entries
}
