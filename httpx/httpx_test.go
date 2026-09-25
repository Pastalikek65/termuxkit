package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestBaseRejectsUnusableURLs(t *testing.T) {
	for _, bad := range []string{"not a url", "api.github.com", "/relative", "ftp://host/x", "https://"} {
		if _, err := Base(bad); err == nil {
			t.Errorf("Base(%q) = nil error, want refusal", bad)
		}
	}
	u, err := Base("https://api.github.com/")
	if err != nil {
		t.Fatal(err)
	}
	if u.String() != "https://api.github.com" {
		t.Errorf("trailing slash survived: %q", u.String())
	}
	if got, err := Base(""); err != nil || got.String() != DefaultGitHubAPI {
		t.Errorf("empty base = %q, %v; want the default", got, err)
	}
}

func TestSendTokenRules(t *testing.T) {
	cases := map[string]bool{
		"https://api.github.com":     true,
		"https://evil.test":          true, // in transit it is still confidential; host pinning is NextLink's job
		"http://127.0.0.1:8080":      true,
		"http://localhost:8080":      true,
		"http://10.0.0.5":            false,
		"http://evil.test":           false,
		"ftp://host":                 false,
		"https://user:pw@api.github": true,
	}
	for raw, want := range cases {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := SendToken(u); got != want {
			t.Errorf("SendToken(%q) = %v, want %v", raw, got, want)
		}
	}
	if SendToken(nil) {
		t.Error("SendToken(nil) must be false")
	}
}

func TestNextLinkStaysOnHost(t *testing.T) {
	base := mustParse(t, "https://api.github.com")
	header := `<https://api.github.com/users/u/repos?page=2>; rel="next", <https://api.github.com/users/u/repos?page=9>; rel="last"`
	if got := NextLink(header, base); got != "https://api.github.com/users/u/repos?page=2" {
		t.Errorf("NextLink = %q", got)
	}
	if got := NextLink(`<https://attacker.test/collect?page=2>; rel="next"`, base); got != "" {
		t.Errorf("off-host next link was accepted: %q", got)
	}
	if got := NextLink(`<https://api.github.com/x>; rel="prev"`, base); got != "" {
		t.Errorf("non-next relation was accepted: %q", got)
	}
	if got := NextLink(`</users/u?page=2>; rel="next"`, base); got != "https://api.github.com/users/u?page=2" {
		t.Errorf("relative next = %q", got)
	}
	if got := NextLink(`<http://api.github.com/x>; rel="next"`, base); got != "" {
		t.Errorf("downgraded scheme accepted: %q", got)
	}
}

// TestTokenStaysInsideTheBaseHost is the regression that matters: a first-party
// response that advertises an off-base next URL must not be followed, and must
// not carry the token anywhere else.
func TestTokenStaysInsideTheBaseHost(t *testing.T) {
	var (
		evilHits int
		evilAuth string
	)
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHits++
		evilAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer evil.Close()

	var baseHits int
	baseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		baseHits++
		if baseHits == 1 {
			w.Header().Set("Link", `<`+evil.URL+`/collect>; rel="next"`)
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer baseSrv.Close()

	client := baseSrv.Client()
	base, err := Base(baseSrv.URL)
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodGet, base.String()+"/users/u/repos", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := Do(client, req, "secret-token")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if got := NextLink(resp.Header.Get("Link"), base); got != "" {
		t.Errorf("next link escaped the base host: %q", got)
	}
	if got := resp.Request.Header.Get("Authorization"); got != "Bearer secret-token" {
		t.Errorf("loopback base should have received the token, got %q", got)
	}
	if evilHits != 0 || evilAuth != "" {
		t.Errorf("the off-host URL was fetched: hits=%d auth=%q", evilHits, evilAuth)
	}
}

// TestSendTokenRefusesPlainHTTPRemoteHost documents the other half of the rule,
// which an httptest server cannot express (it is always loopback).
func TestSendTokenRefusesPlainHTTPRemoteHost(t *testing.T) {
	if SendToken(mustParse(t, "http://example.invalid/x")) {
		t.Error("token allowed to a plain http remote host")
	}
	if !SendToken(mustParse(t, "https://example.invalid/x")) {
		t.Error("token refused over https")
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
