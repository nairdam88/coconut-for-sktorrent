package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

type tester struct {
	*testing.T
	w   *fakenet.World
	app *app
	url string
	dir string // its settings
}

func start(t *testing.T, w *fakenet.World) tester { return startOn(t, w, w) }

// startOn is a server with another internet.
func startOn(t *testing.T, w *fakenet.World, internet http.RoundTripper) tester {
	dir := t.TempDir()
	sktorrent.FilesGap, sktorrent.SuggestGap = time.Millisecond, time.Millisecond
	st, err := settings.Open(dir)
	testkit.Want(t, err, nil)
	a := newApp(st, internet)
	a.titles.Wiki.Pace.Gap, a.titles.Wiki.Retry = 0, time.Millisecond
	a.torbox.Poll, a.realdebrid.Poll = time.Millisecond, time.Millisecond
	s := httptest.NewServer(a.handler())
	t.Cleanup(s.Close)
	return tester{t, w, a, s.URL, dir}
}

func (t tester) profile(change func(*settings.Settings)) string {
	set := settings.Settings{TorBox: "good", Account: sktorrent.Account{UID: "7", Pass: "hash", Name: "me"}, Options: settings.Defaults()}
	if change != nil {
		change(&set)
	}
	token, err := t.app.store.Save("", set)
	testkit.Want(t.T, err, nil)
	return token
}

func (t tester) streams(token, id string) []Stream {
	t.Helper()
	kind := "series"
	if id == "tt1" { // without an episode it is a film
		kind = "movie"
	}
	res, err := http.Get(t.url + "/u/" + token + "/stream/" + kind + "/" + url.PathEscape(id) + ".json")
	testkit.Want(t.T, err, nil)
	defer res.Body.Close()
	var out struct{ Streams []Stream }
	testkit.Want(t.T, json.NewDecoder(res.Body).Decode(&out), nil)
	return out.Streams
}

func (t tester) open(address string) string {
	t.Helper()
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(address)
	testkit.Want(t.T, err, nil)
	res.Body.Close()
	return fmt.Sprint(res.StatusCode, " ", res.Header.Get("Location"))
}

func (t tester) called(part string) int {
	t.w.Lock()
	defer t.w.Unlock()
	return len(text.Filter(t.w.Calls, func(c string) bool { return strings.Contains(c, part) }))
}

func (t tester) send(body string) (int, map[string]any) {
	t.Helper()
	return t.post("/api/settings", body)
}

func (t tester) post(path, body string) (int, map[string]any) {
	t.Helper()
	res, err := http.Post(t.url+path, "application/json", strings.NewReader(body))
	testkit.Want(t.T, err, nil)
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestReadyTorrentPlays(t *testing.T) {
	x := start(t, &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01 [720p]", Seeds: 9}, {Hash: testkit.Hash("b"), Name: "Farma S18 komplet [1080p]", Seeds: 1}, {Hash: testkit.Hash("c"), Name: "Farma S17E01", Seeds: 1}, {Hash: testkit.Hash("d"), Name: "Farmar hleda zenu S18E01", Seeds: 1}},
		Shared: map[string]bool{testkit.Hash("b"): true}})
	list := x.streams(x.profile(nil), "tt1:18:2")
	testkit.Want(t, len(list), 1) // E01, another season and another show are out
	testkit.Want(t, strings.Contains(list[0].Title, "~1.0 GB (🧩 2.0 GB)"), true)
	testkit.Want(t, x.open(list[0].URL), "302 https://cdn.test/1")
	testkit.Want(t, x.open(list[0].URL), "302 https://cdn.test/1")
	testkit.Want(t, x.called("add magnet"), 1)
	testkit.Want(t, x.called("link"), 1) // the second request of the player costs nothing
	testkit.Want(t, x.called("download"), 0)
}

func TestNotReadySendsAnonymousFile(t *testing.T) {
	file := testkit.File("Farma", "SECRET", "Farma.S18E01.mkv")
	parsed, _ := torrent.ParseTorrent(file)
	for _, anonymous := range []bool{true, false} {
		x := start(t, &fakenet.World{File: file, Torrents: []torrent.Result{{Hash: parsed.Hash, Name: "Farma S18E01", Seeds: 9}},
			Mine: []map[string]any{{"id": 3, "hash": parsed.Hash, "size": 0}}}) // an older try stuck on the ID
		list := x.streams(x.profile(func(s *settings.Settings) { s.Anonymous = anonymous }), "tt1:18:1")
		testkit.Want(t, strings.Contains(list[0].Name, "⏳"), true)
		x.w.Lock()
		x.w.Bodies = ""
		x.w.Unlock()
		x.open(list[0].URL)
		testkit.Want(t, x.called("add file"), 1)
		testkit.Want(t, x.called("delete 3"), 1)
		testkit.Want(t, strings.Contains(x.w.Bodies, "SECRET"), !anonymous)
	}
}

