package types

// TextScale is the factor label text sizes (TextStyle.Size, and halo widths)
// are multiplied by at a given zoom. Zoom z draws 10/z metres per pixel.
//
// Text scales with the map, like everything else drawn, so a tile at any
// zoom looks like OS's VectorMap District raster scaled to that zoom: the
// style table is tuned against that raster at zoom 4 (2.5 m per pixel, its
// scale), where TextScale is 4.
func TextScale(zoom float64) float64 {
	if zoom <= 0 {
		zoom = 1
	}

	return zoom
}
