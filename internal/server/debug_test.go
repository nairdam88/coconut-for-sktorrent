package server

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

	"coconut/internal/fakenet"
	"coconut/internal/journal"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/torrent"
)

func (t tester) check() (out []sktorrent.Health, body string) {
	t.Helper()
	res, err := http.Post(t.url+"/debug/check", "application/json", strings.NewReader("{}"))
	testkit.Want(t.T, err, nil)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err, string(b))
	}
	return out, string(b)
}

func states(list []sktorrent.Health) (out []string) {
	for _, h := range list {
		out = append(out, fmt.Sprint(h.Login, " ", h.State, " ", h.Code, " ", h.Until > time.Now().UnixMilli()))
	}
	return out
}

func TestCheckSKTorrent(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Farma", Seeds: 3}}}
	x := start(t, w)
	searches := func() (n int) {
		w.Lock()
		defer w.Unlock()
		for _, c := range w.Calls {
			if strings.HasPrefix(c, "search ") {
				n++
			}
		}
		return n
	}
	got, _ := x.check()
	testkit.Want(t, states(got), "[0 ok 0 false]")
	testkit.Want(t, searches(), 1)

	x.send(`{"torbox":"good","user":"someone","password":"right"}`)
	x.send(`{"torbox":"good","user":"someone","password":"right"}`) // the same login in two setups is one login
	got, body := x.check()
	testkit.Want(t, states(got), "[1 ok 0 false]")
	testkit.Want(t, searches(), 2)
	for range 5 {
		x.check() // pressing again and again asks nothing
	}
	testkit.Want(t, searches(), 2)
	for _, secret := range []string{"someone", "right", "hash", "good"} {
		testkit.Want(t, strings.Contains(body, secret), false)
	}

	// A search has just worked: no request.
	x = start(t, w)
	x.app.skt.Search(t.Context(), sktorrent.Account{}, "Farma", "0")
	n := searches()
	got, _ = x.check()
	testkit.Want(t, []any{states(got), searches() - n}, "[[0 ok 0 false] 0]")

	// Refused: it says until when, and asks no more until then.
	w = &fakenet.World{Limited: true}
	x = start(t, w)
	got, _ = x.check()
	testkit.Want(t, states(got), "[0 limited 0 true]")
	for range 5 {
		got, _ = x.check()
	}
	testkit.Want(t, states(got), "[0 limited 0 true]")
	testkit.Want(t, searches(), 1)

	// Coconut's own limit is used up: no request.
	w = &fakenet.World{}
	x = start(t, w)
	l := x.app.skt.Limits(sktorrent.Account{}).Search
	l.Gap = 0
	for range 4 {
		l.Wait(t.Context())
	}
	got, _ = x.check()
	testkit.Want(t, states(got), "[0 used 0 true]")
	testkit.Want(t, searches(), 0)
}

// The line at the bottom of the debug page never asks SKTorrent.
func TestKnownWithoutAsking(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Farma", Seeds: 3}}}
	x := start(t, w)
	known := func() string {
		w.Lock()
		before := len(w.Calls)
		w.Unlock()
		b, _ := json.Marshal(x.json("/debug/known")["list"])
		var out []sktorrent.Health
		json.Unmarshal(b, &out)
		w.Lock()
		defer w.Unlock()
		testkit.Want(t, len(w.Calls), before)
		return fmt.Sprint(states(out), out[0].Since > 0)
	}
	search := func(text string) { x.app.skt.Search(t.Context(), sktorrent.Account{}, text, "0") }
	testkit.Want(t, known(), "[0 unknown 0 false] false")
	search("nothing like this") // no result, but a real page
	testkit.Want(t, known(), "[0 ok 0 false] false")
	w.Lock()
	w.Limited = true
	w.Unlock()
	time.Sleep(600 * time.Millisecond)
	short, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	x.app.skt.Search(short, sktorrent.Account{}, "Farma", "0")
	testkit.Want(t, known(), "[0 limited 0 true] true")
}

