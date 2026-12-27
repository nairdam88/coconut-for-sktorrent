package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// world is the whole internet for the tests: fake SKTorrent, TorBox and title services.
type world struct {
	mu       sync.Mutex
	calls    []string
	torrents []Result
	file     []byte // the .torrent that download.php gives
	limited  bool   // SKTorrent answers 429
	shared   map[string]bool
	mine     []map[string]any
	queue    []map[string]any
	full     bool   // TorBox has no free slot
	wiki     string // the Wikidata item
	wikiDown bool
	sparql   string // answer of the query service, empty = out of order
	wikiBusy int    // so many answers only say that the search is busy
	bodies   string
	cine     string        // what Cinemeta finds by name
	hold     chan struct{} // the search for season 17 waits until this is closed
	about    string        // a torrent's own page
	rd       *fakeRD
}

func (w *world) RoundTrip(r *http.Request) (*http.Response, error) {
	if w.hold != nil && strings.HasSuffix(r.URL.Query().Get("search"), " S17") {
		<-w.hold
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	res := httptest.NewRecorder()
	q := r.URL.Query()
	note := func(f string, x ...any) { w.calls = append(w.calls, fmt.Sprintf(f, x...)) }
	tb := func(v any) { json.NewEncoder(res).Encode(map[string]any{"success": true, "data": v}) }
	body, _ := io.ReadAll(orBody(r.Body))
	w.bodies += string(body)
	switch path := r.URL.Host + r.URL.Path; {
	case path == "query.wikidata.org/sparql":
		switch w.sparql {
		case "":
			res.WriteHeader(503)
		case "429":
			note("sparql")
			res.WriteHeader(429)
		default:
			note("sparql")
			fmt.Fprintf(res, `{"results":{"bindings":[%s]}}`, w.sparql)
		}
	case strings.Contains(path, "wikidata"):
		note("wikidata %s", q.Get("action"))
		switch {
		case w.wikiBusy > 0:
			w.wikiBusy--
			fmt.Fprint(res, `{"error":{"code":"cirrussearch-too-busy-error"}}`)
		case w.wikiDown:
			res.WriteHeader(429)
		case q.Get("action") == "query" && w.wiki == "":
			fmt.Fprint(res, `{"query":{"search":[]}}`)
		case q.Get("action") == "query":
			fmt.Fprint(res, `{"query":{"search":[{"title":"Q1"}]}}`)
		default:
			fmt.Fprintf(res, `{"entities":{"Q1":%s}}`, w.wiki)
		}
	case strings.Contains(path, "cinemeta") && strings.Contains(path, "/catalog/"):
		fmt.Fprintf(res, `{"metas":[%s]}`, w.cine)
	case strings.HasSuffix(path, "details.php"):
		note("details")
		fmt.Fprint(res, w.about)
	case strings.Contains(path, "cinemeta"):
		fmt.Fprint(res, `{"meta":{"name":"Farma","year":"2008–","videos":[{"season":18,"released":"2020-01-01T00:00:00.000Z"},{"season":18,"released":"2020-01-01T00:00:00.000Z"},{"season":19,"released":"2020-01-01T00:00:00.000Z"},{"season":19,"released":"2999-01-01T00:00:00.000Z"}]}}`)
	case strings.Contains(path, "media-imdb"):
		fmt.Fprint(res, `{"d":[{"id":"tt1","l":"Farma"}]}`)
	case strings.HasPrefix(path, "api.themoviedb.org/3/"):
		if q.Get("api_key") != "tmgood" {
			res.WriteHeader(401)
			break
		}
		note("tmdb %s", strings.TrimPrefix(path, "api.themoviedb.org/3/"))
		switch {
		case strings.Contains(path, "/find/"):
			fmt.Fprint(res, `{"movie_results":[{"id":8}],"tv_results":[{"id":9}]}`)
		case strings.HasSuffix(path, "tv/9"):
			fmt.Fprint(res, `{"name":"Farm","original_name":"Farma","first_air_date":"2008-01-01","seasons":[{"season_number":0,"episode_count":3},{"season_number":1,"episode_count":10},{"season_number":2,"episode_count":20},{"season_number":3,"episode_count":5}],
				"last_episode_to_air":{"season_number":2,"episode_number":7},"external_ids":{"imdb_id":"tt77"},"translations":{"translations":[{"iso_639_1":"en","data":{"name":""}},{"iso_639_1":"cs","data":{"name":"Farma roku"}}]}}`)
		}
	case strings.HasPrefix(path, "api4.thetvdb.com/v4/"):
		note("tvdb %s", strings.TrimPrefix(path, "api4.thetvdb.com/v4/"))
		switch {
		case strings.HasSuffix(path, "login") && strings.Contains(string(body), "tvgood"):
			fmt.Fprint(res, `{"data":{"token":"tok"}}`)
		case r.Header.Get("Authorization") != "Bearer tok":
			res.WriteHeader(401)
		case strings.Contains(path, "/remoteid/"):
			fmt.Fprint(res, `{"data":[{"movie":{"id":3}},{"series":{"id":4}}]}`)
		case strings.HasSuffix(path, "series/4/translations/slk"):
			fmt.Fprint(res, `{"data":{"name":"Gazdovstvo"}}`)
		default:
			res.WriteHeader(404)
		}
	case strings.Contains(path, "csfd.cz"):
		note("csfd")
		fmt.Fprint(res, `<title>Making sure you're not a bot!</title>`)
	case strings.HasSuffix(path, "torrents_v2.php"):
		what := "search " + q.Get("search")
		if q.Get("category") != "0" {
			what = "list " + q.Get("category")
		}
		list := slices.Clone(w.torrents)
		if q.Get("by") == "ASC" {
			what += " oldest"
			slices.Reverse(list)
		}
		note("%s #%s", what, q.Get("page"))
		if w.limited {
			res.Header().Set("Retry-After", "60")
			res.WriteHeader(429)
			break
		}
		wanted, from, n := words(q.Get("search")), atoi(q.Get("page"))*24, 0
		for _, x := range list {
			if !strings.Contains(q.Get("search"), "csfd") && !strings.Contains(words(x.Name), wanted) {
				continue
			}
			if n++; n > from && n <= from+24 {
				fmt.Fprintf(res, `<td class=lista><a href=x><b>%[4]s</b></a><A HREF="details.php?name=x&id=%[1]s" title="Stiahni si %[4]s %[2]s"><img></A><br>Velkost 2 GB | Pridany 1/1/2026<br>Odosielaju : %[3]d<br></td>`, x.Hash, x.Name, x.Seeds, first(x.Category, "TV Pořad"))
			}
		}
		for i := range 20 { // the box with the latest comments is on every page
			fmt.Fprintf(res, `<td class=lista><a href="details.php?id=%040d&page=last" title="Thanks for S18E02">Farma</a></td>`, i)
		}
	case strings.HasSuffix(path, "download.php"):
		note("download %s", r.Header.Get("Cookie"))
		res.Write(w.file)
	case strings.HasSuffix(path, "login.php"):
		note("login")
		if strings.Contains(string(body), "pwd=right") {
			res.Header().Add("Set-Cookie", "uid=7; path=/")
			res.Header().Add("Set-Cookie", "pass=hash; path=/")
		}
		res.WriteHeader(302)
	case strings.HasSuffix(path, "user/me"):
		if r.Header.Get("Authorization") != "Bearer good" {
			res.WriteHeader(403)
			fmt.Fprint(res, `{"success":false,"error":"BAD_TOKEN","detail":"no"}`)
			break
		}
		tb(map[string]any{"plan": 1})
	case strings.HasSuffix(path, "checkcached"):
		list := []any{}
		for _, h := range strings.Split(q.Get("hash"), ",") {
			if w.shared[h] {
				list = append(list, map[string]string{"hash": h})
			}
		}
		tb(list)
	case strings.HasSuffix(path, "mylist"):
		tb(w.mine)
	case strings.HasSuffix(path, "createtorrent"):
		hash := ""
		if b := string(body); strings.Contains(b, "btih:") {
			hash = b[strings.Index(b, "btih:")+5:][:40]
			note("add magnet")
		} else {
			f, h, _ := parseForm(r, body)
			t, err := parseTorrent(f)
			if err != nil {
				return nil, err
			}
			hash = strings.TrimSuffix(h, ".torrent")
			note("add file %v", t.Trackers)
		}
		if w.full {
			w.queue = append(w.queue, map[string]any{"id": 9, "hash": hash})
			tb(map[string]any{"queued_id": 9})
			break
		}
		x := map[string]any{"id": 5, "hash": hash, "name": "pack", "cached": w.shared[hash], "eta": 500, "size": 100, "files": files("Farma/S18E01.mkv", "Farma/S18E02.mkv")}
		w.mine = append(w.mine, x)
		tb(map[string]any{"torrent_id": 5})
	case strings.HasSuffix(path, "getqueued"):
		tb(w.queue)
	case strings.HasSuffix(path, "controlqueued"):
		note("start queued")
		if w.full {
			res.WriteHeader(400)
			break
		}
		w.queue = nil
		tb(nil)
	case strings.HasSuffix(path, "controltorrent"):
		var v map[string]any
		json.Unmarshal(body, &v)
		note("%v %v", v["operation"], v["torrent_id"])
		tb(nil)
	case strings.HasSuffix(path, "requestdl"):
		note("link %s", q.Get("file_id"))
		tb("https://cdn.test/" + q.Get("file_id"))
	case w.rd != nil && strings.HasPrefix(path, "api.real-debrid.com/rest/1.0/"):
		w.rd.answer(res, r, strings.TrimPrefix(path, "api.real-debrid.com/rest/1.0/"), string(body), note)
	default:
		return nil, errors.New("not expected in a test: " + path)
	}
	out := res.Result()
	out.Request = r
	return out, nil
}

func orBody(b io.ReadCloser) io.Reader {
	if b == nil {
		return strings.NewReader("")
	}
	return b
}

func parseForm(r *http.Request, body []byte) ([]byte, string, error) {
	r.Body = io.NopCloser(bytes.NewReader(body))
	f, h, err := r.FormFile("file")
	if err != nil {
		return nil, "", err
	}
	b, err := io.ReadAll(f)
	return b, h.Filename, err
}

func files(paths ...string) []map[string]any {
	var out []map[string]any
	for i, p := range paths {
		out = append(out, map[string]any{"id": i, "name": p, "size": 100})
	}
	return out
}

func hash(c string) string { return strings.Repeat(c, 40) }

type tester struct {
	*testing.T
	w   *world
	app *app
	url string
}

func start(t *testing.T, w *world) tester {
	st, err := openStore(t.TempDir())
	want(t, err, nil)
	a := newApp(st, w)
	a.titles.wiki.pace.gap, a.titles.wiki.retry = 0, time.Millisecond
	a.torbox.poll, a.realdebrid.poll = time.Millisecond, time.Millisecond
	s := httptest.NewServer(a.handler())
	t.Cleanup(s.Close)
	return tester{t, w, a, s.URL}
}

func (t tester) profile(change func(*Settings)) string {
	set := Settings{TorBox: "good", Account: Account{"7", "hash", "me"}, Options: defaults()}
	if change != nil {
		change(&set)
	}
	token, err := t.app.store.save("", set)
	want(t.T, err, nil)
	return token
}

func (t tester) streams(token, id string) []Stream {
	t.Helper()
	res, err := http.Get(t.url + "/u/" + token + "/stream/series/" + url.PathEscape(id) + ".json")
	want(t.T, err, nil)
	defer res.Body.Close()
	var out struct{ Streams []Stream }
	want(t.T, json.NewDecoder(res.Body).Decode(&out), nil)
	return out.Streams
}

func (t tester) open(address string) string {
	t.Helper()
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(address)
	want(t.T, err, nil)
	res.Body.Close()
	return fmt.Sprint(res.StatusCode, " ", res.Header.Get("Location"))
}

func (t tester) called(part string) int {
	t.w.mu.Lock()
	defer t.w.mu.Unlock()
	return len(filter(t.w.calls, func(c string) bool { return strings.Contains(c, part) }))
}

func (t tester) send(body string) (int, map[string]any) {
	t.Helper()
	return t.post("/api/settings", body)
}

func (t tester) post(path, body string) (int, map[string]any) {
	t.Helper()
	res, err := http.Post(t.url+path, "application/json", strings.NewReader(body))
	want(t.T, err, nil)
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestReadyTorrentPlays(t *testing.T) {
	x := start(t, &world{torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01 [720p]", Seeds: 9}, {Hash: hash("b"), Name: "Farma S18 komplet [1080p]", Seeds: 1}, {Hash: hash("c"), Name: "Farma S17E01", Seeds: 1}, {Hash: hash("d"), Name: "Farmar hleda zenu S18E01", Seeds: 1}},
		shared: map[string]bool{hash("b"): true}})
	list := x.streams(x.profile(nil), "tt1:18:2")
	want(t, len(list), 1) // E01, another season and another show are out
	want(t, strings.Contains(list[0].Title, "~1.0 GB (🧩 2.0 GB)"), true)
	want(t, x.open(list[0].URL), "302 https://cdn.test/1")
	want(t, x.open(list[0].URL), "302 https://cdn.test/1")
	want(t, x.called("add magnet"), 1)
	want(t, x.called("link"), 1) // the second request of the player costs nothing
	want(t, x.called("download"), 0)
}

func TestNotReadySendsAnonymousFile(t *testing.T) {
	file := makeTorrent("Farma", "SECRET", "Farma.S18E01.mkv")
	parsed, _ := parseTorrent(file)
	for _, anonymous := range []bool{true, false} {
		x := start(t, &world{file: file, torrents: []Result{{Hash: parsed.Hash, Name: "Farma S18E01", Seeds: 9}},
			mine: []map[string]any{{"id": 3, "hash": parsed.Hash, "size": 0}}}) // an older try stuck on the ID
		list := x.streams(x.profile(func(s *Settings) { s.Anonymous = anonymous }), "tt1:18:1")
		want(t, strings.Contains(list[0].Name, "⏳"), true)
		x.w.mu.Lock()
		x.w.bodies = ""
		x.w.mu.Unlock()
		x.open(list[0].URL)
		want(t, x.called("add file"), 1)
		want(t, x.called("delete 3"), 1)
		want(t, strings.Contains(x.w.bodies, "SECRET"), !anonymous)
	}
}

func TestInfoVideos(t *testing.T) {
	x := start(t, &world{torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01", Seeds: 9}}})
	at := x.streams(x.profile(nil), "tt1:18:1")[0].URL
	want(t, x.open(at), "302 /web/video/nove.mp4") // at once, nothing is known yet
	want(t, x.called("add magnet"), 1)             // download.php gave no torrent
	x.app.clicks = newCache[string](10)
	want(t, x.open(at), "302 /web/video/10.mp4") // 500 s
	want(t, x.called("add magnet"), 1)
	for _, name := range append([]string{"dlho", "hlada", "nove", "pridany", "rad", "subor"}, "1", "180") {
		want(t, x.open(x.url+"/web/video/"+name+".mp4"), "200 ")
	}
}

func TestFullTorBoxQueues(t *testing.T) {
	x := start(t, &world{full: true, torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01", Seeds: 9}},
		mine: []map[string]any{{"id": 1, "hash": hash("e"), "active": true, "download_finished": true}}})
	want(t, x.open(x.streams(x.profile(nil), "tt1:18:1")[0].URL), "302 /web/video/rad.mp4")
	want(t, x.called("stop_seeding 1"), 1)
	want(t, len(x.app.torbox.wait), 1)
	x.w.mu.Lock()
	x.w.full = false
	x.w.mu.Unlock()
	x.app.torbox.round(t.Context()) // a slot is free again
	want(t, len(x.app.torbox.wait), 0)
	want(t, len(x.w.queue), 0)
}

func TestWrongEpisodeNeverPlays(t *testing.T) {
	x := start(t, &world{shared: map[string]bool{hash("a"): true}, torrents: []Result{{Hash: hash("a"), Name: "Farma S18 komplet"}}})
	want(t, x.open(x.streams(x.profile(nil), "tt1:18:7")[0].URL), "404 ")
}

func TestLongShowIsAskedExactly(t *testing.T) {
	w := &world{}
	for i := 70; i > 0; i-- {
		w.torrents = append(w.torrents, Result{Hash: fmt.Sprintf("%040x", i), Name: fmt.Sprintf("Farma S18E%02d", i), Seeds: 1})
	}
	x := start(t, w)
	token := x.profile(nil)
	want(t, len(x.streams(token, "tt1:18:1")), 1)
	want(t, fmt.Sprint(filter(w.calls, func(c string) bool { return strings.HasPrefix(c, "search") })), "[search Farma #0 search Farma S18E01 #0]")
	want(t, len(x.streams(token, "tt1:18:2")), 1)
	want(t, x.called("search"), 3) // next time only the exact search
}

func TestLimitIsRespectedAndTold(t *testing.T) {
	x := start(t, &world{limited: true})
	token := x.profile(nil)
	for range 3 {
		list := x.streams(token, "tt1:18:1")
		want(t, len(list), 1)
		want(t, strings.Contains(list[0].Title, "SKTorrent"), true)
		want(t, strings.HasSuffix(list[0].ExternalURL, "/configure"), true)
	}
	want(t, x.called("search"), 1) // nothing more is sent during the pause
	want(t, x.called("csfd"), 1)   // and a robot check is left alone
}

func TestNextEpisode(t *testing.T) {
	x := start(t, &world{shared: map[string]bool{hash("a"): true}, torrents: []Result{{Hash: hash("a"), Name: "Farma S18E02", Seeds: 9}, {Hash: hash("b"), Name: "Farma S19E01 [1080p]"}, {Hash: hash("c"), Name: "Farma S19E01 [720p]", Seeds: 4}}})
	token := x.profile(func(s *Settings) { s.NextEpisode = true })
	x.open(x.streams(token, "tt1:18:2")[0].URL)
	for range 200 {
		if x.called("add magnet") == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	want(t, x.w.mine[len(x.w.mine)-1]["hash"], hash("c")) // season 18 has 2 episodes; b has nobody to download from
}

func TestSettings(t *testing.T) {
	x := start(t, &world{})
	code, out := x.send(`{"options":{"maxResults":3},"torbox":"bad"}`)
	want(t, fmt.Sprint(code, out), "422 map[error:torbox]")
	code, out = x.send(`{"options":{},"user":"me","password":"wrong"}`)
	want(t, fmt.Sprint(code, out), "422 map[error:login]")
	code, out = x.send(`{"options":{"maxResults":3,"exclude":["CAM","CAM",""],"sort":["size","nonsense"]},"torbox":"good","user":"me","password":"right"}`)
	want(t, code, 200)
	token := out["token"].(string)
	want(t, out["torbox"], true)
	want(t, out["account"], "me")

	// The page never gets the key or the login back.
	res, _ := http.Get(x.url + "/api/settings/" + token)
	b, _ := io.ReadAll(res.Body)
	want(t, strings.Contains(string(b), "good") || strings.Contains(string(b), "hash"), false)

	// A later change keeps both, under the same link.
	code, out = x.send(`{"token":"` + token + `","options":{"maxResults":7}}`)
	want(t, []any{code, out["token"] == token, out["torbox"], out["account"]}, "[200 true true me]")
	set, _ := x.app.store.get(token)
	want(t, []any{set.TorBox, set.Account.UID, set.MaxResults, set.Anonymous}, "[good 7 7 false]")

	info, err := os.Stat(x.app.store.file)
	want(t, err, nil)
	want(t, info.Mode().Perm(), os.FileMode(0o600))
	again, err := openStore(strings.TrimSuffix(x.app.store.file, "/settings.json"))
	want(t, err, nil)
	want(t, len(again.all), 1)

	want(t, x.open(x.url+"/u/"+hash("a")[:32]+"/manifest.json"), "404 ")
	want(t, x.open(x.url+"/u/"+token+"/manifest.json"), "200 ")
	want(t, x.open(x.url+"/u/"+token+"/configure"), "200 ")
	res, _ = http.Post(x.url+"/api/settings", "text/plain", strings.NewReader(`{}`))
	want(t, res.StatusCode, 415)
}

func TestIDs(t *testing.T) {
	for id, w := range map[string]string{
		"tt123": "{tt123 false 0 0} true", "tt123:0:4": "{tt123 true 0 4} true", "tmdb:5:1:2": "{tmdb:5 true 1 2} true",
		"tvdb-5:1:2": "{tvdb:5 true 1 2} true", "tvdb:5:official:1:2": "{tvdb:5 true 1 2} true", `tt1" }`: "{ false 0 0} false", "kitsu:1": "{ false 0 0} false",
	} {
		r, ok := parseID(id)
		want(t, fmt.Sprintf("{%s %v %d %d} %v", r.ID, r.Series, r.Season, r.Episode, ok), w)
	}
}

func TestCSFDChoice(t *testing.T) {
	pageOf := func(items ...string) []csfdItem {
		h := ""
		for i := 0; i < len(items); i += 3 {
			h += `<header class="article-header"><h3><a href="` + items[i] + `" class="film-title-name">` + items[i+1] + `</a> <span class="film-title-info"><span class="info">` + items[i+2] + `</span></span></h3></header>`
		}
		return parseCSFD([]byte(h))
	}
	choose := func(items []csfdItem, name string, year int, series bool) string {
		id, sure := chooseCSFD(items, Title{Names: []string{name}, Year: year, Series: series})
		return fmt.Sprint(id, " ", sure)
	}
	danube := pageOf("/film/1683966-dunaj-pribeh/prehled/", "Dunaj, k vašim službám: Príbeh", "(2025)(TV film)",
		"/film/1287632-dunaj/1400167-season-3/prehled/", "Dunaj, k vašim službám - Season 3", "(2023)(série)",
		"/film/1287632-dunaj/prehled/", "Dunaj, k vašim službám", "(2023)(seriál)")
	want(t, choose(danube, "Dunaj, k vasim sluzbam", 2023, true), "1287632 true")
	party := pageOf("/film/1688989-party-shore-slovensko/prehled/", "Party Shore Slovensko", "(2025)(pořad)")
	want(t, choose(party, "Párty Shore Slovensko", 0, true), "1688989 true")
	want(t, choose(party, "Farma", 2008, true), " false")
	dune := pageOf("/film/1-duna/prehled/", "Duna", "(1984)", "/film/2-duna/prehled/", "Duna", "(2021)")
	want(t, choose(dune, "Duna", 2021, false), "2 true")
	want(t, choose(dune, "Duna", 0, false), "1 false")
	want(t, choose(pageOf("/film/254156-pocatek/prehled/", "Počátek", "(2010)"), "Inception", 2010, false), "254156 false")
}
