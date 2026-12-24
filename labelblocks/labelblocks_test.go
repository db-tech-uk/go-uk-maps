package labelblocks

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go-uk-maps/basemap"
	"go-uk-maps/makeimage"
)

// testService decides blocks with decide, in memory.
func testService(decide func(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error)) *Service {
	s := &Service{mem: newLRU(1024), inFlight: make(map[string]*call)}
	s.decide = decide

	return s
}

// fakeDecide gives a block one label, named for the block and the labels it
// was given, covering the block's middle.
func fakeDecide(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error) {
	names := make([]string, 0, len(prior))
	for _, p := range prior {
		names = append(names, p.Drawing.Texts[0].Text)
	}

	x, y := float64(k.BX*BlockPixels+BlockPixels/2), float64(k.BY*BlockPixels+BlockPixels/2)

	return []makeimage.StoredLabel{{
		Footprint: [][2]float64{{x - 10, y - 10}, {x + 10, y - 10}, {x + 10, y + 10}, {x - 10, y + 10}, {x - 10, y - 10}},
		Drawing:   makeimage.LabelDrawing{Texts: []makeimage.LabelText{{Text: fmt.Sprintf("%d,%d<%v", k.BX, k.BY, names)}}},
	}}, nil
}

func TestNeighboursDifferInColour(t *testing.T) {
	for by := int64(-3); by <= 3; by++ {
		for bx := int64(-3); bx <= 3; bx++ {
			k := Key{BX: bx, BY: by}
			for dy := int64(-1); dy <= 1; dy++ {
				for dx := int64(-1); dx <= 1; dx++ {
					n := Key{BX: bx + dx, BY: by + dy}
					if (dx != 0 || dy != 0) && n.colour() == k.colour() {
						t.Errorf("%v and its neighbour %v are both colour %d", k, n, k.colour())
					}
				}
			}
		}
	}
}

// A block is decided with the labels of exactly its neighbours of lower
// colours, which are decided first.
func TestBlockPriorIsLowerColourNeighbours(t *testing.T) {
	var mu sync.Mutex
	got := make(map[Key][]Key)

	s := testService(func(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error) {
		mu.Lock()
		defer mu.Unlock()
		for _, p := range prior {
			var bx, by int64
			if _, err := fmt.Sscanf(p.Drawing.Texts[0].Text, "%d,%d<", &bx, &by); err != nil {
				return nil, err
			}
			got[k] = append(got[k], Key{BX: bx, BY: by})
		}

		return fakeDecide(k, prior)
	})

	// block (1, 1) is colour 3: its 8 neighbours are all of lower colours
	k := Key{BX: 1, BY: 1}
	if _, err := s.Block(k); err != nil {
		t.Fatal(err)
	}

	want := []Key{{BX: 0, BY: 0}, {BX: 1, BY: 0}, {BX: 2, BY: 0}, {BX: 0, BY: 1}, {BX: 2, BY: 1}, {BX: 0, BY: 2}, {BX: 1, BY: 2}, {BX: 2, BY: 2}}
	if !reflect.DeepEqual(got[k], want) {
		t.Errorf("block %v decided with %v, want %v", k, got[k], want)
	}

	// block (0, 0) is colour 0: nothing before it
	if len(got[Key{}]) != 0 {
		t.Errorf("block (0,0) decided with %v, want nothing", got[Key{}])
	}

	// block (1, 0) is colour 1: only its colour 0 neighbours, (0,0) and (2,0)
	if want := []Key{{BX: 0, BY: 0}, {BX: 2, BY: 0}}; !reflect.DeepEqual(got[Key{BX: 1}], want) {
		t.Errorf("block (1,0) decided with %v, want %v", got[Key{BX: 1}], want)
	}
}

// Blocks are the same whatever order they are asked for in: tiles agree.
func TestBlocksIndependentOfOrder(t *testing.T) {
	var keys []Key
	for by := int64(-2); by <= 3; by++ {
		for bx := int64(-2); bx <= 3; bx++ {
			keys = append(keys, Key{BX: bx, BY: by})
		}
	}

	results := func(order []Key) map[Key]string {
		s := testService(fakeDecide)
		out := make(map[Key]string)
		for _, k := range order {
			labels, err := s.Block(k)
			if err != nil {
				t.Fatal(err)
			}
			out[k] = labels[0].Drawing.Texts[0].Text
		}

		return out
	}

	forwards := results(keys)

	backwards := make([]Key, len(keys))
	for i, k := range keys {
		backwards[len(keys)-1-i] = k
	}
	shuffled := append([]Key(nil), keys...)
	sort.Slice(shuffled, func(i, j int) bool {
		return (shuffled[i].BX*7+shuffled[i].BY*13)%11 < (shuffled[j].BX*7+shuffled[j].BY*13)%11
	})

	for name, order := range map[string][]Key{"backwards": backwards, "shuffled": shuffled} {
		if got := results(order); !reflect.DeepEqual(got, forwards) {
			t.Errorf("asked for %s, blocks differ", name)
		}
	}
}

// A block asked for by many at once is decided once.
func TestBlockDecidedOnce(t *testing.T) {
	var calls atomic.Int64
	s := testService(func(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error) {
		calls.Add(1)
		return fakeDecide(k, prior)
	})

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Block(Key{}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if n := calls.Load(); n != 1 {
		t.Errorf("decided %d times, want once", n)
	}
}

// Labels returns the labels reaching the box, from every block they can come
// from.
func TestLabelsReachingBox(t *testing.T) {
	s := testService(fakeDecide)

	// a box inside block (0,0), not reaching its label in the middle
	got, err := s.Labels(LabelZoom, 0, 0, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("box away from every label: got %d", len(got))
	}

	// a box over the middle of block (0,0) and of (1,0)
	got, err = s.Labels(LabelZoom, 500, 500, BlockPixels+530, 530)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Errorf("box over two labels: got %d", len(got))
	}
}

