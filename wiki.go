package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Wikidata links IMDb, TMDB, TVDB and ČSFD numbers and has Czech and Slovak names.
// Its answers are kept on the disk for a month, so it is asked about a title only once.

type wikiData struct {
	CSFD  string   `json:"csfd,omitempty"`
	IMDb  string   `json:"imdb,omitempty"`
	Names []string `json:"names"`
	Time  int64    `json:"time"`
}

type wiki struct {
	web     *web
	retry   time.Duration
	pace    *limiter // Wikidata refuses many questions at once
	file    string
	mu      sync.Mutex
	known   map[string]wikiData
	pause   time.Time
	err     error     // why it is paused
	noQuery time.Time // the query service is out of order until then
}

const wikiKeep = 30 * 24 * time.Hour

// Wikimedia asks programs to say what they are.
var wikiAgent = "CoconutForSKTorrent/" + version + " (self-hosted Stremio addon)"

func newWiki(w *web, file string) *wiki {
	x := &wiki{web: w, retry: 1500 * time.Millisecond, pace: &limiter{gap: 350 * time.Millisecond, pause: &pause{}}, file: file, known: map[string]wikiData{}}
	if b, err := os.ReadFile(file); err == nil {
		json.Unmarshal(b, &x.known) // a broken file only means asking again
	}
	if x.known == nil {
		x.known = map[string]wikiData{}
	}
	return x
}

func (x *wiki) find(ctx context.Context, id string, series bool) (wikiData, error) {
	source, number, _ := strings.Cut(id, ":")
	property := ""
	switch {
	case strings.HasPrefix(id, "tt"):
		property, number = "P345", id
	case source == "tmdb" && series:
		property = "P4983"
	case source == "tmdb":
		property = "P4947"
	case source == "tvdb" && series:
		property = "P4835"
	default:
		return wikiData{Names: []string{}}, nil
	}
	key := property + "=" + number
	x.mu.Lock()
	d, ok := x.known[key]
	paused, why := time.Now().Before(x.pause), x.err
	x.mu.Unlock()
	if ok && time.Since(time.Unix(d.Time, 0)) < wikiKeep {
		return d, nil
	}
	if paused {
		return orOld(ok, d), why
	}
	fresh, err := x.ask(ctx, key)
	if wait := x.again(err); wait > 0 { // mostly it is only a short trouble
		select {
		case <-ctx.Done():
		case <-time.After(wait):
			fresh, err = x.ask(ctx, key)
		}
	}
	if err != nil {
		x.rest(err)
		return orOld(ok, d), err
	}
	if fresh.CSFD != "" || len(fresh.Names) > 0 {
		x.save(key, fresh)
	}
	return fresh, nil
}

// orOld is the old answer when there is one: better than nothing.
func orOld(ok bool, d wikiData) wikiData {
	if ok {
		return d
	}
	return wikiData{Names: []string{}}
}

var errWiki = errors.New("Wikidata gave no answer")

// again is how long to wait before the second try, 0 when it would not help.
func (x *wiki) again(err error) time.Duration {
	var limited rateError
	switch {
	case errors.As(err, &limited):
		if wait := retryAfter(limited.after); wait > 0 {
			if wait > 5*time.Second {
				return 0
			}
			return wait
		}
		return 2 * x.retry
	case errors.Is(err, errWiki):
		return x.retry
	}
	return 0
}

