package makeimage

import (
	"github.com/db-tech-uk/go-text/fonts/ttf"
	"github.com/golang/freetype/truetype"
	"github.com/llgcode/draw2d"
)

// Labels are set in Arial, as OS's VectorMap District stylesheets set them,
// in place of the Univers go-text registers for the "regular" and "bold"
// fonts the label styles name.
func init() {
	cache := draw2d.GetGlobalFontCache()

	for name, data := range map[string][]byte{"regular": ttf.Arial, "bold": ttf.ArialBold} {
		font, err := truetype.Parse(data)
		if err != nil {
			panic(err)
		}
		cache.Store(draw2d.FontData{Name: name}, font)
	}
}
