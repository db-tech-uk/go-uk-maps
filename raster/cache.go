package raster

import (
	"container/list"
	"image"
	"image/draw"
	"sync"
)

// Cache keeps decoded sheets within a memory limit, forgetting the least
// recently used first. Sheets asked for by several requests at once are
// decoded once.
type Cache struct {
	limit  int64
	decode func(path string) (image.Image, error)

	mu      sync.Mutex
	used    int64
	order   *list.List // of *Decoded, the most recently used first
	entries map[string]*list.Element
	loading map[string]*loadCall
}

type loadCall struct {
	done chan struct{}
	d    *Decoded
	err  error
}

// NewCache makes a cache holding up to limit bytes of decoded sheets. It
// always keeps the sheet used last, however big.
func NewCache(limit int64) *Cache {
	return newCache(limit, decodeFile)
}

func newCache(limit int64, decode func(string) (image.Image, error)) *Cache {
	return &Cache{
		limit:   limit,
		decode:  decode,
		order:   list.New(),
		entries: map[string]*list.Element{},
		loading: map[string]*loadCall{},
	}
}

// Get is the decoded sheet at path, decoding it if it is not held.
func (c *Cache) Get(path string) (*Decoded, error) {
	c.mu.Lock()

	if el, ok := c.entries[path]; ok {
		c.order.MoveToFront(el)
		c.mu.Unlock()

		return entryValue(el), nil
	}

	if call, ok := c.loading[path]; ok {
		c.mu.Unlock()
		<-call.done

		return call.d, call.err
	}

	call := &loadCall{done: make(chan struct{})}
	c.loading[path] = call
	c.mu.Unlock()

	img, err := c.decode(path)

	var d *Decoded
	if err == nil {
		d = newDecoded(c, path, img)
	}

	c.mu.Lock()
	delete(c.loading, path)

	if err == nil {
		c.entries[path] = c.order.PushFront(d)
		c.used += d.bytes
		c.evict()
	}

	c.mu.Unlock()

	call.d, call.err = d, err
	close(call.done)

	return d, err
}

func entryValue(el *list.Element) *Decoded {
	d, _ := el.Value.(*Decoded)

	return d
}

// evict forgets the least recently used sheets until the cache is within its
// limit, keeping at least the most recent. c.mu must be held.
func (c *Cache) evict() {
	for c.used > c.limit && c.order.Len() > 1 {
		el := c.order.Back()
		d := entryValue(el)

		c.order.Remove(el)
		delete(c.entries, d.path)
		c.used -= d.bytes
		d.evicted = true
	}
}

// grow counts n more bytes held by sheet d, as when an overview is built.
func (c *Cache) grow(d *Decoded, n int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	d.bytes += n
	if !d.evicted {
		c.used += n
		c.evict()
	}
}

// Used is the bytes of decoded sheets held.
func (c *Cache) Used() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.used
}

// Holds says whether the sheet at path is held, decoded.
func (c *Cache) Holds(path string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, ok := c.entries[path]

	return ok
}

// Decoded is a decoded sheet and its overviews.
type Decoded struct {
	cache *Cache
	path  string

	// bytes and evicted are guarded by cache.mu.
	bytes   int64
	evicted bool

	mu     sync.Mutex
	levels []Level // levels[k] is half the size of levels[k-1]; built on use
}

func newDecoded(c *Cache, path string, img image.Image) *Decoded {
	var base Level

	switch m := img.(type) {
	case *image.Paletted:
		base = Level{W: m.Rect.Dx(), H: m.Rect.Dy(), pal: m, lut: paletteTable(m)}
	case *image.RGBA:
		base = Level{W: m.Rect.Dx(), H: m.Rect.Dy(), rgba: m}
	default:
		rgba := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		base = Level{W: rgba.Rect.Dx(), H: rgba.Rect.Dy(), rgba: rgba}
	}

	return &Decoded{cache: c, path: path, bytes: base.bytes(), levels: []Level{base}}
}

// Level is overview level k of the sheet, its pixels 2^k sheet pixels
// across, building it and the levels before it if need be.
func (d *Decoded) Level(k int) Level {
	d.mu.Lock()
	defer d.mu.Unlock()

	for len(d.levels) <= k {
		next := halve(d.levels[len(d.levels)-1])
		d.levels = append(d.levels, next)
		d.cache.grow(d, next.bytes())
	}

	return d.levels[k]
}

// Level is one overview level of a sheet.
type Level struct {
	W, H int

	// the pixels: palette indices and their colours, or colours
	pal  *image.Paletted
	lut  *[256][4]uint8
	rgba *image.RGBA
}

// At is pixel (x, y)'s colour, premultiplied by its alpha, as image.RGBA
// holds it. x and y must be within the level.
func (l Level) At(x, y int) [4]uint8 {
	if l.pal != nil {
		return l.lut[l.pal.Pix[y*l.pal.Stride+x]]
	}

	o := y*l.rgba.Stride + x*4

	return [4]uint8(l.rgba.Pix[o : o+4])
}

func (l Level) bytes() int64 {
	if l.pal != nil {
		return int64(len(l.pal.Pix)) + int64(len(l.lut)*4)
	}

	return int64(len(l.rgba.Pix))
}

// paletteTable is a palette's colours, premultiplied; indices beyond the
// palette are transparent.
func paletteTable(m *image.Paletted) *[256][4]uint8 {
	var lut [256][4]uint8

	for i := range min(len(m.Palette), len(lut)) {
		r, g, b, a := m.Palette[i].RGBA()
		lut[i] = [4]uint8{byte8(r >> 8), byte8(g >> 8), byte8(b >> 8), byte8(a >> 8)}
	}

	return &lut
}

// halve is the level below l: each pixel the average of the 2 by 2 pixels it
// covers (fewer at an odd edge).
func halve(l Level) Level {
	w, h := (l.W+1)/2, (l.H+1)/2
	out := image.NewRGBA(image.Rect(0, 0, w, h))

	for y := range h {
		for x := range w {
			var sum [4]int

			n := 0

			for dy := range 2 {
				for dx := range 2 {
					sx, sy := 2*x+dx, 2*y+dy
					if sx >= l.W || sy >= l.H {
						continue
					}

					p := l.At(sx, sy)
					for k := range 4 {
						sum[k] += int(p[k])
					}
					n++
				}
			}

			o := y*out.Stride + x*4
			for k := range 4 {
				out.Pix[o+k] = byte8(uint32((sum[k] + n/2) / n)) //nolint:gosec // an average of bytes, 0 to 255
			}
		}
	}

	return Level{W: w, H: h, rgba: out}
}

// byte8 is v, which must be 0 to 255, as a byte: colour channels scaled or
// averaged from bytes.
func byte8(v uint32) uint8 {
	return uint8(min(v, 0xff))
}
