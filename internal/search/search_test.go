package search

import (
	"fmt"
	"testing"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

func TestFilmOfAnotherYear(t *testing.T) {
	for name, other := range map[string]bool{"Jánošík (2025)(SK)[1080p]": true, "Janosik (1963)(SK)": false, "Janosik (1964)(SK)": false, "Janosik (SK)": false, "Janosik 1-2 (1962-2025)": false,
		"Janosik I., II. (1963)": false, "Janosik (1935)": true, "1963 Janosik (2025)": false} {
		testkit.Want(t, []any{name, otherFilm(name, 1963, 2)}, fmt.Sprintf("[%s %t]", name, other))
	}
	x := New(sktorrent.New(fetch.New(&fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Farma (2008)(SK)[1080p]", Category: "Filmy"}, {Hash: testkit.Hash("2"), Name: "Farma (2025)(SK)[1080p]", Category: "Filmy"}}})))
	got := x.Find(t.Context(), sktorrent.Account{}, titles.Title{ID: "x", Names: []string{"Farma"}, Year: 2008}, 0, 0)
	testkit.Want(t, []any{len(got.Items), got.Items[0].Hash == testkit.Hash("1"), got.Log[len(got.Log)-1].What}, "[1 true year]")
}

func TestFilmWithoutEpisodes(t *testing.T) {
	list := func(names ...string) (out []torrent.Result) {
		for i, n := range names {
			out = append(out, torrent.Result{Hash: fmt.Sprint(i), Name: n, Category: "Filmy"})
		}
		return out
	}
	left := func(year int, sure map[string]bool, names ...string) string {
		items, notes := onlyFilm(list(names...), nil, []string{"Unos", "Kidnapping"}, year, sure)
		return fmt.Sprint(resultNames(items), " ", len(notes))
	}
	testkit.Want(t, left(2017, nil, "Unos (2017)(SK)", "Unos / Kidnapping (2018)(SK)", "Únos / Hijack S01E02 (EN)", "Zoufaly unos / Escaping Dad (2016)(CZ)", "3x unos (SK)"), "[Unos (2017)(SK) Unos / Kidnapping (2018)(SK) 3x unos (SK)] 2")
	testkit.Want(t, left(2017, nil, "Zoufaly unos (2016)(CZ)", "Amissky unos (2019)(CZ)"), "[Zoufaly unos (2016)(CZ)] 1")
	testkit.Want(t, left(2024, map[string]bool{"0": true}, "ČERNÁK S01E01 (2025)(SK)", "Mikina (2020)"), "[ČERNÁK S01E01 (2025)(SK)] 1") // by its ČSFD link
	testkit.Want(t, left(2017, nil, "Únos S01E01 (2017)(SK)"), "[Únos S01E01 (2017)(SK)] 0")                                             // nothing else is there
	testkit.Want(t, left(0, nil, "Unos (2017)(SK)", "Unos (1997)"), "[Unos (2017)(SK) Unos (1997)] 0")
}

// A common name: the film is far behind the newest 24, its year finds it with one more search.
func TestFilmFoundByYear(t *testing.T) {
	w := &fakenet.World{}
	for i := range 60 {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Unos S02E%02d", i+1), Category: "Seriál"})
	}
	w.Torrents = append(w.Torrents, torrent.Result{Hash: testkit.Hash("a"), Name: "Unos (2017)(SK)", Category: "Filmy"})
	x := New(sktorrent.New(fetch.New(w)))
	x.skt.Limits(sktorrent.Account{}).Search.Gap = 0
	find := func(year int) string {
		w.Calls = nil
		got := x.Find(t.Context(), sktorrent.Account{}, titles.Title{ID: "x", Names: []string{"Unos"}, Year: year}, 0, 0)
		return fmt.Sprint(len(got.Items), " ", w.Calls)
	}
	testkit.Want(t, find(2017), "1 [search Unos #0 search Unos 2017 #0]")
	x.skt.Limits(sktorrent.Account{}).Search.Max = 9
	testkit.Want(t, find(0), "48 [search Unos #1]") // no year: the next page, the first one is remembered
}

func TestTitleMatch(t *testing.T) {
	names := torrent.TitleWords(searchNames([]string{"What If...?", "Dunaj, k vašim službám", "Batman: Začiatok"}))
	for name, ok := range map[string]bool{
		"What.If.S01E01.1080p": true, "Dunaj, k vasim sluzbam S01": true, "Batman zaciatok (2005)(CZ)": true, "Batman (1989)": true,
		"Somewhat If": false, "Dunajska kronika": false,
	} {
		testkit.Want(t, name+": "+map[bool]string{true: "yes", false: "no"}[torrent.TitleMatches(name, names)], name+": "+map[bool]string{true: "yes", false: "no"}[ok])
	}
	testkit.Want(t, torrent.Languages("Film (CZ/EN)"), "[cz en]")
	testkit.Want(t, torrent.Languages("Film"), "[en]")
	testkit.Want(t, torrent.Quality("Film [2160p][HDR]"), torrent.UHD4K)
	testkit.Want(t, torrent.Quality("Film HDTV"), torrent.HD720)
	testkit.Want(t, torrent.Quality("Film HDR10"), torrent.UnknownQuality)
	testkit.Want(t, torrent.Quality("Film TVRip"), torrent.SD)
}
