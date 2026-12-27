package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/settings"
	"coconut/internal/testkit"
	"coconut/internal/torrent"
)

func TestTitleKeysAreChecked(t *testing.T) {
	x := start(t, &fakenet.World{})
	for body, answer := range map[string]string{`{"tmdb":"bad"}`: "422 tmdb", `{"tvdb":"bad"}`: "422 tvdb"} {
		status, out := x.send(body)
		testkit.Want(t, fmt.Sprint(status, " ", out["error"]), answer)
	}
	status, out := x.send(`{"tmdb":"tmgood","tvdb":"tvgood"}`)
	testkit.Want(t, []any{status, out["tmdb"], out["tvdb"]}, "[200 true true]")
	token := out["token"].(string)
	_, out = x.send(`{"token":"` + token + `","tmdb":""}`)
	testkit.Want(t, []any{out["tmdb"], out["tvdb"]}, "[false true]")
}

func TestPreview(t *testing.T) {
	w := &fakenet.World{}
	x := start(t, w)
	look := func(options string) string {
		status, out := x.post("/api/preview", `{"options":`+options+`}`)
		testkit.Want(t, status, 200)
		b, _ := json.Marshal(out)
		return string(b)
	}
	all := look(`{}`)
	testkit.Want(t, strings.Count(all, `"name":"[TB`), len(samples)+1) // and the example for phones
	var both struct {
		Shown   []card
		Example card
	}
	json.Unmarshal([]byte(all), &both)
	testkit.Want(t, slices.Contains(both.Shown, both.Example) && strings.Contains(both.Example.About, "Séria 2 • Epizóda 5"), true)
	got := look(`{"exclude":["CAM"],"maxSize":20,"maxResults":2,"show":["size"]}`)
	testkit.Want(t, strings.Count(got, `"why"`), len(samples)-2)
	testkit.Want(t, strings.Contains(got, `"about":"Letný film (2024)\n💿 18.0 GB\n🗂️ Torrent: Letn`), true)
	testkit.Want(t, strings.Contains(got, `"text":"(CZ)[720p][CAM]","why":"words"`), true)
	testkit.Want(t, strings.Count(look(`{"service":"p2p","readyOnly":true}`), `"name":"[P2P]`), len(samples)+1)
	testkit.Want(t, strings.Contains(look(`{"service":"realdebrid"}`), "❌"), true)
	testkit.Want(t, len(w.Calls), 0) // nothing is searched
}

func TestSeenWords(t *testing.T) {
	file := filepath.Join(t.TempDir(), "words.json")
	s := newSeen(file)
	list := []torrent.Result{}
	for i := range 5 {
		list = append(list, torrent.Result{Hash: fmt.Sprint(i), Name: "Tajny film (2020)(CZ)[HEVC]"})
	}
	list[0].Name += "[CAM]"
	s.add(append(list, torrent.Result{Hash: "x", Name: "Film (2020)[Remux]"}, torrent.Result{Hash: "y", Name: "Film (2020)[Remux]"}, torrent.Result{Hash: "z", Name: "Film (2020)[Remux]"}))
	s.add(list) // the same torrents count once
	testkit.Want(t, s.common(), "[HEVC Remux]")
	s.close()
	testkit.Want(t, newSeen(file).common(), "[HEVC Remux]")
	testkit.Want(t, strings.Contains(fmt.Sprint(newSeen(file).counts), "Tajny"), false)
}

func TestPublicServer(t *testing.T) {
	x := start(t, &fakenet.World{})
	publicURL = "https://coconut.example.org"
	defer func() { publicURL = "" }()
	testkit.Want(t, x.open(x.url+"/debug"), "404 ")
	r := httptest.NewRequest("GET", "http://192.168.1.5:7100/", nil)
	testkit.Want(t, []any{baseURL(r), fromHome(r)}, "[https://coconut.example.org false]")
	res, _ := http.Get(x.url + "/api/info")
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	testkit.Want(t, []any{out["home"], out["addresses"], out["suggested"]}, "[false [] <nil>]")
}

// The hint on the settings page: no source, so the user turns "Anonymous torrent" off and tries again.
func TestNoSourceThenWithCode(t *testing.T) {
	file := testkit.File("Farma", "SECRET", "Farma.S18E01.mkv")
	parsed, _ := torrent.ParseTorrent(file)
	old := func(minutes, seeds int) map[string]any {
		return map[string]any{"id": 3, "hash": parsed.Hash, "size": 100, "progress": 0, "seeds": seeds, "created_at": time.Now().Add(-time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339)}
	}
	for _, c := range []struct {
		anonymous      bool
		minutes, seeds int
		sent           int
	}{{false, 10, 0, 1}, {true, 10, 0, 0}, {false, 1, 0, 0}, {false, 10, 1, 0}} {
		x := start(t, &fakenet.World{File: file, Torrents: []torrent.Result{{Hash: parsed.Hash, Name: "Farma S18E01", Seeds: 9}}, Mine: []map[string]any{old(c.minutes, c.seeds)}})
		at := x.streams(x.profile(func(s *settings.Settings) { s.Anonymous = c.anonymous }), "tt1:18:1")[0].URL
		x.open(at)
		testkit.Want(t, []any{x.called("add file"), x.called("delete 3"), strings.Contains(x.w.Bodies, "SECRET")}, fmt.Sprint([]any{c.sent, c.sent, c.sent == 1}))
		if c.sent == 1 { // still nobody: it is not sent again and again
			x.w.Lock()
			x.w.Mine = []map[string]any{old(10, 0)}
			x.w.Unlock()
			x.app.clicks = fetch.NewCache[string](10)
			testkit.Want(t, x.open(at), "302 /web/video/hlada.mp4")
			testkit.Want(t, x.called("add file"), 1)
		}
	}
}

