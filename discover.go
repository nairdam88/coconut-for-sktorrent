package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Our own row in Stremio's search. Small local shows are in no database, so they could not be opened at all.
// Here they get an id with their name, and a list of episodes put together from the names of torrents.

type season struct {
	last  int
	guess bool
}

const guessed = 20 // a whole season in one pack that does not say how many episodes it has

type group struct {
	key, kind string
	names     []string
	year      int
	hash      string // its picture and description are used
	seasons   map[int]season
}

func (g *group) id() string { return nameID(g.names, g.year) }

func (g *group) meta() Meta {
	name := g.names[0]
	if g.year > 0 {
		name += fmt.Sprintf(" (%d)", g.year)
	}
	m := Meta{ID: g.id(), Type: g.kind, Name: name}
	if g.hash != "" {
		m.Poster, m.Background = poster(g.hash), poster(g.hash)
	}
	return m
}

var (
	episodeMark = regexp.MustCompile(`(?i)\bS(\d{1,2})[._-]?E(\d{1,3})(?:\s*-\s*E?(\d{1,3})\b)?`)
	crossMark   = regexp.MustCompile(`\b(\d{1,2})x(\d{2,3})\b`)
	bareRange   = regexp.MustCompile(`(?i)\bE(\d{1,3})\s*-\s*E?(\d{1,3})\b`) // "E01-E47" without a season
)

// seasonsOf tells which seasons a torrent holds and how many episodes; nil = not a show.
func seasonsOf(name string) map[int]season {
	if m := episodeMark.FindStringSubmatch(name); m != nil {
		return map[int]season{atoi(m[1]): {last: max(atoi(m[2]), atoi(m[3]))}}
	}
	if m := crossMark.FindStringSubmatch(name); m != nil {
		return map[int]season{atoi(m[1]): {last: atoi(m[2])}}
	}
	s := seasonsIn(fold(name))
	if s == nil {
		if m := bareRange.FindStringSubmatch(name); m != nil {
			return map[int]season{1: {last: atoi(m[2])}}
		}
		return nil
	}
	x := season{last: episodesInName(name)}
	if x.last == 0 {
		x = season{guessed, true}
	}
	out := map[int]season{}
	for i := s.from; i <= min(s.to, s.from+40); i++ {
		out[i] = x
	}
	return out
}

// addSeason: a real episode number is better than a guess from a pack.
func addSeason(to map[int]season, n int, x season) {
	if old, ok := to[n]; !ok || old.guess && !x.guess || old.guess == x.guess && x.last > old.last {
		to[n] = x
	}
}

func groupKey(kind string, names []string, year int) string {
	if kind == "series" {
		year = 0
	}
	return fmt.Sprintf("%s:%s:%d", kind, letters(last(names)), year)
}

func groups(items []Result) []*group {
	var out []*group
	byKey := map[string]*group{}
	for _, r := range items {
		names, year, _ := splitName(r.Name)
		if !suitable(r, false) || letters(last(names)) == "" {
			continue
		}
		seasons, kind := seasonsOf(r.Name), "series"
		if seasons == nil {
			if strings.Contains(fold(r.Category), "seri") {
				continue // a show, but no episode can be found in it
			}
			kind = "movie"
		} else {
			year = 0
		}
		key := groupKey(kind, names, year)
		g := byKey[key]
		if g == nil {
			g = &group{key: key, kind: kind, names: unique([]string{names[0], last(names)}), year: year, hash: r.Hash, seasons: map[int]season{}}
			byKey[key] = g
			out = append(out, g)
		}
		for n, x := range seasons {
			addSeason(g.seasons, n, x)
		}
	}
	return out
}

type discover struct {
	app      *app
	mu       sync.Mutex
	latest   map[string]string // what each link typed last
	complete []typed           // searches that fitted on one page
	groups   map[string]*knownGroup
	older    map[string]*olderSeasons
	searches *cache[page]
	typing   time.Duration
}

