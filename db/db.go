// Package db opens SQLite databases the way every offline Termux tool needs:
// WAL, a busy timeout, owner-only files, and never a surprise write.
//
// The tools this replaces each got one of those wrong. One created an empty
// database when the user mistyped a path. Another set the journal mode on a
// file it claimed to only inspect. A third applied 0600 before the file
// existed, so the mode never took effect, and left the -wal and -shm sidecars
// unprotected.
package db

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Options controls how a database is opened.
type Options struct {
	// ReadOnly refuses to create or modify the file. SQLite opens it through the
	// VFS in read-only mode, so every write attempt fails rather than degrading.
	ReadOnly bool
	// BusyTimeoutMS is applied to every pooled connection. Zero means 5000.
	BusyTimeoutMS int
	// PrivateMode applies 0600 to the database and its sidecar files. Default true.
	PrivateMode *bool
}

// Open returns a pooled handle to path.
func Open(path string, o Options) (*sql.DB, error) {
	if path == "" {
		return nil, errors.New("db: empty path")
	}
	if o.BusyTimeoutMS <= 0 {
		o.BusyTimeoutMS = 5000
	}
	dsn, err := dsn(path, o)
	if err != nil {
		return nil, err
	}
	if !o.ReadOnly {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, fmt.Errorf("db: create %s: %w", filepath.Dir(path), err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, fmt.Errorf("db: create %s: %w", path, err)
		}
		if err := f.Close(); err != nil {
			return nil, fmt.Errorf("db: close %s: %w", path, err)
		}
	}
	handle, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if _, err := handle.Exec("SELECT 1"); err != nil {
		handle.Close()
		return nil, fmt.Errorf("db: open %s: %w", path, err)
	}
	if wantsPrivate(o) {
		if err := Secure(path); err != nil {
			handle.Close()
			return nil, err
		}
	}
	return handle, nil
}

// dsn builds a URI that the driver parses with SQLITE_OPEN_URI. Percent-encoding
// the path is what makes names with spaces, ?, # and % work.
func dsn(path string, o Options) (string, error) {
	if o.BusyTimeoutMS <= 0 {
		o.BusyTimeoutMS = 5000
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if o.ReadOnly {
		if _, err := os.Stat(abs); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return "", fmt.Errorf("db: %s does not exist and this handle is read-only", abs)
			}
			return "", fmt.Errorf("db: stat %s: %w", abs, err)
		}
	}
	mode := "rw"
	if o.ReadOnly {
		mode = "ro"
	}
	escaped := (&url.URL{Path: filepath.ToSlash(abs)}).EscapedPath()
	return fmt.Sprintf("file:%s?mode=%s&_pragma=busy_timeout(%d)", escaped, mode, o.BusyTimeoutMS), nil
}

// JournalMode reports the persisted journal mode. It only ever runs the read
// form of the pragma: assigning journal_mode writes the database header.
func JournalMode(handle *sql.DB) (string, error) {
	var mode string
	if err := handle.QueryRow("PRAGMA journal_mode;").Scan(&mode); err != nil {
		return "", fmt.Errorf("db: read journal mode: %w", err)
	}
	return mode, nil
}

// SetJournalMode changes the persisted journal mode. Callers must own the file.
func SetJournalMode(handle *sql.DB, mode string) error {
	if _, err := handle.Exec("PRAGMA journal_mode=" + mode); err != nil {
		return fmt.Errorf("db: set journal mode: %w", err)
	}
	return nil
}

// Secure applies 0600 to path and to the -wal and -shm sidecars that WAL mode
// creates beside it. Missing sidecars are skipped; every other failure is
// returned, because a silently unsecured database file is the bug this fixes.
func Secure(path string) error {
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if _, err := os.Stat(p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return fmt.Errorf("db: stat %s: %w", filepath.Base(p), err)
		}
		if err := os.Chmod(p, 0600); err != nil {
			return fmt.Errorf("db: secure %s: %w", filepath.Base(p), err)
		}
	}
	return nil
}

func wantsPrivate(o Options) bool { return o.PrivateMode == nil || *o.PrivateMode }

// Ptr is a helper for the one tri-state option field.
func Ptr(v bool) *bool { return &v }
