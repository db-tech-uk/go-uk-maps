package database

import (
	"slices"
	"testing"
)

// The spatial index check covers District's layers unless told the layers of
// every basemap.
func TestSpatialLayers(t *testing.T) {
	if got := (Config{}).spatialLayers(); !slices.Equal(got, LayerTypes) {
		t.Errorf("default %v, want District's layers", got)
	}

	all := []string{"openmaplocal_road", "road"}
	if got := (Config{SpatialLayers: all}).spatialLayers(); !slices.Equal(got, all) {
		t.Errorf("got %v, want %v", got, all)
	}
}