type typed struct {
	account, text string
	page          page
	at            time.Time
}

type knownGroup struct {
	*group
	full bool // there are more torrents than the page showed
	at   time.Time
}

const freshTime = 10 * time.Minute

func newDiscover(a *app) *discover {
	return &discover{app: a, latest: map[string]string{}, groups: map[string]*knownGroup{}, older: map[string]*olderSeasons{}, searches: newCache[page](200), typing: 300 * time.Millisecond}
}

var errTypedOn = errors.New("the text has changed")

// torrents searches once there is a free place. An answer that comes too late is ready the next time.
func (d *discover) torrents(ctx context.Context, a Account, text string, still func() bool) (page, error) {
	low, all := strings.ToLower(text), letters(text)
	d.mu.Lock()
	for _, x := range d.complete { // while a word is being typed, a shorter search may have found everything
		if x.account == a.key() && time.Since(x.at) < freshTime && strings.HasPrefix(low, x.text) {
			d.mu.Unlock()
			return page{items: filter(x.page.items, func(r Result) bool { return strings.Contains(letters(r.Name), all) })}, nil
		}
	}
	d.mu.Unlock()
	return d.searches.get(ctx, a.key()+"|"+low, 2*time.Minute, func(ctx context.Context) (page, time.Duration, error) {
		for try := 0; ; try++ {
			d.app.skt.limits(a).search.tell()
			if err := d.app.skt.free(ctx, a, 1, still); err != nil {
				return page{}, 0, err
			}
			p, err := d.app.skt.search(ctx, a, text, "0")
			if try == 0 && waiting(err) {
				continue // not the same as "nothing found"
			}
			if err != nil {
				return p, 0, err
			}
			if p.full && still() {
				p = d.second(ctx, a, text, p)
			}
			d.mu.Lock()
			if !p.full {
				d.complete = append(d.complete, typed{a.key(), low, p, time.Now()})
				d.complete = d.complete[max(0, len(d.complete)-100):]
			}
			d.mu.Unlock()
			return p, freshTime, nil
		}
	})
}

const secondWait = 2500 * time.Millisecond

// second adds the next page. The first one holds only the 24 newest torrents, and episodes of one show can fill
// it: Únos (2017) was the 38th. One place stays free for opening what was found.
func (d *discover) second(ctx context.Context, a Account, text string, p page) page {
	if d.app.skt.limits(a).search.free() < 2 {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, secondWait)
	defer cancel()
	next, err := d.app.skt.search(ctx, a, text, "1")
	if err != nil {
		return p // the first page alone is better than nothing
	}
	items := slices.Clone(p.items)
	for _, r := range next.items {
		if !slices.ContainsFunc(items, func(x Result) bool { return x.Hash == r.Hash }) {
			items = append(items, r)
		}
	}
	return page{items: items, full: next.full}
}

func (d *discover) keep(list []*group, full bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.groups) > 1000 {
		clear(d.groups)
	}
	for _, g := range list {
		d.groups[g.kind+"|"+g.id()] = &knownGroup{g, full, time.Now()}
	}
}

// results answers a search. Stremio asks for films and shows separately, some players after every letter.
func (d *discover) results(ctx context.Context, token string, a Account, text, kind string) (metas []Meta, done bool) {
	if hash := directHash(text); hash != "" {
		return d.direct(ctx, a, hash, kind)
	}
	text = strings.TrimSpace(spaceRe.ReplaceAllString(text, " "))
	if r := []rune(text); len(r) > 80 {
		text = string(r[:80])
	}
	if text = plain(text); len(letters(text)) < 3 {
		return []Meta{}, true
	}
	d.mu.Lock()
	if len(d.latest) > 1000 {
		clear(d.latest)
	}
	d.latest[token] = text
	d.mu.Unlock()
	still := func() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.latest[token] == text }
	select {
	case <-time.After(d.typing):
	case <-ctx.Done():
	}
	if !still() {
		return []Meta{}, false
	}
	p, err := d.torrents(ctx, a, text, still)
	if err != nil {
		return []Meta{}, false
	}
	list := groups(p.items)
	d.keep(list, p.full)
	list = filter(list, func(g *group) bool { return g.kind == kind })
	wanted := letters(text)
	rank := func(g *group) int {
		best := 2
		for _, n := range g.names {
			if l := letters(n); l == wanted {
				best = 0
			} else if strings.HasPrefix(l, wanted) {
				best = min(best, 1)
			}
		}
		return best
	}
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i]) < rank(list[j]) })
	metas = []Meta{}
	for _, g := range list {
		metas = append(metas, g.meta())
	}
	return metas, true
}

