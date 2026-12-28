package catalog

import (
	"fmt"
	"strings"
	"testing"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

func TestSeasonsOf(t *testing.T) {
	testkit.Want(t, seasonsOf("Farma S18E70 - Finále (2026)(SK)[1080p]"), "map[18:{70 false}]")
	testkit.Want(t, seasonsOf("Farma S18E01-E05 (SK)"), "map[18:{5 false}]")
	testkit.Want(t, seasonsOf("Pinocchio E01-E47 (2021-2022)(SK)[1080p]"), "map[1:{47 false}]")
	testkit.Want(t, seasonsOf("Trollhunters 1-3. serie (2016-2018)(EN)[1080p]"), "map[1:{20 true} 2:{20 true} 3:{20 true}]")
	for _, film := range []string{"Toy Story 5: Příběh hraček (2026)(CZ/SK/EN)[1080p]", "6 gramů (2026)(CZ)[1080p]"} {
		testkit.Want(t, seasonsOf(film) == nil, true)
	}
}

func TestGroups(t *testing.T) {
	var out []string
	for _, g := range groups([]torrent.Result{{Name: "Farma S18E70 (SK)"}, {Name: "Farma Česko S02E01 (CZ)"}, {Name: "Farma S18E69 (SK)"}, {Name: "Zlaté časy / Golden Days (2026)(CZ)[1080p]", Category: "Filmy"},
		{Name: "Zlaté časy / Golden Days (2026)(CZ)[2160p]", Category: "Filmy"}, {Name: "Niečo zvláštne (SK)", Category: "Seriál"}, {Name: "[SK]"}}) {
		out = append(out, fmt.Sprint(g.kind, " ", g.names[0], " ", g.year, " ", g.seasons))
	}
	testkit.Want(t, strings.Join(out, "; "), "series Farma 0 map[18:{70 false}]; series Farma Česko 0 map[2:{1 false}]; movie Zlaté časy 2026 map[]")
}

func TestDescribe(t *testing.T) {
	d := &sktorrent.Details{CSFD: "58"}
	testkit.Want(t, Describe(titles.Meta{Type: "series"}, d, nil, "sk", "").Description, "ČSFD 58 %\n\nPopis nemáme.")
	told := &sktorrent.Details{Story: "Zo SKTorrentu."}
	testkit.Want(t, Describe(titles.Meta{Type: "movie"}, told, nil, "sk", "").Description, "Zo SKTorrentu.") // better than nothing
	testkit.Want(t, Describe(titles.Meta{Type: "movie"}, told, &titles.Meta{Description: "Z IMDb."}, "sk", "").Description, "Z IMDb.")
	testkit.Want(t, Describe(titles.Meta{Type: "series"}, told, &titles.Meta{Description: "Z IMDb."}, "sk", "").Description, "Zo SKTorrentu.")
	imdb := &titles.Meta{Description: "Four friends meet.", Cast: []string{"A B"}, Director: []string{"Other"}, Runtime: "95 min", IMDbRating: "7.2"}
	d = &sktorrent.Details{CSFD: "58", Country: "USA", Length: "140 min", Director: []string{"Jana Nová"}, Story: fakenet.Story}
	m := Describe(titles.Meta{Type: "movie"}, d, imdb, "sk", "")
	testkit.Want(t, []any{m.Description, m.Country, m.Runtime, m.Director, m.Cast, m.IMDbRating}, "[ČSFD 58 %\n\nFour friends meet. USA 140 min [Jana Nová] [A B] 7.2]")
	testkit.Want(t, Describe(titles.Meta{Type: "series"}, d, nil, "sk", "").Description, "ČSFD 58 %\n\n"+fakenet.Story)
}

func newSearch(w *fakenet.World) *Discover {
	web := fetch.New(w)
	return NewDiscover(sktorrent.New(web), titles.New(web))
}

// Episodes of a show fill the first page, the film is on the second one.
func TestSearchReadsSecondPage(t *testing.T) {
	w := &fakenet.World{}
	for i := range 24 {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Únos / Hijack S01E%02d (EN)[1080p]", i+1), Category: "Seriál"})
	}
	w.Torrents = append(w.Torrents, torrent.Result{Hash: testkit.Hash("a"), Name: "Unos (2017)(SK)[1080p]", Category: "Filmy"})
	x := newSearch(w)
	films := func() string {
		metas, _ := x.Results(t.Context(), "me", sktorrent.Account{}, "Únos", "movie")
		names := []string{}
		for _, m := range metas {
			names = append(names, m.Name)
		}
		return fmt.Sprint(names)
	}
	testkit.Want(t, films(), "[Unos (2017)]")
	testkit.Want(t, films(), "[Unos (2017)]")
	searches := func() int {
		return len(text.Filter(w.Calls, func(c string) bool { return strings.HasPrefix(c, "search ") }))
	}
	testkit.Want(t, searches(), 2) // both pages once
	// With one place left, it is kept for opening a film.
	x = newSearch(w)
	for range 2 {
		x.skt.Limits(sktorrent.Account{}).Search.Wait(t.Context())
	}
	testkit.Want(t, films(), "[]")
	testkit.Want(t, searches(), 3)
}

func TestDirectHash(t *testing.T) {
	h := testkit.Hash("a")
	for text, ok := range map[string]bool{"skt-" + h: true, "SKT-" + strings.ToUpper(h): true, " skt " + h + " ": true, h: true,
		"https://sktorrent.eu/torrent/details.php?name=Zrození-x-3935&id=" + h: true, "https://sktorrent.eu/torrent/details.php?id=" + h + "&page=1": true,
		"skt-" + h[1:]: false, "skt-farma": false, "Farma": false, "https://example.com/?id=" + h: false} {
		testkit.Want(t, []any{text, directHash(text) == h}, fmt.Sprintf("[%s %t]", text, ok))
	}
}
