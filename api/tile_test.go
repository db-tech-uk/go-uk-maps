package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// Before the fix writeError set headers after WriteHeader, so they were dropped.
func TestTileHandlerValidationErrorHeaders(t *testing.T) {
	tests := map[string]string{
		"invalid json":   `{`,
		"no location":    `{"TileWidth":256,"TileHeight":256}`,
		"oversized tile": `{"Location":{"Type":"OSGB36","LatLon":{"Lat":1,"Lon":1}},"TileWidth":100000,"TileHeight":256}`,
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body))
			rec := httptest.NewRecorder()

			tileHandler(rec, req)

			res := rec.Result()
			defer res.Body.Close()

			if res.StatusCode != http.StatusBadRequest {
				t.Errorf("status: expected %d, got %d", http.StatusBadRequest, res.StatusCode)
			}

			if ct := res.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
				t.Errorf("Content-Type: expected text/plain, got %q", ct)
			}

			if cl := res.Header.Get("Content-Length"); cl != strconv.Itoa(rec.Body.Len()) {
				t.Errorf("Content-Length: header %q, body is %d bytes", cl, rec.Body.Len())
			}
		})
	}
}
