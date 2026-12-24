package zoomstack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"

	"golang.org/x/image/draw"
)

// sprites are OS's Zoomstack symbols (style/sprites*.png and .json, Open
// Government Licence v3): an image holding every symbol, and where each is.
type sprites struct {
	img   image.Image
	items map[string]spriteItem
}

type spriteItem struct {
	X, Y, Width, Height int
	PixelRatio          float64
}

func loadSprites(name string) (*sprites, error) {
	data, err := styleFiles.ReadFile("style/" + name + ".png")
	if err != nil {
		return nil, err
	}

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s.png: %w", name, err)
	}

	meta, err := styleFiles.ReadFile("style/" + name + ".json")
	if err != nil {
		return nil, err
	}

	var raw map[string]struct {
		X          int     `json:"x"`
		Y          int     `json:"y"`
		Width      int     `json:"width"`
		Height     int     `json:"height"`
		PixelRatio float64 `json:"pixelRatio"`
	}

	if err := json.Unmarshal(meta, &raw); err != nil {
		return nil, fmt.Errorf("%s.json: %w", name, err)
	}

	s := &sprites{img: img, items: map[string]spriteItem{}}
	for k, v := range raw {
		s.items[k] = spriteItem{X: v.X, Y: v.Y, Width: v.Width, Height: v.Height, PixelRatio: v.PixelRatio}
	}

	return s, nil
}

// draw draws a symbol centred at (x, y), size source pixels per CSS pixel.
// A symbol the sheet does not have is not drawn.
func (s *sprites) draw(dst draw.Image, name string, x, y, size float64) {
	it, ok := s.items[name]
	if !ok || size <= 0 {
		return
	}

	ratio := it.PixelRatio
	if ratio <= 0 {
		ratio = 1
	}

	w := float64(it.Width) / ratio * size
	h := float64(it.Height) / ratio * size
	r := image.Rect(int(x-w/2+0.5), int(y-h/2+0.5), int(x+w/2+0.5), int(y+h/2+0.5))
	src := image.Rect(it.X, it.Y, it.X+it.Width, it.Y+it.Height)

	draw.CatmullRom.Scale(dst, r, s.img, src, draw.Over, nil)
}
