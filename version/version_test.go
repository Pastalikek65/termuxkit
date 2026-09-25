package version

import (
	"strings"
	"testing"
)

func TestOverrideWins(t *testing.T) {
	old := Override
	t.Cleanup(func() { Override = old })

	Override = "v1.2.3"
	if got := String(); got != "v1.2.3" {
		t.Errorf("String() = %q, want v1.2.3", got)
	}
	if got := UserAgent("habit"); got != "habit/v1.2.3" {
		t.Errorf("UserAgent = %q", got)
	}
}

func TestBlankOverrideIsIgnored(t *testing.T) {
	old := Override
	t.Cleanup(func() { Override = old })

	Override = "   "
	got := String()
	if got == "" {
		t.Error("String() must never return an empty version")
	}
	if got != "dev" && !strings.HasPrefix(got, "v") {
		t.Errorf("String() = %q, want a semver-ish value or dev", got)
	}
}

// TestFallsBackToTheBuildIdentity is the whole point of the package: with no
// injected value there is still a truthful answer, not a stale hand-written one.
func TestFallsBackToTheBuildIdentity(t *testing.T) {
	old := Override
	t.Cleanup(func() { Override = old })
	Override = ""

	got := String()
	if got == "0.1.0" {
		t.Error("the old hand-edited default came back")
	}
	if !strings.HasPrefix(got, "v") && got != "dev" {
		t.Errorf("String() = %q; want v<semver> or dev", got)
	}
	if ua := UserAgent("txs"); !strings.HasPrefix(ua, "txs/") || strings.HasSuffix(ua, "/") {
		t.Errorf("UserAgent = %q", ua)
	}
}

func TestRevisionNeverPanicsWithoutVCSInfo(t *testing.T) {
	_ = Revision()
}
