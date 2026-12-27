package titles

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/journal"
	"coconut/internal/testkit"
	"coconut/internal/text"
)

const wikiItem = `{"labels":{"cs":{"value":"Pelíšky"},"sk":{"value":"Pelíšky"},"en":{"value":"Cosy Dens"}},"claims":{
	"P2529":[{"rank":"deprecated","mainsnak":{"datavalue":{"value":"9"}}},{"rank":"normal","mainsnak":{"datavalue":{"value":"4570"}}}],
	"P345":[{"rank":"normal","mainsnak":{"datavalue":{"value":"tt0167331"}}}],"P18":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"x":1}}}}]}}`

func TestWiki(t *testing.T) {
	w := &fakenet.World{Wiki: wikiItem}
	file := filepath.Join(t.TempDir(), "names.json")
	x := NewWiki(fetch.New(w), file)
	x.Pace.Gap, x.Retry = 0, time.Millisecond
	d, err := x.find(t.Context(), "tmdb:15387", false)
	testkit.Want(t, []any{d.CSFD, d.IMDb, d.Names, err}, "[4570 tt0167331 [Pelíšky Pelíšky Cosy Dens] <nil>]")
	testkit.Want(t, w.Calls, "[wikidata query wikidata wbgetentities]")
	// Kept on the disk: a restarted server does not ask again.
	w.WikiDown = true
	d, err = NewWiki(fetch.New(w), file).find(t.Context(), "tmdb:15387", false)
	testkit.Want(t, []any{d.CSFD, err, len(w.Calls)}, "[4570 <nil> 2]")
	// The same number of a show is something else.
	_, err = x.find(t.Context(), "tmdb:15387", true)
	testkit.Want(t, []any{journal.ErrorCode(err), len(w.Calls)}, "[limited 4]") // tried twice
	_, err = x.find(t.Context(), "tt1", true)                                   // no more questions during the pause
	testkit.Want(t, []any{journal.ErrorCode(err), len(w.Calls)}, "[limited 4]")
	// An old answer is better than none.
	x.known["P345=tt5"] = wikiData{CSFD: "7", Time: time.Now().Add(-90 * 24 * time.Hour).Unix()}
	d, err = x.find(t.Context(), "tt5", false)
	testkit.Want(t, []any{d.CSFD, err != nil}, "[7 true]")
}

func TestWikidataIsNotFlooded(t *testing.T) {
	x := NewWiki(fetch.New(&fakenet.World{Wiki: wikiItem}), "")
	x.Pace.Gap = 20 * time.Millisecond
	start := time.Now()
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Go(func() { x.find(t.Context(), "tt"+text.Itoa(i+1), false) })
	}
	wg.Wait()
	testkit.Want(t, time.Since(start) >= 9*20*time.Millisecond, true) // 10 questions
}

func TestWikidataBusyOnce(t *testing.T) {
	w := &fakenet.World{Wiki: wikiItem, WikiBusy: 1}
	x := NewWiki(fetch.New(w), "")
	x.Pace.Gap, x.Retry = 0, time.Millisecond
	d, err := x.find(t.Context(), "tt5", false)
	testkit.Want(t, []any{d.CSFD, err}, "[4570 <nil>]")
	testkit.Want(t, []any{x.again(fetch.RateError{After: "3"}), x.again(fetch.RateError{After: "60"}), x.again(fetch.StatusError{Code: 500})}, "[3s 0s 0s]")
}

func TestWikidataQueryService(t *testing.T) {
	row := func(item, csfd, name string) string {
		return `{"i":{"value":"` + item + `"},"csfd":{"value":"` + csfd + `"},"imdb":{"value":"tt5"},"name":{"value":"` + name + `"}}`
	}
	look := func(sparql string) string {
		w := &fakenet.World{Wiki: wikiItem, Sparql: sparql}
		x := NewWiki(fetch.New(w), "")
		x.Pace.Gap, x.Retry = 0, time.Millisecond
		d, err := x.find(t.Context(), "tt5", false)
		return strings.TrimSpace(fmt.Sprint(d.CSFD, " ", d.IMDb, " ", d.Names, " ", err != nil, " ", w.Calls))
	}
	testkit.Want(t, look(row("Q1", "7", "Pelíšky")+","+row("Q1", "7", "Cosy Dens")), "7 tt5 [Pelíšky Cosy Dens] false [sparql]")
	testkit.Want(t, look(row("Q1", "7", "A")+","+row("Q1", "8", "A")), "tt5 [A] false [sparql]") // which ČSFD page is not clear
	testkit.Want(t, look(row("Q1", "7", "A")+","+row("Q2", "7", "B")), "[] false [sparql]")      // two different things
	testkit.Want(t, look(""), "4570 tt0167331 [Pelíšky Pelíšky Cosy Dens] false [wikidata query wikidata wbgetentities]")
	testkit.Want(t, look("429"), "[] true [sparql sparql]") // refused: never goes around it through the API
}
