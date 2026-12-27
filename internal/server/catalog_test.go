package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

func (t tester) json(path string) map[string]any {
	t.Helper()
	res, err := http.Get(t.url + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%s: %s", path, b)
	}
	return out
}

func each(list any, key string) (out []any) {
	for _, x := range list.([]any) {
		out = append(out, x.(map[string]any)[key])
	}
	return out
}

func TestCatalogs(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Zlaté časy / Golden Days (2026)(CZ)[1080p]", Category: "Filmy"}, {Hash: testkit.Hash("2"), Name: "Zlaté časy / Golden Days (2026)(CZ)[2160p]", Category: "Filmy"}, {Hash: testkit.Hash("3"), Name: "6 gramů (2026)(CZ)[1080p]", Category: "Sport"}},
		Cine: `{"id":"tt22","name":"Golden Days","releaseInfo":"2026","poster":"https://p/1.jpg"}`, Shared: map[string]bool{testkit.Hash("3"): true}}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","options":{"page":"en","catalogs":[]}}`)
	off := "/u/" + out["token"].(string)
	m := x.json(off + "/manifest.json")
	testkit.Want(t, []any{m["catalogs"], m["resources"], m["types"]}, "[[] [stream] [movie series]]")
	testkit.Want(t, x.json(off + "/catalog/movie/skt_movies_new.json")["metas"], "[]")
	testkit.Want(t, len(w.Calls), 0) // a list that is off downloads nothing

	_, out = x.send(`{"torbox":"good","options":{"page":"en","readyOnly":true,"maxSize":0.1,"langOnly":true,"lang":["en"],"catalogs":["skt_sport","skt_movies_new","nonsense"],"catalogsHidden":["skt_sport"]}}`)
	on := "/u/" + out["token"].(string)
	m = x.json(on + "/manifest.json")
	testkit.Want(t, each(m["catalogs"], "id"), "[skt_sport skt_movies_new]")
	testkit.Want(t, each(m["catalogs"], "name"), "[SKTorrent: Sport SKTorrent: New films]")
	testkit.Want(t, each(m["catalogs"], "showInHome"), "[false true]")
	testkit.Want(t, m["types"], "[movie series other]")
	testkit.Want(t, each(m["catalogs"].([]any)[0].(map[string]any)["extra"], "isRequired"), "[true false]")

	films := x.json(on + "/catalog/movie/skt_movies_new.json")["metas"]
	testkit.Want(t, each(films, "name"), "[Golden Days 6 gramů (2026)]")
	testkit.Want(t, each(films, "id")[0], "tt22")
	testkit.Want(t, len(x.json(on + "/catalog/movie/skt_movies_new/skip=2.json")["metas"].([]any)), 0) // the next page does not repeat
	sport := x.json(on + "/catalog/other/skt_sport/genre=All&skip=0.json")["metas"]
	testkit.Want(t, sport, "[]")                                                    // a guest has places for two lists a minute, this one waits
	testkit.Want(t, []any{x.journal()[0].Kind, x.journal()[0].Why}, "[limit list]") // and the debug page says so
	asked := func() []string {                                                      // SKTorrent only
		w.Lock()
		defer w.Unlock()
		return slices.DeleteFunc(slices.Clone(w.Calls), func(c string) bool { return strings.HasPrefix(c, "wikidata") })
	}
	testkit.Want(t, asked(), "[list 1 #0 list 1 #1]")

	id := url.PathEscape(each(films, "id")[1].(string))
	testkit.Want(t, x.json(on + "/meta/movie/" + id + ".json")["meta"].(map[string]any)["name"], "6 gramů (2026)")
	streams := x.json(on + "/stream/movie/" + id + ".json")["streams"]
	testkit.Want(t, len(streams.([]any)), 1) // the filters do not hide what somebody opened
	testkit.Want(t, strings.Contains(each(streams, "url")[0].(string), "/play/movie/"+testkit.Hash("3")+"/0/0?"), true)
	testkit.Want(t, strings.Contains(each(streams, "title")[0].(string), "Seeder"), false)
	testkit.Want(t, len(asked()), 2)
	testkit.Want(t, x.open(x.url+on+"/meta/movie/cot:bad.json"), "404 ")
}

