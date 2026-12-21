package api

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"strconv"

	"github.com/db-tech-uk/go-geos-draw/geom"
	"github.com/db-tech-uk/go-logger/logger"

	"go-uk-maps/api/types"
	"go-uk-maps/database"
	"go-uk-maps/labelblocks"
	"go-uk-maps/layerdata"
	"go-uk-maps/makeimage"
)

func tileHandler(w http.ResponseWriter, r *http.Request) {
	var tileRequest types.TileRequest

	_, err := validateRequest(&tileRequest, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	tile, err := makeTile(db, tileRequest)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeImage(w, *tile, tileRequest.Format, tileRequest.Quality)
}

// writeImage encodes img as format (png, or jpeg at quality) and sends it.
func writeImage(w http.ResponseWriter, img image.Image, format string, quality int) {
	buffer := new(bytes.Buffer)
	var contentType string
	var err error

	switch format {
	case "png":
		contentType = "image/png"
		err = png.Encode(buffer, img)

	default:
		if quality == 0 {
			quality = 100
		}

		contentType = "image/jpeg"
		err = jpeg.Encode(buffer, img, &jpeg.Options{Quality: quality})
	}

	if err != nil {
		msg := fmt.Sprintf("unable to encode image %v", err)
		logger.Log(
			logger.LVL_ERROR,
			msg,
		)
		writeError(w, http.StatusInternalServerError, errors.New(msg))
		return
	}

	// Headers must be set before the body is written, or they are ignored.
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(buffer.Len()))

	// Once the body has started we can no longer change the status code,
	// so a write failure (usually the client going away) is only logged.
	if _, err := w.Write(buffer.Bytes()); err != nil {
		logger.Log(
			logger.LVL_ERROR,
			fmt.Sprintf("unable to write image %v", err),
		)
	}
}

func writeError(w http.ResponseWriter, rcode int, err error) {
	body := []byte(err.Error())

	// Headers must be set before WriteHeader, or they are ignored.
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(rcode)

	// Plain text that browsers may not sniff as HTML, so an error that quotes
	// the request cannot run as a page.
	w.Write(body) //nolint:errcheck,gosec
}

func makeTile(db database.StorageEngine, r types.TileRequest) (*image.Image, error) {
	tileGeom, err := geom.BoundsGeom(
		0.0,
		r.TileWidth,
		0.0,
		r.TileHeight,
	)
	if err != nil {
		return nil, err
	}

	r.TileGeom = tileGeom

	layerOrder, layerData, err := layerdata.GetLayerData(db, r)
	if err != nil {
		return nil, err
	}

	return makeimage.DrawImage(r, layerOrder, layerData)
}

// makeTileWithLabels draws a tile with labels decided beforehand (see
// labelblocks) instead of placing its own.
func makeTileWithLabels(db database.StorageEngine, r types.TileRequest, labels []makeimage.StoredLabel) (*image.Image, error) {
	tileGeom, err := geom.BoundsGeom(0.0, r.TileWidth, 0.0, r.TileHeight)
	if err != nil {
		return nil, err
	}

	r.TileGeom = tileGeom

	layerOrder, layerData, err := layerdata.GetLayerData(db, r)
	if err != nil {
		return nil, err
	}

	return makeimage.DrawImageWithLabels(r, layerOrder, layerData, labels, labelblocks.LabelZoom)
}
