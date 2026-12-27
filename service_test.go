package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// fakeRD answers like Real-Debrid's API.
type fakeRD struct {
	list   []*rdTorrent
	has    bool // Real-Debrid already has the torrent
	refuse bool
	paths  []string
}

func (d *fakeRD) answer(res *httptest.ResponseRecorder, r *http.Request, path, body string, note func(string, ...any)) {
	fail := func(status, code int, text string) {
		res.WriteHeader(status)
		fmt.Fprintf(res, `{"error":%q,"error_code":%d}`, text, code)
	}
	if r.Header.Get("Authorization") != "Bearer rdgood" {
		fail(401, 8, "bad_token")
		return
	}
	last := path[strings.LastIndex(path, "/")+1:]
	find := func() *rdTorrent {
		for _, t := range d.list {
			if t.ID == last {
				return t
			}
		}
		return nil
	}
	add := func(hash, status string) {
		t := &rdTorrent{ID: fmt.Sprint("N", len(d.list)), Hash: hash, Status: status, Filename: "Farma"}
		for i, p := range d.paths {
			t.Files = append(t.Files, struct {
				ID       int
				Path     string
				Bytes    int64
				Selected int
			}{i + 1, p, 100, 0})
		}
		d.list = append(d.list, t)
		res.WriteHeader(201)
		fmt.Fprintf(res, `{"id":%q,"uri":"x"}`, t.ID)
	}
	form, _ := url.ParseQuery(body)
	switch {
	case path == "user":
		fmt.Fprint(res, `{"id":1}`)
	case path == "torrents":
		if len(d.list) == 0 {
			res.WriteHeader(204)
			return
		}
		json.NewEncoder(res).Encode(d.list)
	case d.refuse && strings.HasPrefix(path, "torrents/add"):
		fail(451, 35, "infringing_file")
	case path == "torrents/addTorrent":
		t, _ := parseTorrent([]byte(body))
		note("rd file %s %v", r.Method, t.Trackers)
		add(t.Hash, "waiting_files_selection")
	case path == "torrents/addMagnet":
		note("rd magnet")
		add(strings.TrimPrefix(form.Get("magnet"), "magnet:?xt=urn:btih:"), "magnet_conversion")
	case strings.HasPrefix(path, "torrents/delete/"):
		note("rd delete %s", last)
		res.WriteHeader(204)
	case strings.HasPrefix(path, "torrents/info/"):
		t := find()
		json.NewEncoder(res).Encode(t)
		if t.Status == "magnet_conversion" { // the next question finds it further
			t.Status = "waiting_files_selection"
		}
	case strings.HasPrefix(path, "torrents/selectFiles/"):
		t := find()
		note("rd select %s", form.Get("files"))
		t.Status = "downloading"
		if d.has {
			t.Status, t.Progress = "downloaded", 100
		}
		for i := range t.Files {
			if contains(strings.Split(form.Get("files"), ","), fmt.Sprint(t.Files[i].ID)) {
				t.Files[i].Selected = 1
				if d.has {
					t.Links = append(t.Links, "https://real-debrid.com/d/"+fmt.Sprint(t.Files[i].ID))
				}
			}
		}
		res.WriteHeader(204)
	case path == "unrestrict/link":
		note("rd link %s", form.Get("link"))
		fmt.Fprintf(res, `{"download":"https://cdn.test/rd%s"}`, form.Get("link")[strings.LastIndex(form.Get("link"), "/")+1:])
	default:
		fail(404, 7, "unknown_ressource")
	}
}

func onRD(s *Settings) {
	s.Service, s.RealDebrid, s.TorBox, s.Anonymous = "realdebrid", "rdgood", "", true
}

