// Package httpx holds the two rules that keep an API token from leaking to a
// host the caller never configured.
//
// Both came out of real code in this family: one tool followed a Link header's
// absolute URL across hosts while re-attaching Authorization on every hop, and
// a sibling tool fixed exactly that but the fix never spread. These are the
// guards, in one place, with the tests that caught it.
package httpx

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// DefaultGitHubAPI is used when no base URL is configured.
const DefaultGitHubAPI = "https://api.github.com"

// Base validates a configured API base URL. Anything that is not an absolute
// http(s) URL with a host is refused instead of being joined and guessed at.
func Base(raw string) (*url.URL, error) {
	if strings.TrimSpace(raw) == "" {
		raw = DefaultGitHubAPI
	}
	u, err := url.Parse(strings.TrimSuffix(raw, "/"))
	if err != nil {
		return nil, fmt.Errorf("httpx: bad base URL %q: %w", raw, err)
	}
	if u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("httpx: base URL %q must be an absolute http(s) URL", raw)
	}
	return u, nil
}

// SendToken reports whether a bearer token may be attached to a request for u.
// https is always allowed; http only for loopback, where a test server lives.
func SendToken(u *url.URL) bool {
	if u == nil {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
	default:
		return false
	}
	if strings.EqualFold(u.Hostname(), "localhost") {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}

// NextLink returns the rel="next" URL from a Link header, but only when it
// points at the same scheme and host as base. An empty result means stop.
func NextLink(linkHeader string, base *url.URL) string {
	if linkHeader == "" || base == nil {
		return ""
	}
	for _, part := range strings.Split(linkHeader, ",") {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		open, close := strings.Index(part, "<"), strings.Index(part, ">")
		if open < 0 || close < open {
			continue
		}
		candidate, err := url.Parse(part[open+1 : close])
		if err != nil {
			continue
		}
		if !candidate.IsAbs() {
			candidate = base.ResolveReference(candidate)
		}
		if candidate.Scheme != base.Scheme || candidate.Host != base.Host {
			return ""
		}
		return candidate.String()
	}
	return ""
}

// Do issues a GET with the standard headers, attaching token only when
// SendToken allows it for the request URL.
func Do(client *http.Client, req *http.Request, token string) (*http.Response, error) {
	if req.URL != nil && token != "" && SendToken(req.URL) {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(req)
}
