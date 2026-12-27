package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Catalogues for the Stremio home page: what is new and popular on SKTorrent. New users start with the two lists of what is new.
// A title found in Cinemeta opens as usual, the rest gets our own id.

type catalog struct {
	id, kind, sk, en string
	kids             bool
	direct           bool // every torrent is a thing of its own, nothing is looked up
	params           url.Values
}

func about2(category, order, active, genre string) url.Values {
	v := url.Values{"search": {""}, "category": {category}, "order": {order}, "active": {active}, "by": {"DESC"}}
	if genre != "" {
		v.Set("zaner", genre)
	}
	return v
}

// The ids are those of the older addon, so its settings can move here.
var catalogs = []catalog{
	{id: "skt_movies_trending", kind: "movie", sk: "Populárne filmy", en: "Popular films", params: about2("1", "seeds", "1", "")},
	{id: "skt_movies_new", kind: "movie", sk: "Nové filmy", en: "New films", params: about2("1", "data", "0", "")},
	{id: "skt_movies_popular", kind: "movie", sk: "Najsťahovanejšie filmy", en: "Most downloaded films", params: about2("1", "finished", "0", "")},
	{id: "skt_series_trending", kind: "series", sk: "Populárne seriály", en: "Popular shows", params: about2("16", "seeds", "0", "")},
	{id: "skt_series_new", kind: "series", sk: "Nové seriály", en: "New shows", params: about2("16", "data", "0", "")},
	{id: "skt_series_popular", kind: "series", sk: "Najsťahovanejšie seriály", en: "Most downloaded shows", params: about2("16", "finished", "0", "")},
	{id: "skt_docs_trending", kind: "movie", direct: true, sk: "Populárne dokumenty", en: "Popular documentaries", params: about2("17", "seeds", "0", "")},
	{id: "skt_docs", kind: "movie", direct: true, sk: "Nové dokumenty", en: "New documentaries", params: about2("17", "data", "0", "")},
	{id: "skt_docs_popular", kind: "movie", direct: true, sk: "Najsťahovanejšie dokumenty", en: "Most downloaded documentaries", params: about2("17", "finished", "0", "")},
	{id: "skt_kids", kind: "movie", kids: true, sk: "Rozprávky", en: "Fairy tales", params: about2("5", "seeds", "0", "")},
	{id: "skt_kids_series", kind: "series", kids: true, sk: "Detské seriály", en: "Kids' shows", params: about2("16", "data", "0", "Animovany")},
	{id: "skt_sport", kind: "other", direct: true, sk: "Šport", en: "Sport", params: about2("44", "data", "0", "")},
}

func catalogIDs() (out []string) {
	for _, c := range catalogs {
		out = append(out, c.id)
	}
	return out
}

func catalogByID(id string) *catalog {
	for i := range catalogs {
		if catalogs[i].id == id {
			return &catalogs[i]
		}
	}
	return nil
}

func (c catalog) name(page string) string {
	if page == "en" {
		return "SKTorrent: " + c.en
	}
	return "SKTorrent: " + c.sk
}

// Meta is one item for Stremio and Nuvio.
type Meta struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	Poster      string   `json:"poster,omitempty"`
	Background  string   `json:"background,omitempty"`
	Logo        string   `json:"logo,omitempty"`
	Description string   `json:"description,omitempty"`
	ReleaseInfo string   `json:"releaseInfo,omitempty"`
	Genres      []string `json:"genres,omitempty"`
	Director    []string `json:"director,omitempty"`
	Writer      []string `json:"writer,omitempty"`
	Cast        []string `json:"cast,omitempty"`
	Runtime     string   `json:"runtime,omitempty"`
	Country     string   `json:"country,omitempty"`
	IMDbRating  string   `json:"imdbRating,omitempty"`
	Videos      []Video  `json:"videos,omitzero"` // an empty list is kept: a show without episodes yet
	torrent     *Result  // when it is only a torrent, without a film database
}

