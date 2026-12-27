package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTitleKeys(t *testing.T) {
	w := &world{}
	x := newTitles(newWeb(w))
	got, err := x.of(t.Context(), Request{ID: "tt5", Series: true, Keys: titleKeys{"tmgood", "tvgood"}})
	want(t, []any{got.Names, err, len(got.Trouble)}, "[[Farma Farm Farma roku Gazdovstvo] <nil> 0]")
	// A title known only by its TMDB number: the key gives the IMDb number and the episodes.
	d, err := x.keyed.tmdb(t.Context(), "tmgood", "tmdb:9", true)
	want(t, []any{d.imdb, d.year, d.counts, err}, "[tt77 2008 map[1:10 2:7] <nil>]")
	_, err = x.of(t.Context(), Request{ID: "tmdb:9", Series: true})
	want(t, err != nil, true)
	got, err = x.of(t.Context(), Request{ID: "tmdb:9", Series: true, Keys: titleKeys{TMDB: "tmgood"}})
	want(t, []any{got.Names[0], err}, "[Farma <nil>]")
	// A key that stopped working is shown on the debug page, the rest still works.
	got, err = x.of(t.Context(), Request{ID: "tt6", Series: true, Keys: titleKeys{"bad", "bad"}})
	want(t, []any{got.Names, err, got.Trouble}, `[[Farma] <nil> [tmdb: HTTP 401 tvdb: HTTP 401]]`)
	n := len(w.calls)
	x.of(t.Context(), Request{ID: "tt7", Series: true})
	want(t, strings.Contains(fmt.Sprint(w.calls[n:]), "tmdb") || strings.Contains(fmt.Sprint(w.calls[n:]), "tvdb"), false)
}

func TestTitleKeysAreChecked(t *testing.T) {
	x := start(t, &world{})
	for body, answer := range map[string]string{`{"tmdb":"bad"}`: "422 tmdb", `{"tvdb":"bad"}`: "422 tvdb"} {
		status, out := x.send(body)
		want(t, fmt.Sprint(status, " ", out["error"]), answer)
	}
	status, out := x.send(`{"tmdb":"tmgood","tvdb":"tvgood"}`)
	want(t, []any{status, out["tmdb"], out["tvdb"]}, "[200 true true]")
	token := out["token"].(string)
	_, out = x.send(`{"token":"` + token + `","tmdb":""}`)
	want(t, []any{out["tmdb"], out["tvdb"]}, "[false true]")
}

