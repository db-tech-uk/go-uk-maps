package zoomstack

import (
	"embed"
	"fmt"

	"github.com/golang/freetype/truetype"
)

// The fonts Road's labels are set in: Source Sans 3, Adobe's open release of
// Source Sans Pro, the font OS's Zoomstack styles name (fonts/, SIL Open Font
// License 1.1: fonts/LICENSE-OFL.md).
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

// regularFont is Road's usual face.
const regularFont = "Source Sans Pro Regular"

// fontFile is each face Road names, by its name in the stylesheet.
var fontFile = map[string]string{
	regularFont:                "fonts/SourceSans3-Regular.ttf",
	"Source Sans Pro SemiBold": "fonts/SourceSans3-Semibold.ttf",
	"Source Sans Pro Bold":     "fonts/SourceSans3-Bold.ttf",
	"Source Sans Pro Italic":   "fonts/SourceSans3-It.ttf",
}

// Fonts are the faces Road's labels are set in, by their stylesheet names.
func Fonts() (map[string]*truetype.Font, error) {
	out := make(map[string]*truetype.Font, len(fontFile))

	for name, file := range fontFile {
		data, err := fontFiles.ReadFile(file)
		if err != nil {
			return nil, err
		}

		f, err := truetype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out[name] = f
	}

	return out, nil
}
