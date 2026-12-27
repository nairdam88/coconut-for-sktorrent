package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Finds the names, the year and the ČSFD page of a title. No key is needed:
// Cinemeta and IMDb give names, Wikidata links the databases and adds Czech and Slovak names.

type Title struct {
	ID       string // tt123, tmdb:123 or tvdb:123
	Series   bool
	Names    []string
	Year     int
	Counts   map[int]int // aired episodes by season
	CSFD     string
	CSFDSure bool   // torrents found through this ČSFD link need no check by name
	Trouble  []Step // services that did not answer, so names may be missing
}

type titles struct {
	web       *web
	cache     *cache[Title]
	found     *cache[*cineItem]
	films     *cache[*Meta]
	wiki      *wiki
	keyed     *keyed
	mu        sync.Mutex
	csfdPause time.Time
}

func newTitles(w *web) *titles {
	return &titles{web: w, cache: newCache[Title](2000), found: newCache[*cineItem](5000), films: newCache[*Meta](500), wiki: newWiki(w, ""), keyed: &keyed{web: w, tokens: map[string]tvdbToken{}}}
}

type Request struct {
	ID              string
	Series          bool
	Season, Episode int
	Names           []string // of a title that is in no database
	Year            int
	Only            *Result // exactly this torrent
	Keys            titleKeys
}

var idRe = regexp.MustCompile(`^(?:(tt\d{1,12})|(tmdb|tvdb)[-: ]?(\d{1,12})(?::official)?)(?::(\d{1,4}):(\d{1,5}))?$`)

func parseID(id string) (Request, bool) {
	if r, ok := parseOwnID(id); ok {
		return r, true
	}
	m := idRe.FindStringSubmatch(id)
	if m == nil {
		return Request{}, false
	}
	r := Request{ID: m[1], Series: m[4] != "", Season: atoi(m[4]), Episode: atoi(m[5])}
	if r.ID == "" {
		r.ID = m[2] + ":" + m[3]
	}
	return r, true
}

// of finds the title of a request; our own ids already hold the names.
func (t *titles) of(ctx context.Context, r Request) (Title, error) {
	switch {
	case r.Only != nil:
		return Title{ID: r.ID, Series: r.Series, Names: []string{withoutLabels(r.Only.Name)}}, nil
	case r.Names != nil:
		return Title{ID: r.ID, Series: r.Series, Names: r.Names, Year: r.Year}, nil
	}
	return t.find(ctx, r.ID, r.Series, r.Keys)
}

func (t *titles) find(ctx context.Context, id string, series bool, keys titleKeys) (Title, error) {
	return t.cache.get(ctx, fmt.Sprint(id, series, keys.TMDB != "", keys.TVDB != ""), 20*time.Second, func(ctx context.Context) (Title, time.Duration, error) {
		out := Title{ID: id, Series: series}
		imdb := ""
		if strings.HasPrefix(id, "tt") {
			imdb = id
		}
		var wiki wikiData
		var wikiErr error
		var cine Title
		var suggested string
		if imdb == "" { // the other names hang on the IMDb number
			wiki, wikiErr = t.wiki.find(ctx, id, series)
			imdb = wiki.IMDb
		}
		var tmdb, tvdb extra
		var tmdbErr, tvdbErr error
		if imdb == "" && keys.TMDB != "" {
			tmdb, tmdbErr = t.keyed.tmdb(ctx, keys.TMDB, id, series)
			imdb = tmdb.imdb
		}
		var wg sync.WaitGroup
		if wiki.Names == nil && strings.HasPrefix(id, "tt") {
			wg.Go(func() { wiki, wikiErr = t.wiki.find(ctx, id, series) })
		}
		if tmdb.names == nil && tmdbErr == nil && keys.TMDB != "" {
			wg.Go(func() { tmdb, tmdbErr = t.keyed.tmdb(ctx, keys.TMDB, id, series) })
		}
		if keys.TVDB != "" {
			wg.Go(func() { tvdb, tvdbErr = t.keyed.tvdb(ctx, keys.TVDB, id, series) })
		}
		if imdb != "" {
			wg.Go(func() { cine = t.cinemeta(ctx, imdb, series) })
			wg.Go(func() { suggested = t.suggestion(ctx, imdb) })
		}
		wg.Wait()

		out.Year, out.Counts = cine.Year, cine.Counts
		if out.Year == 0 {
			out.Year = tmdb.year
		}
		if len(out.Counts) == 0 {
			out.Counts = tmdb.counts
		}
		out.Names = unique(slices.Concat(cine.Names, []string{suggested}, wiki.Names, tmdb.names, tvdb.names))
		if len(out.Names) == 0 {
			return out, 0, fmt.Errorf("no name found for %s", id)
		}
		ttl := 6 * time.Hour
		for _, x := range []struct {
			what string
			err  error
		}{{"wikidata", wikiErr}, {"tmdb", tmdbErr}, {"tvdb", tvdbErr}} {
			if x.err != nil {
				ttl, out.Trouble = 2*time.Minute, append(out.Trouble, Step{What: x.what, Error: errorCode(x.err)})
			}
		}
		if wiki.CSFD != "" {
			out.CSFD, out.CSFDSure = csfdURL(wiki.CSFD), true
		} else {
			out.CSFD, out.CSFDSure = t.csfd(ctx, out)
		}
		return out, ttl, nil
	})
}

