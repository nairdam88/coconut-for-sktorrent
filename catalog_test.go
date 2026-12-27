package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSplitName(t *testing.T) {
	for name, wanted := range map[string]string{
		"Další (ne)zdary Cliffa / The Further Mis-Adventures (2026)(CZ)[1080p]": "The Further Mis-Adventures 2026 false",
		"Fallout S02E03 (2025)(CZ/EN)[1080p] = CSFD 83%":                        "Fallout 2025 true",
		"Fallout S02E01-E03 (2025)(CZ/EN)":                                      "Fallout 2025 false",
		"Příběhy z Arkádie / Trollhunters 1-3. serie (2016-2018)(EN)":           "Trollhunters 2016 false",
		"South Park 29. série [2160p]":                                          "South Park 0 false",
		"Bluey Seria 1,2,3  MP4 , SK":                                           "Bluey 0 false",
		"Toy Story 5: Příběh hraček (2026)(CZ)":                                 "Toy Story 5: Příběh hraček 2026 false",
	} {
		names, year, episode := splitName(name)
		want(t, fmt.Sprint(last(names), " ", year, " ", episode), wanted)
	}
}

func TestChooseItem(t *testing.T) {
	list := []cineItem{{ID: "tt1", Name: "Runner", ReleaseInfo: "1999"}, {ID: "tt2", Name: "Runner Runner", ReleaseInfo: "2026"}, {ID: "tt3", Name: "Fallout", ReleaseInfo: "2024–"}, {ID: "tt4", Name: "Farma", ReleaseInfo: "2009–2016"}}
	id := func(name string, year int, kind string) string {
		if x := chooseItem(list, name, year, kind); x != nil {
			return x.ID
		}
		return ""
	}
	want(t, id("Runner", 2026, "movie"), "")
	want(t, id("Runner", 2000, "movie"), "tt1")
	want(t, id("Fallout", 2026, "series"), "tt3")
	want(t, id("Farma", 2026, "series"), "") // another show of the same name, ended long ago
}

func TestSuitable(t *testing.T) {
	r := func(name string, genres ...string) Result { return Result{Name: name, Genres: genres} }
	want(t, suitable(r("South Park 29. série"), true), false)
	want(t, suitable(r("Niečo", "Horor"), true), false)
	want(t, suitable(r("Zootropolis 2", "krimi"), true), true)
	want(t, suitable(r("Niečo", "Horor"), false), true)
	want(t, suitable(r("Niečo", "Erotický"), false), false)
}

func TestOwnID(t *testing.T) {
	x := Result{Hash: hash("a"), Name: "F1 - ABU DHABI - Závod", Category: "Sport", Size: 5 << 30}
	r, ok := parseID(torrentID(x))
	want(t, []any{ok, r.Only.Hash == x.Hash, r.Only.Name, r.Only.Category, r.Only.Size, r.Series}, "[true true F1 - ABU DHABI - Závod Sport 5368709120 false]")
	id := nameID([]string{"Zlaté časy", "Golden Days"}, 2026)
	r, ok = parseID(id + ":17:1")
	want(t, []any{ok, r.ID == id, r.Names, r.Year, r.Series, r.Season, r.Episode}, "[true true [Zlaté časy Golden Days] 2026 true 17 1]")
	for _, bad := range []string{"cot:x", "cot:" + hash("a"), "cot:" + hash("a") + ".bnVsbA", "con:x", "con:bnVsbA", "con:W10", id + ":17"} {
		_, ok := parseID(bad)
		want(t, ok, false)
	}
}

func TestSeasonsOf(t *testing.T) {
	want(t, seasonsOf("Farma S18E70 - Finále (2026)(SK)[1080p]"), "map[18:{70 false}]")
	want(t, seasonsOf("Farma S18E01-E05 (SK)"), "map[18:{5 false}]")
	want(t, seasonsOf("Pinocchio E01-E47 (2021-2022)(SK)[1080p]"), "map[1:{47 false}]")
	want(t, seasonsOf("Trollhunters 1-3. serie (2016-2018)(EN)[1080p]"), "map[1:{20 true} 2:{20 true} 3:{20 true}]")
	for _, film := range []string{"Toy Story 5: Příběh hraček (2026)(CZ/SK/EN)[1080p]", "6 gramů (2026)(CZ)[1080p]"} {
		want(t, seasonsOf(film) == nil, true)
	}
}

