// Package fetch is the only door to the internet, with a cache and a gentle pace.
package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"coconut/internal/text"
)

// Limit is when a server refused, or Coconut waits so that it does not. "why" picks the explanation and the advice.
type Limit struct {
	Who, Why string
	Wait     time.Duration
	Most     int
}

const userAgent = "Mozilla/5.0 (compatible; Coconut addon)"

// ErrKey: the service said that the key is wrong.
var ErrKey = errors.New("the service does not accept this key")

type StatusError struct{ Code int }

func (e StatusError) Error() string { return fmt.Sprintf("HTTP %d", e.Code) }

// Client is the only door to the internet, so tests can replace its transport.
type Client struct {
	client *http.Client
	Told   func(Limit) // a limit for the debug page
}

func (w *Client) Tell(l Limit) {
	if w.Told != nil {
		w.Told(l)
	}
}

// ownWords are the servers whose limits are explained where they are asked, with more than "too many requests".
var ownWords = []string{"sktorrent.eu", "api.torbox.app", "api.real-debrid.com"}

var serverNames = map[string]string{"query.wikidata.org": "Wikidata", "www.wikidata.org": "Wikidata", "www.csfd.cz": "ČSFD",
	"api.themoviedb.org": "TMDB", "api4.thetvdb.com": "TVDB", "v3-cinemeta.strem.io": "Cinemeta", "v2.sg.media-imdb.com": "IMDb"}

func New(rt http.RoundTripper) *Client {
	return &Client{client: &http.Client{Transport: rt, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.Context().Value(NoRedirect{}) != nil {
			return http.ErrUseLastResponse
		}
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return nil
	}}}
}

type NoRedirect struct{}

const maxBody = 32 << 20

func (w *Client) Send(ctx context.Context, method, address string, header map[string]string, body io.Reader) ([]byte, *http.Response, error) {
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
		if host := req.URL.Host; !text.Contains(ownWords, host) {
			why := "other"
			if serverNames[host] == "Wikidata" {
				why = "names"
			}
			w.Tell(Limit{Who: text.First(serverNames[host], host), Why: why, Wait: RetryAfter(after)})
		}
		return b, res, RateError{after}
	case res.StatusCode >= 400:
		return b, res, StatusError{res.StatusCode}
	}
	return b, res, nil
}

func (w *Client) GetJSON(ctx context.Context, timeout time.Duration, address string, header map[string]string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	b, _, err := w.Send(ctx, "GET", address, header, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func Query(base string, pairs ...string) string {
	q := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		q.Set(pairs[i], pairs[i+1])
	}
	return base + "?" + q.Encode()
}

func Bearer(key string) map[string]string { return map[string]string{"Authorization": "Bearer " + key} }

func PathEscape(s string) string { return strings.ReplaceAll(url.PathEscape(s), "+", "%2B") }
