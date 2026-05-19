package core

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"

	dqliteClient "github.com/canonical/go-dqlite/v3/client"
	dqliteDriver "github.com/canonical/go-dqlite/v3/driver"
	"github.com/pocketbase/dbx"
)

var (
	dqliteRegistryMu sync.Mutex
	dqliteRegistry   = make(map[string]bool) // tracks registered sql driver names
)

// DQLiteBackend implements DBBackend by connecting to an external dqlite cluster.
// It uses the pure-Go dqlite wire protocol client — no CGO required on the PocketBase side.
type DQLiteBackend struct {
	nodes      []string
	driverName string
	once       sync.Once
	initErr    error
}

func newDQLiteBackend(nodes []string, driverName string) *DQLiteBackend {
	return &DQLiteBackend{
		nodes:      nodes,
		driverName: driverName,
	}
}

func (b *DQLiteBackend) initialize() error {
	b.once.Do(func() {
		store := dqliteClient.NewInmemNodeStore()
		infos := make([]dqliteClient.NodeInfo, len(b.nodes))
		for i, addr := range b.nodes {
			infos[i] = dqliteClient.NodeInfo{ID: uint64(i + 1), Address: addr}
		}
		if err := store.Set(context.Background(), infos); err != nil {
			b.initErr = err
			return
		}

		d, err := dqliteDriver.New(store)
		if err != nil {
			b.initErr = err
			return
		}

		dqliteRegistryMu.Lock()
		defer dqliteRegistryMu.Unlock()
		if !dqliteRegistry[b.driverName] {
			sql.Register(b.driverName, d)
			dqliteRegistry[b.driverName] = true
		}
	})
	return b.initErr
}

func (b *DQLiteBackend) Connect(dbPath string) (*dbx.DB, error) {
	if err := b.initialize(); err != nil {
		return nil, err
	}
	// Use only the filename as the dqlite database name (e.g. "data.db").
	dbName := filepath.Base(dbPath)
	return dbx.Open(b.driverName, dbName)
}

func (b *DQLiteBackend) Checkpoint(_ dbx.Builder) error {
	// dqlite manages WAL checkpointing automatically.
	return nil
}

func (b *DQLiteBackend) Optimize(_ dbx.Builder) error {
	// dqlite handles internal optimization; no PRAGMA optimize needed.
	return nil
}

func (b *DQLiteBackend) Backup(_ App, _ string, _ []string) error {
	return errors.New("backup is not implemented for dqlite - manage backups at the cluster level")
}

func (b *DQLiteBackend) Restore(_ App, _, _ string, _ []string) (func() error, error) {
	return nil, errors.New("restore is not implemented for dqlite - manage restores at the cluster level")
}