func TestGroups(t *testing.T) {
	var out []string
	for _, g := range groups([]Result{{Name: "Farma S18E70 (SK)"}, {Name: "Farma Česko S02E01 (CZ)"}, {Name: "Farma S18E69 (SK)"}, {Name: "Zlaté časy / Golden Days (2026)(CZ)[1080p]", Category: "Filmy"},
		{Name: "Zlaté časy / Golden Days (2026)(CZ)[2160p]", Category: "Filmy"}, {Name: "Niečo zvláštne (SK)", Category: "Seriál"}, {Name: "[SK]"}}) {
		out = append(out, fmt.Sprint(g.kind, " ", g.names[0], " ", g.year, " ", g.seasons))
	}
	want(t, strings.Join(out, "; "), "series Farma 0 map[18:{70 false}]; series Farma Česko 0 map[2:{1 false}]; movie Zlaté časy 2026 map[]")
}

const story = "Štyria kamaráti sa po rokoch stretnú na chate a zistia, že si každý pamätá niečo iné."

func torrentPage(text string) string {
	return `<title>Chata (2026)(CZ)[1080p] = CSFD 58%</title><table><tr><td>Zaner:</td><td><font>Komedie,Drama</font></td></tr>
<tr itemprop="description"><td>` + text + `<br><div align="left"><a name="#expand" href="#expand">Mediainfo</a></div><div>General Unique ID : 123 Writing library : libebml v1.4.7 + libmatroska v1.7.2 / Lavf60.16.100</div></td></tr></table>`
}