// ---- Seasons that did not fit on the first page ----

type olderSeasons struct {
	seasons map[int]season
	at      time.Time
	busy    bool
	started chan struct{} // closed when the first season is known
}

// fill finds the older seasons of a long show. One search from the oldest torrent tells where the show begins,
// so all seasons can be shown at once with a guessed length; the exact one comes later, one search per season.
func (d *discover) fill(a Account, g *knownGroup) *olderSeasons {
	d.mu.Lock()
	defer d.mu.Unlock()
	x := d.older[g.key]
	if x != nil && (x.busy || time.Since(x.at) < 24*time.Hour) {
		return x
	}
	before := map[int]season{}
	if x != nil {
		before = x.seasons
	}
	if len(d.older) > 200 {
		clear(d.older)
	}
	x = &olderSeasons{seasons: before, busy: true, started: make(chan struct{})}
	d.older[g.key] = x
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		err := d.findOlder(ctx, a, g, x)
		d.mu.Lock()
		defer d.mu.Unlock()
		if x.busy, x.at = false, time.Now(); err != nil {
			log.Printf("episodes of %s: %v", g.names[0], err)
			x.at = time.Now().Add(-24*time.Hour + 10*time.Minute) // try again in 10 minutes
		}
	}()
	return x
}

func (d *discover) findOlder(ctx context.Context, a Account, g *knownGroup, x *olderSeasons) error {
	started := sync.OnceFunc(func() { close(x.started) })
	defer started()
	find := func(text, by string, places int) (map[int]season, error) {
		p, err := d.app.skt.quiet(ctx, a, url.Values{"search": {plain(text)}, "category": {"0"}, "active": {"0"}, "order": {"data"}, "by": {by}, "page": {"0"}}, places)
		for _, o := range groups(p.items) {
			if o.key == g.key {
				return o.seasons, err
			}
		}
		return nil, err
	}
	old, err := find(g.names[0], "ASC", 1) // the open page waits for this one
	if err != nil {
		return err
	}
	newest, length := slices.Max(slices.Collect(maps.Keys(g.seasons))), 0
	for _, s := range g.seasons {
		length = max(length, s.last)
	}
	begin, sure := 1, len(old) > 0
	if sure {
		begin = slices.Min(slices.Collect(maps.Keys(old)))
	}
	var missing []int
	d.mu.Lock()
	for s := newest - 1; s >= begin && len(missing) < 30; s-- {
		if _, ok := g.seasons[s]; ok {
			continue
		}
		missing = append(missing, s)
		if _, ok := x.seasons[s]; sure && !ok {
			x.seasons[s] = season{length, true}
		}
	}
	d.mu.Unlock()
	started()
	empty := 0
	for _, s := range missing {
		got, err := find(g.names[0]+" S"+pad(s), "DESC", 3)
		if err != nil {
			return err
		}
		d.mu.Lock()
		if y, ok := got[s]; ok {
			x.seasons[s], empty = y, 0
		} else {
			delete(x.seasons, s)
			empty++
		}
		d.mu.Unlock()
		if empty >= 3 && !sure {
			break
		}
	}
	return nil
}

// ---- The page of a film or show ----

