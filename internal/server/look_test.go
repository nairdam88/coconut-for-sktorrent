package server

import (
	"fmt"
	"strings"
	"testing"

	"coconut/internal/fakenet"
	"coconut/internal/settings"
	"coconut/internal/testkit"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

func TestShownDetails(t *testing.T) {
	x := start(t, &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01 (SK)[1080p][HEVC]", Seeds: 9}}})
	look := func(change func(*settings.Settings), id string) string {
		s := x.streams(x.profile(change), id)[0]
		return s.Name + "\n" + s.Title
	}
	with := func(show ...string) string {
		return look(func(s *settings.Settings) { s.Options.Show = show; s.Options = s.Options.Clean() }, "tt1:18:1")
	}
	top, end := "Coconut%s\nFarma (2008)\n📺 Séria 18 • Epizóda 1\n", "\n🗂️ Torrent: Farma S18E01 (SK)[1080p][HEVC]"
	testkit.Want(t, with("lang", "quality", "size", "seeds"), "[TB ⏳] "+fmt.Sprintf(top, "\n1080p")+"🔊 🇸🇰   |   🎥 1080p • HEVC\n💿 2.0 GB   |   👥 Seederi: 9"+end)
	testkit.Want(t, with("size", "lang"), "[TB ⏳] "+fmt.Sprintf(top, "")+"🔊 🇸🇰\n💿 2.0 GB"+end)
	testkit.Want(t, with("quality"), "[TB ⏳] "+fmt.Sprintf(top, "\n1080p")+"🎥 1080p • HEVC"+end)
	testkit.Want(t, strings.Contains(look(func(s *settings.Settings) { s.Page = "en" }, "tt1:18:1"), "📺 Season 18 • Episode 1"), true)
}

// At the first look it must be clear what plays now.
func TestMarks(t *testing.T) {
	for want_, c := range map[string]struct {
		Service        string
		ready, refused bool
	}{"[TB ⚡]": {"torbox", true, false}, "[TB ⏳]": {"torbox", false, false}, "[RD ⚡]": {"realdebrid", true, false}, "[RD ❌]": {"realdebrid", false, true}, "[RD ⏳]": {"realdebrid", false, false}, "[P2P]": {"p2p", false, false}} {
		name, _ := offer{ready: c.ready, refused: c.refused}.written(settings.Options{Service: c.Service}, titles.Request{}, titles.Title{Names: []string{"X"}})
		testkit.Want(t, name, want_+" Coconut")
	}
	_, about := offer{Result: torrent.Result{Name: "Farma S18 (SK/CZ)[2160p]", Size: 20 << 30, Seeds: 3}, size: 2 << 30, guess: true, quality: torrent.UHD4K}.written(settings.Options{}, titles.Request{}, titles.Title{Names: []string{"X"}})
	testkit.Want(t, about, "X\n🔊 🇸🇰 / 🇨🇿   |   🎥 4K\n💿 ~2.0 GB (🧩 20.0 GB)   |   👥 Seederi: 3\n🗂️ Torrent: Farma S18 (SK/CZ)[2160p]")
}

func TestLook(t *testing.T) {
	o := offer{Result: torrent.Result{Name: "Farma S18E01 (SK)[1080p]", Size: 2 << 30, Seeds: 9}, size: 2 << 30, quality: torrent.HD1080, ready: true}
	r, title := titles.Request{Series: true, Season: 18, Episode: 1}, titles.Title{Names: []string{"Farma"}, Year: 2009}
	see := func(l settings.Look) string {
		name, about := o.written(settings.Options{Service: "torbox", Page: "en", Look: &l}.Clean(), r, title)
		return name + "\n--\n" + about
	}
	mine := settings.Look{Name: [][]settings.Part{{{What: "icon"}, {What: "text", Before: "Moje", Join: true}}}, About: [][]settings.Part{{{What: "code"}, {What: "seeds", Before: "🌱"}}, {{What: "text", Before: "Pack:"}, {What: "pack", Join: true}}}, Between: " ~ ", Ready: "🥥"}
	testkit.Want(t, see(mine), "🥥 Moje\n--\nS18E01 ~ 🌱9") // no pack, so the word about it is gone too
	testkit.Want(t, see(settings.Look{}), "Coconut\n--\n")
	looks := settings.Presets("en")
	testkit.Want(t, see(looks[1].Look), "TB ready\n1080p\n--\nFarma (2009)\nSeason 18 • Episode 1\nSK | 1080p\n2.0 GB | Seeders: 9\nFarma S18E01 (SK)[1080p]")
	testkit.Want(t, see(looks[2].Look), "⚡ 1080p\n--\n🇸🇰 • 2.0 GB • 👥 9\nFarma S18E01 (SK)[1080p]")
	testkit.Want(t, see(looks[3].Look), "⚡ Farma (2009) S18E01\n--\n🇸🇰 • 👥 9")
	cam := offer{Result: torrent.Result{Name: "Farma S18 (CZ)[720p][CAM][WEB-DL]", Seeds: 3}, size: 2 << 30, guess: true, quality: torrent.HD720}
	_, about := cam.written(settings.Options{Look: &looks[3].Look}, titles.Request{}, titles.Title{Names: []string{"X"}})
	testkit.Want(t, about, "🇨🇿 • CAM • ~2.0 GB • 👥 3") // what has no badge stays in the text
}

func TestLookIsSaved(t *testing.T) {
	x := start(t, &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("a"), Name: "Farma S18E01 (SK)[1080p]", Seeds: 9}}})
	_, out := x.send(`{"torbox":"good","options":{"look":{"name":[[{"what":"icon","before":"<"}]],"about":[[{"what":"code"}]],"wait":"🐶"}}}`)
	s := x.streams(out["token"].(string), "tt1:18:1")[0]
	testkit.Want(t, []any{s.Name, s.Title}, "[<🐶 S18E01]")
	_, out = x.send(`{"torbox":"good","options":{"show":["size"]}}`) // from a page opened before the update
	s = x.streams(out["token"].(string), "tt1:18:1")[0]
	testkit.Want(t, s.Title, "Farma (2008)\n📺 Séria 18 • Epizóda 1\n💿 2.0 GB\n🗂️ Torrent: Farma S18E01 (SK)[1080p]")
}