func TestDetails(t *testing.T) {
	d := parseDetails([]byte(torrentPage(`<b>Chata</b><br>Jazyk: česky<br>Titulky: žádné<br>Komedie<br>Česko, 2026, 90 min<br>Režie: Jana Nová, Petr Malý<br>Scénář: Iva Krátká<br>Kamera: Kto Vie<br>Hrají: Eva Stará, Jan Mladý<br><a href=x>https://www.csfd.cz/film/1-chata/prehled/</a><br><img src=x><br>` + story)))
	want(t, *d, "{"+story+" Česko 2026 58 90 min [Komedie Drama] [Jana Nová Petr Malý] [Iva Krátká] [Eva Stará Jan Mladý] { Chata (2026)(CZ)[1080p] = CSFD 58%  [] 0 -1} []}")
	want(t, parseDetails([]byte("<html></html>")) == nil, true)
	d = parseDetails([]byte(torrentPage("Jazyk: CZ<br>Titulky: CZ Forced ke stažení, CZ full, SK full, EN full, a ještě pár dalších jazyků")))
	want(t, d.story, "")
	links := parseDetails([]byte(torrentPage("Odkaz na CSFD: http://www.csfd.cz/film/273760-kriminalka-stare-mesto/ Odkaz na ČT: http://www.ceskatelevize.cz/porady/10251833556-kriminalka-stare-mesto/<br>" + story)))
	want(t, links.story, story)
	want(t, Meta{Type: "series"}.describe(d, nil, "sk", "").Description, "ČSFD 58 %\n\nPopis nemáme.")

	imdb := &Meta{Description: "Four friends meet.", Cast: []string{"A B"}, Director: []string{"Other"}, Runtime: "95 min", IMDbRating: "7.2"}
	d = parseDetails([]byte(torrentPage("USA&nbsp; 2026 &nbsp;140 min<br>Režie: Jana Nová<br>" + story)))
	m := Meta{Type: "movie"}.describe(d, imdb, "sk", "")
	want(t, []any{m.Description, m.Country, m.Runtime, m.Director, m.Cast, m.IMDbRating}, "[ČSFD 58 %\n\nFour friends meet. USA 140 min [Jana Nová] [A B] 7.2]")
	want(t, Meta{Type: "series"}.describe(d, nil, "sk", "").Description, "ČSFD 58 %\n\n"+story)
}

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
	w := &world{torrents: []Result{{Hash: hash("1"), Name: "Zlaté časy / Golden Days (2026)(CZ)[1080p]", Category: "Filmy"}, {Hash: hash("2"), Name: "Zlaté časy / Golden Days (2026)(CZ)[2160p]", Category: "Filmy"}, {Hash: hash("3"), Name: "6 gramů (2026)(CZ)[1080p]", Category: "Sport"}},
		cine: `{"id":"tt22","name":"Golden Days","releaseInfo":"2026","poster":"https://p/1.jpg"}`, shared: map[string]bool{hash("3"): true}}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","options":{"page":"en","catalogs":[]}}`)
	off := "/u/" + out["token"].(string)
	m := x.json(off + "/manifest.json")
	want(t, []any{m["catalogs"], m["resources"], m["types"]}, "[[] [stream] [movie series]]")
	want(t, x.json(off + "/catalog/movie/skt_movies_new.json")["metas"], "[]")
	want(t, len(w.calls), 0) // a list that is off downloads nothing

	_, out = x.send(`{"torbox":"good","options":{"page":"en","readyOnly":true,"maxSize":0.1,"langOnly":true,"lang":["en"],"catalogs":["skt_sport","skt_movies_new","nonsense"],"catalogsHidden":["skt_sport"]}}`)
	on := "/u/" + out["token"].(string)
	m = x.json(on + "/manifest.json")
	want(t, each(m["catalogs"], "id"), "[skt_sport skt_movies_new]")
	want(t, each(m["catalogs"], "name"), "[SKTorrent: Sport SKTorrent: New films]")
	want(t, each(m["catalogs"], "showInHome"), "[false true]")
	want(t, m["types"], "[movie series other]")
	want(t, each(m["catalogs"].([]any)[0].(map[string]any)["extra"], "isRequired"), "[true false]")

	films := x.json(on + "/catalog/movie/skt_movies_new.json")["metas"]
	want(t, each(films, "name"), "[Golden Days 6 gramů (2026)]")
	want(t, each(films, "id")[0], "tt22")
	want(t, len(x.json(on + "/catalog/movie/skt_movies_new/skip=2.json")["metas"].([]any)), 0) // the next page does not repeat
	sport := x.json(on + "/catalog/other/skt_sport/genre=All&skip=0.json")["metas"]
	want(t, sport, "[]")                                                    // a guest has places for two lists a minute, this one waits
	want(t, []any{x.journal()[0].Kind, x.journal()[0].Why}, "[limit list]") // and the debug page says so
	asked := func() []string {                                              // SKTorrent only
		w.mu.Lock()
		defer w.mu.Unlock()
		return slices.DeleteFunc(slices.Clone(w.calls), func(c string) bool { return strings.HasPrefix(c, "wikidata") })
	}
	want(t, asked(), "[list 1 #0 list 1 #1]")

	id := url.PathEscape(each(films, "id")[1].(string))
	want(t, x.json(on + "/meta/movie/" + id + ".json")["meta"].(map[string]any)["name"], "6 gramů (2026)")
	streams := x.json(on + "/stream/movie/" + id + ".json")["streams"]
	want(t, len(streams.([]any)), 1) // the filters do not hide what somebody opened
	want(t, strings.Contains(each(streams, "url")[0].(string), "/play/movie/"+hash("3")+"/0/0?"), true)
	want(t, strings.Contains(each(streams, "title")[0].(string), "Seeder"), false)
	want(t, len(asked()), 2)
	want(t, x.open(x.url+on+"/meta/movie/cot:bad.json"), "404 ")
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
	w := &world{about: torrentPage("Slovensko, 2026<br>" + story), torrents: []Result{{Hash: hash("1"), Name: "Party Shore Slovensko S02E12 (SK)[1080p]"}, {Hash: hash("2"), Name: "Iny Party Shore S01E01"}, {Hash: hash("3"), Name: "Party Shore film (2020)(SK)", Category: "Filmy"}}}
	x := start(t, w)
	x.app.discover.typing = 20 * time.Millisecond
	_, out := x.send(`{"torbox":"good","options":{"page":"sk"}}`)
	want(t, x.json("/u/" + out["token"].(string) + "/catalog/series/skt_search/search=party%20shore.json")["metas"], "[]")
	want(t, len(w.calls), 0)

	_, out = x.send(`{"torbox":"good","options":{"page":"sk","searchRow":true,"catalogs":[]}}`)
	on := "/u/" + out["token"].(string)
	want(t, each(x.json(on + "/manifest.json")["catalogs"], "type"), "[series movie]")
	find := func(kind, text string) any {
		return x.json(on + "/catalog/" + kind + "/skt_search/search=" + url.PathEscape(text) + ".json")["metas"]
	}
	shows := find("series", "Párty Shore")
	want(t, each(shows, "name"), "[Party Shore Slovensko Iny Party Shore]")
	want(t, each(find("movie", "Párty Shore"), "name"), "[Party Shore film (2020)]")
	want(t, each(find("series", "party shore slov"), "name"), "[Party Shore Slovensko]") // from the shorter search
	want(t, find("series", "pa"), "[]")
	want(t, w.calls, "[search Party Shore #0]")

	id := each(shows, "id")[0].(string)
	meta := x.json(on + "/meta/series/" + url.PathEscape(id) + ".json")["meta"]
	want(t, counts(meta), "map[2:12]")
	want(t, strings.HasPrefix(meta.(map[string]any)["description"].(string), "ČSFD 58 %\n\n"+story+"\n\nZoznam epizód"), true)
	want(t, []any{meta.(map[string]any)["id"] == id, meta.(map[string]any)["country"]}, "[true Slovensko]")
	streams := x.json(on + "/stream/series/" + url.PathEscape(id+":2:12") + ".json")["streams"]
	want(t, len(streams.([]any)), 1)
	want(t, strings.HasSuffix(each(streams, "title")[0].(string), "Party Shore Slovensko S02E12 (SK)[1080p]"), true)
}

