package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (t tester) journal() []Entry {
	t.Helper()
	b, _ := json.Marshal(t.json("/debug/data")["list"])
	var out []Entry
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDebugTellsWhy(t *testing.T) {
	w := &world{torrents: []Result{{Hash: hash("1"), Name: "Farma S18E01 (SK)[1080p]", Seeds: 3}}}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","user":"someone","password":"right","options":{"exclude":["x265"]}}`)
	token := out["token"].(string)
	open := func(id string) Entry { x.json("/u/" + token + "/stream/series/" + id + ".json"); return x.journal()[0] }

	e := open("tt1:18:1")
	want(t, []any{e.Kind, e.Title, e.Shown, e.Why}, "[search Farma S18E01 1 ]")
	e = open("tt1:18:2")
	want(t, []any{e.Shown, e.Why}, "[0 episode]")
	last := e.Steps[len(e.Steps)-1]
	want(t, []any{last.What, last.N, last.Of, last.Names}, "[episode 0 1 [Farma S18E01 (SK)[1080p]]]")

	x.send(`{"token":"` + token + `","options":{"exclude":["1080p"]}}`)
	e = open("tt1:18:1")
	want(t, []any{e.Shown, e.Why, e.Steps[len(e.Steps)-1].What}, "[0 settings words]")

	b, _ := json.Marshal(x.json("/debug/data"))
	for _, secret := range []string{token, "good", "someone", "right", "hash"} {
		want(t, strings.Contains(string(b), secret), false)
	}
}

func TestDebugNothingAndErrors(t *testing.T) {
	x := start(t, &world{})
	_, out := x.send(`{"torbox":"good"}`)
	x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
	want(t, x.journal()[0].Why, "nothing")
	x = start(t, &world{limited: true})
	_, out = x.send(`{"torbox":"good"}`)
	x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
	want(t, x.journal()[0].Why, "limit")
	want(t, x.journal()[0].Steps[1].Error, "limited")
}

func TestDebugOnlyAtHome(t *testing.T) {
	x := start(t, &world{})
	for _, path := range []string{"/debug", "/debug/data"} {
		want(t, x.open(x.url+path), "200 ")
		r, _ := http.NewRequest("GET", x.url+path, nil)
		r.Header.Set("X-Forwarded-For", "8.8.8.8")
		res, err := http.DefaultClient.Do(r)
		want(t, err, nil)
		want(t, res.StatusCode, 404)
	}
	res, _ := http.Get(x.url + "/debug/data?version=" + x.json("/debug/data")["version"].(string))
	want(t, res.StatusCode, 204)
}

func TestJournalKeeps(t *testing.T) {
	file := filepath.Join(t.TempDir(), "debug.json")
	j := newJournal(file)
	for i := range 130 {
		j.add(Entry{Title: fmt.Sprint(i)})
	}
	want(t, []any{len(j.list), j.list[0].Title}, "[100 129]")
	want(t, []any{j.setKeep(20), len(j.list), j.list[0].Title}, "[true 20 129]")
	want(t, []any{j.setKeep(7), j.setKeep(-1)}, "[false false]")
	want(t, newJournal(file).keep, 20)
	j.setKeep(0)
	j.add(Entry{})
	want(t, len(j.list), 0)
}

func TestLimitsAreExplained(t *testing.T) {
	last := func(x tester) string {
		e := x.journal()[0]
		return fmt.Sprint(e.Kind, " ", e.Title, " ", e.Why, " ", e.Count)
	}
	limits := func(x tester) (out []string) {
		for _, e := range x.journal() {
			if e.Kind == "limit" {
				out = append(out, fmt.Sprint(e.Title, " ", e.Why, " ", e.Most, " ", e.Wait > 0))
			}
		}
		return out
	}
	// SKTorrent refuses, a guest and an account get another advice.
	for user, why := range map[string]string{"": "guest429 4", "someone": "account429 9"} {
		w := &world{}
		x := start(t, w)
		_, out := x.send(`{"torbox":"good","user":"` + user + `","password":"right"}`)
		w.mu.Lock()
		w.limited = true
		w.mu.Unlock()
		x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
		want(t, limits(x), "[SKTorrent "+why+" true]")
	}
	// Coconut's own limit, before SKTorrent refuses.
	x := start(t, &world{})
	l := x.app.skt.limits(Account{}).search
	l.gap = 0
	short, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for range 6 {
		l.do(short, func() error { return nil })
	}
	want(t, limits(x), "[SKTorrent guest 4 true]")
	want(t, last(x), "limit SKTorrent guest 2") // the same one again is only counted
	// The others.
	answer := func(status int, body string) http.RoundTripper {
		return fake(func(r *http.Request) *http.Response {
			return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": {"30"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
		})
	}
	for _, c := range []struct {
		status    int
		body, who string
	}{
		{429, `slow down`, "TorBox tbrate"}, {400, `{"success":false,"error":"MONTHLY_LIMIT","detail":"x"}`, "TorBox tbmonth"},
		{429, `{"success":false,"error":"COOLDOWN_LIMIT","detail":"x"}`, "TorBox tbcool"}, {429, `{"success":false,"error":"","detail":"x"}`, "TorBox tbrate"},
		{400, `{"success":false,"error":"BAD_TOKEN","detail":"x"}`, ""},
		{503, `{"error":"too_many_active_downloads","error_code":21}`, "Real-Debrid rdactive"}, {429, `{"error":"too_many_requests","error_code":34}`, "Real-Debrid rdrate"},
		{429, `no`, "Real-Debrid rdrate"}, {403, `{"error":"infringing_file","error_code":35}`, ""},
		{429, ``, "Wikidata names"}, {429, ``, "TMDB other"},
	} {
		x := start(t, &world{})
		x.app.skt.web.client.Transport = answer(c.status, c.body)
		switch {
		case strings.Contains(c.body, "error_code") || strings.HasPrefix(c.who, "Real"):
			x.app.realdebrid.call(t.Context(), "k", "GET", "user", nil, "", nil)
		case strings.HasPrefix(c.who, "Wiki"):
			x.app.skt.web.send(t.Context(), "GET", "https://query.wikidata.org/sparql", nil, nil)
		case strings.HasPrefix(c.who, "TMDB"):
			x.app.skt.web.send(t.Context(), "GET", "https://api.themoviedb.org/3/find?api_key=secret", nil, nil)
		default:
			x.app.torbox.call(t.Context(), "k", "GET", "user/me", nil, "", nil)
		}
		if c.who == "" {
			want(t, len(x.journal()), 0)
		} else {
			want(t, last(x), "limit "+c.who+" 1")
		}
	}
}

type fake func(*http.Request) *http.Response

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// The page has an explanation and an advice for every limit, in all three languages.
func TestPageExplainsLimits(t *testing.T) {
	page, _ := os.ReadFile("web/debug.js")
	why := []string{"guest", "account", "own", "guest429", "account429", "own429", "login", "list", "tbrate", "names", "other"}
	for _, x := range tbLimits {
		why = append(why, x)
	}
	for _, x := range rdLimits {
		why = append(why, x)
	}
	for _, x := range why {
		want(t, []any{x, strings.Count(string(page), "\n      "+x+": [")}, "["+x+" 3]")
	}
}
