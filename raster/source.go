package raster

import (
	"image"
	"math"

	"go-uk-maps/webtile"
)

// Source draws Web Mercator tiles from a raster product's sheets.
type Source struct {
	index *Index
	cache *Cache

	// the sheets are drawn this far east and north of where their tags put
	// them, in metres
	offsetEast, offsetNorth float64
}

// NewSource draws the indexed sheets, decoded through cache, moved east and
// north by the offset given, in metres.
func NewSource(index *Index, cache *Cache, offsetEast, offsetNorth float64) *Source {
	return &Source{index: index, cache: cache, offsetEast: offsetEast, offsetNorth: offsetNorth}
}

// Draw draws a tile. Each tile pixel blends the four raster pixels around its
// centre, from the overview level whose pixels are the largest no bigger than
// the tile's; pixels with no sheet are transparent.
func (s *Source) Draw(tile webtile.Tile) (*image.RGBA, error) {
	plan := webtile.NewPlan(tile)
	size := tile.Pixels()
	out := image.NewRGBA(image.Rect(0, 0, size, size))

	level := s.level(plan, size)
	step := 1 << level
	pixelSize := s.index.pixelSize * float64(step)

	f := fetcher{s: s, level: level, step: step, levels: map[int]Level{}}

	for py := range size {
		for px := range size {
			e, n := plan.Ground(float64(px)+0.5, float64(py)+0.5)
			e -= s.offsetEast
			n -= s.offsetNorth

			// raster pixel (i, j)'s centre is at ((i+0.5), (j+0.5)) pixels
			fx, fy := e/pixelSize-0.5, n/pixelSize-0.5
			i, j := int(math.Floor(fx)), int(math.Floor(fy))
			tx, ty := fx-float64(i), fy-float64(j)

			sw, err := f.at(i, j)
			if err != nil {
				return nil, err
			}

			se, err := f.at(i+1, j)
			if err != nil {
				return nil, err
			}

			nw, err := f.at(i, j+1)
			if err != nil {
				return nil, err
			}

			ne, err := f.at(i+1, j+1)
			if err != nil {
				return nil, err
			}

			o := out.PixOffset(px, py)
			for k := range 4 {
				south := float64(sw[k])*(1-tx) + float64(se[k])*tx
				north := float64(nw[k])*(1-tx) + float64(ne[k])*tx
				out.Pix[o+k] = uint8(math.Round(south*(1-ty) + north*ty))
			}
		}
	}

	return out, nil
}

// level is the overview level to draw a tile from: the deepest whose pixels
// are no bigger on the ground than the tile's, at the tile's centre.
func (s *Source) level(plan webtile.Plan, size int) int {
	c := float64(size) / 2
	e0, n0 := plan.Ground(c, c)
	e1, n1 := plan.Ground(c+1, c)
	tilePixel := math.Hypot(e1-e0, n1-n0)

	level := 0
	for level < s.index.levels && s.index.pixelSize*float64(int(1)<<(level+1)) <= tilePixel {
		level++
	}

	return level
}

// fetcher reads pixels at one overview level for one tile, keeping the
// levels of the sheets it has used.
type fetcher struct {
	s      *Source
	level  int
	step   int
	levels map[int]Level // by sheet
}

// at is overview pixel (i, j)'s colour, transparent if no sheet holds it.
func (f *fetcher) at(i, j int) ([4]uint8, error) {
	k := f.s.index.Lookup(i*f.step, j*f.step)
	if k < 0 {
		return [4]uint8{}, nil
	}

	l, ok := f.levels[k]
	if !ok {
		d, err := f.s.cache.Get(f.s.index.sheets[k].Path)
		if err != nil {
			return [4]uint8{}, err
		}

		l = d.Level(f.level)
		f.levels[k] = l
	}

	sh := &f.s.index.sheets[k]

	return l.At(i-sh.minI/f.step, sh.maxJ/f.step-1-j), nil
}
