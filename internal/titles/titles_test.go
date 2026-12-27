package titles

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/testkit"
	"coconut/internal/torrent"
)

func TestIDs(t *testing.T) {
	for id, w := range map[string]string{
		"tt123": "{tt123 false 0 0} true", "tt123:0:4": "{tt123 true 0 4} true", "tmdb:5:1:2": "{tmdb:5 true 1 2} true",
		"tvdb-5:1:2": "{tvdb:5 true 1 2} true", "tvdb:5:official:1:2": "{tvdb:5 true 1 2} true", `tt1" }`: "{ false 0 0} false", "kitsu:1": "{ false 0 0} false",
	} {
		r, ok := ParseID(id)
		testkit.Want(t, fmt.Sprintf("{%s %v %d %d} %v", r.ID, r.Series, r.Season, r.Episode, ok), w)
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
	testkit.Want(t, choose(danube, "Dunaj, k vasim sluzbam", 2023, true), "1287632 true")
	party := pageOf("/film/1688989-party-shore-slovensko/prehled/", "Party Shore Slovensko", "(2025)(pořad)")
	testkit.Want(t, choose(party, "Párty Shore Slovensko", 0, true), "1688989 true")
	testkit.Want(t, choose(party, "Farma", 2008, true), " false")
	dune := pageOf("/film/1-duna/prehled/", "Duna", "(1984)", "/film/2-duna/prehled/", "Duna", "(2021)")
	testkit.Want(t, choose(dune, "Duna", 2021, false), "2 true")
	testkit.Want(t, choose(dune, "Duna", 0, false), "1 false")
	testkit.Want(t, choose(pageOf("/film/254156-pocatek/prehled/", "Počátek", "(2010)"), "Inception", 2010, false), "254156 false")
}

func TestChooseItem(t *testing.T) {
	list := []cineItem{{ID: "tt1", Name: "Runner", ReleaseInfo: "1999"}, {ID: "tt2", Name: "Runner Runner", ReleaseInfo: "2026"}, {ID: "tt3", Name: "Fallout", ReleaseInfo: "2024–"}, {ID: "tt4", Name: "Farma", ReleaseInfo: "2009–2016"}}
	id := func(name string, year int, kind string) string {
		if x := chooseItem(list, name, year, kind); x != nil {
			return x.ID
		}
		return ""
	}
	testkit.Want(t, id("Runner", 2026, "movie"), "")
	testkit.Want(t, id("Runner", 2000, "movie"), "tt1")
	testkit.Want(t, id("Fallout", 2026, "series"), "tt3")
	testkit.Want(t, id("Farma", 2026, "series"), "") // another show of the same name, ended long ago
}

func TestOwnID(t *testing.T) {
	x := torrent.Result{Hash: testkit.Hash("a"), Name: "F1 - ABU DHABI - Závod", Category: "Sport", Size: 5 << 30}
	r, ok := ParseID(TorrentID(x))
	testkit.Want(t, []any{ok, r.Only.Hash == x.Hash, r.Only.Name, r.Only.Category, r.Only.Size, r.Series}, "[true true F1 - ABU DHABI - Závod Sport 5368709120 false]")
	id := NameID([]string{"Zlaté časy", "Golden Days"}, 2026)
	r, ok = ParseID(id + ":17:1")
	testkit.Want(t, []any{ok, r.ID == id, r.Names, r.Year, r.Series, r.Season, r.Episode}, "[true true [Zlaté časy Golden Days] 2026 true 17 1]")
	for _, bad := range []string{"cot:x", "cot:" + testkit.Hash("a"), "cot:" + testkit.Hash("a") + ".bnVsbA", "con:x", "con:bnVsbA", "con:W10", id + ":17"} {
		_, ok := ParseID(bad)
		testkit.Want(t, ok, false)
	}
}

// The search says "The Feather Fairy", the item itself is called Perinbaba.
func TestOriginalNameIsFound(t *testing.T) {
	opened := []string{}
	x := New(fetch.New(fakenet.Fake(func(r *http.Request) *http.Response {
		body := `{"metas":[{"id":"tt1","name":"Frau Holle","releaseInfo":"2008"},{"id":"tt2","name":"Snow","releaseInfo":"1985"},{"id":"tt3","name":"The Feather Fairy","releaseInfo":"1985"}]}`
		if id, ok := strings.CutPrefix(r.URL.Path, "/meta/movie/"); ok {
			opened = append(opened, id)
			body = `{"meta":{"name":"` + map[string]string{"tt2.json": "Sneh", "tt3.json": "Perinbaba"}[id] + `","description":"She gives snow to the people."}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
	})))
	x.Wiki.Pace.Gap, x.Wiki.Retry = 0, time.Millisecond
	m := x.Film(t.Context(), []string{"Perinbaba"}, 1985)
	testkit.Want(t, m != nil && m.Description == "She gives snow to the people.", true)
	testkit.Want(t, opened, "[tt2.json tt3.json tt3.json]") // the film of 2008 is not opened
	testkit.Want(t, x.Film(t.Context(), []string{"Perinbaba"}, 1999) == nil, true)
	testkit.Want(t, x.Film(t.Context(), []string{"Iný film"}, 1985) == nil, true)
}

// Cinemeta has only the English name, Wikidata knows the Slovak one.
func TestSlovakNameFromWikidata(t *testing.T) {
	x := New(fetch.New(fakenet.Fake(func(r *http.Request) *http.Response {
		body := `{"metas":[{"id":"tt4","name":"The Other","releaseInfo":"1964"},{"id":"tt5","name":"The Shop on Main Street","releaseInfo":"1965"}]}`
		switch {
		case strings.Contains(r.URL.Path, "/meta/"):
			body = `{"meta":{"name":"The Shop on Main Street","description":"A carpenter."}}`
		case strings.Contains(r.URL.Host, "wikidata"):
			body = `{"results":{"bindings":[{"i":{"value":"Q1"},"name":{"value":"Iné"}}]}}`
			if strings.Contains(r.URL.Query().Get("query"), `"tt5"`) {
				body = `{"results":{"bindings":[{"i":{"value":"Q2"},"name":{"value":"Obchod na korze"}},{"i":{"value":"Q2"},"name":{"value":"The Shop on Main Street"}}]}}`
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
	})))
	x.Wiki.Pace.Gap, x.Wiki.Retry = 0, time.Millisecond
	m := x.Film(t.Context(), []string{"Obchod na korze"}, 1965)
	testkit.Want(t, m != nil && m.Description == "A carpenter.", true)
	testkit.Want(t, x.Film(t.Context(), []string{"Obchod"}, 1965) == nil, true)
}

// Two films of 2017: "Únos" and "Kidnapping". The torrent has both names, Wikidata knows which film has both too.
func TestTwoNamesTwoFilms(t *testing.T) {
	x := New(fetch.New(fakenet.Fake(func(r *http.Request) *http.Response {
		body := `{"metas":[{"id":"tt7","name":"Kidnapping","releaseInfo":"2017"}]}`
		switch {
		case strings.Contains(r.URL.Path, "/meta/movie/tt7"):
			body = `{"meta":{"name":"Kidnapping","description":"Another film."}}`
		case strings.Contains(r.URL.Path, "/meta/movie/tt8"):
			body = `{"meta":{"name":"Únos","description":"In the 90s."}}`
		case strings.Contains(r.URL.Host, "wikidata"):
			body = `{"results":{"bindings":[]}}`
			if strings.Contains(r.URL.Query().Get("query"), `"tt8"`) {
				body = `{"results":{"bindings":[{"i":{"value":"Q8"},"name":{"value":"Únos"}},{"i":{"value":"Q8"},"name":{"value":"Kidnapping"}}]}}`
			}
		case strings.Contains(strings.ToLower(r.URL.Path), "unos"):
			body = `{"metas":[{"id":"tt8","name":"Únos","releaseInfo":"2017"}]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
	})))
	x.Wiki.Pace.Gap, x.Wiki.Retry = 0, time.Millisecond
	m := x.Film(t.Context(), []string{"Unos", "Kidnapping"}, 2017)
	testkit.Want(t, m != nil && m.Description == "In the 90s.", true)
}

func TestTitleKeys(t *testing.T) {
	w := &fakenet.World{}
	x := New(fetch.New(w))
	got, err := x.Of(t.Context(), Request{ID: "tt5", Series: true, Keys: Keys{"tmgood", "tvgood"}})
	testkit.Want(t, []any{got.Names, err, len(got.Trouble)}, "[[Farma Farm Farma roku Gazdovstvo] <nil> 0]")
	// A title known only by its TMDB number: the key gives the IMDb number and the episodes.
	d, err := x.Keyed.tmdb(t.Context(), "tmgood", "tmdb:9", true)
	testkit.Want(t, []any{d.imdb, d.year, d.counts, err}, "[tt77 2008 map[1:10 2:7] <nil>]")
	_, err = x.Of(t.Context(), Request{ID: "tmdb:9", Series: true})
	testkit.Want(t, err != nil, true)
	got, err = x.Of(t.Context(), Request{ID: "tmdb:9", Series: true, Keys: Keys{TMDB: "tmgood"}})
	testkit.Want(t, []any{got.Names[0], err}, "[Farma <nil>]")
	// A key that stopped working is shown on the debug page, the rest still works.
	got, err = x.Of(t.Context(), Request{ID: "tt6", Series: true, Keys: Keys{"bad", "bad"}})
	testkit.Want(t, []any{got.Names, err, got.Trouble}, `[[Farma] <nil> [tmdb: HTTP 401 tvdb: HTTP 401]]`)
	n := len(w.Calls)
	x.Of(t.Context(), Request{ID: "tt7", Series: true})
	testkit.Want(t, strings.Contains(fmt.Sprint(w.Calls[n:]), "tmdb") || strings.Contains(fmt.Sprint(w.Calls[n:]), "tvdb"), false)
}