func counts(meta any) map[int]int {
	out := map[int]int{}
	for _, v := range meta.(map[string]any)["videos"].([]any) {
		x := v.(map[string]any)
		out[int(x["season"].(float64))] = max(out[int(x["season"].(float64))], int(x["episode"].(float64)))
	}
	return out
}

func TestStremioSearch(t *testing.T) {
	w := &fakenet.World{About: fakenet.DetailsPage("Slovensko, 2026<br>" + fakenet.Story), Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Party Shore Slovensko S02E12 (SK)[1080p]"}, {Hash: testkit.Hash("2"), Name: "Iny Party Shore S01E01"}, {Hash: testkit.Hash("3"), Name: "Party Shore film (2020)(SK)", Category: "Filmy"}}}
	x := start(t, w)
	x.app.discover.Typing = 20 * time.Millisecond
	_, out := x.send(`{"torbox":"good","options":{"page":"sk"}}`)
	testkit.Want(t, x.json("/u/" + out["token"].(string) + "/catalog/series/skt_search/search=party%20shore.json")["metas"], "[]")
	testkit.Want(t, len(w.Calls), 0)

	_, out = x.send(`{"torbox":"good","options":{"page":"sk","searchRow":true,"catalogs":[]}}`)
	on := "/u/" + out["token"].(string)
	testkit.Want(t, each(x.json(on + "/manifest.json")["catalogs"], "type"), "[series movie]")
	find := func(kind, text string) any {
		return x.json(on + "/catalog/" + kind + "/skt_search/search=" + url.PathEscape(text) + ".json")["metas"]
	}
	shows := find("series", "Párty Shore")
	testkit.Want(t, each(shows, "name"), "[Party Shore Slovensko Iny Party Shore]")
	testkit.Want(t, each(find("movie", "Párty Shore"), "name"), "[Party Shore film (2020)]")
	testkit.Want(t, each(find("series", "party shore slov"), "name"), "[Party Shore Slovensko]") // from the shorter search
	testkit.Want(t, find("series", "pa"), "[]")
	testkit.Want(t, []int{x.called("search "), x.called("suggest ")}, "[1 1]") // the text came at once

	id := each(shows, "id")[0].(string)
	meta := x.json(on + "/meta/series/" + url.PathEscape(id) + ".json")["meta"]
	testkit.Want(t, counts(meta), "map[2:12]")
	testkit.Want(t, strings.HasPrefix(meta.(map[string]any)["description"].(string), "ČSFD 58 %\n\n"+fakenet.Story+"\n\nZoznam epizód"), true)
	testkit.Want(t, []any{meta.(map[string]any)["id"] == id, meta.(map[string]any)["country"]}, "[true Slovensko]")
	streams := x.json(on + "/stream/series/" + url.PathEscape(id+":2:12") + ".json")["streams"]
	testkit.Want(t, len(streams.([]any)), 1)
	testkit.Want(t, strings.HasSuffix(each(streams, "title")[0].(string), "Party Shore Slovensko S02E12 (SK)[1080p]"), true)
}

func TestTypingSendsOneSearch(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Farma S18E70"}}}
	x := start(t, w)
	x.app.discover.Typing, x.app.discover.Quiet = 80*time.Millisecond, 20*time.Millisecond
	_, out := x.send(`{"torbox":"good","options":{"searchRow":true}}`)
	done := make(chan int)
	for i, text := range []string{"far", "farm", "farma"} {
		go func() {
			time.Sleep(time.Duration(i) * 20 * time.Millisecond)
			done <- len(x.json("/u/" + out["token"].(string) + "/catalog/series/skt_search/search=" + text + ".json")["metas"].([]any))
		}()
	}
	testkit.Want(t, <-done+<-done+<-done, 1)
	testkit.Want(t, w.Calls, "[suggest farm csfd search farma #0]") // the suggestions know nothing, so one search is made when the typing stops
}

func TestOlderSeasons(t *testing.T) {
	w := &fakenet.World{About: fakenet.DetailsPage(fakenet.Story), Hold: make(chan struct{})}
	add := func(s, e int) {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%038d%02d", s, e), Name: fmt.Sprintf("Farma S%02dE%02d", s, e)})
	}
	for e := 70; e > 10; e-- {
		add(18, e)
	}
	add(17, 75)
	add(15, 60)
	x := start(t, w)
	x.app.skt.Limits(sktorrent.Account{}).Search.Max = 9
	x.app.skt.Limits(sktorrent.Account{}).Search.Gap = 0
	_, out := x.send(`{"torbox":"good","options":{"searchRow":true}}`)
	at := "/u/" + out["token"].(string) + "/meta/series/" + titles.NameID([]string{"Farma"}, 0) + ".json"
	first := counts(x.json(at)["meta"]) // all seasons at once, the length of some is a guess
	testkit.Want(t, []any{len(first), first[18]}, "[4 70]")
	close(w.Hold)
	for range 100 {
		if len(counts(x.json(at)["meta"])) == 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	testkit.Want(t, counts(x.json(at)["meta"]), "map[15:60 17:75 18:70]")         // a season that is not there goes away
	w.Calls = text.Filter(w.Calls, func(c string) bool { return c != "details" }) // runs next to the searches
	testkit.Want(t, w.Calls, "[search Farma #0 search Farma #1 search Farma oldest #0 search Farma S17 #0 search Farma S16 #0 search Farma S15 #0]")
}

func TestTorrentByID(t *testing.T) {
	w := &fakenet.World{About: fakenet.PageOf("Neznámy film (2026)(SK)[1080p] = CSFD 81%", "Neznamy film.mp4", "info.txt")}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","options":{"page":"en","searchRow":true}}`)
	at := "/u/" + out["token"].(string)
	search := func(kind, text string) []any {
		return x.json(at + "/catalog/" + kind + "/skt_search/search=" + url.PathEscape(text) + ".json")["metas"].([]any)
	}
	h := testkit.Hash("a")
	testkit.Want(t, len(search("series", "skt-"+h)), 0)
	for _, text := range []string{"skt-" + h, "https://sktorrent.eu/torrent/details.php?name=x&id=" + h} {
		got := search("movie", text)
		testkit.Want(t, each(got, "name"), "[Neznámy film (2026)]")
		testkit.Want(t, each(got, "description"), "[Neznámy film (2026)(SK)[1080p] = CSFD 81%\nDocumentary, 3.2 GB]")
	}
	id := url.PathEscape(each(search("movie", "skt-"+h), "id")[0].(string))
	streams := x.json(at + "/stream/movie/" + id + ".json")["streams"].([]any)
	testkit.Want(t, len(streams), 1)
	testkit.Want(t, strings.Contains(each(streams, "url")[0].(string), "/play/movie/"+h+"/0/0?"), true)
	testkit.Want(t, w.Calls, "[details]") // one request to SKTorrent for all of it

	// A pack is a show with exactly the episodes that its files have.
	w = &fakenet.World{About: fakenet.PageOf("Neznáma šou S01-S02 (SK)", "S01/Sou S01E01.mkv", "S01/Sou S01E03.mkv", "S02/Sou S02E05-E06.avi", "S02/sample.txt")}
	x = start(t, w)
	_, out = x.send(`{"torbox":"good","options":{"page":"en","searchRow":true}}`)
	at = "/u/" + out["token"].(string)
	testkit.Want(t, len(search("movie", "skt-"+h)), 0)
	id = url.PathEscape(each(search("series", "skt-"+h), "id")[0].(string))
	videos := x.json(at + "/meta/series/" + id + ".json")["meta"].(map[string]any)["videos"]
	testkit.Want(t, fmt.Sprint(each(videos, "season"), each(videos, "episode")), "[1 1 2 2] [1 3 5 6]")
	streams = x.json(at + "/stream/series/" + url.PathEscape(each(videos, "id")[1].(string)) + ".json")["streams"].([]any)
	testkit.Want(t, len(streams), 1)
	link := each(streams, "url")[0].(string)
	testkit.Want(t, strings.Contains(link, "/play/series/"+h+"/1/3?"), true)
	u, _ := url.Parse(link)
	req, ok := titles.ParseID(u.Query().Get("id"))
	testkit.Want(t, []any{ok, req.Only != nil && req.Only.Hash == h}, "[true true]")

	// Books and unknown IDs give nothing.
	for _, page := range []string{fakenet.PageOf("Kniha (1996)", "kniha.pdf"), "<html></html>"} {
		x = start(t, &fakenet.World{About: page})
		_, out = x.send(`{"torbox":"good","options":{"searchRow":true}}`)
		at = "/u/" + out["token"].(string)
		testkit.Want(t, len(search("movie", "skt-"+h))+len(search("series", "skt-"+h)), 0)
	}
}
