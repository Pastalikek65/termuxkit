package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// backspace and tab come from runes so this file holds no invisible literals of
// its own. An earlier revision "passed" only because a shell heredoc turned \b
// into a real backspace that the assertion never compared against.
var (
	backspace = string(rune(8))
	tab       = string(rune(9))
)

func TestXDGVariablesWin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	want := filepath.Clean(filepath.Join(dir, "demo"))
	if got := mustString(DataDir("demo")); got != want {
		t.Errorf("DataDir = %q, want %q", got, want)
	}
	if got := mustString(CacheDir("demo")); got != want {
		t.Errorf("CacheDir = %q, want %q", got, want)
	}
}

func TestMissingXDGFallsBackToHomeLayout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	}
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")

	if got, want := mustString(DataDir("demo")), filepath.Clean(filepath.Join(home, ".local/share/demo")); got != want {
		t.Errorf("DataDir = %q, want %q", got, want)
	}
	if got, want := mustString(CacheDir("demo")), filepath.Clean(filepath.Join(home, ".cache/demo")); got != want {
		t.Errorf("CacheDir = %q, want %q", got, want)
	}
}

func TestNoHomeIsAnErrorAndNotAGuess(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if runtime.GOOS == "windows" {
		t.Skip("os.UserHomeDir resolves from the process token on Windows")
	}
	if _, err := DataDir("demo"); err == nil {
		t.Error("DataDir returned no error; a silent fallback location is worse than none")
	}
	if _, err := CacheDir("demo"); err == nil {
		t.Error("CacheDir returned no error")
	}
}

func TestFileRefusesEscapes(t *testing.T) {
	dir := t.TempDir()
	cases := []string{
		"",
		".",
		"..",
		"../evil",
		"a/b",
		"a" + string(filepath.Separator) + "b",
		"a" + backspace + "b",
		"a" + tab + "b",
		filepath.Join(dir, "abs"),
	}
	for _, bad := range cases {
		if got, err := File(dir, bad); err == nil {
			t.Errorf("File(%q) = %q, want an error", bad, got)
		}
	}
	if _, err := File(dir, "app.db"); err != nil {
		t.Errorf("a plain name must be accepted: %v", err)
	}
}

func TestEnsurePrivateTightensAnExistingLooseDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(dir, 0777); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePrivate(dir); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0700 {
		t.Errorf("mode = %o, want 700", fi.Mode().Perm())
	}
}

func TestEnsurePrivateRefusesDangerousTargets(t *testing.T) {
	for _, bad := range []string{"", ".", string(filepath.Separator)} {
		if err := EnsurePrivate(bad); err == nil {
			t.Errorf("EnsurePrivate(%q) = nil, want refusal", bad)
		}
	}
}

func TestDataFileCreatesTheDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", root)
	p, err := DataFile("demo", "demo.db")
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Dir(p)); err != nil || !fi.IsDir() {
		t.Fatalf("DataFile did not create %s: %v", filepath.Dir(p), err)
	}
}

func TestCacheFileAndDataFileUseDifferentRoots(t *testing.T) {
	cacheRoot, dataRoot := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheRoot)
	t.Setenv("XDG_DATA_HOME", dataRoot)
	cache, err := CacheFile("demo", "demo.db")
	if err != nil {
		t.Fatal(err)
	}
	data, err := DataFile("demo", "demo.db")
	if err != nil {
		t.Fatal(err)
	}
	if cache == data {
		t.Errorf("cache and data resolved to the same path %q", cache)
	}
	if filepath.Dir(cache) != filepath.Clean(filepath.Join(cacheRoot, "demo")) {
		t.Errorf("CacheFile ignored XDG_CACHE_HOME: %q", cache)
	}
	if filepath.Dir(data) != filepath.Clean(filepath.Join(dataRoot, "demo")) {
		t.Errorf("DataFile ignored XDG_DATA_HOME: %q", data)
	}
}

func mustString(s string, err error) string {
	if err != nil {
		panic(err)
	}
	return s
}
