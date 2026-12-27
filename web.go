package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const userAgent = "Mozilla/5.0 (compatible; Coconut addon)"

type httpError struct{ status int }

func (e httpError) Error() string { return fmt.Sprintf("HTTP %d", e.status) }

// web is the only door to the internet, so tests can replace its transport.
type web struct {
	client *http.Client
	told   func(limit) // a limit for the debug page
}

func (w *web) tell(l limit) {
	if w.told != nil {
		w.told(l)
	}
}

// ownWords are the servers whose limits are explained where they are asked, with more than "too many requests".
var ownWords = []string{"sktorrent.eu", "api.torbox.app", "api.real-debrid.com"}

var serverNames = map[string]string{"query.wikidata.org": "Wikidata", "www.wikidata.org": "Wikidata", "www.csfd.cz": "ČSFD",
	"api.themoviedb.org": "TMDB", "api4.thetvdb.com": "TVDB", "v3-cinemeta.strem.io": "Cinemeta", "v2.sg.media-imdb.com": "IMDb"}

func newWeb(rt http.RoundTripper) *web {
	return &web{client: &http.Client{Transport: rt, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.Context().Value(noRedirect{}) != nil {
			return http.ErrUseLastResponse
		}
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return nil
	}}}
}

type noRedirect struct{}

const maxBody = 32 << 20

func (w *web) send(ctx context.Context, method, address string, header map[string]string, body io.Reader) ([]byte, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := w.client.Do(req)
	if err != nil {
		// The address may hold a key, so it never goes into an error text.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, nil, fmt.Errorf("%s: %w", req.URL.Host, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, res, err
	}
	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		after := res.Header.Get("Retry-After")
		if host := req.URL.Host; !contains(ownWords, host) {
			why := "other"
			if serverNames[host] == "Wikidata" {
				why = "names"
			}
			w.tell(limit{who: first(serverNames[host], host), why: why, wait: retryAfter(after)})
		}
		return b, res, rateError{after}
	case res.StatusCode >= 400:
		return b, res, httpError{res.StatusCode}
	}
	return b, res, nil
}

func (w *web) getJSON(ctx context.Context, timeout time.Duration, address string, header map[string]string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	b, _, err := w.send(ctx, "GET", address, header, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func query(base string, pairs ...string) string {
	q := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		q.Set(pairs[i], pairs[i+1])
	}
	return base + "?" + q.Encode()
}

// cache remembers results for a while. Several people asking for the same thing cause one request,
// and the work goes on even when the player that asked has already given up.
type cache[T any] struct {
	mu    sync.Mutex
	items map[string]*entry[T]
	max   int
}

type entry[T any] struct {
	done    chan struct{}
	value   T
	err     error
	expires time.Time
}

func newCache[T any](max int) *cache[T] { return &cache[T]{items: map[string]*entry[T]{}, max: max} }

func (c *cache[T]) get(ctx context.Context, key string, limit time.Duration, fn func(context.Context) (T, time.Duration, error)) (T, error) {
	c.mu.Lock()
	e := c.items[key]
	if e != nil {
		select {
		case <-e.done:
			if time.Now().After(e.expires) {
				e = nil
			}
		default:
		}
	}
	if e == nil {
		e = &entry[T]{done: make(chan struct{})}
		c.trim()
		c.items[key] = e
		go func() {
			work, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
			defer cancel()
			var ttl time.Duration
			defer func() {
				if r := recover(); r != nil {
					e.err, ttl = fmt.Errorf("internal error: %v", r), 0
				}
				e.expires = time.Now().Add(ttl)
				close(e.done)
			}()
			e.value, ttl, e.err = fn(work)
			if e.err != nil {
				ttl = 0
			}
		}()
	}
	c.mu.Unlock()
	select {
	case <-e.done:
		return e.value, e.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (c *cache[T]) trim() {
	if len(c.items) < c.max {
		return
	}
	now := time.Now()
	for k, e := range c.items {
		select {
		case <-e.done:
			if now.After(e.expires) || len(c.items) >= c.max {
				delete(c.items, k)
			}
		default:
		}
	}
}

func bearer(key string) map[string]string { return map[string]string{"Authorization": "Bearer " + key} }

func pathEscape(s string) string { return strings.ReplaceAll(url.PathEscape(s), "+", "%2B") }
