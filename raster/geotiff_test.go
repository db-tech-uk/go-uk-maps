package raster

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// os250kKeys is the GeoKey directory of the OS 1:250 000 raster's sheets, with
// keys held in other tags as well as in the directory.
var os250kKeys = []uint16{
	1, 1, 0, 22, 1024, 0, 1, 1, 1025, 0, 1, 1, 1026, 34737, 34, 0, 2048, 0, 1, 4277,
	2049, 34737, 10, 34, 2050, 0, 1, 6277, 2052, 0, 1, 9001, 2054, 0, 1, 9102, 2056, 0, 1, 7001,
	2057, 34736, 1, 7, 2058, 34736, 1, 5, 2059, 34736, 1, 6, 3072, 0, 1, 27700, 3073, 34737, 34, 44,
	3074, 0, 1, 32767, 3075, 0, 1, 1, 3076, 0, 1, 9001, 3080, 34736, 1, 1, 3081, 34736, 1, 0,
	3082, 34736, 1, 3, 3083, 34736, 1, 4, 3092, 34736, 1, 2,
}

func TestReadSheetDistrict(t *testing.T) {
	s, err := ReadSheet("../resources/OSData/Tiff/SD91.tif")
	if err != nil {
		t.Fatal(err)
	}

	want := Sheet{Width: 4000, Height: 4000, West: 390000, North: 420000, PixelSize: 2.5, EPSG: NationalGrid}
	s.Path = ""

	if s != want {
		t.Fatalf("SD91: %+v, want %+v", s, want)
	}

	if s.East() != 400000 || s.South() != 410000 {
		t.Errorf("SD91 east %g south %g, want 400000 and 410000", s.East(), s.South())
	}
}

// The 1:250 000 raster's sheets: a real one when GUKM_TEST_RASTER_250K names
// it, and always a sheet written with the same tags as the SD sheet.
func TestReadSheet250k(t *testing.T) {
	want := Sheet{Width: 4000, Height: 4000, West: 300000, North: 500000, PixelSize: 25, EPSG: NationalGrid}

	paths := []string{writeTestSheet(t, t.TempDir(), "SD.tif", testSheet{
		width: 4000, height: 4000, west: 300000, north: 500000, pixelSize: 25, keys: os250kKeys,
	})}

	if sheet := os.Getenv("GUKM_TEST_RASTER_250K"); sheet != "" {
		paths = append(paths, sheet)
	}

	for _, path := range paths {
		s, err := ReadSheet(path)
		if err != nil {
			t.Fatal(err)
		}

		s.Path = ""
		if s != want {
			t.Errorf("%s: %+v, want %+v", filepath.Base(path), s, want)
		}
	}
}

func TestReadSheetVariants(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name    string
		sheet   testSheet
		want    Sheet
		wantErr error
	}{
		{
			name:  "big-endian",
			sheet: testSheet{width: 8, height: 4, west: 1000, north: 2000, pixelSize: 5, bigEndian: true},
			want:  Sheet{Width: 8, Height: 4, West: 1000, North: 2000, PixelSize: 5, EPSG: NationalGrid},
		},
		{
			name: "pixel is point",
			sheet: testSheet{width: 4, height: 4, west: 1000, north: 2000, pixelSize: 10,
				keys: []uint16{1, 1, 0, 2, keyRasterType, 0, 1, rasterPixelIsPoint, keyProjectedCSType, 0, 1, NationalGrid}},
			want: Sheet{Width: 4, Height: 4, West: 995, North: 2005, PixelSize: 10, EPSG: NationalGrid},
		},
		{
			name: "latitude and longitude",
			sheet: testSheet{width: 4, height: 4, west: -2, north: 54, pixelSize: 0.01,
				keys: []uint16{1, 1, 0, 1, keyGeographicType, 0, 1, 4326}},
			wantErr: ErrNotNationalGrid,
		},
		{
			name: "web mercator",
			sheet: testSheet{width: 4, height: 4, west: 0, north: 0, pixelSize: 10,
				keys: []uint16{1, 1, 0, 1, keyProjectedCSType, 0, 1, 3857}},
			wantErr: ErrNotNationalGrid,
		},
		{
			name:    "no tie point",
			sheet:   testSheet{width: 4, height: 4, pixelSize: 10, noTiepoint: true},
			wantErr: ErrNotGeoTIFF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := ReadSheet(writeTestSheet(t, dir, tt.name+".tif", tt.sheet))

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error %v, want %v", err, tt.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			s.Path = ""
			if s != tt.want {
				t.Errorf("%+v, want %+v", s, tt.want)
			}
		})
	}
}

func TestReadSheetNotTIFF(t *testing.T) {
	dir := t.TempDir()

	for name, body := range map[string]string{"text.tif": "not an image", "short.tif": "II", "png.tif": "\x89PNG\r\n\x1a\n"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := ReadSheet(path); !errors.Is(err, ErrNotGeoTIFF) {
			t.Errorf("%s: error %v, want ErrNotGeoTIFF", name, err)
		}
	}
}