type Video struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Season   int    `json:"season"`
	Episode  int    `json:"episode"`
	Overview string `json:"overview,omitempty"`
}

// SKTorrent's names of categories in plain Slovak and English
var categoryNames = map[string][2]string{
	"tv porad":           {"TV relácia", "TV show"},
	"serial":             {"Seriál", "Series"},
	"dokument":           {"Dokument", "Documentary"},
	"sport":              {"Šport", "Sport"},
	"filmy cz/sk dabing": {"Film s CZ/SK dabingom", "Film with CZ/SK dubbing"},
	"filmy kreslene":     {"Kreslený film", "Animated film"},
	"filmy kamera":       {"Film nahraný v kine", "Film recorded in a cinema"},
	"filmy s titulkama":  {"Film s titulkami", "Film with subtitles"},
	"filmy bez titulku":  {"Film bez titulkov", "Film without subtitles"},
	"filmy dvd":          {"Film na DVD", "DVD film"},
	"3d filmy":           {"3D film", "3D film"},
	"hd filmy":           {"HD film", "HD film"},
	"uhd filmy":          {"UHD film", "UHD film"},
	"blu-ray filmy":      {"Blu-ray film", "Blu-ray film"},
	"3d blu-ray filmy":   {"3D Blu-ray film", "3D Blu-ray film"},
}

func (r Result) about(page string) string {
	category := r.Category
	if x, ok := categoryNames[fold(category)]; ok {
		category = x[0]
		if page == "en" {
			category = x[1]
		}
	}
	return r.Name + "\n" + category + ", " + formatSize(r.Size)
}

// The lists are shared by all setups, so the descriptions get their language when they are sent.
func inLanguage(metas []Meta, page string) []Meta {
	out := slices.Clone(metas)
	for i, m := range out {
		if m.torrent != nil {
			out[i].Description = m.torrent.about(page)
		}
	}
	return out
}

func directMeta(r Result, kind, page string) Meta {
	return Meta{ID: torrentID(r), Type: kind, Name: withoutLabels(r.Name), Poster: poster(r.Hash), Background: poster(r.Hash),
		Description: r.about(page), torrent: &r}
}

// A rough filter, not a parental lock.
var (
	notForKids  = regexp.MustCompile(`south park|rick (?:and|&|a) morty|family guy|griffinovi|futurama|bojack|sausage party|klobasy|\barcher\b|big mouth|harley quinn|invincible|neporazitelny|hazbin|helluva|castlevania|chainsaw|attack on titan|\b1[58]\s?\+`)
	grownGenres = regexp.MustCompile(`horor|thriller|valecny|vojnovy|psycholog`)
)

func suitable(r Result, kids bool) bool {
	return !adult(r) && !(kids && (notForKids.MatchString(fold(r.Name)) || grownGenres.MatchString(fold(strings.Join(r.Genres, " ")))))
}

// ---- Cinemeta by name ----

type cineItem struct {
	ID, Name, Poster, ReleaseInfo string
	Year                          json.RawMessage
}

// chooseItem wants the exact name and a fitting year. Better nothing than the poster of another film.
func chooseItem(items []cineItem, name string, year int, kind string) *cineItem {
	for i, x := range items {
		if strings.HasPrefix(x.ID, "tt") && letters(x.Name) == letters(name) && x.yearFits(year, kind) {
			return &items[i]
		}
	}
	return nil
}

func (x cineItem) yearFits(year int, kind string) bool {
	years := yearRe.FindAllString(first(x.ReleaseInfo, string(x.Year)), 2)
	if year == 0 || len(years) == 0 {
		return true
	}
	from := atoi(years[0])
	if kind == "series" {
		// The year in a torrent's name is often the year of the season. A show that ended long ago is another one.
		return from <= year+1 && (len(years) == 1 || year <= atoi(years[1])+1)
	}
	return from >= year-1 && from <= year+1
}

const otherNames = 3

