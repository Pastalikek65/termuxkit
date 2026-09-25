// Package version resolves the version a binary should report.
//
// Every tool in this family had a hand-edited `var version = "0.1.0"` in main,
// while the released tags said v1.0.0 — and one of them put that stale string in
// its User-Agent header. Here the value comes from the build: either an
// injected Override or, for `go install …@v1.2.3`, the module version the tool
// chain already recorded.
package version

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Override is set at build time:
//
//	go build -ldflags "-X github.com/Pastalikek65/termuxkit/version.Override=v1.2.3"
var Override string

// String returns the most trustworthy version available, in this order:
// the injected Override, the module version recorded by the toolchain, and
// finally "dev" for a plain working-tree build. It never invents one.
func String() string {
	if v := strings.TrimSpace(Override); v != "" {
		return v
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	v := strings.TrimSpace(info.Main.Version)
	if v == "" || v == "(devel)" {
		return "dev"
	}
	return v
}

// UserAgent renders the header value tools send, e.g. "gh-starview/v1.0.1".
func UserAgent(tool string) string {
	return fmt.Sprintf("%s/%s", tool, String())
}

// Revision reports the VCS revision, when the build recorded one.
func Revision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 7 {
			return s.Value[:7]
		}
	}
	return ""
}
