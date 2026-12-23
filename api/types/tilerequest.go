package types

import (
	"fmt"
	"reflect"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/twpayne/go-geos"

	"go-uk-maps/basemap"
)

type TileRequest struct {
	Location   nationalgrid.Location
	TileWidth  float64
	TileHeight float64
	Zoom       float64
	Layers     []string
	Format     string
	Quality    int
	TileGeom   *geos.Geom

	// LabelsOnly fetches only what labels need, and no margin: set when
	// deciding labels for a region that includes its own margin (see
	// labelblocks). Never read from a request body.
	LabelsOnly bool `json:"-"`

	// Overlay draws the tile's features on a transparent background, with no
	// background fill or grid, to be stacked over a basemap. Never read from a
	// request body.
	Overlay bool `json:"-"`

	// Profile is the product drawn: nil is District. Never read from a
	// request body.
	Profile *basemap.Profile `json:"-"`
}

// Basemap is the product the request draws: its Profile, or District.
func (r TileRequest) Basemap() basemap.Profile {
	if r.Profile == nil {
		return basemap.District
	}

	return *r.Profile
}

// Request limits. The tile image is allocated at TileWidth x TileHeight pixels,
// and Zoom scales both the ground area fetched from the database and the size of
// icons and fonts, so unbounded values let a single request exhaust memory/CPU.
// A low zoom is the costly end (more ground); MaxZoom only has to allow web map
// zoom 17 @2x tiles, drawn at about 28.5 (webtile.Tile.RenderZoom).
const (
	MaxTileDimension = 4096
	MinZoom          = 0.25
	MaxZoom          = 30.0
	MinQuality       = 1
	MaxQuality       = 100
)

func (r TileRequest) Validate() error {
	var errorList []string

	if !r.LocationIsValid() {
		errorList = append(errorList, "tile location is not defined")
	}

	if r.TileWidth <= 0 || r.TileWidth > MaxTileDimension {
		errorList = append(errorList, fmt.Sprintf("TileWidth must be between 1 and %d", MaxTileDimension))
	}

	if r.TileHeight <= 0 || r.TileHeight > MaxTileDimension {
		errorList = append(errorList, fmt.Sprintf("TileHeight must be between 1 and %d", MaxTileDimension))
	}

	// 0 means "not set" and defaults to 1
	if r.Zoom != 0 && (r.Zoom < MinZoom || r.Zoom > MaxZoom) {
		errorList = append(errorList, fmt.Sprintf("Zoom must be between %v and %v", MinZoom, MaxZoom))
	}

	// 0 means "not set" and defaults to 100
	if r.Quality != 0 && (r.Quality < MinQuality || r.Quality > MaxQuality) {
		errorList = append(errorList, fmt.Sprintf("Quality must be between %d and %d", MinQuality, MaxQuality))
	}

	switch r.Format {
	case "", "png", "jpg", "jpeg":
	default:
		errorList = append(errorList, "Format must be png or jpg")
	}

	return ErrorMsg(errorList)
}

func (r TileRequest) LocationIsValid() bool {
	return !reflect.DeepEqual(r.Location, nationalgrid.Location{})
}

func (r TileRequest) Envelope() *geos.Box2D {
	tileWidth, tileHeight := r.Dims()
	tileOrigin := r.Origin()

	return geos.NewBox2D(tileOrigin.LatLon.Lat, tileOrigin.LatLon.Lon, tileOrigin.LatLon.Lat+tileWidth, tileOrigin.LatLon.Lon+tileHeight)
}

func (r TileRequest) Dims() (float64, float64) {
	var tileWidth, tileHeight float64

	zoom := r.Zoom
	if zoom == float64(0) {
		zoom = float64(1)
	}

	switch r.Location.Type {
	case nationalgrid.NATIONALGRID.String():

		gridRef, _ := nationalgrid.ParseGridRef(r.Location.GridRef)

		switch {
		case gridRef.Quadrant != "":

			tileWidth = nationalgrid.QuadrantSize
			tileHeight = nationalgrid.QuadrantSize

		case gridRef.SubSquare != "":

			tileWidth = nationalgrid.SubSquareSize
			tileHeight = nationalgrid.SubSquareSize

		case gridRef.Square != "":

			tileWidth = nationalgrid.SquareSize
			tileHeight = nationalgrid.SquareSize
		}
	default:
		tileWidth = r.TileWidth * 10 / zoom
		tileHeight = r.TileHeight * 10 / zoom
	}

	return tileWidth, tileHeight
}

func (r TileRequest) Origin() nationalgrid.OSGB36LatLon {
	tileWidth, tileHeight := r.Dims()
	tileCenter := r.Location.ToOSGB36()

	return nationalgrid.OSGB36LatLon{
		LatLon: nationalgrid.LatLon{
			Lat: tileCenter.LatLon.Lat - tileWidth/2,
			Lon: tileCenter.LatLon.Lon - tileHeight/2,
		},
	}
}

func (r TileRequest) BoundsCoords() ([]float64, []float64) {
	tileWidth, tileHeight := r.Dims()
	tileOrigin := r.Origin()

	return []float64{
		tileOrigin.LatLon.Lat,
		tileOrigin.LatLon.Lon + tileHeight,
	}, []float64{
		tileOrigin.LatLon.Lat + tileWidth,
		tileOrigin.LatLon.Lon,
	}
}

func (r TileRequest) BoundsGeom() (*geos.Geom, error) {
	tileWidth, tileHeight := r.Dims()
	tileOrigin := r.Origin()

	g, err := geom.BoundsGeom(
		tileOrigin.LatLon.Lat,
		tileOrigin.LatLon.Lat+tileWidth,
		tileOrigin.LatLon.Lon,
		tileOrigin.LatLon.Lon+tileHeight,
	)
	if err != nil {
		return &geos.Geom{}, err
	}

	return g, nil
}