func TestFileNameForBadges(t *testing.T) {
	film := titles.Title{Names: []string{"Perinbaba"}}
	for _, c := range []struct {
		name    string
		quality int
		want    string
	}{
		{"Perinbaba (1985)(CZ/SK)(1080p FullHD BDRemux) = CSFD 76%", torrent.HD1080, "Perinbaba (1985)(CZ-SK)(1080p FullHD BDRemux) [1080p REMUX BluRay]"},
		{"Perinbaba (1985)(SK/CZ) = CSFD 76%", torrent.SD, "Perinbaba (1985)(SK-CZ) [480p]"},
		{"Perinbaba (1985)(SK/CZ) = CSFD 76%", torrent.UnknownQuality, "Perinbaba (1985)(SK-CZ)"},
		{"Film: A? (2024)(CZ)[2160p][WEB-DL][x265][DV][DD5.1]", torrent.UHD4K, "Film A (2024)(CZ)[2160p][WEB-DL][x265][DV][DD5.1] [2160p WEB-DL DV HEVC 5.1]"},
	} {
		testkit.Want(t, offer{Result: torrent.Result{Name: c.name}, quality: c.quality}.fileName(titles.Request{}, film), c.want)
	}
	pack := offer{Result: torrent.Result{Name: "Farma S18 (SK)[1080p]"}, quality: torrent.HD1080, size: 2 << 30, guess: true}
	series := titles.Request{Series: true, Season: 18, Episode: 5}
	testkit.Want(t, pack.fileName(series, titles.Title{Names: []string{"Farma"}}), "Farma S18E05 Farma S18 (SK)[1080p] [1080p]")
	_, told := pack.stream("", "", settings.Defaults(), series, titles.Title{Names: []string{"Farma"}}).BehaviorHints["videoSize"]
	testkit.Want(t, told, false) // only a size that is known
	pack.guess = false
	testkit.Want(t, pack.stream("", "", settings.Defaults(), series, titles.Title{Names: []string{"Farma"}}).BehaviorHints["videoSize"], 2<<30)
}