// byOtherName: the search of Cinemeta often says only the English name ("The Feather Fairy"). The item itself
// sometimes has the original one ("Perinbaba"), Wikidata has the Czech and Slovak names of the very same film.
func (t *titles) byOtherName(ctx context.Context, items []cineItem, name string, year int, kind string) (*cineItem, error) {
	var likely []cineItem
	for _, x := range items {
		if year > 0 && len(likely) < otherNames && strings.HasPrefix(x.ID, "tt") && first(x.ReleaseInfo, string(x.Year)) != "" && x.yearFits(year, kind) {
			likely = append(likely, x)
		}
	}
	var failed error
	for _, x := range likely {
		var data struct{ Meta struct{ Name string } }
		if err := t.web.getJSON(ctx, 4*time.Second, "https://v3-cinemeta.strem.io/meta/"+kind+"/"+x.ID+".json", nil, &data); err != nil {
			failed = err
		} else if n := html.UnescapeString(data.Meta.Name); letters(n) == letters(name) {
			x.Name = n
			return &x, nil
		}
	}
	for _, x := range likely {
		d, err := t.wiki.find(ctx, x.ID, kind == "series")
		if err != nil {
			failed = err
		}
		for _, n := range d.Names {
			if letters(n) == letters(name) {
				x.Name = n
				return &x, nil
			}
		}
	}
	return nil, failed
}

func (t *titles) byName(ctx context.Context, name string, year int, kind string) (*cineItem, error) {
	return t.found.get(ctx, fmt.Sprint(kind, year, letters(name)), 20*time.Second, func(ctx context.Context) (*cineItem, time.Duration, error) {
		var data struct{ Metas []cineItem }
		if err := t.web.getJSON(ctx, 6*time.Second, "https://v3-cinemeta.strem.io/catalog/"+kind+"/top/search="+pathEscape(name)+".json", nil, &data); err != nil {
			return nil, 0, err
		}
		if x := chooseItem(data.Metas, name, year, kind); x != nil {
			return x, 24 * time.Hour, nil
		}
		x, err := t.byOtherName(ctx, data.Metas, name, year, kind)
		return x, 24 * time.Hour, err
	})
}

// anyName tries the original name first (it is the last one, and Cinemeta knows mostly that), then the local one.
func (t *titles) anyName(ctx context.Context, names []string, year int, kind string) *cineItem {
	for _, n := range unique([]string{last(names), names[0]}) {
		if x, err := t.byName(ctx, n, year, kind); err == nil && x != nil {
			return x
		}
	}
	return nil
}

// ---- The lists ----

const (
	perPage     = 24
	catalogPage = 5
	fullList    = 20              // fewer items than this and the next page is added
	freshWait   = 3 * time.Second // for a newer list; then the old one is shown
	answerTime  = 4 * time.Second // Nuvio gives up after 5
)

type shelf struct {
	app   *app
	mu    sync.Mutex
	pages map[string]*shelfPage
	pace  *limiter // lists come second to searches: at most 3 a minute, and only when nobody needs the place
	file  string   // the lists stay after a restart; an old list is better than none
}

type shelfPage struct {
	metas  []Meta
	loaded time.Time
	retry  time.Time // after an error not sooner
	busy   chan struct{}
	waits  bool // nothing was asked yet, there is no free place
	wanted bool // somebody waits for it; otherwise it only fills a short list
}

func newShelf(a *app) *shelf {
	return &shelf{app: a, pages: map[string]*shelfPage{}, pace: &limiter{max: 3, window: 65 * time.Second, pause: &pause{}}}
}

type savedPage struct {
	Loaded   time.Time
	Metas    []Meta
	Torrents map[string]*Result // by the id of the item
}

func (s *shelf) read(file string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.file = file
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	saved := map[string]savedPage{}
	json.Unmarshal(b, &saved) // a broken file only means loading again
	for key, p := range saved {
		if p.Metas == nil || catalogByID(strings.TrimRight(key, "0123456789")) == nil {
			continue
		}
		for i := range p.Metas {
			p.Metas[i].torrent = p.Torrents[p.Metas[i].ID]
		}
		s.pages[key] = &shelfPage{metas: p.Metas, loaded: p.Loaded}
	}
}