func TestInfoVideos(t *testing.T) {
	x := start(t, &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01", Seeds: 9}}})
	at := x.streams(x.profile(nil), "tt1:18:1")[0].URL
	testkit.Want(t, x.open(at), "302 /web/video/nove.mp4") // at once, nothing is known yet
	testkit.Want(t, x.called("add magnet"), 1)             // download.php gave no torrent
	x.app.clicks = fetch.NewCache[string](10)
	testkit.Want(t, x.open(at), "302 /web/video/10.mp4") // 500 s
	testkit.Want(t, x.called("add magnet"), 1)
	for _, name := range append([]string{"dlho", "hlada", "nove", "pridany", "rad", "subor"}, "1", "180") {
		testkit.Want(t, x.open(x.url+"/web/video/"+name+".mp4"), "200 ")
	}
}

func TestFullTorBoxQueues(t *testing.T) {
	x := start(t, &fakenet.World{Full: true, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01", Seeds: 9}},
		Mine: []map[string]any{{"id": 1, "hash": testkit.Hash("e"), "active": true, "download_finished": true}}})
	testkit.Want(t, x.open(x.streams(x.profile(nil), "tt1:18:1")[0].URL), "302 /web/video/rad.mp4")
	testkit.Want(t, x.called("stop_seeding 1"), 1)
	testkit.Want(t, len(x.w.Queue), 1)
	x.w.Lock()
	x.w.Full = false
	x.w.Unlock()
	x.app.torbox.Round(t.Context()) // a slot is free again
	testkit.Want(t, len(x.w.Queue), 0)
}

func TestWrongEpisodeNeverPlays(t *testing.T) {
	x := start(t, &fakenet.World{Shared: map[string]bool{testkit.Hash("a"): true}, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18 komplet"}}})
	testkit.Want(t, x.open(x.streams(x.profile(nil), "tt1:18:7")[0].URL), "404 ")
}

func TestFilmFromPackPlays(t *testing.T) {
	play := func(files ...string) string {
		x := start(t, &fakenet.World{Shared: map[string]bool{testkit.Hash("a"): true}, Holds: files, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma 1-3 (2008-2012)(SK)", Category: "Filmy"}}})
		list := x.streams(x.profile(nil), "tt1")
		testkit.Want(t, strings.Contains(list[0].Title, "~683 MB (🧩 2.0 GB)"), true)
		return x.open(list[0].URL)
	}
	testkit.Want(t, play("Farma 3 (2012).mkv", "Farma 1 (2008).mkv", "Farma 2 (2010).mkv"), "302 https://cdn.test/1")
	testkit.Want(t, play("Farma 3 (2012).mkv", "Farma 2 (2010).mkv"), "404 ") // better nothing than another film
}

// A pack opened from the search or a list: each of its films is a result.
func TestFilmsOfAnOpenedPack(t *testing.T) {
	files := []string{"Farma 3 (2012).mkv", "Farma 1 (2008).mkv", "Farma 2 (2010).mkv"}
	pack := torrent.Result{Hash: testkit.Hash("a"), Name: "Farma 1-3 (2008-2012)(SK)[1080p]", Category: "Filmy", Size: 6 << 30}
	about := fakenet.PageOf(pack.Name, files...)
	open := func(x tester, token, id string) (out []Stream) {
		t.Helper()
		b, _ := json.Marshal(x.json("/u/" + token + "/stream/movie/" + url.PathEscape(id) + ".json")["streams"])
		testkit.Want(t, json.Unmarshal(b, &out), nil)
		return out
	}
	for _, id := range []string{titles.TorrentID(pack), titles.NameID([]string{"Farma 1-3"}, 2008)} {
		x := start(t, &fakenet.World{About: about, Holds: files, Shared: map[string]bool{pack.Hash: true}, Torrents: []torrent.Result{pack, {Hash: testkit.Hash("b"), Name: "Farma 1-3 (2008-2012)(CZ)[720p]", Category: "Filmy"}}})
		token := x.profile(func(s *settings.Settings) { s.MaxResults = 1 }) // the limit counts torrents, not films
		list := open(x, token, id)
		testkit.Want(t, len(list), 3)
		for i, want := range []string{"Farma 1 (2008)", "Farma 2 (2010)", "Farma 3 (2012)"} {
			testkit.Want(t, strings.Contains(list[i].Title, want) && strings.Contains(list[i].Title, "1.6 GB"), true)
			testkit.Want(t, x.open(list[i].URL), "302 https://cdn.test/"+[]string{"1", "2", "0"}[i])
		}
		testkit.Want(t, x.called("details"), 1)
		open(x, token, id)
		testkit.Want(t, x.called("details"), 1) // the page is remembered
	}

	// Without the page the pack stays as it was.
	x := start(t, &fakenet.World{About: "<html></html>", Holds: files, Shared: map[string]bool{pack.Hash: true}})
	list := open(x, x.profile(nil), titles.TorrentID(pack))
	testkit.Want(t, len(list), 1)
	testkit.Want(t, strings.HasPrefix(x.open(list[0].URL), "302 https://cdn.test/"), true)

	// P2P takes the files from the .torrent file, a guest cannot have it.
	file := testkit.File("Farma", "SECRET", files...)
	parsed, _ := torrent.ParseTorrent(file)
	pack.Hash = parsed.Hash
	for _, guest := range []bool{false, true} {
		x := start(t, &fakenet.World{About: about, File: file})
		list := open(x, x.profile(func(s *settings.Settings) {
			s.Service, s.TorBox = "p2p", ""
			if guest {
				s.Account = sktorrent.Account{}
			}
		}), titles.TorrentID(pack))
		testkit.Want(t, x.called("details"), 0)
		if guest {
			testkit.Want(t, []any{len(list), list[0].FileIdx == nil}, "[1 true]")
			continue
		}
		testkit.Want(t, []any{len(list), *list[0].FileIdx, *list[1].FileIdx, *list[2].FileIdx}, "[3 1 2 0]")
	}
}

// Two films that only the years give away, and settings that hide everything.
func TestTwoFilmsAndHiddenBySettings(t *testing.T) {
	one, two := "Dedictvi aneb A", "Dedictvi aneb B"
	files := []string{two + " (2014).mkv", one + " (1992).mkv"}
	single := torrent.Result{Hash: testkit.Hash("c"), Name: one + " / " + two + " (1992)(CZ)", Category: "Filmy", Seeds: 7}
	open := func(change func(*settings.Settings), more ...torrent.Result) (tester, []any) {
		name := one + " / " + two + " (1992/2014)(CZ)[1080p]"
		x := start(t, &fakenet.World{About: fakenet.PageOf(name, files...), Holds: files, Shared: map[string]bool{}, Torrents: append([]torrent.Result{{Hash: testkit.Hash("a"), Name: name, Category: "Filmy", Seeds: 7}}, more...)})
		return x, x.json("/u/" + x.profile(change) + "/stream/movie/" + url.PathEscape(titles.NameID([]string{one, two}, 1992)) + ".json")["streams"].([]any)
	}
	x, list := open(nil)
	testkit.Want(t, len(list), 2)
	testkit.Want(t, strings.Contains(each(list, "title")[1].(string), two+" (2014)"), true)
	x.w.Shared[testkit.Hash("a")] = true
	testkit.Want(t, x.open(each(list, "url")[1].(string)), "302 https://cdn.test/0")
	_, list = open(nil, single) // the entry has the film alone too, so it is not a pack
	testkit.Want(t, len(list), 2)
	testkit.Want(t, strings.Contains(fmt.Sprint(each(list, "url")), "&f="), false)

	_, list = open(func(s *settings.Settings) { s.MinSeeds = 10 })
	testkit.Want(t, each(list, "title"), "[Všetko, čo sa našlo, skryli tvoje nastavenia:\nNajmenej seederov 10: 1]")
	_, list = open(func(s *settings.Settings) { s.MinSeeds, s.Page, s.Res = 10, "en", []string{"720p"} })
	testkit.Want(t, each(list, "title"), "[Your settings hid everything that was found:\nResolution: 1]")

	// The largest size is for one film. The fake torrents have 2 GB.
	for name, n := range map[string]int{"Farma 1-3": 1, "Farma 1-2": 0} {
		x := start(t, &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: name + " (2008-2012)(SK)", Category: "Filmy"}}})
		x.json("/u/" + x.profile(func(s *settings.Settings) { s.MaxSize = .8 }) + "/stream/movie/" + url.PathEscape(titles.NameID([]string{name}, 2008)) + ".json")
		testkit.Want(t, x.journal()[0].Shown, n)
	}
}

func TestLongShowIsAskedExactly(t *testing.T) {
	w := &fakenet.World{}
	for i := 70; i > 0; i-- {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", i), Name: fmt.Sprintf("Farma S18E%02d", i), Seeds: 1})
	}
	x := start(t, w)
	token := x.profile(nil)
	testkit.Want(t, len(x.streams(token, "tt1:18:1")), 1)
	testkit.Want(t, fmt.Sprint(text.Filter(w.Calls, func(c string) bool { return strings.HasPrefix(c, "search") })), "[search Farma #0 search Farma S18E01 #0]")
	testkit.Want(t, len(x.streams(token, "tt1:18:2")), 1)
	testkit.Want(t, x.called("search"), 3) // next time only the exact search
}

func TestLimitIsRespectedAndTold(t *testing.T) {
	x := start(t, &fakenet.World{Limited: true})
	token := x.profile(nil)
	for range 3 {
		list := x.streams(token, "tt1:18:1")
		testkit.Want(t, len(list), 1)
		testkit.Want(t, strings.Contains(list[0].Title, "SKTorrent"), true)
		testkit.Want(t, strings.HasSuffix(list[0].ExternalURL, "/configure"), true)
	}
	testkit.Want(t, x.called("search"), 1) // nothing more is sent during the pause
	testkit.Want(t, x.called("csfd"), 1)   // and a robot check is left alone
}

func TestNextEpisode(t *testing.T) {
	x := start(t, &fakenet.World{Shared: map[string]bool{testkit.Hash("a"): true}, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E02", Seeds: 9}, {Hash: testkit.Hash("b"), Name: "Farma S19E01 [1080p]"}, {Hash: testkit.Hash("c"), Name: "Farma S19E01 [720p]", Seeds: 4}}})
	token := x.profile(func(s *settings.Settings) { s.NextEpisode = true })
	x.open(x.streams(token, "tt1:18:2")[0].URL)
	for range 200 {
		if x.called("add magnet") == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	x.w.Lock()
	defer x.w.Unlock()
	testkit.Want(t, x.w.Mine[len(x.w.Mine)-1]["hash"], testkit.Hash("c")) // season 18 has 2 episodes; b has nobody to download from
}

func TestSettings(t *testing.T) {
	x := start(t, &fakenet.World{})
	code, out := x.send(`{"options":{"maxResults":3},"torbox":"bad"}`)
	testkit.Want(t, fmt.Sprint(code, out), "422 map[error:torbox]")
	code, out = x.send(`{"options":{},"user":"me","password":"wrong"}`)
	testkit.Want(t, fmt.Sprint(code, out), "422 map[error:login]")
	code, out = x.send(`{"options":{"maxResults":3,"exclude":["CAM","CAM",""],"sort":["size","nonsense"]},"torbox":"good","user":"me","password":"right"}`)
	testkit.Want(t, code, 200)
	token := out["token"].(string)
	testkit.Want(t, out["torbox"], true)
	testkit.Want(t, out["account"], "me")

	// The page never gets the key or the login back.
	res, _ := http.Get(x.url + "/api/settings/" + token)
	b, _ := io.ReadAll(res.Body)
	testkit.Want(t, strings.Contains(string(b), "good") || strings.Contains(string(b), "hash"), false)

	// A later change keeps both, under the same link.
	code, out = x.send(`{"token":"` + token + `","options":{"maxResults":7}}`)
	testkit.Want(t, []any{code, out["token"] == token, out["torbox"], out["account"]}, "[200 true true me]")
	set, _ := x.app.store.Get(token)
	testkit.Want(t, []any{set.TorBox, set.Account.UID, set.MaxResults, set.Anonymous}, "[good 7 7 false]")

	info, err := os.Stat(x.dir + "/settings.json")
	testkit.Want(t, err, nil)
	testkit.Want(t, info.Mode().Perm(), os.FileMode(0o600))
	again, err := settings.Open(x.dir)
	testkit.Want(t, err, nil)
	_, kept := again.Get(token)
	testkit.Want(t, kept, true)

	testkit.Want(t, x.open(x.url+"/u/"+testkit.Hash("a")[:32]+"/manifest.json"), "404 ")
	testkit.Want(t, x.open(x.url+"/u/"+token+"/manifest.json"), "200 ")
	testkit.Want(t, x.open(x.url+"/u/"+token+"/configure"), "200 ")
	res, _ = http.Post(x.url+"/api/settings", "text/plain", strings.NewReader(`{}`))
	testkit.Want(t, res.StatusCode, 415)
}
