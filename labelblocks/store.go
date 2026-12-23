package labelblocks

import (
	"container/list"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/jmoiron/sqlx"

	"go-uk-maps/database"
	"go-uk-maps/makeimage"
)

// store keeps decided blocks between runs.
type store interface {
	get(key string) ([]byte, bool, error)
	put(key string, data []byte) error

	// clear forgets the blocks of a label namespace (see namespaced).
	clear(namespace string) error
}

// labelsSchema is the database blocks are stored in, beside the layer
// databases; only its own table is ever created or emptied.
const labelsSchema = "map_labels"

//nolint:ireturn // nil when blocks cannot be stored
func newStore(db database.StorageEngine) store {
	m, ok := db.(*database.MySQL)
	if !ok || m.DB == nil {
		return nil
	}

	s, err := newMySQLStore(m.DB)
	if err != nil {
		logger.Log(
			logger.LVL_ERROR,
			fmt.Sprintf("label blocks are kept in memory only: %v", err),
		)

		return nil
	}

	return s
}

type mysqlStore struct {
	db *sqlx.DB
}

func newMySQLStore(db *sqlx.DB) (*mysqlStore, error) {
	if _, err := db.ExecContext(context.Background(), "CREATE DATABASE IF NOT EXISTS "+labelsSchema); err != nil {
		return nil, err
	}

	if _, err := db.ExecContext(context.Background(), "CREATE TABLE IF NOT EXISTS "+labelsSchema+".label_blocks ("+
		"block_key VARCHAR(100) NOT NULL PRIMARY KEY, "+
		"labels MEDIUMBLOB NOT NULL, "+
		"created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP)"); err != nil {
		return nil, err
	}

	return &mysqlStore{db: db}, nil
}

func (s *mysqlStore) get(key string) ([]byte, bool, error) {
	var data []byte

	err := s.db.GetContext(context.Background(), &data, "SELECT labels FROM "+labelsSchema+".label_blocks WHERE block_key = ?", key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	return data, true, nil
}

func (s *mysqlStore) put(key string, data []byte) error {
	// a block is the same whoever decides it, so a copy already stored by
	// another request is as good
	_, err := s.db.ExecContext(context.Background(), "INSERT IGNORE INTO "+labelsSchema+".label_blocks (block_key, labels) VALUES (?, ?)", key, data)

	return err
}

// clear deletes a namespace's blocks. District's, with no namespace, are
// those named from a version number ("6|4|..."); another namespace's are
// named from it ("openmaplocal|6|4|...").
func (s *mysqlStore) clear(namespace string) error {
	cond, arg := "block_key REGEXP ?", "^[0-9]+[|]"
	if namespace != "" {
		cond, arg = "block_key LIKE ?", namespace+"|%"
	}

	_, err := s.db.ExecContext(context.Background(), "DELETE FROM "+labelsSchema+".label_blocks WHERE "+cond, arg)

	return err
}

// Clear forgets the basemap's stored and kept blocks, leaving other
// basemaps': run it after its map data is imported again, as blocks are
// decided from the data.
func (s *Service) Clear() error {
	s.mu.Lock()
	s.mem = newLRU(s.mem.capacity)
	s.mu.Unlock()

	if s.store == nil {
		return nil
	}

	return s.store.clear(s.profile.LabelNamespace)
}

// lru keeps the most recently used blocks in memory.
type lru struct {
	capacity int
	order    *list.List
	items    map[string]*list.Element
}

type lruItem struct {
	key    string
	labels []makeimage.StoredLabel
}

func newLRU(capacity int) *lru {
	return &lru{capacity: capacity, order: list.New(), items: make(map[string]*list.Element)}
}

func (c *lru) get(key string) ([]makeimage.StoredLabel, bool) {
	e, ok := c.items[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(e)

	return e.Value.(*lruItem).labels, true //nolint:forcetypeassert // only lruItems are stored
}

func (c *lru) put(key string, labels []makeimage.StoredLabel) {
	if e, ok := c.items[key]; ok {
		e.Value.(*lruItem).labels = labels //nolint:forcetypeassert // only lruItems are stored
		c.order.MoveToFront(e)

		return
	}

	c.items[key] = c.order.PushFront(&lruItem{key: key, labels: labels})

	for c.order.Len() > c.capacity {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.items, last.Value.(*lruItem).key) //nolint:forcetypeassert // only lruItems are stored
	}
}