// write is called with the lock held.
func (s *shelf) write() {
	if s.file == "" {
		return
	}
	out := map[string]savedPage{}
	for key, x := range s.pages {
		if x.metas == nil {
			continue
		}
		p := savedPage{x.loaded, x.metas, map[string]*Result{}}
		for _, m := range x.metas {
			if m.torrent != nil {
				p.Torrents[m.ID] = m.torrent
			}
		}
		out[key] = p
	}
	b, err := json.Marshal(out)
	if err == nil {
		err = writeFile(s.file, b)
	}
	if err != nil {
		log.Printf("the lists were not saved: %v", err)
	}
}

// turn waits for a place. A page that only fills a short list starts when places stay free for the lists
// that people open: one here, and 3 of the 4 that guests have at SKTorrent. If somebody opens it meanwhile, it goes at once.
func (s *shelf) turn(ctx context.Context, account Account, key string) error {
	ready := func() bool {
		s.mu.Lock()
		wanted := s.pages[key].wanted
		s.mu.Unlock()
		return wanted || s.pace.free() > 1 && s.app.skt.limits(account).search.free() > 3
	}
	for !ready() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	_, err := s.pace.wait(ctx)
	return err
}

func (s *shelf) load(ctx context.Context, account Account, c *catalog, number int) ([]Meta, error) {
	if err := s.turn(ctx, account, c.id+itoa(number)); err != nil {
		return nil, err
	}
	if err := s.app.skt.free(ctx, account, 3, func() bool { return true }); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.pages[c.id+itoa(number)].waits = false
	s.mu.Unlock()
	v := url.Values{}
	for k, x := range c.params {
		v[k] = x
	}
	v.Set("page", itoa(number))
	p, err := s.app.skt.quiet(ctx, account, v, 3)
	if err != nil {
		return nil, err
	}
	if len(p.items) == 0 && number == 0 {
		return nil, errors.New("empty page")
	}
	seen, items := map[string]bool{}, []Result{}
	for _, r := range p.items { // more qualities of a film or episodes of a show are one item
		names, _, _ := splitName(r.Name)
		key := first(letters(last(names)), r.Hash)
		if c.direct {
			key = r.Hash
		}
		if suitable(r, c.kids) && !seen[key] {
			seen[key] = true
			items = append(items, r)
		}
	}
	metas := make([]*Meta, len(items))
	var wg sync.WaitGroup
	room := make(chan struct{}, 4)
	for i, r := range items {
		wg.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			metas[i] = s.item(ctx, c, r)
		})
	}
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	have, out := map[string]bool{}, []Meta{}
	for n := range number {
		if x := s.pages[c.id+itoa(n)]; x != nil {
			for _, m := range x.metas {
				have[m.ID] = true
			}
		}
	}
	for _, m := range metas {
		if m != nil && !have[m.ID] {
			have[m.ID] = true
			out = append(out, *m)
		}
	}
	return out, nil
}

func (s *shelf) item(ctx context.Context, c *catalog, r Result) *Meta {
	names, year, episode := splitName(r.Name)
	if !c.direct && len(names) > 0 {
		if x := s.app.titles.anyName(ctx, names, year, c.kind); x != nil {
			return &Meta{ID: x.ID, Type: c.kind, Name: x.Name, Poster: first(x.Poster, poster(r.Hash)), ReleaseInfo: x.ReleaseInfo}
		}
		if c.kind == "series" {
			if !episode {
				return nil // a whole season would play a random file
			}
			m := directMeta(r, "movie", "sk")
			return &m
		}
	}
	m := directMeta(r, c.kind, "sk")
	return &m
}