// rest stops asking for a while when the server says no.
func (x *wiki) rest(err error) {
	var limited rateError
	var status httpError
	d := time.Duration(0)
	switch {
	case errors.As(err, &limited):
		d = max(retryAfter(limited.after), 20*time.Second)
	case errors.As(err, &status) && (status.status == http.StatusForbidden || status.status >= 500):
		d = 5 * time.Minute
	default:
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.pause, x.err = time.Now().Add(d), err
}

func (x *wiki) get(ctx context.Context, limit time.Duration, address string, h map[string]string, out any) error {
	if _, err := x.pace.wait(ctx); err != nil {
		return err
	}
	x.mu.Lock()
	paused, why := time.Now().Before(x.pause), x.err
	x.mu.Unlock()
	if paused { // refused while this question waited for its turn
		return why
	}
	return x.web.getJSON(ctx, limit, address, h, out)
}

// ask needs one question to the query service. That one is sometimes out of order; only then the normal API
// is asked, which needs two. After "too many requests" nothing more is sent.
func (x *wiki) ask(ctx context.Context, key string) (wikiData, error) {
	x.mu.Lock()
	works := time.Now().After(x.noQuery)
	x.mu.Unlock()
	if works {
		out, err := x.askQuery(ctx, key)
		var limited rateError
		var status httpError
		if err == nil || ctx.Err() != nil || errors.As(err, &limited) || errors.As(err, &status) && status.status < 500 {
			return out, err
		}
		x.mu.Lock()
		x.noQuery = time.Now().Add(5 * time.Minute)
		x.mu.Unlock()
	}
	return x.askAPI(ctx, key)
}

func (x *wiki) askQuery(ctx context.Context, key string) (wikiData, error) {
	out := wikiData{Names: []string{}, Time: time.Now().Unix()}
	property, number, _ := strings.Cut(key, "=")
	ask := `SELECT DISTINCT ?i ?csfd ?imdb ?name WHERE { ?i wdt:` + property + ` "` + number + `". OPTIONAL { ?i wdt:P2529 ?csfd } OPTIONAL { ?i wdt:P345 ?imdb } ` +
		`OPTIONAL { ?i rdfs:label ?name FILTER(LANG(?name) IN ("cs","sk","en")) } } LIMIT 40`
	var data struct {
		Results *struct {
			Bindings []map[string]struct{ Value string }
		}
	}
	h := map[string]string{"User-Agent": wikiAgent, "Accept": "application/sparql-results+json"}
	if err := x.get(ctx, 3*time.Second, query("https://query.wikidata.org/sparql", "query", ask), h, &data); err != nil {
		return out, err
	}
	if data.Results == nil {
		return out, errWiki
	}
	items, csfd, imdb := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, b := range data.Results.Bindings {
		items[b["i"].Value] = true
		if v := b["csfd"].Value; digitsOnly.MatchString(v) {
			csfd[v], out.CSFD = true, v
		}
		if v := b["imdb"].Value; idRe.MatchString(v) {
			imdb[v], out.IMDb = true, v
		}
		if v := b["name"].Value; v != "" {
			out.Names = append(out.Names, v)
		}
	}
	if len(items) > 1 { // two different things share the number
		return wikiData{Names: []string{}, Time: out.Time}, nil
	}
	if len(csfd) != 1 {
		out.CSFD = ""
	}
	if len(imdb) != 1 {
		out.IMDb = ""
	}
	out.Names = unique(out.Names)
	return out, nil
}

func (x *wiki) askAPI(ctx context.Context, key string) (wikiData, error) {
	out, h := wikiData{Names: []string{}, Time: time.Now().Unix()}, map[string]string{"User-Agent": wikiAgent}
	const api = "https://www.wikidata.org/w/api.php"
	var list struct {
		Query *struct{ Search []struct{ Title string } }
	}
	if err := x.get(ctx, 5*time.Second, query(api, "action", "query", "list", "search", "srsearch", "haswbstatement:"+key, "srlimit", "5", "srprop", "", "format", "json"), h, &list); err != nil {
		return out, err
	}
	if list.Query == nil {
		return out, errWiki // its errors come with status 200
	}
	if len(list.Query.Search) != 1 { // unknown, or two different things share the number
		return out, nil
	}
	var data struct {
		Entities map[string]struct {
			Labels map[string]struct{ Value string }
			Claims map[string][]struct {
				Rank     string
				Mainsnak struct{ Datavalue struct{ Value any } }
			}
		}
	}
	id := list.Query.Search[0].Title
	if err := x.get(ctx, 5*time.Second, query(api, "action", "wbgetentities", "ids", id, "props", "labels|claims", "languages", "cs|sk|en", "format", "json"), h, &data); err != nil && data.Entities == nil {
		return out, err
	}
	e, ok := data.Entities[id]
	if !ok {
		return out, errWiki
	}
	only := func(property string, fits func(string) bool) string {
		found := map[string]bool{}
		value := ""
		for _, c := range e.Claims[property] {
			if v, ok := c.Mainsnak.Datavalue.Value.(string); ok && c.Rank != "deprecated" && fits(v) {
				found[v], value = true, v
			}
		}
		if len(found) != 1 {
			return ""
		}
		return value
	}
	out.CSFD = only("P2529", digitsOnly.MatchString)
	out.IMDb = only("P345", idRe.MatchString)
	for _, l := range []string{"cs", "sk", "en"} {
		if v := e.Labels[l].Value; v != "" {
			out.Names = append(out.Names, v)
		}
	}
	return out, nil
}

func (x *wiki) save(key string, d wikiData) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(x.known) >= 5000 {
		clear(x.known)
	}
	x.known[key] = d
	if x.file == "" {
		return
	}
	b, _ := json.Marshal(x.known)
	writeFile(x.file, b) // without it the server only asks again after a restart
}

// writeFile replaces a file in one step, so a crash never leaves half of it. Only this user may read it.
func writeFile(name string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+"-*") // made with 0600
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err2 := tmp.Close(); err == nil {
		err = err2
	}
	if err == nil {
		err = os.Rename(tmp.Name(), name)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
