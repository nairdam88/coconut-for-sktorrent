package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

func onRD(s *settings.Settings) {
	s.Service, s.RealDebrid, s.TorBox, s.Anonymous = "realdebrid", "rdgood", "", true
}

func TestRealDebridPlays(t *testing.T) {
	file := testkit.File("Farma", "SECRET", "Farma.S18E01.mkv", "Farma.S18E02.mkv")
	parsed, _ := torrent.ParseTorrent(file)
	rd := &fakenet.RealDebrid{Has: true, Paths: []string{"/Farma/info.txt", "/Farma/Farma.S18E01.mkv", "/Farma/Farma.S18E02.mkv"}}
	x := start(t, &fakenet.World{RD: rd, File: file, Torrents: []torrent.Result{{Hash: parsed.Hash, Name: "Farma S18 komplet", Seeds: 9}, {Hash: testkit.Hash("b"), Name: "Farma S18 komplet WEBRip", Seeds: 99}}})
	token := x.profile(onRD)
	list := x.streams(token, "tt1:18:2")
	testkit.Want(t, []any{len(list), strings.Contains(list[0].Name, "⏳"), strings.Contains(list[1].Name, "❌")}, "[2 true true]") // what it mostly refuses is last
	testkit.Want(t, x.open(list[0].URL), "302 https://cdn.test/rd3")
	testkit.Want(t, x.called("rd select 2,3"), 1) // only videos
	testkit.Want(t, x.called("rd file PUT"), 1)
	testkit.Want(t, strings.Contains(x.w.Bodies, "SECRET"), false)
	// It is in the user's list now: ready, and another episode costs no new torrent.
	list = x.streams(token, "tt1:18:1")
	testkit.Want(t, strings.Contains(list[0].Name, "⚡"), true)
	testkit.Want(t, x.open(list[0].URL), "302 https://cdn.test/rd2")
	testkit.Want(t, len(rd.List), 1)
	// Only another episode was downloaded before: the torrent is added again.
	rd.List[0].Files[2].Selected, rd.List[0].Links = 0, rd.List[0].Links[:1]
	x.app.clicks = fetch.NewCache[string](10)
	testkit.Want(t, x.open(x.streams(token, "tt1:18:2")[0].URL), "302 https://cdn.test/rd3")
	testkit.Want(t, len(rd.List), 2)
	testkit.Want(t, x.called("TorBox")+x.called("add magnet"), 0)
}

