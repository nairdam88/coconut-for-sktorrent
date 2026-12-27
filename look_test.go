package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLook(t *testing.T) {
	o := offer{Result: Result{Name: "Farma S18E01 (SK)[1080p]", Size: 2 << 30, Seeds: 9}, size: 2 << 30, quality: hd1080, ready: true}
	r, title := Request{Series: true, Season: 18, Episode: 1}, Title{Names: []string{"Farma"}, Year: 2009}
	see := func(l Look) string {
		name, about := o.written(Options{Service: "torbox", Page: "en", Look: l.clean("en")}, r, title)
		return name + "\n--\n" + about
	}
	mine := Look{Name: [][]Part{{{What: "icon"}, {What: "text", Before: "Moje", Join: true}}}, About: [][]Part{{{What: "code"}, {What: "seeds", Before: "🌱"}}, {{What: "text", Before: "Pack:"}, {What: "pack", Join: true}}}, Between: " ~ ", Ready: "🥥"}
	want(t, see(mine), "🥥 Moje\n--\nS18E01 ~ 🌱9") // no pack, so the word about it is gone too
	want(t, see(Look{}), "Coconut\n--\n")
	looks := presets("en")
	want(t, see(looks[1].Look), "TB ready\n1080p\n--\nFarma (2009)\nSeason 18 • Episode 1\nSK | 1080p\n2.0 GB | Seeders: 9\nFarma S18E01 (SK)[1080p]")
	want(t, see(looks[2].Look), "⚡ 1080p\n--\n🇸🇰 • 2.0 GB • 👥 9\nFarma S18E01 (SK)[1080p]")
}

func TestLookIsCleaned(t *testing.T) {
	for page, word := range map[string]string{"sk": "Seederi: ", "en": "Seeders: "} {
		usual := classic(page)
		want(t, usual.clean(page) == nil, true) // nobody is kept on an old look
		for _, p := range presets(page)[:2] {
			b, _ := json.Marshal(p.Look)
			want(t, strings.Contains(string(b), word), true)
		}
	}
	long := []Part{}
	for range 30 {
		long = append(long, Part{What: "size", Before: strings.Repeat("🥥", 90)})
	}
	bad := Look{Name: [][]Part{{{What: "nonsense"}}, {{What: "text", Before: " "}}, {{What: "state", Before: "a\nb\x00", Join: true}}}, Ready: "👨‍👩‍👧"}
	for range 30 {
		bad.About = append(bad.About, long)
	}
	c := bad.clean("sk")
	want(t, c.Name, "[[{state ab  false}]]")
	want(t, []any{len(c.About), len(c.About[0]), len([]rune(c.About[0][0].Before)), c.Ready}, "[8 10 40 👨‍👩‍👧]") // joined emoji stay whole
	for _, page := range []string{"sk", "en"} {
		for _, p := range presets(page) { // the page finds out by comparing which one is on
			a, _ := json.Marshal(p.Look)
			b, _ := json.Marshal(Options{Page: page, Look: p.Look.clean(page)}.look())
			want(t, string(a), string(b))
		}
	}
}

func TestLookIsSaved(t *testing.T) {
	x := start(t, &world{torrents: []Result{{Hash: hash("a"), Name: "Farma S18E01 (SK)[1080p]", Seeds: 9}}})
	_, out := x.send(`{"torbox":"good","options":{"look":{"name":[[{"what":"icon","before":"<"}]],"about":[[{"what":"code"}]],"wait":"🐶"}}}`)
	s := x.streams(out["token"].(string), "tt1:18:1")[0]
	want(t, []any{s.Name, s.Title}, "[<🐶 S18E01]")
	_, out = x.send(`{"torbox":"good","options":{"show":["size"]}}`) // from a page opened before the update
	s = x.streams(out["token"].(string), "tt1:18:1")[0]
	want(t, s.Title, "Farma (2008)\n📺 Séria 18 • Epizóda 1\n💿 2.0 GB\n🗂️ Torrent: Farma S18E01 (SK)[1080p]")
}
