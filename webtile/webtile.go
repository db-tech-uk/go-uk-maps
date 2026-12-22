// Package webtile draws Web Mercator tiles, the z/x/y tiles that web maps
// (Leaflet, OpenLayers, pigeon-maps, ...) ask for.
//
// Our map data is in British National Grid, and the tile server draws upright
// National Grid squares. A web map tile is a square in Web Mercator, which is
// slightly rotated against the National Grid (0.24 degrees at Bury, more
// further from 2 degrees West), so drawing each web tile as a National Grid
// square leaves a step of about a pixel wherever text or a line crosses a tile
// edge. Instead, each tile is drawn in National Grid over the ground it covers
// and then resampled into the tile, each tile pixel taken from its own place on
// the ground. Neighbouring tiles then meet exactly.
package webtile

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/db-tech-uk/go-nationalgrid"
)

const (
	// Size is the width and height of a tile in pixels, @2x tiles have twice as many.
	Size = 256

	// MinZoom and MaxZoom are the web map zoom levels the District renderer
	// draws. Their render zooms must be within the tile server's zoom limits
	// (types.MinZoom and types.MaxZoom) at 1x and @2x. Other sources set their
	// own zooms, up to MaxWebZoom.
	MinZoom = 12
	MaxZoom = 17

	// MaxWebZoom is the deepest zoom a tile URL may ask for, the deepest web
	// maps commonly use.
	MaxWebZoom = 22

	// earthCircumference is the Web Mercator sphere's equator in metres.
	earthCircumference = 40075016.686

	// referenceLatitude is where tiles are drawn at true scale (the middle of
	// Great Britain); see RenderZoom.
	referenceLatitude = 54.0

	// gridStep is the spacing, in tile pixels, of the points converted exactly
	// from latitude and longitude to the National Grid. Pixels in between are
	// interpolated; the projections are smooth enough that the error is a few
	// thousandths of a pixel.
	gridStep = 16

	// sourcePadding is the extra pixels drawn around the ground a tile covers,
	// so every tile pixel has source pixels on all sides to sample from.
	sourcePadding = 2
)

var errBadTile = errors.New("tile must be /{z}/{x}/{y}.png or /{z}/{x}/{y}@2x.png")

// Tile is a Web Mercator tile: zoom level Z, column X, row Y, and Scale pixels
// per tile pixel (1, or 2 for @2x).
type Tile struct {
	Z, X, Y int
	Scale   int
}

// Parse reads a tile from the parts of a /{z}/{x}/{y}.png path, where y ends
// in .png or @2x.png, and checks it is on the map. Whether a source serves its
// zoom is for the source to say.
func Parse(z, x, y string) (Tile, error) {
	t := Tile{Scale: 1}

	switch {
	case strings.HasSuffix(y, "@2x.png"):
		t.Scale = 2
		y = strings.TrimSuffix(y, "@2x.png")
	case strings.HasSuffix(y, ".png"):
		y = strings.TrimSuffix(y, ".png")
	default:
		return t, errBadTile
	}

	var err error
	if t.Z, err = strconv.Atoi(z); err != nil {
		return t, errBadTile
	}
	if t.X, err = strconv.Atoi(x); err != nil {
		return t, errBadTile
	}
	if t.Y, err = strconv.Atoi(y); err != nil {
		return t, errBadTile
	}

	return t, t.Validate()
}

// Validate checks the tile is on the map, at a zoom from 0 to MaxWebZoom.
func (t Tile) Validate() error {
	if t.Z < 0 || t.Z > MaxWebZoom {
		return fmt.Errorf("zoom must be between 0 and %d", MaxWebZoom)
	}

	n := 1 << t.Z
	if t.X < 0 || t.X >= n || t.Y < 0 || t.Y >= n {
		return fmt.Errorf("x and y must be between 0 and %d at zoom %d", n-1, t.Z)
	}

	if t.Scale != 1 && t.Scale != 2 {
		return errBadTile
	}

	return nil
}

// Pixels is the width and height of the tile image.
func (t Tile) Pixels() int {
	return Size * t.Scale
}

// RenderZoom is the tile server zoom (10 / metres per pixel) the tile is drawn
// at: Web Mercator's scale at referenceLatitude for zoom level Z.
//
// It depends on Z alone, never on where the tile is: labels are laid out in
// pixels, so neighbouring tiles only place them alike if they are drawn at the
// same zoom. Web Mercator's own scale changes with latitude, so the map comes
// out about 10% larger in the far north and smaller in the far south.
func (t Tile) RenderZoom() float64 {
	metresPerPixel := earthCircumference * math.Cos(referenceLatitude*math.Pi/180) /
		(Size * math.Exp2(float64(t.Z)))

	return 10 / metresPerPixel * float64(t.Scale)
}

// lonLat is the longitude and latitude of a point given in tile pixels.
func (t Tile) lonLat(px, py float64) (float64, float64) {
	world := float64(t.Pixels()) * math.Exp2(float64(t.Z))
	x := (float64(t.X*t.Pixels()) + px) / world
	y := (float64(t.Y*t.Pixels()) + py) / world

	lon := x*360 - 180
	lat := math.Atan(math.Sinh(math.Pi*(1-2*y))) * 180 / math.Pi

	return lon, lat
}

