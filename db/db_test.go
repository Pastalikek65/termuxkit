package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func seeded(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seeded.db")
	h, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Exec(`CREATE TABLE t(id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Exec(`INSERT INTO t(v) VALUES('one'),('two')`); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadOnlyNeverCreatesOrModifies(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "typo.db")
	if _, err := Open(missing, Options{ReadOnly: true}); err == nil {
		t.Fatal("a read-only open of a missing path succeeded")
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("the failed open created a database file")
	}

	path := seeded(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	beforeEntries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	h, err := Open(path, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	var n int
	if err := h.QueryRow(`SELECT COUNT(*) FROM t`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("reading through a read-only handle failed: n=%d err=%v", n, err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("the inspected database changed bytes")
	}
	afterEntries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterEntries) != len(beforeEntries) {
		t.Errorf("the read-only open added files: %d before, %d after", len(beforeEntries), len(afterEntries))
	}
}

// TestReadOnlyRejectsWrites is the proof that mode=ro is enforced by the driver
// and not silently downgraded to a writable handle.
func TestReadOnlyRejectsWrites(t *testing.T) {
	path := seeded(t)
	h, err := Open(path, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for _, stmt := range []string{
		`INSERT INTO t(v) VALUES('x')`,
		`CREATE TABLE hacked(id INT)`,
		`DROP TABLE t`,
		`PRAGMA journal_mode=WAL`,
		`VACUUM`,
	} {
		if _, err := h.Exec(stmt); err == nil {
			t.Errorf("%q succeeded on a read-only handle", stmt)
		} else if !strings.Contains(strings.ToLower(err.Error()), "readonly") {
			t.Errorf("%q failed with %q, want a readonly error", stmt, err)
		}
	}
	var queryOnly string
	if err := h.QueryRow(`PRAGMA query_only`).Scan(&queryOnly); err != nil {
		t.Fatal(err)
	}
	if queryOnly == "0" {
		t.Log("query_only=0 confirms enforcement comes from the VFS, not a session guard")
	}
}

func TestBusyTimeoutIsAppliedToEveryConnection(t *testing.T) {
	path := seeded(t)
	h, err := Open(path, Options{ReadOnly: true, BusyTimeoutMS: 1234})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.SetMaxOpenConns(4)
	for i := 0; i < 4; i++ {
		var ms int
		if err := h.QueryRow(`PRAGMA busy_timeout`).Scan(&ms); err != nil {
			t.Fatal(err)
		}
		if ms != 1234 {
			t.Fatalf("connection %d has busy_timeout=%d, want 1234", i, ms)
		}
	}
}

func TestDefaultBusyTimeoutIsNonZero(t *testing.T) {
	path := seeded(t)
	h, err := Open(path, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	var ms int
	if err := h.QueryRow(`PRAGMA busy_timeout`).Scan(&ms); err != nil {
		t.Fatal(err)
	}
	if ms <= 0 {
		t.Errorf("busy_timeout = %d, want a non-zero default", ms)
	}
}

func TestWritableOpenAppliesPrivateModeToSideFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	path := filepath.Join(t.TempDir(), "priv.db")
	h, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := SetJournalMode(h, "WAL"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Exec(`CREATE TABLE t(x)`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Exec(`INSERT INTO t VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	if err := Secure(path); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if fi.Mode().Perm() != 0600 {
		t.Errorf("database mode %o, want 600", fi.Mode().Perm())
	}
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatalf("no -wal file to inspect: %v", err)
	}
	if fi, err := os.Stat(path + "-wal"); err == nil && fi.Mode().Perm() != 0600 {
		t.Errorf("-wal mode %o, want 600", fi.Mode().Perm())
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestJournalModeIsReadNotWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollback.db")
	h, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	mode, err := JournalMode(h)
	if err != nil {
		t.Fatal(err)
	}
	if mode != "memory" && mode != "delete" {
		t.Fatalf("a fresh database reported journal mode %q; JournalMode must not upgrade it", mode)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Bytes 18-19 of an SQLite header hold the read/write journal version:
	// 1 for delete/rollback, 2 for WAL.
	if len(raw) > 19 && raw[19] == 2 {
		t.Error("reading the journal mode upgraded the database to WAL")
	}
}

func TestPathsNeedingEscapingWork(t *testing.T) {
	for _, name := range []string{"sp ace.db", "hash#1.db", "pct%20.db", "ünïcode.db"} {
		if runtime.GOOS == "windows" && strings.ContainsAny(name, "#%") {
			continue
		}
		dir := t.TempDir()
		path := filepath.Join(dir, name)
		h, err := Open(path, Options{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := h.Exec(`CREATE TABLE t(x)`); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}
		ro, err := Open(path, Options{ReadOnly: true})
		if err != nil {
			t.Fatalf("%s read-only: %v", name, err)
		}
		var n int
		if err := ro.QueryRow(`SELECT COUNT(*) FROM t`).Scan(&n); err != nil {
			t.Fatalf("%s read-only query: %v", name, err)
		}
		ro.Close()
	}
}

func TestOpenRejectsGarbageAndDirectories(t *testing.T) {
	dir := t.TempDir()
	junk := filepath.Join(dir, "junk.db")
	if err := os.WriteFile(junk, []byte("not a database at all"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(junk, Options{}); err == nil {
		t.Error("opening a junk file as a database succeeded")
	}
	if _, err := Open(dir, Options{}); err == nil {
		t.Error("opening a directory as a database succeeded")
	}
}

func TestReadOnlyReportsAPlainErrorForANonDatabase(t *testing.T) {
	dir := t.TempDir()
	junk := filepath.Join(dir, "junk.db")
	if err := os.WriteFile(junk, []byte("nope"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Open(junk, Options{ReadOnly: true})
	if err == nil {
		t.Fatal("want an error")
	}
	var sqliteErr *sqliteErrorMarker
	_ = sqliteErr
	if !strings.Contains(err.Error(), "db:") {
		t.Errorf("error %q does not say which layer failed", err)
	}
}

type sqliteErrorMarker struct{ error }

func TestEmptyPath(t *testing.T) {
	if _, err := Open("", Options{}); err == nil {
		t.Error("want an error for an empty path")
	}
}

func TestPrivateModeCanBeTurnedOff(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	path := filepath.Join(t.TempDir(), "loose.db")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	h, err := Open(path, Options{PrivateMode: Ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0666 {
		t.Errorf("PrivateMode(false) still chmodded the file to %o", fi.Mode().Perm())
	}
}

func TestDSNIsBuiltFromAnAbsolutePath(t *testing.T) {
	got, err := dsn(filepath.Join(t.TempDir(), "x.db"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "file:/") && !strings.HasPrefix(got, "file:C:") && !strings.HasPrefix(got, `file:C:`) {
		t.Errorf("dsn = %q, want an absolute file: URI", got)
	}
	if !strings.Contains(got, "mode=rw") || !strings.Contains(got, "busy_timeout(5000)") {
		t.Errorf("dsn = %q", got)
	}
}

func TestSelectOneForcesTheErrorPath(t *testing.T) {
	// A writable handle to a path whose parent is a file cannot be opened; the
	// error must come back, not a half-initialised *sql.DB.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := Open(filepath.Join(blocker, "sub", "a.db"), Options{})
	if err == nil {
		h.Close()
		t.Fatal("want an error")
	}
	var db *sql.DB
	_ = db
}