// page returns what it has at once and loads a newer list in the background. Nothing is loaded until somebody opens it.
// The lists are shared by all setups; keep says how old this one accepts.
func (s *shelf) page(account Account, c *catalog, number int, keep time.Duration, wanted bool) *shelfPage {
	key := c.id + itoa(number)
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.pages[key]
	if x == nil {
		x = &shelfPage{}
		s.pages[key] = x
	}
	x.wanted = wanted || x.wanted && x.busy != nil
	if x.busy == nil && time.Now().After(x.retry) && time.Since(x.loaded) >= keep {
		busy := make(chan struct{})
		x.busy, x.waits = busy, true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()
			metas, err := s.load(ctx, account, c, number)
			s.mu.Lock()
			if err != nil {
				log.Printf("catalogue %s: %v", key, err)
				x.retry = time.Now().Add(time.Minute)
			} else {
				x.metas, x.loaded = metas, time.Now()
				s.write()
			}
			x.busy = nil
			s.mu.Unlock()
			close(busy)
		}()
	}
	return &shelfPage{metas: x.metas, busy: x.busy}
}

// list answers in time for the players; done is false when the list is not ready yet.
func (s *shelf) list(ctx context.Context, account Account, c *catalog, skip int, keep time.Duration) (metas []Meta, done bool) {
	number, sum := 0, 0
	s.mu.Lock()
	for ; number < catalogPage && sum < skip; number++ { // the players send how many items they already have
		if x := s.pages[c.id+itoa(number)]; x != nil && x.metas != nil {
			sum += len(x.metas)
		} else {
			sum += perPage
		}
	}
	s.mu.Unlock()
	if number >= catalogPage {
		return []Meta{}, true
	}
	x := s.page(account, c, number, keep, true)
	if x.busy != nil {
		if x.metas != nil {
			short, cancel := context.WithTimeout(ctx, freshWait)
			defer cancel()
			ctx = short
		}
		select {
		case <-x.busy:
			x = s.page(account, c, number, keep, true)
		case <-ctx.Done():
			s.mu.Lock()
			waits := s.pages[c.id+itoa(number)].waits
			s.mu.Unlock()
			if waits && x.metas == nil {
				s.app.skt.web.tell(limit{who: "SKTorrent", why: "list"})
			}
		}
	}
	if x.metas == nil {
		return []Meta{}, false
	}
	// One page can be all episodes of a few shows. Then the next pages fill the list, in the background when they are not there yet.
	metas, done = slices.Clone(x.metas), true
	for number++; len(metas) < fullList && number < catalogPage; number++ {
		next := s.page(account, c, number, keep, false)
		if next.metas == nil {
			return metas, false
		}
		for _, m := range next.metas { // a page loaded at another time can repeat an item
			if !slices.ContainsFunc(metas, func(x Meta) bool { return x.ID == m.ID }) {
				metas = append(metas, m)
			}
		}
	}
	return metas, done
}

// ---- The manifest ----

func (set Options) manifestCatalogs() (list []map[string]any, kinds []string) {
	list, kinds = []map[string]any{}, []string{"movie", "series"}
	for _, id := range set.Catalogs {
		c := catalogByID(id)
		hidden := contains(set.CatalogsHidden, id)
		extra := []map[string]any{}
		if hidden { // Stremio leaves a list with a required choice out of the home page; Nuvio looks at showInHome
			all := "Všetko"
			if set.Page == "en" {
				all = "All"
			}
			extra = append(extra, map[string]any{"name": "genre", "isRequired": true, "options": []string{all}})
		}
		extra = append(extra, map[string]any{"name": "skip", "isRequired": false})
		list = append(list, map[string]any{"type": c.kind, "id": id, "name": c.name(set.Page), "showInHome": !hidden, "extra": extra})
		if !slices.Contains(kinds, c.kind) {
			kinds = append(kinds, c.kind)
		}
	}
	if set.SearchRow {
		for _, kind := range []string{"series", "movie"} {
			list = append(list, map[string]any{"type": kind, "id": searchCatalog, "name": "SKTorrent", "extra": []map[string]any{{"name": "search", "isRequired": true}}})
		}
	}
	return list, kinds
}

const searchCatalog = "skt_search"
