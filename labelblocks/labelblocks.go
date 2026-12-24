// Package labelblocks decides map labels once, block by block, so that every
// tile draws the same labels.
//
// A tile that places its own labels decides them from the data it fetched: a
// margin around itself. Whether a label is placed depends on the labels
// placed before it, which depend on others in turn, in chains that can run
// beyond any margin, so neighbouring tiles can decide differently and a label
// crossing their edge is drawn by one but not the other (cut off).
//
// Instead, at each zoom the map is cut into fixed blocks of BlockPixels square
// (global pixels, see makeimage.StoredLabel). The labels of a block are those
// anchored in it, decided from the data within MarginPixels of it. Blocks are
// coloured in a 2x2 pattern, and a block's labels are decided after those of
// its neighbours of lower colours, which are obstacles to it; no two
// neighbours share a colour. So a block's labels depend only on the map data
// and on blocks decided before it in a fixed order: they are the same
// whichever tile asks, and whenever. Blocks are decided when first needed (or
// ahead, see Prewarm), kept in memory and stored in the database.
//
// Each basemap has a service of its own, deciding labels from its product's
// layers and storing them under its label namespace (basemap.Profile), so one
// basemap's labels never change another's.
package labelblocks

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/twpayne/go-geos"

	apitypes "go-uk-maps/api/types"
	"go-uk-maps/basemap"
	"go-uk-maps/database"
	"go-uk-maps/layerdata"
	"go-uk-maps/makeimage"
)

const (
	// BlockPixels is the size of a block. Labels interact (overlap, repeat
	// rules) over a few hundred pixels at most, so labels in blocks that
	// are not neighbours never do.
	BlockPixels = 1024

	// ReachPixels is how far a label can reach outside its block: a road
	// name moved along its road reaches 1.25 name widths from its anchor.
	ReachPixels = 384

	// MarginPixels is how far around a block its data is fetched: as far as
	// its labels reach, for the roads names are laid out along.
	MarginPixels = ReachPixels

	// Version names how labels are decided and drawn. Change it whenever
	// placement or label styles change: stored blocks of another version are
	// not used.
	Version = "6"

	// LabelZoom is the one zoom labels are decided at: OS's VectorMap
	// District raster's scale (2.5 m per pixel), which the label styles are
	// tuned to. Tiles at any zoom draw them scaled, as the whole map scales,
	// so every zoom shows the same labels, like that raster scaled to it.
	LabelZoom = 4.0
)

// labelLayers are the layers with labels, or with symbols labels keep clear
// of (roundabouts' dots), by District's names: a product without one of them,
// as OpenMap Local has no spot heights, is decided from the rest.
var labelLayers = []string{"road", "motorway_junction", "railway_station", "named_place", "spot_height", "roundabout"}

// Key names a block: its zoom and position, in blocks from the origin.
type Key struct {
	Zoom   float64
	BX, BY int64
}

func (k Key) String() string {
	return fmt.Sprintf("%s|%s|%d|%d", Version, strconv.FormatFloat(k.Zoom, 'g', -1, 64), k.BX, k.BY)
}

// colour is the block's place in the order blocks are decided in.
func (k Key) colour() int {
	return int(mod2(k.BX) + 2*mod2(k.BY))
}

func mod2(v int64) int64 {
	return ((v % 2) + 2) % 2
}

// Service decides, keeps and stores one basemap's label blocks.
type Service struct {
	db      database.StorageEngine
	store   store
	profile basemap.Profile

	mu       sync.Mutex
	mem      *lru
	inFlight map[string]*call

	// decide decides a block's labels; tests replace it.
	decide func(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error)
}

type call struct {
	done   chan struct{}
	labels []makeimage.StoredLabel
	err    error
}

// New starts a service for a basemap over db. Blocks are stored in the
// database if it is MySQL (see newMySQLStore), and kept in memory only
// otherwise.
func New(db database.StorageEngine, profile basemap.Profile) *Service {
	s := &Service{
		db:       db,
		store:    newStore(db),
		profile:  profile,
		mem:      newLRU(4096),
		inFlight: make(map[string]*call),
	}
	s.decide = s.decideBlock

	return s
}