// next is the episode after this one: the next in the season, or the first of the next season.
func (t Title) next(s, e int) (int, int, bool) {
	n := t.Counts[s]
	if n == 0 || e < n {
		return s, e + 1, true
	}
	return s + 1, 1, t.Counts[s+1] > 0
}

func kind(series bool) string {
	if series {
		return "series"
	}
	return "movie"
}

var yearRe = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)

func (t *titles) cinemeta(ctx context.Context, imdb string, series bool) Title {
	var data struct {
		Meta struct {
			Name        string
			Year        json.RawMessage
			ReleaseInfo string
			Videos      []struct {
				Season   int
				Released time.Time
			}
		}
	}
	out := Title{Counts: map[int]int{}}
	if t.web.getJSON(ctx, 5*time.Second, "https://v3-cinemeta.strem.io/meta/"+kind(series)+"/"+imdb+".json", nil, &data) != nil {
		return out
	}
	if n := html.UnescapeString(data.Meta.Name); n != "" {
		out.Names = []string{n}
	}
	out.Year = atoi(yearRe.FindString(string(data.Meta.Year) + " " + data.Meta.ReleaseInfo))
	for _, v := range data.Meta.Videos {
		if v.Season > 0 && !v.Released.After(time.Now()) {
			out.Counts[v.Season]++
		}
	}
	return out
}

func (t *titles) suggestion(ctx context.Context, imdb string) string {
	var data struct {
		D []struct{ ID, L string }
	}
	if t.web.getJSON(ctx, 4*time.Second, "https://v2.sg.media-imdb.com/suggestion/t/"+imdb+".json", nil, &data) == nil {
		for _, d := range data.D {
			if d.ID == imdb || d.ID == "" {
				return d.L
			}
		}
	}
	return ""
}

var digitsOnly = regexp.MustCompile(`^\d+$`)

// ---- ČSFD ----

func csfdURL(id string) string { return "https://www.csfd.cz/film/" + id }

type csfdItem struct {
	id, name string
	year     int
	series   bool
}

var (
	csfdHeadRe = regexp.MustCompile(`(?is)<header[^>]*class="[^"]*article-header[^"]*"[^>]*>(.*?)</header>`)
	csfdLinkRe = regexp.MustCompile(`(?is)<a\s[^>]*?href="([^"]*)"[^>]*class="[^"]*film-title-name[^"]*"[^>]*>(.*?)</a>`)
	csfdInfoRe = regexp.MustCompile(`(?is)<span[^>]*class="info"[^>]*>(.*?)</span>`)
	// Seasons and episodes have two numbers in the address; torrents point to the whole show.
	csfdIDRe  = regexp.MustCompile(`/film/(\d+)[^/]*/?(?:prehled/?|prehlad/?)?$`)
	seriesRe  = regexp.MustCompile(`serial|miniserie|porad`)
	robotRe   = regexp.MustCompile(`(?i)not a bot|\.within\.website|anubis`)
	bracketRe = regexp.MustCompile(`\(.*?\)`)
)

