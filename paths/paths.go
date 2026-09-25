// Package paths resolves where an offline Termux tool should keep its data.
//
// It exists because every tool in this family re-implemented the same three
// lines and each one got a different piece of it wrong: a silent fallback to
// /tmp when the home directory could not be resolved, persistent state placed
// in a cache directory that cleaners purge, or a directory created with one
// mode and left world-readable.
package paths

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// ErrNoHome means neither an XDG variable nor a home directory could be
// resolved. Callers must surface it, not guess a location.
var ErrNoHome = errors.New("no home directory: set XDG_DATA_HOME, XDG_CACHE_HOME or HOME")

// Home reports the user's home directory.
func Home() (string, error) {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return filepath.Clean(h), nil
	}
	if h := os.Getenv("HOME"); h != "" {
		return filepath.Clean(h), nil
	}
	return "", ErrNoHome
}

// DataDir returns the directory for state that must survive a cache clean.
// It is $XDG_DATA_HOME/<app>, or <home>/.local/share/<app>.
func DataDir(app string) (string, error) {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return join(x, app)
	}
	home, err := Home()
	if err != nil {
		return "", err
	}
	return join(home, ".local/share", app)
}

// CacheDir returns the directory for state that may be thrown away.
// It is $XDG_CACHE_HOME/<app>, or <home>/.cache/<app>. Databases that a user
// cannot regenerate belong in DataDir, not here.
func CacheDir(app string) (string, error) {
	if x := os.Getenv("XDG_CACHE_HOME"); x != "" {
		return join(x, app)
	}
	home, err := Home()
	if err != nil {
		return "", err
	}
	return join(home, ".cache", app)
}

// File returns dir/name as an absolute, cleaned path. It refuses anything that
// is not exactly one plain name: an absolute path, a separator, "." or "..", a
// control character, or anything Base() would resolve differently.
func File(dir, name string) (string, error) {
	if name == "" {
		return "", errors.New("empty file name")
	}
	if name == "." || name == ".." || filepath.IsAbs(name) || filepath.Base(name) != name {
		return "", fmt.Errorf("refusing to place %q inside %q", name, dir)
	}
	if strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("refusing to place %q inside %q: it contains a path separator", name, dir)
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("refusing to place %q inside %q: it contains a control character", name, dir)
	}
	return join(dir, name)
}

// EnsurePrivate creates dir with 0700 and re-applies that mode if the
// directory already existed with looser permissions.
func EnsurePrivate(dir string) error {
	if dir == "" || dir == "." || dir == string(filepath.Separator) {
		return fmt.Errorf("refusing to create %q", dir)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return fmt.Errorf("secure %s: %w", dir, err)
	}
	return nil
}

// DataFile resolves <data-dir>/<app>/<name>, creating the private directory.
func DataFile(app, name string) (string, error) { return appFile(false, app, name) }

// CacheFile resolves <cache-dir>/<app>/<name>, creating the private directory.
// Only put regenerable state here; a user's database belongs in DataFile.
func CacheFile(app, name string) (string, error) { return appFile(true, app, name) }

func appFile(cache bool, app, name string) (string, error) {
	var (
		dir string
		err error
	)
	if cache {
		dir, err = CacheDir(app)
	} else {
		dir, err = DataDir(app)
	}
	if err != nil {
		return "", err
	}
	if err := EnsurePrivate(dir); err != nil {
		return "", err
	}
	return File(dir, name)
}

func join(parts ...string) (string, error) {
	p := filepath.Clean(filepath.Join(parts...))
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("resolved to a relative path: %q", p)
	}
	return p, nil
}