func TestTypingSendsOneSearch(t *testing.T) {
	w := &world{torrents: []Result{{Hash: hash("1"), Name: "Farma S18E70"}}}
	x := start(t, w)
	x.app.discover.typing = 80 * time.Millisecond
	_, out := x.send(`{"torbox":"good","options":{"searchRow":true}}`)
	done := make(chan int)
	for i, text := range []string{"far", "farm", "farma"} {
		go func() {
			time.Sleep(time.Duration(i) * 20 * time.Millisecond)
			done <- len(x.json("/u/" + out["token"].(string) + "/catalog/series/skt_search/search=" + text + ".json")["metas"].([]any))
		}()
	}
	want(t, <-done+<-done+<-done, 1)
	want(t, w.calls, "[search farma #0]")
}

func TestOlderSeasons(t *testing.T) {
	w := &world{about: torrentPage(story), hold: make(chan struct{})}
	add := func(s, e int) {
		w.torrents = append(w.torrents, Result{Hash: fmt.Sprintf("%038d%02d", s, e), Name: fmt.Sprintf("Farma S%02dE%02d", s, e)})
	}
	for e := 70; e > 10; e-- {
		add(18, e)
	}
	add(17, 75)
	add(15, 60)
	x := start(t, w)
	x.app.skt.limits(Account{}).search.max = 9
	x.app.skt.limits(Account{}).search.gap = 0
	_, out := x.send(`{"torbox":"good","options":{"searchRow":true}}`)
	at := "/u/" + out["token"].(string) + "/meta/series/" + nameID([]string{"Farma"}, 0) + ".json"
	first := counts(x.json(at)["meta"]) // all seasons at once, the length of some is a guess
	want(t, []any{len(first), first[18]}, "[4 70]")
	close(w.hold)
	for range 100 {
		if len(counts(x.json(at)["meta"])) == 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	want(t, counts(x.json(at)["meta"]), "map[15:60 17:75 18:70]")            // a season that is not there goes away
	w.calls = filter(w.calls, func(c string) bool { return c != "details" }) // runs next to the searches
	want(t, w.calls, "[search Farma #0 search Farma #1 search Farma oldest #0 search Farma S17 #0 search Farma S16 #0 search Farma S15 #0]")
}

// Real pages, when they are at hand: PAGES=folder go test -run RealPages -v
func TestRealPages(t *testing.T) {
	dir := os.Getenv("PAGES")
	if dir == "" {
		t.Skip("no pages")
	}
	list, _ := os.ReadDir(dir)
	for _, f := range list {
		b, _ := os.ReadFile(dir + "/" + f.Name())
		if d := parseDetails(b); d != nil {
			t.Logf("%s: %+v", f.Name(), *d)
		}
		if p := parsePage(b); len(p.items) > 0 {
			t.Logf("%s: %d torrents, %d groups, first %q", f.Name(), len(p.items), len(groups(p.items)), p.items[0].Name)
		}
	}
}

// An old list is loaded again when somebody opens it, and that opening already shows the new one.
func TestOldListIsRenewed(t *testing.T) {
	w := &world{torrents: []Result{{Hash: hash("1"), Name: "Prvý film (2026)(CZ)[1080p]", Category: "Filmy"}}}
	x := start(t, w)
	open := func(hours time.Duration) any {
		c := catalogByID("skt_docs")
		metas, _ := x.app.shelf.list(t.Context(), Account{}, c, 0, hours*time.Hour)
		return len(metas)
	}
	want(t, open(6), 1)
	w.mu.Lock()
	w.torrents = append(w.torrents, Result{Hash: hash("2"), Name: "Druhý film (2026)(CZ)[1080p]", Category: "Filmy"})
	w.mu.Unlock()
	want(t, open(6), 1) // still new enough
	x.app.shelf.mu.Lock()
	old := x.app.shelf.pages["skt_docs0"]
	old.loaded = time.Now().Add(-7 * time.Hour)
	x.app.skt.pages = newCache[page](100) // hours later the page itself is forgotten too
	x.app.shelf.mu.Unlock()
	want(t, []any{open(24), open(12), open(6)}, "[1 1 2]")
	for sent, kept := range map[int]int{0: 24, 6: 6, 12: 12, 24: 24, 1: 24} {
		want(t, Options{CatalogHours: sent}.clean().CatalogHours, kept)
	}
}

func TestCategoryNames(t *testing.T) {
	r := Result{Hash: hash("1"), Name: "Relácia (2025)(CZ)", Category: "TV Pořad", Size: 2 << 30}
	want(t, []string{r.about("sk"), r.about("en")}, "[Relácia (2025)(CZ)\nTV relácia, 2.0 GB Relácia (2025)(CZ)\nTV show, 2.0 GB]")
	want(t, Result{Name: "X", Category: "Hudba"}.about("sk"), "X\nHudba, ?") // others stay as they are
	list := []Meta{directMeta(r, "movie", "sk"), {Name: "Known", Description: "Story"}}
	english := inLanguage(list, "en")
	want(t, []any{english[0].Description == r.about("en"), english[1].Description, list[0].Description == r.about("sk")}, "[true Story true]") // the shared list stays
	for name := range categoryNames {
		want(t, name, fold(name))
	}
	for _, c := range []string{"Dokument", "TV Pořad", "Seriál", "UHD Filmy"} {
		want(t, isVideo(Result{Category: c}), true)
	}
}

// Every list can be switched on: the settings page knows it in both languages.
func TestPageKnowsLists(t *testing.T) {
	page, _ := os.ReadFile("web/settings.js")
	for _, c := range catalogs {
		want(t, []any{c.id, strings.Contains(string(page), c.id+`: ["`+c.sk+`", "`), strings.Contains(string(page), c.id+`: ["`+c.en+`", "`)}, "["+c.id+" true true]")
	}
}

// The first page can be only episodes of one show. The next page fills the list.
func TestShortListIsFilled(t *testing.T) {
	w := &world{}
	for i := range 24 {
		w.torrents = append(w.torrents, Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Prvá šou S01E%02d (CZ)[1080p]", i+1), Category: "Seriál"})
	}
	for i := range 22 {
		w.torrents = append(w.torrents, Result{Hash: fmt.Sprintf("%040x", i+100), Name: fmt.Sprintf("Druhá šou %c S01E01 (CZ)[1080p]", 'a'+i), Category: "Seriál"})
	}
	x := start(t, w)
	open := func(skip int) (int, bool) {
		metas, done := x.app.shelf.list(t.Context(), Account{"7", "hash", "me"}, catalogByID("skt_series_trending"), skip, 24*time.Hour)
		return len(metas), done
	}
	n, done := open(0)
	want(t, []any{n, done}, "[1 false]") // not kept by the player, more is coming
	for i := 0; i < 50 && !done; i++ {
		time.Sleep(50 * time.Millisecond)
		n, done = open(0)
	}
	want(t, []any{n, done}, "[23 true]")
}

// Filling a short list does not hold up a list that somebody opens.
func TestFillingLeavesPlace(t *testing.T) {
	w := &world{torrents: []Result{{Hash: hash("1"), Name: "Prvý film (2026)(CZ)[1080p]", Category: "Dokument"}}}
	x := start(t, w)
	for _, id := range []string{"skt_docs", "skt_docs_trending"} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		metas, _ := x.app.shelf.list(ctx, Account{}, catalogByID(id), 0, 24*time.Hour)
		want(t, len(metas), 1)
		cancel()
		time.Sleep(700 * time.Millisecond) // time for the filling to take what it can
	}
}

// After a restart the saved list is there, also when SKTorrent refuses to give a newer one.
func TestListsStayAfterRestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lists.json")
	open := func(x tester) string {
		metas, done := x.app.shelf.list(t.Context(), Account{}, catalogByID("skt_docs"), 0, 24*time.Hour)
		if len(metas) == 0 {
			return fmt.Sprint(done)
		}
		return fmt.Sprint(len(metas), " ", metas[0].Name, " / ", inLanguage(metas, "en")[0].Description)
	}
	x := start(t, &world{torrents: []Result{{Hash: hash("1"), Name: "Prvý film (2026)(CZ)[1080p]", Category: "Dokument"}}})
	x.app.shelf.read(file)
	first := open(x)
	want(t, strings.HasPrefix(first, "1 Prvý film (2026) / Prvý film (2026)(CZ)[1080p]\nDocumentary, "), true)

	w := &world{limited: true}
	x = start(t, w)
	x.app.shelf.read(file)
	want(t, open(x), first)
	w.mu.Lock()
	want(t, slices.Contains(w.calls, "list 17 #0"), false) // still new enough, nothing is asked
	w.mu.Unlock()
	x.app.shelf.mu.Lock()
	x.app.shelf.pages["skt_docs0"].loaded = time.Now().Add(-90 * time.Hour)
	x.app.shelf.mu.Unlock()
	want(t, open(x), first) // too old, but there is no newer one
	os.WriteFile(file, []byte("{broken"), 0o600)
	x = start(t, w)
	x.app.shelf.read(file)
	want(t, len(x.app.shelf.pages), 0)
}