// Decider decides a block's labels, given the labels of the blocks decided
// before it (see Service.load).
type Decider func(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error)

// NewWith starts a service whose blocks are decided by decide, stored under
// namespace: for a renderer other than District's, such as Zoomstack's, whose
// blocks are keyed by the zoom they are decided at (see LabelsAt).
func NewWith(db database.StorageEngine, namespace string, decide Decider) *Service {
	s := New(db, basemap.Profile{ID: namespace, LabelNamespace: namespace})
	s.decide = decide

	return s
}

// name is a block's name in the store: its key, after the basemap's label
// namespace. District's namespace is empty, so its blocks keep the names
// they were stored under before namespaces.
func (s *Service) name(k Key) string {
	return namespaced(s.profile.LabelNamespace, k.String())
}

func namespaced(namespace, key string) string {
	if namespace == "" {
		return key
	}

	return namespace + "|" + key
}

// Labels returns the labels reaching the box (global pixels at zoom), in
// global pixels at LabelZoom (see makeimage.DrawImageWithLabels).
func (s *Service) Labels(zoom, minX, minY, maxX, maxY float64) ([]makeimage.StoredLabel, error) {
	return s.LabelsAt(LabelZoom, LabelZoom/zoom, minX, minY, maxX, maxY)
}

// LabelsAt returns the labels decided at blockZoom reaching the box, whose
// pixels are 1/k of blockZoom's global pixels; in global pixels at blockZoom.
func (s *Service) LabelsAt(blockZoom, k, minX, minY, maxX, maxY float64) ([]makeimage.StoredLabel, error) {
	minX, minY, maxX, maxY = minX*k, minY*k, maxX*k, maxY*k
	box := geos.NewGeomFromBounds(minX, minY, maxX, maxY)

	bx0, bx1 := blockOf(minX-ReachPixels), blockOf(maxX+ReachPixels)
	by0, by1 := blockOf(minY-ReachPixels), blockOf(maxY+ReachPixels)

	var out []makeimage.StoredLabel

	for by := by0; by <= by1; by++ {
		for bx := bx0; bx <= bx1; bx++ {
			labels, err := s.Block(Key{Zoom: blockZoom, BX: bx, BY: by})
			if err != nil {
				return nil, err
			}

			for _, l := range labels {
				if footprintReaches(l.Footprint, box) {
					out = append(out, l)
				}
			}
		}
	}

	return out, nil
}

func blockOf(px float64) int64 {
	return int64(math.Floor(px / BlockPixels))
}

func footprintReaches(ring [][2]float64, box *geos.Geom) bool {
	if len(ring) == 0 {
		return false
	}

	minX, minY, maxX, maxY := ring[0][0], ring[0][1], ring[0][0], ring[0][1]
	for _, p := range ring[1:] {
		minX, maxX = math.Min(minX, p[0]), math.Max(maxX, p[0])
		minY, maxY = math.Min(minY, p[1]), math.Max(maxY, p[1])
	}

	return box.Bounds().Intersects(geos.NewBox2D(minX, minY, maxX, maxY))
}

// Block returns a block's labels: kept, stored, or decided now (once, however
// many ask at the same time).
func (s *Service) Block(k Key) ([]makeimage.StoredLabel, error) {
	name := s.name(k)

	s.mu.Lock()
	if labels, ok := s.mem.get(name); ok {
		s.mu.Unlock()
		return labels, nil
	}
	if c, ok := s.inFlight[name]; ok {
		s.mu.Unlock()
		<-c.done

		return c.labels, c.err
	}
	c := &call{done: make(chan struct{})}
	s.inFlight[name] = c
	s.mu.Unlock()

	c.labels, c.err = s.load(k)

	s.mu.Lock()
	delete(s.inFlight, name)
	if c.err == nil {
		s.mem.put(name, c.labels)
	}
	s.mu.Unlock()
	close(c.done)

	return c.labels, c.err
}