func (d *discover) meta(ctx context.Context, a Account, page string, r Request, kind string) (m Meta, done bool) {
	key := kind + "|" + r.ID
	wanted := groupKey(kind, r.Names, r.Year)
	load := func(ctx context.Context) {
		p, err := d.torrents(ctx, a, plain(r.Names[0]), func() bool { return true })
		if err != nil {
			return
		}
		for _, g := range groups(p.items) {
			if g.key == wanted {
				d.mu.Lock()
				d.groups[key] = &knownGroup{g, p.full, time.Now()}
				d.mu.Unlock()
			}
		}
	}
	read := func() *knownGroup { d.mu.Lock(); defer d.mu.Unlock(); return d.groups[key] }
	g := read()
	if g == nil {
		load(ctx)
		g = read()
	} else if time.Since(g.at) > freshTime {
		go load(context.WithoutCancel(ctx)) // a new episode shows the next time
	}
	if g == nil {
		m = (&group{kind: kind, names: r.Names, year: r.Year}).meta()
		if m.ID = r.ID; kind == "series" {
			m.Videos = []Video{}
		}
		return m, false
	}
	m = g.meta()
	m.ID = r.ID
	var about *details
	var imdb *Meta
	var wg sync.WaitGroup
	wg.Go(func() { about, _ = d.app.skt.details(ctx, a, g.hash) })
	if kind == "movie" {
		wg.Go(func() { imdb = d.app.titles.film(ctx, r.Names, r.Year) })
		wg.Wait()
		return m.describe(about, imdb, page, ""), about != nil && imdb != nil
	}
	seasons, done := maps.Clone(g.seasons), true
	if g.full {
		x := d.fill(a, g)
		select {
		case <-x.started:
		case <-ctx.Done():
		}
		d.mu.Lock()
		for n, y := range x.seasons {
			addSeason(seasons, n, y)
		}
		done = !x.busy
		d.mu.Unlock()
	}
	wg.Wait()
	m.Videos = videosOf(r.ID, seasons, page)
	note := "Zoznam epizód je poskladaný zo SKTorrentu, niektoré tam byť nemusia."
	if page == "en" {
		note = "The list of episodes is put together from SKTorrent, some may not be there."
	}
	return m.describe(about, nil, page, note), done && about != nil
}

func videosOf(id string, seasons map[int]season, page string) []Video {
	out := []Video{}
	name, guess := "Epizóda", "Počet epizód v tejto sérii je len odhad."
	if page == "en" {
		name, guess = "Episode", "The number of episodes in this season is only a guess."
	}
	for _, s := range slices.Sorted(maps.Keys(seasons)) {
		x := seasons[s]
		for e := 1; e <= x.last; e++ {
			v := Video{ID: fmt.Sprintf("%s:%d:%d", id, s, e), Title: fmt.Sprintf("%s %d", name, e), Season: s, Episode: e}
			if x.guess {
				v.Overview = guess
			}
			out = append(out, v)
		}
	}
	return out
}

// film reads the whole IMDb item. Without a year it could be another film of the same name. The two names of a torrent
// can lead to two films ("Unos / Kidnapping" of 2017), then the one that is known under more of the names is right.
func (t *titles) film(ctx context.Context, names []string, year int) *Meta {
	if year == 0 {
		return nil
	}
	try := unique([]string{last(names), names[0]})
	films, points := make([]*Meta, len(try)), make([]int, len(try))
	each := func(fn func(i int)) {
		var wg sync.WaitGroup
		for i := range try {
			wg.Go(func() { fn(i) })
		}
		wg.Wait()
	}
	each(func(i int) {
		if x, err := t.byName(ctx, try[i], year, "movie"); err == nil && x != nil {
			films[i] = t.item(ctx, x.ID)
		}
	})
	if len(try) == 1 || films[1] == nil || films[0] != nil && films[0].ID == films[1].ID {
		return films[0]
	}
	if films[0] == nil {
		return films[1]
	}
	each(func(i int) {
		d, _ := t.wiki.find(ctx, films[i].ID, false)
		known := map[string]bool{letters(try[i]): true, letters(films[i].Name): true}
		for _, n := range d.Names {
			known[letters(n)] = true
		}
		for _, n := range names {
			if known[letters(n)] {
				points[i] += 2
			}
		}
		if films[i].Description != "" {
			points[i]++
		}
	})
	if points[1] > points[0] {
		return films[1]
	}
	return films[0]
}