// toNationalGrid converts longitude and latitude (WGS84) to eastings and
// northings, as the tile server does for its WGS84 tile requests.
func toNationalGrid(lon, lat float64) (float64, float64) {
	l := nationalgrid.Location{
		Type:   nationalgrid.WGS84.String(),
		LatLon: nationalgrid.LatLon{Lat: lat, Lon: lon},
	}.ToOSGB36()

	return l.LatLon.Lat, l.LatLon.Lon
}

// Plan is how a tile is drawn: the National Grid image to draw, and where each
// tile pixel is in it.
type Plan struct {
	Tile Tile

	// The source image: its top-left corner in the National Grid, its size in
	// pixels, and the ground size of a pixel. The corner is a whole number of
	// pixels from the National Grid origin, so every tile's source image has
	// its pixels in the same places on the ground and draws shared features
	// pixel for pixel alike.
	West, North    float64
	Width, Height  int
	MetresPerPixel float64

	// east and north of the grid points, every gridStep tile pixels
	east, north [][]float64
}

// NewPlan works out the source image for a tile.
func NewPlan(t Tile) Plan {
	p := Plan{Tile: t, MetresPerPixel: 10 / t.RenderZoom()}

	nodes := t.Pixels()/gridStep + 1
	p.east = make([][]float64, nodes)
	p.north = make([][]float64, nodes)

	minE, minN := math.Inf(1), math.Inf(1)
	maxE, maxN := math.Inf(-1), math.Inf(-1)

	for j := range nodes {
		p.east[j] = make([]float64, nodes)
		p.north[j] = make([]float64, nodes)

		for i := range nodes {
			e, n := toNationalGrid(t.lonLat(float64(i*gridStep), float64(j*gridStep)))
			p.east[j][i], p.north[j][i] = e, n

			minE, maxE = math.Min(minE, e), math.Max(maxE, e)
			minN, maxN = math.Min(minN, n), math.Max(maxN, n)
		}
	}

	m := p.MetresPerPixel
	west := math.Floor(minE/m) - sourcePadding
	east := math.Ceil(maxE/m) + sourcePadding
	south := math.Floor(minN/m) - sourcePadding
	north := math.Ceil(maxN/m) + sourcePadding

	p.West, p.North = west*m, north*m
	p.Width, p.Height = int(east-west), int(north-south)

	return p
}

// Centre is the middle of the source image, in eastings and northings.
func (p Plan) Centre() (float64, float64) {
	return p.West + float64(p.Width)*p.MetresPerPixel/2,
		p.North - float64(p.Height)*p.MetresPerPixel/2
}

// Ground is where on the ground the tile pixel position (px, py) is, in
// National Grid eastings and northings. Pixel (i, j)'s centre is at (i+0.5,
// j+0.5).
func (p Plan) Ground(px, py float64) (float64, float64) {
	gx, gy := px/gridStep, py/gridStep
	last := len(p.east) - 2
	i, j := min(max(int(gx), 0), last), min(max(int(gy), 0), last)
	fx, fy := gx-float64(i), gy-float64(j)

	lerp := func(g [][]float64) float64 {
		top := g[j][i]*(1-fx) + g[j][i+1]*fx
		bottom := g[j+1][i]*(1-fx) + g[j+1][i+1]*fx

		return top*(1-fy) + bottom*fy
	}

	return lerp(p.east), lerp(p.north)
}

// sourcePoint is where, in source image pixels, the tile pixel (px, py) is.
func (p Plan) sourcePoint(px, py float64) (float64, float64) {
	e, n := p.Ground(px, py)

	return (e - p.West) / p.MetresPerPixel, (p.North - n) / p.MetresPerPixel
}

// Resample makes the tile from the source image, which must be Width by Height
// pixels, each tile pixel blended from the four source pixels around it.
func (p Plan) Resample(src *image.RGBA) *image.RGBA {
	size := p.Tile.Pixels()
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	b := src.Bounds()

	at := func(x, y int) []uint8 {
		x = min(max(x, 0), b.Dx()-1)
		y = min(max(y, 0), b.Dy()-1)
		o := src.PixOffset(b.Min.X+x, b.Min.Y+y)

		return src.Pix[o : o+4]
	}

	for py := range size {
		for px := range size {
			// tile pixel centre, in source pixels; source pixel k covers k to k+1
			sx, sy := p.sourcePoint(float64(px)+0.5, float64(py)+0.5)
			sx, sy = sx-0.5, sy-0.5

			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			fx, fy := sx-float64(x0), sy-float64(y0)

			c00, c10 := at(x0, y0), at(x0+1, y0)
			c01, c11 := at(x0, y0+1), at(x0+1, y0+1)

			o := dst.PixOffset(px, py)
			for k := range 4 {
				top := float64(c00[k])*(1-fx) + float64(c10[k])*fx
				bottom := float64(c01[k])*(1-fx) + float64(c11[k])*fx
				dst.Pix[o+k] = uint8(math.Round(top*(1-fy) + bottom*fy))
			}
		}
	}

	return dst
}
