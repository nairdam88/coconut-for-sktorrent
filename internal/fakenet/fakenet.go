// Package fakenet is a made-up internet for the tests: SKTorrent, TorBox, Real-Debrid and title services.
package fakenet

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"coconut/internal/text"
	"coconut/internal/torrent"
)

// World is the whole internet for the tests: fake SKTorrent, TorBox and title services.
type World struct {
	sync.Mutex
	Calls    []string
	Torrents []torrent.Result
	File     []byte // the .torrent that download.php gives
	Limited  bool   // SKTorrent answers 429
	Shared   map[string]bool
	Mine     []map[string]any
	Queue    []map[string]any
	Holds    []string // the files of a torrent, usually two episodes of Farma
	Full     bool     // TorBox has no free slot
	Wiki     string   // the Wikidata item
	WikiDown bool
	Sparql   string // answer of the query service, empty = out of order
	WikiBusy int    // so many answers only say that the search is busy
	Bodies   string
	Cine     string                          // what Cinemeta finds by name
	Hold     chan struct{}                   // the search for season 17 waits until this is closed
	About    string                          // a torrent's own page
	NoNames  bool                            // SKTorrent has no suggestions any more
	Slow     func(path string) time.Duration // how long an answer takes
	RD       *RealDebrid
}

func (w *World) RoundTrip(r *http.Request) (*http.Response, error) {
	if w.Hold != nil && strings.HasSuffix(r.URL.Query().Get("search"), " S17") {
		<-w.Hold
	}
	if w.Slow != nil {
		time.Sleep(w.Slow(r.URL.Path))
	}
	w.Lock()
	defer w.Unlock()
	res := httptest.NewRecorder()
	q := r.URL.Query()
	note := func(f string, x ...any) { w.Calls = append(w.Calls, fmt.Sprintf(f, x...)) }
	tb := func(v any) { json.NewEncoder(res).Encode(map[string]any{"success": true, "data": v}) }
	body, _ := io.ReadAll(orBody(r.Body))
	w.Bodies += string(body)
	switch path := r.URL.Host + r.URL.Path; {
	case path == "query.wikidata.org/sparql":
		switch w.Sparql {
		case "":
			res.WriteHeader(503)
		case "429":
			note("sparql")
			res.WriteHeader(429)
		default:
			note("sparql")
			fmt.Fprintf(res, `{"results":{"bindings":[%s]}}`, w.Sparql)
		}
	case strings.Contains(path, "wikidata"):
		note("wikidata %s", q.Get("action"))
		switch {
		case w.WikiBusy > 0:
			w.WikiBusy--
			fmt.Fprint(res, `{"error":{"code":"cirrussearch-too-busy-error"}}`)
		case w.WikiDown:
			res.WriteHeader(429)
		case q.Get("action") == "query" && w.Wiki == "":
			fmt.Fprint(res, `{"query":{"search":[]}}`)
		case q.Get("action") == "query":
			fmt.Fprint(res, `{"query":{"search":[{"title":"Q1"}]}}`)
		default:
			fmt.Fprintf(res, `{"entities":{"Q1":%s}}`, w.Wiki)
		}
	case strings.Contains(path, "cinemeta") && strings.Contains(path, "/catalog/"):
		fmt.Fprintf(res, `{"metas":[%s]}`, w.Cine)
	case strings.HasSuffix(path, "details.php"):
		note("details")
		fmt.Fprint(res, w.About)
	case strings.Contains(path, "cinemeta"):
		fmt.Fprint(res, `{"meta":{"name":"Farma","year":"2008–","videos":[{"season":18,"released":"2020-01-01T00:00:00.000Z"},{"season":18,"released":"2020-01-01T00:00:00.000Z"},{"season":19,"released":"2020-01-01T00:00:00.000Z"},{"season":19,"released":"2999-01-01T00:00:00.000Z"}]}}`)
	case strings.Contains(path, "media-imdb"):
		fmt.Fprint(res, `{"d":[{"id":"tt1","l":"Farma"}]}`)
	case strings.HasSuffix(path, "/data/czsk.json"):
		fmt.Fprint(res, `{"list":8744430,"films":{"3":{"poster":"https://p/3.jpg"},"1":{"background":"https://p/1.jpg"}}}`)
	case strings.HasPrefix(path, "api.themoviedb.org/3/"):
		if q.Get("api_key") != "tmgood" {
			res.WriteHeader(401)
			break
		}
		note("tmdb %s", strings.TrimPrefix(path, "api.themoviedb.org/3/"))
		switch {
		case strings.HasSuffix(path, "/list/8744430"):
			fmt.Fprint(res, `{"total_pages":1,"items":[
				{"id":1,"title":"Jeden hlas","release_date":"2001-01-01","vote_average":10,"vote_count":1,"popularity":1,"poster_path":"/a.jpg"},
				{"id":2,"title":"Obľúbený","release_date":"1999-01-01","vote_average":8,"vote_count":500,"popularity":9,"backdrop_path":"/wide.jpg"},
				{"id":3,"title":"Priemer","release_date":"2999-01-01","vote_average":5,"vote_count":900,"popularity":5}]}`)
		case strings.HasSuffix(path, "movie/1") && q.Get("append_to_response") == "release_dates":
			fmt.Fprint(res, `{"release_dates":{"results":[{"iso_3166_1":"CZ","release_dates":[{"certification":"15+"}]}]}}`)
		case strings.HasSuffix(path, "movie/3") && q.Get("append_to_response") == "release_dates":
			fmt.Fprint(res, `{}`)
		case strings.HasSuffix(path, "movie/2") && q.Get("append_to_response") == "release_dates":
			fmt.Fprint(res, `{"imdb_id":"tt2","release_dates":{"results":[{"iso_3166_1":"SK","release_dates":[{"certification":"12"}]}]}}`)
		case strings.HasSuffix(path, "movie/2") && q.Get("append_to_response") != "":
			fmt.Fprint(res, `{"overview":"O filme","runtime":89,"genres":[{"name":"Komédia"}],"credits":{"cast":[{"name":"Herec","character":"Eda","profile_path":"/h.jpg"}],"crew":[{"name":"Režisér","job":"Director"}]},"images":{"logos":[{"file_path":"/en.png","iso_639_1":"en"},{"file_path":"/cs.png","iso_639_1":"cs"}]},"release_dates":{"results":[{"iso_3166_1":"KR","release_dates":[{"certification":"19"}]},{"iso_3166_1":"CZ","release_dates":[{"certification":"15+"}]},{"iso_3166_1":"SK","release_dates":[{"certification":""},{"certification":"12"}]}]}}`)
		case strings.HasSuffix(path, "movie/2"):
			fmt.Fprint(res, `{"imdb_id":"tt2"}`)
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
	case strings.HasSuffix(path, "/search.php"): // the suggestions of SKTorrent's own search box
		note("suggest %s", q.Get("term"))
		names, words := []string{}, strings.Fields(text.Words(q.Get("term")))
		for _, x := range w.Torrents {
			unsought := func(s string) bool {
				return len([]rune(s)) < 3 || strings.Contains(" for from how the who with ", " "+s+" ")
			}
			in, fits := slices.DeleteFunc(strings.Fields(text.Words(x.Name)), unsought), false
			for _, word := range words {
				if unsought(word) {
					continue
				}
				if fits = slices.ContainsFunc(in, func(s string) bool { return strings.HasPrefix(s, word) }); !fits {
					break
				}
			}
			if fits && len(names) < 30 && len(q.Get("term")) > 3 {
				names = append(names, html.EscapeString(x.Name))
			}
		}
		if w.NoNames {
			res.WriteHeader(404)
			break
		}
		json.NewEncoder(res).Encode(names)
	case strings.HasSuffix(path, "torrents_v2.php"):
		what := "search " + q.Get("search")
		if q.Get("category") != "0" {
			what = "list " + q.Get("category")
		}
		list := slices.Clone(w.Torrents)
		if q.Get("by") == "ASC" {
			what += " oldest"
			slices.Reverse(list)
		}
		note("%s #%s", what, q.Get("page"))
		if w.Limited {
			res.Header().Set("Retry-After", "60")
			res.WriteHeader(429)
			break
		}
		wanted, from, n := text.Words(q.Get("search")), text.Atoi(q.Get("page"))*24, 0
		for _, x := range list {
			if !strings.Contains(q.Get("search"), "csfd") && !strings.Contains(text.Words(x.Name), wanted) {
				continue
			}
			if n++; n > from && n <= from+24 {
				fmt.Fprintf(res, `<td class=lista><a href=x><b>%[4]s</b></a><A HREF="details.php?name=x&id=%[1]s" title="Stiahni si %[4]s %[2]s"><img></A><br>Velkost 2 GB | Pridany 1/1/2026<br>Odosielaju : %[3]d<br></td>`, x.Hash, x.Name, x.Seeds, text.First(x.Category, "TV Pořad"))
			}
		}
		for i := range 20 { // the box with the latest comments is on every page
			fmt.Fprintf(res, `<td class=lista><a href="details.php?id=%040d&page=last" title="Thanks for S18E02">Farma</a></td>`, i)
		}
	case strings.HasSuffix(path, "download.php"):
		note("download %s", r.Header.Get("Cookie"))
		res.Write(w.File)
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
			if w.Shared[h] {
				list = append(list, map[string]string{"hash": h})
			}
		}
		tb(list)
	case strings.HasSuffix(path, "mylist"):
		tb(w.Mine)
	case strings.HasSuffix(path, "createtorrent"):
		hash := ""
		if b := string(body); strings.Contains(b, "btih:") {
			hash = b[strings.Index(b, "btih:")+5:][:40]
			note("add magnet")
		} else {
			f, h, _ := parseForm(r, body)
			t, err := torrent.ParseTorrent(f)
			if err != nil {
				return nil, err
			}
			hash = strings.TrimSuffix(h, ".torrent")
			note("add file %v", t.Trackers)
		}
		if w.Full {
			w.Queue = append(w.Queue, map[string]any{"id": 9, "hash": hash})
			tb(map[string]any{"queued_id": 9})
			break
		}
		x := map[string]any{"id": 5, "hash": hash, "name": "pack", "cached": w.Shared[hash], "eta": 500, "size": 100, "files": files("Farma/S18E01.mkv", "Farma/S18E02.mkv")}
		if w.Holds != nil {
			x["files"] = files(w.Holds...)
		}
		w.Mine = append(w.Mine, x)
		tb(map[string]any{"torrent_id": 5})
	case strings.HasSuffix(path, "getqueued"):
		tb(w.Queue)
	case strings.HasSuffix(path, "controlqueued"):
		note("start queued")
		if w.Full {
			res.WriteHeader(400)
			break
		}
		w.Queue = nil
		tb(nil)
	case strings.HasSuffix(path, "controltorrent"):
		var v map[string]any
		json.Unmarshal(body, &v)
		note("%v %v", v["operation"], v["torrent_id"])
		tb(nil)
	case strings.HasSuffix(path, "requestdl"):
		note("link %s", q.Get("file_id"))
		tb("https://cdn.test/" + q.Get("file_id"))
	case w.RD != nil && strings.HasPrefix(path, "api.real-debrid.com/rest/1.0/"):
		w.RD.answer(res, r, strings.TrimPrefix(path, "api.real-debrid.com/rest/1.0/"), string(body), note)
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

type Trip func(*http.Request) (*http.Response, error)

func (f Trip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type Fake func(*http.Request) *http.Response

func (f Fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
