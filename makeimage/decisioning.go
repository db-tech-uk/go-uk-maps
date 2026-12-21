package makeimage

import (
	"github.com/twpayne/go-geos"
)

// do the geometries overlap?
func IsOvelapping(item *geos.Geom, target *geos.Geom) bool {
	intersects := item.Intersects(target)
	return intersects
}

// is the polyWkt within the target tile poly?
func IsFullyVisible(item *geos.Geom, target *geos.Geom) bool {
	within := item.Within(target)
	return within
}
