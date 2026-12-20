package types

import "math"

// TextScale is the factor label text sizes (TextStyle.Size, and halo widths)
// are multiplied by at a given zoom. Zoom z draws 10/z metres per pixel.
//
// Text used to scale with zoom like the geometry does (Size * zoom), giving it
// a fixed size on the ground: far too large zoomed in, and unreadably small
// zoomed out (5-6px place names at zoom 1). Instead it grows with the square
// root of zoom, and equals 4 at zoom 4 (2.5 m per pixel), the scale of the OS
// VectorMap District raster, so at that scale sizes match the style table as
// tuned against OS's own cartography.
func TextScale(zoom float64) float64 {
	if zoom <= 0 {
		zoom = 1
	}

	return 2 * math.Sqrt(zoom)
}