func (t *titles) item(ctx context.Context, id string) *Meta {
	m, _ := t.films.get(ctx, id, 8*time.Second, func(ctx context.Context) (*Meta, time.Duration, error) {
		var data struct{ Meta Meta }
		err := t.web.getJSON(ctx, 6*time.Second, "https://v3-cinemeta.strem.io/meta/movie/"+id+".json", nil, &data)
		if data.Meta.Name != "" { // one odd field does not spoil the rest
			data.Meta.ID = id
			return &data.Meta, 24 * time.Hour, nil
		}
		return nil, 0, errors.Join(err, errors.New("no such film"))
	})
	return m
}

// ---- Addresses ----

var (
	searchExtra = regexp.MustCompile(`(?s)^search=(.*?)((?:&(?:skip|genre)=[^&]*)*)$`)
	skipExtra   = regexp.MustCompile(`(?:^|&)skip=(\d{1,6})`)
)

func answer(w http.ResponseWriter, done bool, key string, v any) {
	if done {
		w.Header().Set("Cache-Control", "max-age=1800")
	}
	reply(w, 200, map[string]any{key: v})
}

func (a *app) catalogRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	token, set, ok := a.settings(w, r)
	if !ok {
		return
	}
	id, extra := r.PathValue("id"), r.PathValue("extra")
	if extra == "" {
		id = strings.TrimSuffix(id, ".json")
	}
	extra = strings.TrimSuffix(extra, ".json")
	ctx, cancel := context.WithTimeout(r.Context(), answerTime)
	defer cancel()
	kind := r.PathValue("kind")
	skip := 0
	if m := skipExtra.FindStringSubmatch(extra); m != nil {
		skip = atoi(m[1])
	}
	if id == searchCatalog {
		m := searchExtra.FindStringSubmatch(extra)
		if !set.SearchRow || m == nil || skip > 0 {
			reply(w, 200, map[string]any{"metas": []Meta{}})
			return
		}
		metas, _ := a.discover.results(ctx, token, set.Account, m[1], kind)
		answer(w, false, "metas", inLanguage(metas, set.Page))
		return
	}
	c := catalogByID(id)
	if c == nil || c.kind != kind || !contains(set.Catalogs, id) {
		reply(w, 200, map[string]any{"metas": []Meta{}})
		return
	}
	metas, done := a.shelf.list(ctx, set.Account, c, skip, time.Duration(set.CatalogHours)*time.Hour)
	answer(w, done, "metas", inLanguage(metas, set.Page))
}

func (a *app) metaRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, set, ok := a.settings(w, r)
	if !ok {
		return
	}
	req, ok := parseOwnID(strings.TrimSuffix(r.PathValue("id"), ".json"))
	if !ok {
		reply(w, http.StatusNotFound, map[string]any{"meta": nil})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), answerTime)
	defer cancel()
	kind := r.PathValue("kind")
	if req.Only == nil {
		if kind != "series" {
			kind = "movie"
		}
		m, done := a.discover.meta(ctx, set.Account, set.Page, req, kind)
		answer(w, done, "meta", m)
		return
	}
	if kind == "series" {
		m, done := a.discover.packMeta(ctx, set.Account, req, set.Page)
		answer(w, done, "meta", m)
		return
	}
	if kind != "other" {
		answer(w, true, "meta", directMeta(*req.Only, "movie", set.Page))
		return
	}
	m := directMeta(*req.Only, kind, set.Page)
	d, _ := a.skt.details(ctx, set.Account, req.Only.Hash)
	if d != nil && d.story != "" {
		m = m.describe(d, nil, set.Page, m.Description)
	}
	answer(w, d != nil, "meta", m)
}
