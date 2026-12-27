package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const wikiItem = `{"labels":{"cs":{"value":"Pelíšky"},"sk":{"value":"Pelíšky"},"en":{"value":"Cosy Dens"}},"claims":{
	"P2529":[{"rank":"deprecated","mainsnak":{"datavalue":{"value":"9"}}},{"rank":"normal","mainsnak":{"datavalue":{"value":"4570"}}}],
	"P345":[{"rank":"normal","mainsnak":{"datavalue":{"value":"tt0167331"}}}],"P18":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"x":1}}}}]}}`

func TestWiki(t *testing.T) {
	w := &world{wiki: wikiItem}
	file := filepath.Join(t.TempDir(), "names.json")
	x := newWiki(newWeb(w), file)
	x.pace.gap, x.retry = 0, time.Millisecond
	d, err := x.find(t.Context(), "tmdb:15387", false)
	want(t, []any{d.CSFD, d.IMDb, d.Names, err}, "[4570 tt0167331 [Pelíšky Pelíšky Cosy Dens] <nil>]")
	want(t, w.calls, "[wikidata query wikidata wbgetentities]")
	// Kept on the disk: a restarted server does not ask again.
	w.wikiDown = true
	d, err = newWiki(newWeb(w), file).find(t.Context(), "tmdb:15387", false)
	want(t, []any{d.CSFD, err, len(w.calls)}, "[4570 <nil> 2]")
	// The same number of a show is something else.
	_, err = x.find(t.Context(), "tmdb:15387", true)
	want(t, []any{errorCode(err), len(w.calls)}, "[limited 4]") // tried twice
	_, err = x.find(t.Context(), "tt1", true)                   // no more questions during the pause
	want(t, []any{errorCode(err), len(w.calls)}, "[limited 4]")
	// An old answer is better than none.
	x.known["P345=tt5"] = wikiData{CSFD: "7", Time: time.Now().Add(-90 * 24 * time.Hour).Unix()}
	d, err = x.find(t.Context(), "tt5", false)
	want(t, []any{d.CSFD, err != nil}, "[7 true]")
}

func TestWikidataOutageIsShown(t *testing.T) {
	x := start(t, &world{wikiDown: true})
	_, out := x.send(`{"torbox":"good"}`)
	list := x.streams(out["token"].(string), "tt1:18:1")
	want(t, []any{len(list), strings.Contains(list[0].Title, "názvami")}, "[1 true]")
	e := x.journal()[0]
	want(t, []any{e.Why, e.Steps[1].What, e.Steps[1].Error}, "[names wikidata limited]")
}

func TestWikidataIsNotFlooded(t *testing.T) {
	x := newWiki(newWeb(&world{wiki: wikiItem}), "")
	x.pace.gap = 20 * time.Millisecond
	start := time.Now()
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Go(func() { x.find(t.Context(), "tt"+itoa(i+1), false) })
	}
	wg.Wait()
	want(t, time.Since(start) >= 9*20*time.Millisecond, true) // 10 questions
}

func TestWikidataBusyOnce(t *testing.T) {
	w := &world{wiki: wikiItem, wikiBusy: 1}
	x := newWiki(newWeb(w), "")
	x.pace.gap, x.retry = 0, time.Millisecond
	d, err := x.find(t.Context(), "tt5", false)
	want(t, []any{d.CSFD, err}, "[4570 <nil>]")
	want(t, []any{x.again(rateError{"3"}), x.again(rateError{"60"}), x.again(httpError{500})}, "[3s 0s 0s]")
}

func TestWikidataQueryService(t *testing.T) {
	row := func(item, csfd, name string) string {
		return `{"i":{"value":"` + item + `"},"csfd":{"value":"` + csfd + `"},"imdb":{"value":"tt5"},"name":{"value":"` + name + `"}}`
	}
	look := func(sparql string) string {
		w := &world{wiki: wikiItem, sparql: sparql}
		x := newWiki(newWeb(w), "")
		x.pace.gap, x.retry = 0, time.Millisecond
		d, err := x.find(t.Context(), "tt5", false)
		return strings.TrimSpace(fmt.Sprint(d.CSFD, " ", d.IMDb, " ", d.Names, " ", err != nil, " ", w.calls))
	}
	want(t, look(row("Q1", "7", "Pelíšky")+","+row("Q1", "7", "Cosy Dens")), "7 tt5 [Pelíšky Cosy Dens] false [sparql]")
	want(t, look(row("Q1", "7", "A")+","+row("Q1", "8", "A")), "tt5 [A] false [sparql]") // which ČSFD page is not clear
	want(t, look(row("Q1", "7", "A")+","+row("Q2", "7", "B")), "[] false [sparql]")      // two different things
	want(t, look(""), "4570 tt0167331 [Pelíšky Pelíšky Cosy Dens] false [wikidata query wikidata wbgetentities]")
	want(t, look("429"), "[] true [sparql sparql]") // refused: never goes around it through the API
}
