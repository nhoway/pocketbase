package core

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/tools/archive"
	"github.com/pocketbase/pocketbase/tools/osutils"
)

// SQLiteBackend implements DBBackend using a local SQLite file.
type SQLiteBackend struct {
	connectFn DBConnectFunc
}

func newSQLiteBackend(connectFn DBConnectFunc) *SQLiteBackend {
	return &SQLiteBackend{connectFn: connectFn}
}

func (b *SQLiteBackend) Connect(dbPath string) (*dbx.DB, error) {
	return b.connectFn(dbPath)
}

func (b *SQLiteBackend) Checkpoint(db dbx.Builder) error {
	_, err := db.NewQuery("PRAGMA wal_checkpoint(TRUNCATE)").Execute()
	return err
}

func (b *SQLiteBackend) Optimize(db dbx.Builder) error {
	_, err := db.NewQuery("PRAGMA optimize").Execute()
	return err
}

// Backup creates a zip archive of the pb_data directory at destPath.
// It acquires nested write transactions to block concurrent writes and
// checkpoints the WAL before archiving.
func (b *SQLiteBackend) Backup(app App, destPath string, exclude []string) error {
	return app.RunInTransaction(func(txApp App) error {
		return txApp.AuxRunInTransaction(func(txApp App) error {
			// errors are ignored — PRAGMA may not be supported by all drivers
			txApp.DB().NewQuery("PRAGMA wal_checkpoint(TRUNCATE)").Execute()
			txApp.AuxDB().NewQuery("PRAGMA wal_checkpoint(TRUNCATE)").Execute()
			return archive.Create(txApp.DataDir(), destPath, exclude...)
		})
	})
}

// Restore verifies and installs an already-extracted backup directory.
// It moves the current pb_data content to oldTempDir, then moves the
// extracted content into pb_data — all within nested write transactions.
// Returns a revert function that undoes those moves on failure.
func (b *SQLiteBackend) Restore(app App, extractedDir, oldTempDir string, exclude []string) (func() error, error) {
	if _, err := os.Stat(filepath.Join(extractedDir, "data.db")); err != nil {
		return nil, fmt.Errorf("data.db file is missing or invalid: %w", err)
	}

	replaceErr := app.RunInTransaction(func(txApp App) error {
		return txApp.AuxRunInTransaction(func(txApp App) error {
			if err := osutils.MoveDirContent(txApp.DataDir(), oldTempDir, exclude...); err != nil {
				return fmt.Errorf("failed to move the current pb_data content to a temp location: %w", err)
			}
			if err := osutils.MoveDirContent(extractedDir, txApp.DataDir(), exclude...); err != nil {
				return fmt.Errorf("failed to move the extracted archive content to pb_data: %w", err)
			}
			return nil
		})
	})
	if replaceErr != nil {
		return nil, replaceErr
	}

	revert := func() error {
		return app.RunInTransaction(func(txApp App) error {
			return txApp.AuxRunInTransaction(func(txApp App) error {
				if err := osutils.MoveDirContent(txApp.DataDir(), extractedDir, exclude...); err != nil {
					return fmt.Errorf("failed to revert the extracted dir change: %w", err)
				}
				if err := osutils.MoveDirContent(oldTempDir, txApp.DataDir(), exclude...); err != nil {
					return fmt.Errorf("failed to revert old pb_data dir change: %w", err)
				}
				return nil
			})
		})
	}

	return revert, nil
}
