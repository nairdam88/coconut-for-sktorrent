package main

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
)

func pageOf(name string, files ...string) string {
	rows := ""
	for _, f := range files {
		rows += "<tr>\n<td align=\"left\" class=\"lista\">" + f + "</td>\n<td align=\"right\" class=\"lista\">1.6 GB</td>\n"
	}
	return `<title>` + name + ` | SkTorrent.eu</title><table><tr><td class="lista" width=70>Kategória:</td><td class="lista" align="left"><a href=x>Dokument - <img src=y> </a></td>
<td class="lista">Velikost:</td><td class="lista"><font color=black>3.2 GB</font></td><td>Zaner:</td><td></td></tr></table>
<div id="files"><table class="lista"><tr><td align="center">Nazov</td><td align="center">Velkost</td></tr>` + rows + `</table></div>`
}

func TestDirectHash(t *testing.T) {
	h := hash("a")
	for text, ok := range map[string]bool{"skt-" + h: true, "SKT-" + strings.ToUpper(h): true, " skt " + h + " ": true, h: true,
		"https://sktorrent.eu/torrent/details.php?name=Zrození-x-3935&id=" + h: true, "https://sktorrent.eu/torrent/details.php?id=" + h + "&page=1": true,
		"skt-" + h[1:]: false, "skt-farma": false, "Farma": false, "https://example.com/?id=" + h: false} {
		want(t, []any{text, directHash(text) == h}, fmt.Sprintf("[%s %t]", text, ok))
	}
}

func TestTorrentByID(t *testing.T) {
	w := &world{about: pageOf("Neznámy film (2026)(SK)[1080p] = CSFD 81%", "Neznamy film.mp4", "info.txt")}
	x := start(t, w)
	_, out := x.send(`{"torbox":"good","options":{"page":"en","searchRow":true}}`)
	at := "/u/" + out["token"].(string)
	search := func(kind, text string) []any {
		return x.json(at + "/catalog/" + kind + "/skt_search/search=" + url.PathEscape(text) + ".json")["metas"].([]any)
	}
	h := hash("a")
	want(t, len(search("series", "skt-"+h)), 0)
	for _, text := range []string{"skt-" + h, "https://sktorrent.eu/torrent/details.php?name=x&id=" + h} {
		got := search("movie", text)
		want(t, each(got, "name"), "[Neznámy film (2026)]")
		want(t, each(got, "description"), "[Neznámy film (2026)(SK)[1080p] = CSFD 81%\nDocumentary, 3.2 GB]")
	}
	id := url.PathEscape(each(search("movie", "skt-"+h), "id")[0].(string))
	streams := x.json(at + "/stream/movie/" + id + ".json")["streams"].([]any)
	want(t, len(streams), 1)
	want(t, strings.Contains(each(streams, "url")[0].(string), "/play/movie/"+h+"/0/0?"), true)
	want(t, w.calls, "[details]") // one request to SKTorrent for all of it

	// A pack is a show with exactly the episodes that its files have.
	w = &world{about: pageOf("Neznáma šou S01-S02 (SK)", "S01/Sou S01E01.mkv", "S01/Sou S01E03.mkv", "S02/Sou S02E05-E06.avi", "S02/sample.txt")}
	x = start(t, w)
	_, out = x.send(`{"torbox":"good","options":{"page":"en","searchRow":true}}`)
	at = "/u/" + out["token"].(string)
	want(t, len(search("movie", "skt-"+h)), 0)
	id = url.PathEscape(each(search("series", "skt-"+h), "id")[0].(string))
	videos := x.json(at + "/meta/series/" + id + ".json")["meta"].(map[string]any)["videos"]
	want(t, fmt.Sprint(each(videos, "season"), each(videos, "episode")), "[1 1 2 2] [1 3 5 6]")
	streams = x.json(at + "/stream/series/" + url.PathEscape(each(videos, "id")[1].(string)) + ".json")["streams"].([]any)
	want(t, len(streams), 1)
	link := each(streams, "url")[0].(string)
	want(t, strings.Contains(link, "/play/series/"+h+"/1/3?"), true)
	u, _ := url.Parse(link)
	req, ok := parseID(u.Query().Get("id"))
	want(t, []any{ok, req.Only != nil && req.Only.Hash == h}, "[true true]")

	// Books and unknown IDs give nothing.
	for _, page := range []string{pageOf("Kniha (1996)", "kniha.pdf"), "<html></html>"} {
		x = start(t, &world{about: page})
		_, out = x.send(`{"torbox":"good","options":{"searchRow":true}}`)
		at = "/u/" + out["token"].(string)
		want(t, len(search("movie", "skt-"+h))+len(search("series", "skt-"+h)), 0)
	}
}

func TestRealTorrentPage(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("DETAILS_PAGE"))
	if err != nil {
		t.Skip("no saved page")
	}
	d := parseDetails(b)
	want(t, fmt.Sprint(d.torrent.Name, "|", d.torrent.Category, "|", formatSize(d.torrent.Size), "|", d.files[0].Path, "|", len(d.files)), "Zrození svatovítských varhan (2026)(CZ)[WebRip][1080p] = CSFD 81%|Dokument|1.6 GB|Zrozeni svatovitskych varhan (2026)(CZ)[WebRip][1080p].mp4|1")
}

// SKTorrent counts every page that a guest opens, so all of them together stay within the limit.
func TestGuestPagesCount(t *testing.T) {
	x := start(t, &world{about: pageOf("Film (2026)", "film.mp4")})
	guest, mine := Account{}, Account{"7", "hash", "me"}
	x.app.skt.limits(guest).search.gap = 0
	for i := range 3 {
		x.app.skt.details(t.Context(), guest, hash(fmt.Sprint(i)))
	}
	want(t, x.app.skt.limits(guest).search.free(), 1)
	x.app.skt.details(t.Context(), mine, hash("a"))
	want(t, x.app.skt.limits(mine).search.free(), 9)
}