func TestShownDetails(t *testing.T) {
	x := start(t, &world{torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01 (SK)[1080p][HEVC]", Seeds: 9}}})
	look := func(change func(*Settings), id string) string {
		s := x.streams(x.profile(change), id)[0]
		return s.Name + "\n" + s.Title
	}
	with := func(show ...string) string {
		return look(func(s *Settings) { s.Options.Show = show; s.Options = s.Options.clean() }, "tt1:18:1")
	}
	top, end := "Coconut%s\nFarma (2008)\n📺 Séria 18 • Epizóda 1\n", "\n🗂️ Torrent: Farma S18E01 (SK)[1080p][HEVC]"
	want(t, with(allShow...), "[TB ⏳] "+fmt.Sprintf(top, "\n1080p")+"🔊 🇸🇰   |   🎥 1080p • HEVC\n💿 2.0 GB   |   👥 Seederi: 9"+end)
	want(t, with("size", "lang"), "[TB ⏳] "+fmt.Sprintf(top, "")+"🔊 🇸🇰\n💿 2.0 GB"+end)
	want(t, with("quality"), "[TB ⏳] "+fmt.Sprintf(top, "\n1080p")+"🎥 1080p • HEVC"+end)
	want(t, strings.Contains(look(func(s *Settings) { s.Page = "en" }, "tt1:18:1"), "📺 Season 18 • Episode 1"), true)
}

// At the first look it must be clear what plays now.
func TestMarks(t *testing.T) {
	for want_, c := range map[string]struct {
		service        string
		ready, refused bool
	}{"[TB ⚡]": {"torbox", true, false}, "[TB ⏳]": {"torbox", false, false}, "[RD ⚡]": {"realdebrid", true, false}, "[RD ❌]": {"realdebrid", false, true}, "[RD ⏳]": {"realdebrid", false, false}, "[P2P]": {"p2p", false, false}} {
		name, _ := offer{ready: c.ready, refused: c.refused}.written(Options{Service: c.service}, Request{}, Title{Names: []string{"X"}})
		want(t, name, want_+" Coconut")
	}
	_, about := offer{Result: Result{Name: "Farma S18 (SK/CZ)[2160p]", Size: 20 << 30, Seeds: 3}, size: 2 << 30, guess: true, quality: uhd4k}.written(Options{}, Request{}, Title{Names: []string{"X"}})
	want(t, about, "X\n🔊 🇸🇰 / 🇨🇿   |   🎥 4K\n💿 ~2.0 GB (🧩 20.0 GB)   |   👥 Seederi: 3\n🗂️ Torrent: Farma S18 (SK/CZ)[2160p]")
}

func TestPreview(t *testing.T) {
	w := &world{}
	x := start(t, w)
	look := func(options string) string {
		status, out := x.post("/api/preview", `{"options":`+options+`}`)
		want(t, status, 200)
		b, _ := json.Marshal(out)
		return string(b)
	}
	all := look(`{}`)
	want(t, strings.Count(all, `"name":"[TB`), len(samples)+1) // and the example for phones
	var both struct {
		Shown   []card
		Example card
	}
	json.Unmarshal([]byte(all), &both)
	want(t, slices.Contains(both.Shown, both.Example) && strings.Contains(both.Example.About, "Séria 2 • Epizóda 5"), true)
	got := look(`{"exclude":["CAM"],"maxSize":20,"maxResults":2,"show":["size"]}`)
	want(t, strings.Count(got, `"why"`), len(samples)-2)
	want(t, strings.Contains(got, `"about":"Letný film (2024)\n💿 18.0 GB\n🗂️ Torrent: Letn`), true)
	want(t, strings.Contains(got, `"text":"(CZ)[720p][CAM]","why":"words"`), true)
	want(t, strings.Count(look(`{"service":"p2p","readyOnly":true}`), `"name":"[P2P]`), len(samples)+1)
	want(t, strings.Contains(look(`{"service":"realdebrid"}`), "❌"), true)
	want(t, len(w.calls), 0) // nothing is searched
}

func TestSeenWords(t *testing.T) {
	file := filepath.Join(t.TempDir(), "words.json")
	s := newSeen(file)
	list := []Result{}
	for i := range 5 {
		list = append(list, Result{Hash: fmt.Sprint(i), Name: "Tajny film (2020)(CZ)[HEVC]"})
	}
	list[0].Name += "[CAM]"
	s.add(append(list, Result{Hash: "x", Name: "Film (2020)[Remux]"}, Result{Hash: "y", Name: "Film (2020)[Remux]"}, Result{Hash: "z", Name: "Film (2020)[Remux]"}))
	s.add(list) // the same torrents count once
	want(t, s.common(), "[HEVC Remux]")
	s.close()
	want(t, newSeen(file).common(), "[HEVC Remux]")
	want(t, strings.Contains(fmt.Sprint(newSeen(file).counts), "Tajny"), false)
}

func TestPublicServer(t *testing.T) {
	x := start(t, &world{})
	publicURL = "https://coconut.example.org"
	defer func() { publicURL = "" }()
	want(t, x.open(x.url+"/debug"), "404 ")
	r := httptest.NewRequest("GET", "http://192.168.1.5:7100/", nil)
	want(t, []any{baseURL(r), fromHome(r)}, "[https://coconut.example.org false]")
	res, _ := http.Get(x.url + "/api/info")
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	want(t, []any{out["home"], out["addresses"], out["suggested"]}, "[false [] <nil>]")
}

// The hint on the settings page: no source, so the user turns "Anonymous torrent" off and tries again.
func TestNoSourceThenWithCode(t *testing.T) {
	file := makeTorrent("Farma", "SECRET", "Farma.S18E01.mkv")
	parsed, _ := parseTorrent(file)
	old := func(minutes, seeds int) map[string]any {
		return map[string]any{"id": 3, "hash": parsed.Hash, "size": 100, "progress": 0, "seeds": seeds, "created_at": time.Now().Add(-time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339)}
	}
	for _, c := range []struct {
		anonymous      bool
		minutes, seeds int
		sent           int
	}{{false, 10, 0, 1}, {true, 10, 0, 0}, {false, 1, 0, 0}, {false, 10, 1, 0}} {
		x := start(t, &world{file: file, torrents: []Result{{Hash: parsed.Hash, Name: "Farma S18E01", Seeds: 9}}, mine: []map[string]any{old(c.minutes, c.seeds)}})
		at := x.streams(x.profile(func(s *Settings) { s.Anonymous = c.anonymous }), "tt1:18:1")[0].URL
		x.open(at)
		want(t, []any{x.called("add file"), x.called("delete 3"), strings.Contains(x.w.bodies, "SECRET")}, fmt.Sprint([]any{c.sent, c.sent, c.sent == 1}))
		if c.sent == 1 { // still nobody: it is not sent again and again
			x.w.mu.Lock()
			x.w.mine = []map[string]any{old(10, 0)}
			x.w.mu.Unlock()
			x.app.clicks = newCache[string](10)
			want(t, x.open(at), "302 /web/video/hlada.mp4")
			want(t, x.called("add file"), 1)
		}
	}
}

// Some torrents find nobody without the user's code, so leaving it out is a choice. Who chose it before keeps it.
func TestAnonymousIsOffByDefault(t *testing.T) {
	want(t, []any{defaults().Anonymous, defaults().Trackers}, "[false true]")
	x := start(t, &world{})
	set, _ := x.app.store.get(x.profile(func(s *Settings) { s.Anonymous = true }))
	want(t, set.Anonymous, true)
}

// "Hide dead torrents" was the same as at least 1 seeder. Who had it on keeps what it did.
func TestHideDeadIsOneSeeder(t *testing.T) {
	for _, c := range [][2]int{{0, 1}, {1, 1}, {5, 5}} {
		o := Options{SkipDead: true, MinSeeds: c[0]}.clean()
		want(t, []any{o.MinSeeds, o.SkipDead}, fmt.Sprint([]any{c[1], false}))
	}
	want(t, defaults().clean().MinSeeds, 0)
	want(t, []any{defaults().clean().Catalogs, Options{}.clean().Catalogs}, "[[skt_movies_new skt_series_new] []]") // older settings stay without lists
	x := start(t, &world{torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01", Seeds: 0}, {Hash: hash("b"), Name: "Farma S18E01 HD", Seeds: 1}}})
	want(t, len(x.streams(x.profile(func(s *Settings) { s.Options = Options{SkipDead: true}.clean() }), "tt1:18:1")), 1)
	want(t, len(x.streams(x.profile(nil), "tt1:18:1")), 2)
}

// The page makes an https name from an IP address by itself. A stranger does not learn anything about the home.
func TestInfoForOwnAddress(t *testing.T) {
	x := start(t, &world{})
	x.app.port, x.app.tls = "7100", &homeTLS{port: "7543"}
	info := func(proxied bool) string {
		r := httptest.NewRequest("GET", "http://192.168.1.10:7100/api/info", nil)
		if proxied {
			r.Header.Set("X-Forwarded-For", "1.2.3.4")
		}
		w := httptest.NewRecorder()
		x.app.info(w, r)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return fmt.Sprint(out["domain"], " ", out["https"], " ", out["http"])
	}
	want(t, info(false), "local-ip.medicmobile.org 7543 7100")
	want(t, info(true), "<nil> <nil> <nil>")
}

// Settings saved by an earlier version keep what was switched off.
func TestEarlierSettings(t *testing.T) {
	o := Options{Show: []string{"size"}, SkipDead: true}.clean()
	about := fmt.Sprint(o.Look.About)
	want(t, []any{strings.Contains(about, "size"), strings.Contains(about, "seeds"), o.MinSeeds, o.Show}, "[true false 1 []]")
}