func TestRealDebridNotReady(t *testing.T) {
	rd := &fakenet.RealDebrid{Paths: []string{"/Farma.S18E01.mkv"}, List: []*fakenet.RDItem{{ID: "bad", Hash: testkit.Hash("a"), Status: "dead"}}}
	x := start(t, &fakenet.World{RD: rd, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01", Seeds: 9}}})
	at := x.streams(x.profile(onRD), "tt1:18:1")[0].URL
	testkit.Want(t, x.open(at), "302 /web/video/nove.mp4")
	testkit.Want(t, []int{x.called("rd magnet"), x.called("rd select 1")}, "[1 1]") // no .torrent from SKTorrent, so by the ID
	rd.List[1].Progress, rd.List[1].Bytes, rd.List[1].Speed = 50, 1e9, 1e6
	x.app.clicks = fetch.NewCache[string](10)
	testkit.Want(t, x.open(at), "302 /web/video/10.mp4") // 500 s left
	testkit.Want(t, x.called("rd magnet"), 1)
	state, queued, err := x.app.realdebrid.State(t.Context(), "rdgood", testkit.Hash("a"))
	testkit.Want(t, []any{state.Progress, queued, err}, "[0.5 false <nil>]")
}

func TestRealDebridRefuses(t *testing.T) {
	x := start(t, &fakenet.World{RD: &fakenet.RealDebrid{Refuse: true}, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01", Seeds: 9}}})
	testkit.Want(t, x.open(x.streams(x.profile(onRD), "tt1:18:1")[0].URL), "502 ")
	testkit.Want(t, x.journal()[0].Why, "refused")
}

func TestRealDebridNextEpisode(t *testing.T) {
	rd := &fakenet.RealDebrid{Paths: []string{"/Farma.S18E02.mkv"}}
	x := start(t, &fakenet.World{RD: rd, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E02", Seeds: 9}, {Hash: testkit.Hash("b"), Name: "Farma S18E02 WEBRip", Seeds: 99}}})
	token := x.profile(func(s *settings.Settings) { onRD(s); s.NextEpisode = true })
	set, _ := x.app.store.Get(token)
	x.app.prepareNext(t.Context(), token, set, titles.Request{ID: "tt1", Series: true, Season: 18, Episode: 1})
	testkit.Want(t, []any{len(rd.List), rd.List[0].Hash, rd.List[0].Status}, "[1 "+testkit.Hash("a")+" downloading]")
}

func TestServiceKeys(t *testing.T) {
	x := start(t, &fakenet.World{RD: &fakenet.RealDebrid{}})
	status, out := x.send(`{"realdebrid":"wrong","options":{"service":"realdebrid"}}`)
	testkit.Want(t, []any{status, out["error"]}, "[422 realdebrid]")
	status, out = x.send(`{"realdebrid":"rdgood","options":{"service":"realdebrid"}}`)
	testkit.Want(t, []any{status, out["realdebrid"], out["torbox"]}, "[200 true false]")
	b, _ := json.Marshal(out)
	testkit.Want(t, strings.Contains(string(b), "rdgood"), false)
	// The key is missing for the chosen service
	list := x.streams(x.profile(func(s *settings.Settings) { s.Service = "realdebrid" }), "tt1:18:1")
	testkit.Want(t, strings.Contains(list[0].Title, "Real-Debrid"), true)
}

func (t tester) raw(token, id string) string {
	t.Helper()
	res, err := http.Get(t.url + "/u/" + token + "/stream/series/" + id + ".json")
	testkit.Want(t.T, err, nil)
	defer res.Body.Close()
	var out struct{ Streams []json.RawMessage }
	json.NewDecoder(res.Body).Decode(&out)
	parts := []string{}
	for _, s := range out.Streams {
		parts = append(parts, string(s))
	}
	return strings.Join(parts, "\n")
}

func TestP2P(t *testing.T) {
	file := testkit.File("Farma", "SECRET", "Farma.S18E02.mkv", "Farma.S18E01.mkv")
	parsed, _ := torrent.ParseTorrent(file)
	w := &fakenet.World{File: file, Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E02", Seeds: 9}, {Hash: parsed.Hash, Name: "Farma S18 komplet", Seeds: 5}, {Hash: testkit.Hash("c"), Name: "Farma S18 pack", Seeds: 3}}}
	x := start(t, w)
	p2p := func(change func(*settings.Settings)) string {
		return x.profile(func(s *settings.Settings) { s.Service, s.TorBox, s.ReadyOnly = "p2p", "", true; change(s) })
	}
	x.app.skt.Limits(sktorrent.Account{UID: "7", Pass: "hash", Name: "me"}).Files.Gap = 0 // the pace for files has its own test
	token := p2p(func(*settings.Settings) {})
	list := x.streams(token, "tt1:18:2")
	testkit.Want(t, len(list), 2) // the file of the third torrent did not come, it could play another episode
	testkit.Want(t, []any{list[0].InfoHash, list[0].FileIdx == nil, list[0].URL, list[0].Sources}, "["+testkit.Hash("a")+" true  []]")
	testkit.Want(t, []any{list[1].InfoHash, *list[1].FileIdx}, "["+parsed.Hash+" 0]")
	testkit.Want(t, strings.Contains(x.raw(token, "tt1:18:2"), `"fileIdx":0`), true) // 0 must not be left out
	steps := x.journal()[0].Steps
	testkit.Want(t, steps[len(steps)-1].What, "files")
	testkit.Want(t, x.called("add")+x.called("link"), 0)

	// Tracker addresses: with the code only when the user wants it
	testkit.Want(t, strings.Contains(x.raw(p2p(func(s *settings.Settings) { s.Trackers, s.Anonymous = true, true }), "tt1:18:2"), "SECRET"), false)
	raw := x.raw(p2p(func(s *settings.Settings) { s.Trackers, s.Anonymous = true, false }), "tt1:18:2")
	testkit.Want(t, strings.Contains(raw, "SECRET") && strings.Contains(raw, "dht:"+parsed.Hash), true)

	// A guest gets no .torrent files
	list = x.streams(p2p(func(s *settings.Settings) { s.Account = sktorrent.Account{} }), "tt1:18:2")
	testkit.Want(t, len(list), 1)
	w.Torrents = w.Torrents[1:]
	x = start(t, w)
	list = x.streams(p2p(func(s *settings.Settings) { s.Account = sktorrent.Account{} }), "tt1:18:2")
	testkit.Want(t, []any{len(list), strings.Contains(list[0].Title, "SKTorrent"), x.journal()[0].Why}, "[1 true files]")
}

func TestP2PManifest(t *testing.T) {
	x := start(t, &fakenet.World{})
	for _, service := range settings.AllServices {
		res, err := http.Get(x.url + "/u/" + x.profile(func(s *settings.Settings) { s.Service = service }) + "/manifest.json")
		testkit.Want(t, err, nil)
		var m struct{ BehaviorHints map[string]bool }
		json.NewDecoder(res.Body).Decode(&m)
		res.Body.Close()
		testkit.Want(t, m.BehaviorHints["p2p"], service == "p2p")
	}
}

// The packs of a long show are its oldest torrents, two pages behind the newest.
func TestPackOnTheLastPage(t *testing.T) {
	w := &fakenet.World{Wiki: `{"labels":{"cs":{"value":"Farma"}},"claims":{"P2529":[{"mainsnak":{"datavalue":{"value":"77"}}}]}}`}
	for i := range 60 {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Farma S19E%02d", i+1), Seeds: 1})
	}
	w.Torrents = append(w.Torrents, torrent.Result{Hash: testkit.Hash("b"), Name: "Farma 1-18. serie", Seeds: 1})
	x := start(t, w)
	list := x.streams(x.profile(nil), "tt1:18:2")
	testkit.Want(t, len(list), 1)
	testkit.Want(t, x.called("csfd.cz/film/77"), 3)
}

func TestWikidataOutageIsShown(t *testing.T) {
	x := start(t, &fakenet.World{WikiDown: true})
	_, out := x.send(`{"torbox":"good"}`)
	list := x.streams(out["token"].(string), "tt1:18:1")
	testkit.Want(t, []any{len(list), strings.Contains(list[0].Title, "názvami")}, "[1 true]")
	e := x.journal()[0]
	testkit.Want(t, []any{e.Why, e.Steps[1].What, e.Steps[1].Error}, "[names wikidata limited]")
}