// The search says "The Feather Fairy", the item itself is called Perinbaba.
func TestOriginalNameIsFound(t *testing.T) {
	x := start(t, &world{})
	opened := []string{}
	x.app.titles.web.client.Transport = fake(func(r *http.Request) *http.Response {
		body := `{"metas":[{"id":"tt1","name":"Frau Holle","releaseInfo":"2008"},{"id":"tt2","name":"Snow","releaseInfo":"1985"},{"id":"tt3","name":"The Feather Fairy","releaseInfo":"1985"}]}`
		if id, ok := strings.CutPrefix(r.URL.Path, "/meta/movie/"); ok {
			opened = append(opened, id)
			body = `{"meta":{"name":"` + map[string]string{"tt2.json": "Sneh", "tt3.json": "Perinbaba"}[id] + `","description":"She gives snow to the people."}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
	})
	m := x.app.titles.film(t.Context(), []string{"Perinbaba"}, 1985)
	want(t, m != nil && m.Description == "She gives snow to the people.", true)
	want(t, opened, "[tt2.json tt3.json tt3.json]") // the film of 2008 is not opened
	want(t, x.app.titles.film(t.Context(), []string{"Perinbaba"}, 1999) == nil, true)
	want(t, x.app.titles.film(t.Context(), []string{"Iný film"}, 1985) == nil, true)
}

// Cinemeta has only the English name, Wikidata knows the Slovak one.
func TestSlovakNameFromWikidata(t *testing.T) {
	x := start(t, &world{})
	x.app.titles.web.client.Transport = fake(func(r *http.Request) *http.Response {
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
	})
	m := x.app.titles.film(t.Context(), []string{"Obchod na korze"}, 1965)
	want(t, m != nil && m.Description == "A carpenter.", true)
	want(t, x.app.titles.film(t.Context(), []string{"Obchod"}, 1965) == nil, true)
}

func TestFilmOfAnotherYear(t *testing.T) {
	for name, other := range map[string]bool{"Jánošík (2025)(SK)[1080p]": true, "Janosik (1963)(SK)": false, "Janosik (1964)(SK)": false, "Janosik (SK)": false, "Janosik 1-2 (1962-2025)": false,
		"Janosik I., II. (1963)": false, "Janosik (1935)": true, "1963 Janosik (2025)": false} {
		want(t, []any{name, otherFilm(name, 1963, 2)}, fmt.Sprintf("[%s %t]", name, other))
	}
	x := start(t, &world{torrents: []Result{{Hash: hash("1"), Name: "Farma (2008)(SK)[1080p]", Category: "Filmy"}, {Hash: hash("2"), Name: "Farma (2025)(SK)[1080p]", Category: "Filmy"}}})
	got := x.app.finder.find(t.Context(), Account{}, Title{ID: "x", Names: []string{"Farma"}, Year: 2008}, 0, 0)
	want(t, []any{len(got.items), got.items[0].Hash == hash("1"), got.log[len(got.log)-1].What}, "[1 true year]")
}

// Episodes of a show fill the first page, the film is on the second one.
func TestSearchReadsSecondPage(t *testing.T) {
	w := &world{}
	for i := range 24 {
		w.torrents = append(w.torrents, Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Únos / Hijack S01E%02d (EN)[1080p]", i+1), Category: "Seriál"})
	}
	w.torrents = append(w.torrents, Result{Hash: hash("a"), Name: "Unos (2017)(SK)[1080p]", Category: "Filmy"})
	x := start(t, w)
	films := func() string {
		metas, _ := x.app.discover.results(t.Context(), "me", Account{}, "Únos", "movie")
		return fmt.Sprint(each(jsonOf(metas), "name"))
	}
	want(t, films(), "[Unos (2017)]")
	want(t, films(), "[Unos (2017)]")
	want(t, len(w.calls), 2) // both pages once
	// With one place left, it is kept for opening a film.
	x = start(t, w)
	for range 2 {
		x.app.skt.limits(Account{}).search.wait(t.Context())
	}
	want(t, films(), "[]")
	want(t, len(w.calls), 3)
}

func jsonOf(v any) (out []any) {
	b, _ := json.Marshal(v)
	json.Unmarshal(b, &out)
	return out
}

// Two films of 2017: "Únos" and "Kidnapping". The torrent has both names, Wikidata knows which film has both too.
func TestTwoNamesTwoFilms(t *testing.T) {
	x := start(t, &world{})
	x.app.titles.web.client.Transport = fake(func(r *http.Request) *http.Response {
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
	})
	m := x.app.titles.film(t.Context(), []string{"Unos", "Kidnapping"}, 2017)
	want(t, m != nil && m.Description == "In the 90s.", true)
}

func TestFilmWithoutEpisodes(t *testing.T) {
	list := func(names ...string) (out []Result) {
		for i, n := range names {
			out = append(out, Result{Hash: fmt.Sprint(i), Name: n, Category: "Filmy"})
		}
		return out
	}
	left := func(year int, sure map[string]bool, names ...string) string {
		items, notes := onlyFilm(list(names...), nil, []string{"Unos", "Kidnapping"}, year, sure)
		return fmt.Sprint(resultNames(items), " ", len(notes))
	}
	want(t, left(2017, nil, "Unos (2017)(SK)", "Unos / Kidnapping (2018)(SK)", "Únos / Hijack S01E02 (EN)", "Zoufaly unos / Escaping Dad (2016)(CZ)", "3x unos (SK)"), "[Unos (2017)(SK) Unos / Kidnapping (2018)(SK) 3x unos (SK)] 2")
	want(t, left(2017, nil, "Zoufaly unos (2016)(CZ)", "Amissky unos (2019)(CZ)"), "[Zoufaly unos (2016)(CZ)] 1")
	want(t, left(2024, map[string]bool{"0": true}, "ČERNÁK S01E01 (2025)(SK)", "Mikina (2020)"), "[ČERNÁK S01E01 (2025)(SK)] 1") // by its ČSFD link
	want(t, left(2017, nil, "Únos S01E01 (2017)(SK)"), "[Únos S01E01 (2017)(SK)] 0")                                             // nothing else is there
	want(t, left(0, nil, "Unos (2017)(SK)", "Unos (1997)"), "[Unos (2017)(SK) Unos (1997)] 0")
}

// A common name: the film is far behind the newest 24, its year finds it with one more search.
func TestFilmFoundByYear(t *testing.T) {
	w := &world{}
	for i := range 60 {
		w.torrents = append(w.torrents, Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Unos S02E%02d", i+1), Category: "Seriál"})
	}
	w.torrents = append(w.torrents, Result{Hash: hash("a"), Name: "Unos (2017)(SK)", Category: "Filmy"})
	x := start(t, w)
	x.app.skt.limits(Account{}).search.gap = 0
	find := func(year int) string {
		w.calls = nil
		got := x.app.finder.find(t.Context(), Account{}, Title{ID: "x", Names: []string{"Unos"}, Year: year}, 0, 0)
		return fmt.Sprint(len(got.items), " ", w.calls)
	}
	want(t, find(2017), "1 [search Unos #0 search Unos 2017 #0]")
	x.app.skt.limits(Account{}).search.max = 9
	want(t, find(0), "48 [search Unos #1]") // no year: the next page, the first one is remembered
}
