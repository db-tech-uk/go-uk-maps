package zoomstack

import (
	"image/color"
	"math"
	"testing"
)

func road(t *testing.T) *Style {
	t.Helper()

	s, err := LoadRoad()
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func layer(t *testing.T, s *Style, id string) StyleLayer {
	t.Helper()

	l, ok := s.Layer(id)
	if !ok {
		t.Fatalf("no layer %q", id)
	}

	return l
}

// Widths are interpolated between the stylesheet's stops, as Road gives
// them: motorway casings 5.5 at zoom 14, 9.5 at 15.
func TestInterpolatedWidth(t *testing.T) {
	l := layer(t, road(t), "roads 0 Motorway Casing")

	for zoom, want := range map[float64]float64{4: 0.35, 5: 0.35, 14: 5.5, 14.5: 7.5, 15: 9.5, 30: 150} {
		if got := Float(l.Paint, "line-width", zoom, nil, 0); math.Abs(got-want) > 1e-9 {
			t.Errorf("zoom %v: width %v, want %v", zoom, got, want)
		}
	}
}

// A colour chosen by the feature's class.
func TestMatchedColour(t *testing.T) {
	l := layer(t, road(t), "sites")

	got, ok := Colour(l.Paint, "fill-color", "fill-opacity", 14, Props{propType: "Education"})
	if want := (color.NRGBA{0xff, 0xe4, 0x94, 153}); !ok || got != want {
		t.Errorf("education site %v, want %v (#ffe494 at 0.6)", got, want)
	}

	if got, _ := Colour(l.Paint, "fill-color", "", 14, Props{propType: "Something New"}); got != (color.NRGBA{0xe3, 0xe3, 0xe3, 255}) {
		t.Errorf("unknown class %v, want the default #e3e3e3", got)
	}
}

// hsl colours, as Road writes casings, and opacity interpolated by zoom.
func TestHSLAndOpacity(t *testing.T) {
	s := road(t)

	casing := layer(t, s, "roads 0 Motorway Casing")
	if got, _ := Colour(casing.Paint, "line-color", "", 14, nil); got != (color.NRGBA{143, 143, 143, 255}) {
		t.Errorf("motorway casing %v, want hsl(0, 0%%, 56%%)", got)
	}

	parks := layer(t, s, "national-parks")
	for zoom, want := range map[float64]uint8{9: 204, 10.5: 115, 12: 26} {
		if got, _ := Colour(parks.Paint, "fill-color", "fill-opacity", zoom, nil); got.A < want-1 || got.A > want+1 {
			t.Errorf("national parks at zoom %v: alpha %d, want %d", zoom, got.A, want)
		}
	}
}

// Filters on class and level, as roads are split by bridge level.
func TestFilters(t *testing.T) {
	l := layer(t, road(t), "roads 1 Motorway")

	for _, tt := range []struct {
		props Props
		want  bool
	}{
		{Props{propType: "Motorway", propLevel: 1.0}, true},
		{Props{propType: "Motorway", propLevel: 0.0}, false},
		{Props{propType: "A Road", propLevel: 1.0}, false},
	} {
		if got, _ := Eval(l.Filter, 14, tt.props).(bool); got != tt.want {
			t.Errorf("%v: %v, want %v", tt.props, got, tt.want)
		}
	}
}

// Every data layer the style draws, but names (labels), has layers standing
// in for it, and every layer exists in the stylesheet's order.
func TestEveryDataLayerHasSources(t *testing.T) {
	for _, l := range road(t).Layers {
		if l.SourceLayer == "" || l.SourceLayer == "sea" || l.SourceLayer == "names" {
			continue
		}

		if l.Type == "symbol" && l.Layout["icon-image"] == nil {
			continue // labels, drawn with the labels
		}

		if _, ok := sources[l.SourceLayer]; !ok {
			t.Errorf("layer %q draws %q, which has no sources", l.ID, l.SourceLayer)
		}
	}
}

// Each theme has one version at each zoom.
func TestOneVersionPerZoom(t *testing.T) {
	for _, theme := range []string{"land", "woodland", "surfacewater", "urban_areas", "buildings"} {
		for z := MinZoom; z <= MaxZoom; z++ {
			n := 0

			for _, s := range sources[theme] {
				if s.draws(z) {
					n++
				}
			}

			if n > 1 {
				t.Errorf("%s at zoom %d has %d versions", theme, z, n)
			}
		}
	}
}
