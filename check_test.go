package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func (t tester) check() (out []health, body string) {
	t.Helper()
	res, err := http.Post(t.url+"/debug/check", "application/json", strings.NewReader("{}"))
	want(t.T, err, nil)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err, string(b))
	}
	return out, string(b)
}

func states(list []health) (out []string) {
	for _, h := range list {
		out = append(out, fmt.Sprint(h.Login, " ", h.State, " ", h.Code, " ", h.Until > time.Now().UnixMilli()))
	}
	return out
}

func TestCheckSKTorrent(t *testing.T) {
	w := &world{torrents: []Result{{Hash: hash("1"), Name: "Farma", Seeds: 3}}}
	x := start(t, w)
	searches := func() (n int) {
		w.mu.Lock()
		defer w.mu.Unlock()
		for _, c := range w.calls {
			if strings.HasPrefix(c, "search ") {
				n++
			}
		}
		return n
	}
	got, _ := x.check()
	want(t, states(got), "[0 ok 0 false]")
	want(t, searches(), 1)

	x.send(`{"torbox":"good","user":"someone","password":"right"}`)
	x.send(`{"torbox":"good","user":"someone","password":"right"}`) // the same login in two setups is one login
	got, body := x.check()
	want(t, states(got), "[1 ok 0 false]")
	want(t, searches(), 2)
	for range 5 {
		x.check() // pressing again and again asks nothing
	}
	want(t, searches(), 2)
	for _, secret := range []string{"someone", "right", "hash", "good"} {
		want(t, strings.Contains(body, secret), false)
	}

	// A search has just worked: no request.
	x = start(t, w)
	x.app.skt.search(t.Context(), Account{}, "Farma", "0")
	n := searches()
	got, _ = x.check()
	want(t, []any{states(got), searches() - n}, "[[0 ok 0 false] 0]")

	// Refused: it says until when, and asks no more until then.
	w = &world{limited: true}
	x = start(t, w)
	got, _ = x.check()
	want(t, states(got), "[0 limited 0 true]")
	for range 5 {
		got, _ = x.check()
	}
	want(t, states(got), "[0 limited 0 true]")
	want(t, searches(), 1)

	// Coconut's own limit is used up: no request.
	w = &world{}
	x = start(t, w)
	l := x.app.skt.guests.search
	for range 4 {
		l.starts = append(l.starts, time.Now())
	}
	got, _ = x.check()
	want(t, states(got), "[0 used 0 true]")
	want(t, searches(), 0)
}

// The line at the bottom of the debug page never asks SKTorrent.
func TestKnownWithoutAsking(t *testing.T) {
	w := &world{torrents: []Result{{Hash: hash("1"), Name: "Farma", Seeds: 3}}}
	x := start(t, w)
	known := func() string {
		w.mu.Lock()
		before := len(w.calls)
		w.mu.Unlock()
		b, _ := json.Marshal(x.json("/debug/known")["list"])
		var out []health
		json.Unmarshal(b, &out)
		w.mu.Lock()
		defer w.mu.Unlock()
		want(t, len(w.calls), before)
		return fmt.Sprint(states(out), out[0].Since > 0)
	}
	search := func(text string) { x.app.skt.search(t.Context(), Account{}, text, "0") }
	want(t, known(), "[0 unknown 0 false] false")
	search("nothing like this") // no result, but a real page
	want(t, known(), "[0 ok 0 false] false")
	w.mu.Lock()
	w.limited = true
	w.mu.Unlock()
	time.Sleep(600 * time.Millisecond)
	short, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	x.app.skt.search(short, Account{}, "Farma", "0")
	want(t, known(), "[0 limited 0 true] true")
	p := x.app.skt.guests.search.pause
	p.mu.Lock()
	p.until = time.Now() // the pause is over, but nobody asked yet
	p.mu.Unlock()
	want(t, known(), "[0 limited 0 false] true")
	w.mu.Lock()
	w.limited = false
	w.mu.Unlock()
	search("Farma x")
	want(t, known(), "[0 ok 0 false] false")
}

func TestCheckOtherAnswers(t *testing.T) {
	for status, state := range map[int]string{403: "refused 403 true", 503: "broken 503 false", 200: "odd 0 false", 0: "down 0 false"} {
		x := start(t, &world{})
		asked := 0
		x.app.skt.web.client.Transport = trip(func(r *http.Request) (*http.Response, error) {
			asked++
			if status == 0 {
				return nil, io.ErrUnexpectedEOF
			}
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("your address is banned")), Request: r}, nil
		})
		x.check()
		got, _ := x.check()
		want(t, []any{states(got), asked}, "[[0 "+state+"] 1]")
	}
}

type trip func(*http.Request) (*http.Response, error)

func (f trip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCheckOnlyAtHome(t *testing.T) {
	w := &world{}
	x := start(t, w)
	for _, c := range []struct {
		kind, from string
		status     int
	}{{"application/json", "8.8.8.8", 404}, {"text/plain", "", 415}} {
		r, _ := http.NewRequest("POST", x.url+"/debug/check", strings.NewReader("{}"))
		r.Header.Set("Content-Type", c.kind)
		if c.from != "" {
			r.Header.Set("X-Forwarded-For", c.from)
		}
		res, err := http.DefaultClient.Do(r)
		want(t, err, nil)
		want(t, res.StatusCode, c.status)
	}
	r, _ := http.NewRequest("GET", x.url+"/debug/known", nil)
	r.Header.Set("X-Forwarded-For", "8.8.8.8")
	res, _ := http.DefaultClient.Do(r)
	want(t, res.StatusCode, 404)
	want(t, len(w.calls), 0)
	page, _ := os.ReadFile("web/debug.js")
	for _, state := range []string{"ok", "limited", "used", "refused", "broken", "odd", "slow", "down"} {
		want(t, []any{state, strings.Count(string(page), "\n      "+state+": [\"")}, "["+state+" 2]")
	}
}