func TestCheckOtherAnswers(t *testing.T) {
	for status, state := range map[int]string{403: "refused 403 true", 503: "broken 503 false", 200: "odd 0 false", 0: "down 0 false"} {
		asked := 0
		x := startOn(t, &fakenet.World{}, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
			asked++
			if status == 0 {
				return nil, io.ErrUnexpectedEOF
			}
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("your address is banned")), Request: r}, nil
		}))
		x.check()
		got, _ := x.check()
		testkit.Want(t, []any{states(got), asked}, "[[0 "+state+"] 1]")
	}
}

func TestCheckOnlyAtHome(t *testing.T) {
	w := &fakenet.World{}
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
		testkit.Want(t, err, nil)
		testkit.Want(t, res.StatusCode, c.status)
	}
	r, _ := http.NewRequest("GET", x.url+"/debug/known", nil)
	r.Header.Set("X-Forwarded-For", "8.8.8.8")
	res, _ := http.DefaultClient.Do(r)
	testkit.Want(t, res.StatusCode, 404)
	testkit.Want(t, len(w.Calls), 0)
	page, _ := os.ReadFile("../../web/debug.js")
	for _, state := range []string{"ok", "limited", "used", "refused", "broken", "odd", "slow", "down"} {
		testkit.Want(t, []any{state, strings.Count(string(page), "\n      "+state+": [\"")}, "["+state+" 2]")
	}
}