// load reads a block from the store, or decides and stores it.
func (s *Service) load(k Key) ([]makeimage.StoredLabel, error) {
	if s.store != nil {
		if data, ok, err := s.store.get(s.name(k)); err == nil && ok {
			if labels, err := decode(data); err == nil {
				return labels, nil
			}
		}
	}

	// the neighbours decided before this block, decided at the same time if
	// they are not yet (each depends only on blocks of lower colours)
	var neighbours []Key
	for dy := int64(-1); dy <= 1; dy++ {
		for dx := int64(-1); dx <= 1; dx++ {
			n := Key{Zoom: k.Zoom, BX: k.BX + dx, BY: k.BY + dy}
			if (dx != 0 || dy != 0) && n.colour() < k.colour() {
				neighbours = append(neighbours, n)
			}
		}
	}

	results := make([][]makeimage.StoredLabel, len(neighbours))
	errs := make([]error, len(neighbours))

	var wg sync.WaitGroup
	for i, n := range neighbours {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = s.Block(n)
		}()
	}
	wg.Wait()

	// in a fixed order, whichever finished first
	var prior []makeimage.StoredLabel
	for i := range neighbours {
		if errs[i] != nil {
			return nil, errs[i]
		}
		prior = append(prior, results[i]...)
	}

	labels, err := s.decide(k, prior)
	if err != nil {
		return nil, err
	}

	if s.store != nil {
		if data, err := encode(labels); err == nil {
			_ = s.store.put(s.name(k), data) // kept in memory anyway
		}
	}

	return labels, nil
}

// decideBlock decides a block's labels from the data around it.
func (s *Service) decideBlock(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error) {
	mpp := 10 / k.Zoom
	size := float64(BlockPixels + 2*MarginPixels)

	// the region: the block and its margin, in global pixels and metres
	x0 := float64(k.BX*BlockPixels - MarginPixels)
	y0 := float64(k.BY*BlockPixels - MarginPixels)
	west, north := x0*mpp, -y0*mpp
	widthMetres := size * mpp

	r := apitypes.TileRequest{
		Location: nationalgrid.Location{
			Type:   nationalgrid.OSGB36.String(),
			LatLon: nationalgrid.LatLon{Lat: west + widthMetres/2, Lon: north - widthMetres/2},
		},
		TileWidth:  size,
		TileHeight: size,
		Zoom:       k.Zoom,
		Layers:     labelLayers,
		Format:     "png",
		LabelsOnly: true,
		Profile:    &s.profile,
	}
	r.TileGeom = geos.NewGeomFromBounds(0, 0, size, size)

	started := time.Now()

	layerOrder, data, err := layerdata.GetLayerData(s.db, r)
	if err != nil {
		return nil, err
	}

	fetched := time.Now()
	features := 0
	for _, d := range data {
		features += len(d)
	}

	keep := func(mapX, mapY float64) bool {
		return blockOf(mapX/mpp) == k.BX && blockOf(-mapY/mpp) == k.BY
	}

	labels, err := makeimage.DecideLabels(r, layerOrder, data, prior, keep)

	logger.Log(
		logger.LVL_DEBUG,
		fmt.Sprintf("label block %v: %d features fetched in %s, %d labels decided in %s (%d before)",
			k, features, fetched.Sub(started).Round(time.Millisecond), len(labels), time.Since(fetched).Round(time.Millisecond), len(prior)),
	)

	return labels, err
}

func encode(labels []makeimage.StoredLabel) ([]byte, error) {
	var buf bytes.Buffer

	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(labels); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func decode(data []byte) ([]makeimage.StoredLabel, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	var labels []makeimage.StoredLabel
	if err := json.NewDecoder(zr).Decode(&labels); err != nil {
		return nil, err
	}

	if labels == nil {
		labels = []makeimage.StoredLabel{}
	}

	return labels, nil
}
