package makeimage

import (
	"fmt"

	"github.com/db-tech-uk/go-text/fonts"
	"github.com/llgcode/draw2d"
	"github.com/llgcode/draw2d/draw2dimg"

	"go-uk-maps/makeimage/types"
)

func GetTypeFace(gc *draw2dimg.GraphicContext, l *types.ImageLayer, t types.TextStyle) fonts.TypeFace {
	var fontSpacing float64
	var fontData draw2d.FontData
	var fontDataStyle draw2d.FontStyle

	fontName := t.FontName
	fontSize := t.Size * types.TextScale(l.Zoom)
	fillCol := t.Color

	switch fontName {
	case "regular":
		fontDataStyle = draw2d.FontStyleNormal
	default:
		fontDataStyle = draw2d.FontStyleBold
	}

	fontData = draw2d.FontData{
		Name:   fontName,
		Family: draw2d.FontFamilySans,
		Style:  fontDataStyle,
	}

	return fonts.TypeFace{
		Name:  fontName,
		Size:  fontSize,
		Color: fillCol,
		StrokeStyle: draw2d.StrokeStyle{
			Color: t.Stroke.Color,
			Width: t.Stroke.Width * types.TextScale(l.Zoom),
		},
		BackgroundColor: t.BgCol,
		BackgroundStrokeStyle: draw2d.StrokeStyle{
			Color: t.BgStroke.Color,
			Width: t.BgStroke.Width * types.TextScale(l.Zoom),
		},
		Spacing:  fontSpacing,
		FontData: fontData,
		Face:     layerFace(gc, l, fontData, fontSize).Face,
	}
}

// layerFace returns a TypeFace holding the font face for fontData at size,
// made once per layer.
func layerFace(gc *draw2dimg.GraphicContext, l *types.ImageLayer, fontData draw2d.FontData, size float64) fonts.TypeFace {
	key := fmt.Sprintf("%s|%d|%d|%v", fontData.Name, fontData.Family, fontData.Style, size)

	cached, ok := l.FaceCache[key]
	if !ok {
		cached = fonts.TypeFace{Face: fonts.GetFace(gc, fontData, size)}

		if l.FaceCache == nil {
			l.FaceCache = make(map[string]fonts.TypeFace)
		}
		l.FaceCache[key] = cached
	}

	return cached
}