func (t tester) journal() []journal.Entry {
	t.Helper()
	b, _ := json.Marshal(t.json("/debug/data")["list"])
	var out []journal.Entry
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDebugTellsWhy(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Farma S18E01 (SK)[1080p]", Seeds: 3}}}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","user":"someone","password":"right","options":{"exclude":["x265"]}}`)
	token := out["token"].(string)
	open := func(id string) journal.Entry {
		x.json("/u/" + token + "/stream/series/" + id + ".json")
		return x.journal()[0]
	}

	e := open("tt1:18:1")
	testkit.Want(t, []any{e.Kind, e.Title, e.Shown, e.Why}, "[search Farma S18E01 1 ]")
	e = open("tt1:18:2")
	testkit.Want(t, []any{e.Shown, e.Why}, "[0 episode]")
	last := e.Steps[len(e.Steps)-1]
	testkit.Want(t, []any{last.What, last.N, last.Of, last.Names}, "[episode 0 1 [Farma S18E01 (SK)[1080p]]]")

	x.send(`{"token":"` + token + `","options":{"exclude":["1080p"]}}`)
	e = open("tt1:18:1")
	testkit.Want(t, []any{e.Shown, e.Why, e.Steps[len(e.Steps)-1].What}, "[0 settings words]")

	b, _ := json.Marshal(x.json("/debug/data"))
	for _, secret := range []string{token, "good", "someone", "right", "hash"} {
		testkit.Want(t, strings.Contains(string(b), secret), false)
	}
}

func TestDebugNothingAndErrors(t *testing.T) {
	x := start(t, &fakenet.World{})
	_, out := x.send(`{"torbox":"good"}`)
	x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
	testkit.Want(t, x.journal()[0].Why, "nothing")
	x = start(t, &fakenet.World{Limited: true})
	_, out = x.send(`{"torbox":"good"}`)
	x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
	testkit.Want(t, x.journal()[0].Why, "limit")
	testkit.Want(t, x.journal()[0].Steps[1].Error, "limited")
}

func TestDebugOnlyAtHome(t *testing.T) {
	x := start(t, &fakenet.World{})
	for _, path := range []string{"/debug", "/debug/data"} {
		testkit.Want(t, x.open(x.url+path), "200 ")
		r, _ := http.NewRequest("GET", x.url+path, nil)
		r.Header.Set("X-Forwarded-For", "8.8.8.8")
		res, err := http.DefaultClient.Do(r)
		testkit.Want(t, err, nil)
		testkit.Want(t, res.StatusCode, 404)
	}
	res, _ := http.Get(x.url + "/debug/data?version=" + x.json("/debug/data")["version"].(string))
	testkit.Want(t, res.StatusCode, 204)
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
		w := &fakenet.World{}
		x := start(t, w)
		_, out := x.send(`{"torbox":"good","user":"` + user + `","password":"right"}`)
		w.Lock()
		w.Limited = true
		w.Unlock()
		x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
		testkit.Want(t, limits(x), "[SKTorrent "+why+" true]")
	}
	// Coconut's own limit, before SKTorrent refuses.
	x := start(t, &fakenet.World{})
	l := x.app.skt.Limits(sktorrent.Account{}).Search
	l.Gap = 0
	short, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for range 6 {
		l.Do(short, func() error { return nil })
	}
	testkit.Want(t, limits(x), "[SKTorrent guest 4 true]")
	testkit.Want(t, last(x), "limit SKTorrent guest 2") // the same one again is only counted
	// The others.
	answer := func(status int, body string) http.RoundTripper {
		return fakenet.Fake(func(r *http.Request) *http.Response {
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
		x := startOn(t, &fakenet.World{}, answer(c.status, c.body))
		switch {
		case strings.Contains(c.body, "error_code") || strings.HasPrefix(c.who, "Real"):
			x.app.realdebrid.CheckKey(t.Context(), "k")
		case strings.HasPrefix(c.who, "Wiki"):
			x.app.web.Send(t.Context(), "GET", "https://query.wikidata.org/sparql", nil, nil)
		case strings.HasPrefix(c.who, "TMDB"):
			x.app.web.Send(t.Context(), "GET", "https://api.themoviedb.org/3/find?api_key=secret", nil, nil)
		default:
			x.app.torbox.CheckKey(t.Context(), "k")
		}
		if c.who == "" {
			testkit.Want(t, len(x.journal()), 0)
		} else {
			testkit.Want(t, last(x), "limit "+c.who+" 1")
		}
	}
}

// The page goes from what was found to the result by taking the names away, so every one has to be there.
func TestDebugHasTheWholeWay(t *testing.T) {
	w := &fakenet.World{}
	for i, name := range []string{"Farma S18E01 (SK)[1080p] a", "Farma S18E01 (SK)[1080p] b", "Farma S18E01 (SK)[720p]", "Farma S18E01 (SK)[2160p]", "Farma S18E02 (SK)[1080p]", "Farma S18E01 (SK)[1080p] x265"} {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: testkit.Hash(fmt.Sprint(i + 1)), Name: name, Seeds: 9 - i})
	}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","options":{"exclude":["x265"],"res":["1080p","720p","sd"],"maxPerRes":1,"maxResults":1}}`)
	x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
	e, left, way := x.journal()[0], map[string]bool{}, []string{}
	for _, s := range e.Steps {
		switch s.What {
		case "all":
			for _, n := range s.Names {
				left[n] = true
			}
		case "names", "search", "picture":
			continue
		case "order":
			testkit.Want(t, len(s.Names), len(left))
		default:
			for _, n := range s.Names {
				testkit.Want(t, left[n], true)
				delete(left, n)
			}
		}
		way = append(way, fmt.Sprint(s.What, " ", s.Text, " ", len(left)))
		testkit.Want(t, len(left), s.N)
	}
	testkit.Want(t, strings.Join(way, "; "), "all  6; title  6; episode  5; words x265 4; res 1080p, 720p, sd 3; order ready, quality, lang, seeds, size 3; perres 1 2; most 1 1")
	testkit.Want(t, []any{len(left), e.Shown, left["Farma S18E01 (SK)[1080p] a"]}, "[1 1 true]")
	for _, s := range e.Steps {
		if s.What == "res" {
			testkit.Want(t, s.Values, "[2160p]")
		}
	}
}

// What counts in the limit of searches is on the page, with what it was for.
func TestDebugListsRequests(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Farma S18E01 (SK)[1080p]", Seeds: 5}}}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","options":{}}`)
	x.json("/u/" + out["token"].(string) + "/stream/series/tt1:18:1.json")
	if page := fmt.Sprint(x.json("/debug/data")["asked"]); !strings.Contains(page, "why:play") {
		t.Errorf("no request of the playback: %s", page)
	}
}
