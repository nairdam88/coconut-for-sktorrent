//go:build compare

package main

import (
	"net/http"
	"net/url"
	"os"
)

// Test build only: go build -tags compare. Every request goes through a recorder on this computer,
// so Coconut and the older addon search on exactly the same pages and the tracker is asked once.
func init() {
	to, err := url.Parse(os.Getenv("RECORDER"))
	if err != nil || to.Hostname() != "127.0.0.1" {
		panic("RECORDER must be an address on 127.0.0.1")
	}
	direct := http.DefaultTransport
	transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Path, r.URL.RawPath = "/"+r.URL.Host+r.URL.Path, ""
		r.URL.Scheme, r.URL.Host, r.Host = to.Scheme, to.Host, to.Host
		return direct.RoundTrip(r)
	})
	noLimits = true // the recorder keeps the pace
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