// Some torrents find nobody without the user's code, so leaving it out is a choice. Who chose it before keeps it.
func TestAnonymousIsOffByDefault(t *testing.T) {
	testkit.Want(t, []any{settings.Defaults().Anonymous, settings.Defaults().Trackers}, "[false true]")
	x := start(t, &fakenet.World{})
	set, _ := x.app.store.Get(x.profile(func(s *settings.Settings) { s.Anonymous = true }))
	testkit.Want(t, set.Anonymous, true)
}

// "Hide dead torrents" was the same as at least 1 seeder. Who had it on keeps what it did.
func TestHideDeadIsOneSeeder(t *testing.T) {
	for _, c := range [][2]int{{0, 1}, {1, 1}, {5, 5}} {
		o := settings.Options{SkipDead: true, MinSeeds: c[0]}.Clean()
		testkit.Want(t, []any{o.MinSeeds, o.SkipDead}, fmt.Sprint([]any{c[1], false}))
	}
	testkit.Want(t, settings.Defaults().Clean().MinSeeds, 0)
	testkit.Want(t, []any{settings.Defaults().Clean().Catalogs, settings.Options{}.Clean().Catalogs}, "[[skt_movies_new skt_series_new] []]") // older settings stay without lists
	x := start(t, &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01", Seeds: 0}, {Hash: testkit.Hash("b"), Name: "Farma S18E01 HD", Seeds: 1}}})
	testkit.Want(t, len(x.streams(x.profile(func(s *settings.Settings) { s.Options = settings.Options{SkipDead: true}.Clean() }), "tt1:18:1")), 1)
	testkit.Want(t, len(x.streams(x.profile(nil), "tt1:18:1")), 2)
}

// The page makes an https name from an IP address by itself. A stranger does not learn anything about the home.
func TestInfoForOwnAddress(t *testing.T) {
	x := start(t, &fakenet.World{})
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
	testkit.Want(t, info(false), "local-ip.medicmobile.org 7543 7100")
	testkit.Want(t, info(true), "<nil> <nil> <nil>")
}

func TestImport(t *testing.T) {
	x := start(t, &fakenet.World{})
	defaults, _ := json.Marshal(settings.Defaults().Clean())
	for _, c := range []struct {
		body   string
		status int
		want   map[string]any
	}{
		{`{"options":{"service":"p2p","minSeeds":5,"exclude":["CAM"],"res":["1080p"]}}`, 200, map[string]any{"service": "p2p", "minSeeds": 5.0, "exclude": []any{"CAM"}, "res": []any{"1080p"}}},
		{`{"options":{"service":"other","sort":["nonsense"],"minSeeds":-4,"lang":null,"catalogs":null,"exclude":null,"torbox":"secret"}}`, 200, map[string]any{"service": "torbox", "sort": []any{}, "minSeeds": 0.0, "lang": []any{}, "catalogs": []any{}, "exclude": []any{}}},
		{`{"options":{"sort":"text"}}`, 400, nil},
		{`no`, 400, nil},
	} {
		status, out := x.post("/api/import", c.body)
		testkit.Want(t, status, c.status)
		if c.want == nil {
			continue
		}
		var want map[string]any
		json.Unmarshal(defaults, &want) // the rest is as usual
		for k, v := range c.want {
			want[k] = v
		}
		a, _ := json.Marshal(out["options"])
		b, _ := json.Marshal(want)
		testkit.Want(t, string(a), string(b)) // null would break the page, so the text is compared
	}
}

func TestBackupWithKeys(t *testing.T) {
	x := start(t, &fakenet.World{})
	token := x.profile(nil)
	status, keys := x.post("/api/export-keys", `{"token":"`+token+`"}`)
	testkit.Want(t, fmt.Sprint(status, keys), "200 map[account:map[name:me pass:hash uid:7] torbox:good]")
	status, _ = x.post("/api/export-keys", `{"token":"`+testkit.Hash("a")+`"}`)
	testkit.Want(t, status, 404)
	for name, value := range map[string]string{"X-Forwarded-For": "8.8.8.8", "Content-Type": "text/plain"} { // from the internet, from another website
		r, _ := http.NewRequest("POST", x.url+"/api/export-keys", strings.NewReader(`{"token":"`+token+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(name, value)
		res, err := http.DefaultClient.Do(r)
		testkit.Want(t, err, nil)
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		testkit.Want(t, []any{res.StatusCode >= 400, strings.Contains(string(b), "good")}, "[true false]")
	}

	// Another server takes them from the file.
	y := start(t, &fakenet.World{})
	status, out := y.post("/api/settings", `{"options":{},"torbox":"good","account":{"uid":"7","pass":"hash","name":"me"}}`)
	testkit.Want(t, []any{status, out["torbox"], out["account"]}, "[200 true me]")
	set, _ := y.app.store.Get(out["token"].(string))
	testkit.Want(t, []any{set.TorBox, set.Account}, "[good {7 hash me}]")
	for _, bad := range []string{`{"uid":"7; x=1","pass":"hash"}`, `{"uid":"7","pass":"a\r\nX: y"}`, `{"uid":"7"}`} {
		status, out = y.post("/api/settings", `{"options":{},"account":`+bad+`}`)
		testkit.Want(t, fmt.Sprint(status, out), "422 map[error:login]")
	}
}
