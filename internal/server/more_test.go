package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"coconut/internal/fakenet"
	"coconut/internal/settings"
	"coconut/internal/testkit"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

func (t tester) as(agent, path string, out any) {
	t.Helper()
	req, _ := http.NewRequest("GET", t.url+path, nil)
	req.Header.Set("User-Agent", agent)
	res, err := http.DefaultClient.Do(req)
	testkit.Want(t.T, err, nil)
	defer res.Body.Close()
	testkit.Want(t.T, json.NewDecoder(res.Body).Decode(out), nil)
}

func TestMoreRow(t *testing.T) {
	film := titles.NameID([]string{"Farma"}, 2010)
	for _, c := range []struct{ id, kind, end string }{{film, "movie", " (2010)"}, {film + ":1:2", "series", " S01E02"}} {
		var found []torrent.Result
		for _, h := range []string{"a", "b", "c"} {
			name := "Farma" + c.end + " (SK)[1080p] " + h
			found = append(found, torrent.Result{Hash: testkit.Hash(h), Name: name, Category: "Filmy", Seeds: 7})
			if c.kind == "series" {
				found[len(found)-1].Category = "Seriál"
			}
		}
		x := start(t, &fakenet.World{Torrents: found, Shared: map[string]bool{}})
		ask := func(on bool, most int, agent, kind, id string) []Stream {
			var out struct{ Streams []Stream }
			token := x.profile(func(s *settings.Settings) { s.MoreRow, s.MaxResults = on, most })
			x.as(agent, "/u/"+token+"/stream/"+kind+"/"+url.PathEscape(id)+".json", &out)
			return out.Streams
		}
		testkit.Want(t, len(ask(false, 1, "NuvioTV/1", c.kind, c.id)), 1) // off
		testkit.Want(t, len(ask(true, 0, "NuvioTV/1", c.kind, c.id)), 3)  // nothing hidden, no row

		list := ask(true, 1, "Stremio", c.kind, c.id)
		testkit.Want(t, []any{len(list), list[1].Title, list[1].URL}, "[2 Ďalšie výsledky (2) ]")
		testkit.Want(t, strings.HasPrefix(list[1].ExternalURL, "stremio:///detail/movie/con:more."), true)

		list = ask(true, 1, "NuvioDesktop/1", c.kind, c.id)
		link, err := url.Parse(list[1].ExternalURL)
		testkit.Want(t, err, nil)
		testkit.Want(t, []any{link.Scheme, link.Host, link.Query().Get("type")}, "[nuvio meta movie]")

		// The link opens a page of ours and that has everything, without another such row.
		id := link.Query().Get("id")
		token := x.profile(func(s *settings.Settings) { s.MoreRow, s.MaxResults = true, 1 })
		var page struct{ Meta titles.Meta }
		x.as("NuvioDesktop/1", "/u/"+token+"/meta/movie/"+url.PathEscape(id)+".json", &page)
		testkit.Want(t, []any{page.Meta.ID == id, page.Meta.Type, page.Meta.Name}, "[true movie Farma"+c.end+"]")
		before := x.called("search ")
		all := ask(true, 1, "NuvioDesktop/1", "movie", id)
		testkit.Want(t, []any{before > 0, x.called("search ") - before}, "[true 0]") // it asks SKTorrent for nothing new
		testkit.Want(t, len(all), 3)
		for _, s := range all {
			testkit.Want(t, s.URL != "" && s.ExternalURL == "", true)
		}
	}
	for _, bad := range []string{"con:more.", "con:more.xx", titles.MoreID("nonsense", "x"), titles.MoreID(titles.MoreID("tt1", "x"), "x")} {
		_, _, ok := titles.ParseMoreID(bad)
		testkit.Want(t, ok, false)
	}
}