func TestRealDebridPlays(t *testing.T) {
	file := makeTorrent("Farma", "SECRET", "Farma.S18E01.mkv", "Farma.S18E02.mkv")
	parsed, _ := parseTorrent(file)
	rd := &fakeRD{has: true, paths: []string{"/Farma/info.txt", "/Farma/Farma.S18E01.mkv", "/Farma/Farma.S18E02.mkv"}}
	x := start(t, &world{rd: rd, file: file, torrents: []Result{{Hash: parsed.Hash, Name: "Farma S18 komplet", Seeds: 9}, {Hash: hash("b"), Name: "Farma S18 komplet WEBRip", Seeds: 99}}})
	token := x.profile(onRD)
	list := x.streams(token, "tt1:18:2")
	want(t, []any{len(list), strings.Contains(list[0].Name, "⏳"), strings.Contains(list[1].Name, "❌")}, "[2 true true]") // what it mostly refuses is last
	want(t, x.open(list[0].URL), "302 https://cdn.test/rd3")
	want(t, x.called("rd select 2,3"), 1) // only videos
	want(t, x.called("rd file PUT"), 1)
	want(t, strings.Contains(x.w.bodies, "SECRET"), false)
	// It is in the user's list now: ready, and another episode costs no new torrent.
	list = x.streams(token, "tt1:18:1")
	want(t, strings.Contains(list[0].Name, "⚡"), true)
	want(t, x.open(list[0].URL), "302 https://cdn.test/rd2")
	want(t, len(rd.list), 1)
	// Only another episode was downloaded before: the torrent is added again.
	rd.list[0].Files[2].Selected, rd.list[0].Links = 0, rd.list[0].Links[:1]
	x.app.clicks = newCache[string](10)
	want(t, x.open(x.streams(token, "tt1:18:2")[0].URL), "302 https://cdn.test/rd3")
	want(t, len(rd.list), 2)
	want(t, x.called("TorBox")+x.called("add magnet"), 0)
}