func TestEncodeDecode(t *testing.T) {
	labels, _ := fakeDecide(Key{BX: 3, BY: -2}, nil)

	data, err := encode(labels)
	if err != nil {
		t.Fatal(err)
	}
	back, err := decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, labels) {
		t.Errorf("decoded %+v, want %+v", back, labels)
	}

	if empty, err := encode(nil); err != nil {
		t.Fatal(err)
	} else if back, err := decode(empty); err != nil || back == nil || len(back) != 0 {
		t.Errorf("an empty block decoded as %v, %v", back, err)
	}
}

func TestLRU(t *testing.T) {
	c := newLRU(2)
	c.put("a", nil)
	c.put("b", nil)
	c.get("a")
	c.put("c", nil) // b is the least recently used

	for key, want := range map[string]bool{"a": true, "b": false, "c": true} {
		if _, ok := c.get(key); ok != want {
			t.Errorf("%s kept = %v, want %v", key, ok, want)
		}
	}
}

// District's blocks keep the names they were stored under before
// namespaces; another basemap's are named after its namespace.
func TestBlockNamesPerBasemap(t *testing.T) {
	k := Key{Zoom: LabelZoom, BX: 3, BY: -2}

	district := &Service{profile: basemap.District}
	if got, want := district.name(k), Version+"|4|3|-2"; got != want {
		t.Errorf("District block %q, want %q", got, want)
	}

	oml := &Service{profile: basemap.OpenMapLocal}
	if got, want := oml.name(k), "openmaplocal|"+Version+"|4|3|-2"; got != want {
		t.Errorf("OpenMap Local block %q, want %q", got, want)
	}
}

// fakeStore keeps blocks in memory, clearing by namespace as the MySQL store
// does.
type fakeStore struct {
	blocks  map[string][]byte
	cleared []string
}

func (f *fakeStore) get(key string) ([]byte, bool, error) {
	b, ok := f.blocks[key]

	return b, ok, nil
}

func (f *fakeStore) put(key string, data []byte) error {
	f.blocks[key] = data

	return nil
}

func (f *fakeStore) clear(namespace string) error {
	f.cleared = append(f.cleared, namespace)

	for k := range f.blocks {
		ns, _, _ := strings.Cut(k, "|")
		if _, err := strconv.Atoi(ns); (err == nil) == (namespace == "") && (namespace == "" || ns == namespace) {
			delete(f.blocks, k)
		}
	}

	return nil
}

// Two basemaps' services share a store, each storing and clearing its own
// blocks alone.
func TestBasemapsKeptApart(t *testing.T) {
	st := &fakeStore{blocks: map[string][]byte{}}

	district := testService(fakeDecide)
	district.store, district.profile = st, basemap.District

	oml := testService(fakeDecide)
	oml.store, oml.profile = st, basemap.OpenMapLocal

	k := Key{Zoom: LabelZoom}
	for _, s := range []*Service{district, oml} {
		if _, err := s.Block(k); err != nil {
			t.Fatal(err)
		}
	}

	if _, ok := st.blocks[district.name(k)]; !ok {
		t.Fatal("District's block was not stored")
	}

	if _, ok := st.blocks[oml.name(k)]; !ok {
		t.Fatal("OpenMap Local's block was not stored")
	}

	if err := oml.Clear(); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(st.cleared, []string{"openmaplocal"}) {
		t.Errorf("cleared %q, want OpenMap Local's namespace", st.cleared)
	}

	if _, ok := st.blocks[oml.name(k)]; ok {
		t.Error("OpenMap Local's block was kept")
	}

	if _, ok := st.blocks[district.name(k)]; !ok {
		t.Error("clearing OpenMap Local's labels cleared District's")
	}

	if err := district.Clear(); err != nil {
		t.Fatal(err)
	}

	if st.cleared[1] != "" || len(st.blocks) != 0 {
		t.Errorf("District cleared %q, leaving %v", st.cleared[1], st.blocks)
	}
}

// A service with its own decider stores its blocks under its namespace, and
// LabelsAt reads the blocks of the zoom asked for.
func TestNewWithAndLabelsAt(t *testing.T) {
	var zooms []float64

	s := NewWith(nil, "zoomstack", func(k Key, prior []makeimage.StoredLabel) ([]makeimage.StoredLabel, error) {
		zooms = append(zooms, k.Zoom)

		return fakeDecide(k, prior)
	})

	if got := s.name(Key{Zoom: 9.5, BX: 1, BY: 2}); got != "zoomstack|"+Version+"|9.5|1|2" {
		t.Errorf("block name %q", got)
	}

	got, err := s.LabelsAt(9.5, 0.5, 1000, 1000, 1100, 1100)
	if err != nil {
		t.Fatal(err)
	}

	// the box, in the blocks' pixels (k 0.5), is 500 to 550: block (0,0)'s
	// middle label at 512 reaches it
	if len(got) != 1 {
		t.Errorf("%d labels, want block (0,0)'s", len(got))
	}

	for _, z := range zooms {
		if z != 9.5 {
			t.Errorf("decided a block at zoom %v, want 9.5", z)
		}
	}
}