func parseCSFD(b []byte) []csfdItem {
	var out []csfdItem
	for _, h := range csfdHeadRe.FindAllSubmatch(b, -1) {
		link := csfdLinkRe.FindSubmatch(h[1])
		if link == nil {
			continue
		}
		id := csfdIDRe.FindSubmatch(link[1])
		if id == nil {
			continue
		}
		info := ""
		for _, i := range csfdInfoRe.FindAllSubmatch(h[1], -1) {
			info += " " + fold(htmlText(string(i[1])))
		}
		out = append(out, csfdItem{string(id[1]), htmlText(string(link[2])), atoi(yearRe.FindString(info)), seriesRe.MatchString(info)})
	}
	return out
}

// chooseCSFD prefers the exact name with the nearest year. A translated name with the right year is only a guess.
func chooseCSFD(items []csfdItem, t Title) (id string, sure bool) {
	wanted := map[string]bool{}
	for _, n := range t.Names {
		wanted[words(bracketRe.ReplaceAllString(n, " "))] = true
	}
	const far = 1 << 20
	diff := func(i csfdItem) int {
		if t.Year == 0 || i.year == 0 {
			return far
		}
		return max(i.year-t.Year, t.Year-i.year)
	}
	items = filter(items, func(i csfdItem) bool { return i.series == t.Series })
	best, second := far+1, far+1
	for _, i := range items {
		if !wanted[words(bracketRe.ReplaceAllString(i.name, " "))] {
			continue
		}
		if d := diff(i); d < best {
			id, second, best = i.id, best, d
		} else {
			second = min(second, d)
		}
	}
	if id != "" {
		return id, second != best && (t.Year == 0 || best <= 1)
	}
	for _, i := range items {
		if diff(i) <= 1 {
			return i.id, false
		}
	}
	return "", false
}

// csfd searches ČSFD by name; this finds small local shows that Wikidata does not know.
// When the site asks for a robot check, it is left alone for a while, never worked around.
func (t *titles) csfd(ctx context.Context, title Title) (string, bool) {
	guess, seen := "", map[string]bool{}
	for _, n := range title.Names {
		if k := words(n); k == "" || seen[k] {
			continue
		} else if seen[k] = true; len(seen) > 2 {
			break
		}
		t.mu.Lock()
		paused := time.Now().Before(t.csfdPause)
		t.mu.Unlock()
		if paused {
			break
		}
		ask, cancel := context.WithTimeout(ctx, 6*time.Second)
		b, res, err := t.web.send(ask, "GET", "https://www.csfd.cz/hledat/?q="+url.QueryEscape(n), map[string]string{"Accept-Language": "sk,cs;q=0.9,en;q=0.7", "Accept": "text/html"}, nil)
		cancel()
		if res != nil && (res.StatusCode == 403 || res.StatusCode == 429 || res.StatusCode == 503) || robotRe.Match(b[:min(len(b), 5000)]) {
			t.mu.Lock()
			t.csfdPause = time.Now().Add(10 * time.Minute)
			t.mu.Unlock()
			break
		}
		if err != nil {
			continue
		}
		if id := csfdIDRe.FindStringSubmatch(res.Request.URL.Path); id != nil { // sent straight to the film
			if guess == "" {
				guess = csfdURL(id[1])
			}
			continue
		}
		id, sure := chooseCSFD(parseCSFD(b), title)
		if sure {
			return csfdURL(id), true
		}
		if id != "" && guess == "" {
			guess = csfdURL(id)
		}
	}
	return guess, false
}
