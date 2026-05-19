package core

import "github.com/pocketbase/dbx"

// DBBackend abstracts the underlying database implementation.
// It allows PocketBase to connect to either a local SQLite file or
// a remote dqlite cluster, depending on configuration.
type DBBackend interface {
	// Connect opens a new database connection. dbPath is the full filesystem
	// path for SQLite, or is used to derive the database name for dqlite.
	Connect(dbPath string) (*dbx.DB, error)

	// Checkpoint triggers a WAL checkpoint on the given builder. No-op for dqlite.
	Checkpoint(db dbx.Builder) error

	// Optimize runs PRAGMA optimize on the given builder. No-op for dqlite.
	Optimize(db dbx.Builder) error

	// Backup creates a snapshot of the database at destPath (an archive file path),
	// excluding the listed directory entries. The implementation is responsible for
	// any necessary locking. Returns an error if backup is not supported.
	Backup(app App, destPath string, exclude []string) error

	// Restore installs a database backup from extractedDir, using oldTempDir as
	// a staging area for the previous state. Returns a revert function to undo
	// the changes on failure, and any error. On error, revert may be nil.
	Restore(app App, extractedDir, oldTempDir string, exclude []string) (func() error, error)
}
