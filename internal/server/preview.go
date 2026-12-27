package server

import (
	"net/http"
	"strings"

	"coconut/internal/debrid"
	"coconut/internal/settings"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// The preview on the settings page: made-up torrents go through the same rules as real ones. Nothing is searched.

var samples = []offer{
	{Result: torrent.Result{Name: "Letný film (2024)(SK/CZ/EN)[2160p][WEB-DL][HEVC][HDR10]", Seeds: 42}, size: 18 << 30, ready: true},
	{Result: torrent.Result{Name: "Letný film (2024)(CZ)[1080p][BluRay]", Seeds: 31}, size: 84 << 30 / 10, ready: true},
	{Result: torrent.Result{Name: "Letný seriál S02 (SK/CZ)[1080p][WEB-DL][HEVC]", Size: 21 << 30, Seeds: 12}, size: 21 << 30 / 10},
	{Result: torrent.Result{Name: "Letný film (2024)(CZ)[720p][CAM]", Seeds: 55}, size: 19 << 30 / 10, ready: true},
	{Result: torrent.Result{Name: "Letný film (2024)(SK)[DVDRip]", Seeds: 0}, size: 14 << 30 / 10},
}

func (a *app) preview(w http.ResponseWriter, r *http.Request) {
	in := struct{ Options settings.Options }{settings.Defaults()}
	if !readJSON(w, r, &in) {
		return
	}
	set := in.Options.Clean()
	list := append([]offer{}, samples...)
	for i := range list {
		o := &list[i]
		o.quality = torrent.Quality(o.Name)
		switch set.Service {
		case "p2p":
			o.ready, set.ReadyOnly = false, false
		case "realdebrid":
			o.refused = !o.ready && debrid.OftenRefused.MatchString(o.Name)
		}
	}
	list, notes := choose(list, set)
	type row struct {
		Text string `json:"text"`
		Why  string `json:"why,omitempty"`
	}
	shown, hidden := []card{}, []row{}
	for _, o := range list {
		c, _ := o.card(set)
		shown = append(shown, c)
	}
	for _, n := range notes {
		if n.What == "order" {
			continue
		}
		for _, name := range n.Names {
			hidden = append(hidden, row{Text: strings.TrimPrefix(name, "Letný film (2024)"), Why: n.What})
		}
	}
	one, values := example().card(set)
	reply(w, 200, map[string]any{"shown": shown, "hidden": hidden, "example": one, "values": values})
}

type card struct {
	Name    string `json:"name"`
	About   string `json:"about"`
	Torrent string `json:"torrent"`
}

// card is a made-up torrent just as the player shows it, and all its details.
func (o offer) card(set settings.Options) (card, map[string]string) {
	t, r := titles.Title{Names: []string{"Letný film"}, Year: 2024}, titles.Request{}
	if strings.Contains(o.Name, " S02 ") {
		t.Names[0], r = "Letný seriál", titles.Request{Series: true, Season: 2, Episode: 5}
	}
	if set.Page == "en" {
		t.Names[0] = map[bool]string{false: "Summer Film", true: "Summer Show"}[r.Series]
	}
	name, about := o.written(set, r, t)
	return card{name, about, o.Name}, o.values(set, r, t)
}

// example is the episode from a pack: it has every detail there can be.
func example() offer {
	for _, o := range samples {
		if o.Size > 0 {
			o.quality = torrent.Quality(o.Name)
			return o
		}
	}
	return samples[0]
}