func TestRealDebridNotReady(t *testing.T) {
	rd := &fakeRD{paths: []string{"/Farma.S18E01.mkv"}, list: []*rdTorrent{{ID: "bad", Hash: hash("a"), Status: "dead"}}}
	x := start(t, &world{rd: rd, torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01", Seeds: 9}}})
	at := x.streams(x.profile(onRD), "tt1:18:1")[0].URL
	want(t, x.open(at), "302 /web/video/nove.mp4")
	want(t, []int{x.called("rd magnet"), x.called("rd select 1")}, "[1 1]") // no .torrent from SKTorrent, so by the ID
	rd.list[1].Progress, rd.list[1].Bytes, rd.list[1].Speed = 50, 1e9, 1e6
	x.app.clicks = newCache[string](10)
	want(t, x.open(at), "302 /web/video/10.mp4") // 500 s left
	want(t, x.called("rd magnet"), 1)
	state, queued, err := x.app.realdebrid.state(t.Context(), "rdgood", hash("a"))
	want(t, []any{state.Progress, queued, err}, "[0.5 false <nil>]")
}

func TestRealDebridRefuses(t *testing.T) {
	x := start(t, &world{rd: &fakeRD{refuse: true}, torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01", Seeds: 9}}})
	want(t, x.open(x.streams(x.profile(onRD), "tt1:18:1")[0].URL), "502 ")
	want(t, x.journal()[0].Why, "refused")
}

func TestRealDebridNextEpisode(t *testing.T) {
	rd := &fakeRD{paths: []string{"/Farma.S18E02.mkv"}}
	x := start(t, &world{rd: rd, torrents: []Result{{Hash: hash("a"), Name: "Farma S18E02", Seeds: 9}, {Hash: hash("b"), Name: "Farma S18E02 WEBRip", Seeds: 99}}})
	token := x.profile(func(s *Settings) { onRD(s); s.NextEpisode = true })
	set, _ := x.app.store.get(token)
	x.app.prepareNext(t.Context(), token, set, Request{ID: "tt1", Series: true, Season: 18, Episode: 1})
	want(t, []any{len(rd.list), rd.list[0].Hash, rd.list[0].Status}, "[1 "+hash("a")+" downloading]")
}

func TestServiceKeys(t *testing.T) {
	x := start(t, &world{rd: &fakeRD{}})
	status, out := x.send(`{"realdebrid":"wrong","options":{"service":"realdebrid"}}`)
	want(t, []any{status, out["error"]}, "[422 realdebrid]")
	status, out = x.send(`{"realdebrid":"rdgood","options":{"service":"realdebrid"}}`)
	want(t, []any{status, out["realdebrid"], out["torbox"]}, "[200 true false]")
	b, _ := json.Marshal(out)
	want(t, strings.Contains(string(b), "rdgood"), false)
	// The key is missing for the chosen service
	list := x.streams(x.profile(func(s *Settings) { s.Service = "realdebrid" }), "tt1:18:1")
	want(t, strings.Contains(list[0].Title, "Real-Debrid"), true)
}

func (t tester) raw(token, id string) string {
	t.Helper()
	res, err := http.Get(t.url + "/u/" + token + "/stream/series/" + id + ".json")
	want(t.T, err, nil)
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
	noLimits = true // the pace for files has its own test
	defer func() { noLimits = false }()
	file := makeTorrent("Farma", "SECRET", "Farma.S18E02.mkv", "Farma.S18E01.mkv")
	parsed, _ := parseTorrent(file)
	w := &world{file: file, torrents: []Result{{Hash: hash("a"), Name: "Farma S18E02", Seeds: 9}, {Hash: parsed.Hash, Name: "Farma S18 komplet", Seeds: 5}, {Hash: hash("c"), Name: "Farma S18 pack", Seeds: 3}}}
	x := start(t, w)
	p2p := func(change func(*Settings)) string {
		return x.profile(func(s *Settings) { s.Service, s.TorBox, s.ReadyOnly = "p2p", "", true; change(s) })
	}
	token := p2p(func(*Settings) {})
	list := x.streams(token, "tt1:18:2")
	want(t, len(list), 2) // the file of the third torrent did not come, it could play another episode
	want(t, []any{list[0].InfoHash, list[0].FileIdx == nil, list[0].URL, list[0].Sources}, "["+hash("a")+" true  []]")
	want(t, []any{list[1].InfoHash, *list[1].FileIdx}, "["+parsed.Hash+" 0]")
	want(t, strings.Contains(x.raw(token, "tt1:18:2"), `"fileIdx":0`), true) // 0 must not be left out
	want(t, x.app.journal.list[0].Steps[len(x.app.journal.list[0].Steps)-1].What, "files")
	want(t, x.called("add")+x.called("link"), 0)

	// Tracker addresses: with the code only when the user wants it
	want(t, strings.Contains(x.raw(p2p(func(s *Settings) { s.Trackers, s.Anonymous = true, true }), "tt1:18:2"), "SECRET"), false)
	raw := x.raw(p2p(func(s *Settings) { s.Trackers, s.Anonymous = true, false }), "tt1:18:2")
	want(t, strings.Contains(raw, "SECRET") && strings.Contains(raw, "dht:"+parsed.Hash), true)

	// A guest gets no .torrent files
	list = x.streams(p2p(func(s *Settings) { s.Account = Account{} }), "tt1:18:2")
	want(t, len(list), 1)
	w.torrents = w.torrents[1:]
	x.app.skt.pages = newCache[page](10)
	list = x.streams(p2p(func(s *Settings) { s.Account = Account{} }), "tt1:18:2")
	want(t, []any{len(list), strings.Contains(list[0].Title, "SKTorrent"), x.journal()[0].Why}, "[1 true files]")
}

func TestP2PManifest(t *testing.T) {
	x := start(t, &world{})
	for _, service := range allServices {
		res, err := http.Get(x.url + "/u/" + x.profile(func(s *Settings) { s.Service = service }) + "/manifest.json")
		want(t, err, nil)
		var m struct{ BehaviorHints map[string]bool }
		json.NewDecoder(res.Body).Decode(&m)
		res.Body.Close()
		want(t, m.BehaviorHints["p2p"], service == "p2p")
	}
}

func TestOldLinkService(t *testing.T) {
	read := func(v map[string]any) string {
		s, _ := readOldLink(oldLink(v))
		return fmt.Sprint(s.Service, " ", s.RealDebrid, " ", s.Trackers, " ", s.Anonymous)
	}
	want(t, read(map[string]any{"debridProvider": "realdebrid", "realdebrid": "r", "torbox": "k"}), "realdebrid r true true")
	want(t, read(map[string]any{"realdebrid": "r"}), "realdebrid r true true")
	want(t, read(map[string]any{"torbox": "k"}), "torbox  true true")
	want(t, read(map[string]any{"debridProvider": "p2p"}), "p2p  false true")
	want(t, read(map[string]any{"debridProvider": "p2p", "p2pTrackery": true}), "p2p  true false")
	want(t, read(map[string]any{"debridProvider": "p2p", "p2pTrackery": true, "p2pKod": false}), "p2p  true true")
}

// The packs of a long show are its oldest torrents, two pages behind the newest.
func TestPackOnTheLastPage(t *testing.T) {
	w := &world{wiki: `{"labels":{"cs":{"value":"Farma"}},"claims":{"P2529":[{"mainsnak":{"datavalue":{"value":"77"}}}]}}`}
	for i := range 60 {
		w.torrents = append(w.torrents, Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Farma S19E%02d", i+1), Seeds: 1})
	}
	w.torrents = append(w.torrents, Result{Hash: hash("b"), Name: "Farma 1-18. serie", Seeds: 1})
	x := start(t, w)
	list := x.streams(x.profile(nil), "tt1:18:2")
	want(t, len(list), 1)
	want(t, x.called("csfd.cz/film/77"), 3)
}
