// Package store is the search index: a SQLite database that mirrors the vault.
// The vault folder is the truth; everything here can be rebuilt with Reindex.
package store

import (
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // pure-Go driver, registers "sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store is the index database.
type Store struct{ db *sql.DB }

// DataDir is the default folder for a vault's index: the user cache folder,
// in a subfolder named from the vault's path.
func DataDir(vaultRoot string) (string, error) {
	abs, err := filepath.Abs(vaultRoot)
	if err != nil {
		return "", err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Join(cache, "styli", hex.EncodeToString(sum[:4])), nil
}

// Open opens (creating and migrating if needed) the index in dir.
func Open(dir string) (*Store, error) {
	db, path, err := openDB(dir)
	if err != nil {
		return nil, err
	}
	if err := migrate(db, path, migrationFiles); err != nil {
		db.Close()
		return nil, err
	}
	// Finding a note's files (each listing does it for every note) needs this
	// index. It is made here rather than in a migration so the database version
	// stays the same and an older Styli still opens the file.
	// The same goes for stamps (see stampOf), which say what each group was when it was last indexed.
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS files_by_group ON files (group_n, path);
		CREATE TABLE IF NOT EXISTS stamps (group_n INTEGER PRIMARY KEY REFERENCES groups(n) ON DELETE CASCADE, stamp TEXT NOT NULL)`); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// openDB opens the index. It does not wait for the disk on every commit: a power cut can lose the last changes to the
// index (never damage it), and the next start reads those notes again.
func openDB(dir string) (*sql.DB, string, error) {
	return open(dir, "index.db", "&_pragma=synchronous(NORMAL)")
}

// OpenDB opens the SQLite file in dir with the index's rules (private folder and file, WAL, busy wait). Other
// stores that hold private data, such as the AI queue's ai.db, use it so that they get the same care.
func OpenDB(dir, file string) (*sql.DB, string, error) { return open(dir, file, "") }

func open(dir, file, pragmas string) (*sql.DB, string, error) {
	// Absolute, or the file: URL below reads a relative path's first folder as a host.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, "", err
	}
	// The index holds the full text of every note, so only this user may read
	// it. Folders and files that already exist are tightened too.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, "", err
	}
	path := filepath.Join(dir, file)
	// Create the database file ourselves, private: SQLite gives its -wal and
	// -shm files the same permissions as the database file.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, "", err
	}
	f.Close()
	for _, name := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(name, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, "", err
		}
	}
	// WAL for concurrent readers, foreign keys for the cascades, and a wait
	// instead of an immediate "database is locked", which also needs a transaction to take the write lock as it begins.
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") { // Windows: C:/… without a slash in front would be read as a host
		p = "/" + p
	}
	dsn := (&url.URL{Scheme: "file", Path: p}).String() +
		"?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)" + pragmas
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, "", err
	}
	return db, path, nil
}
