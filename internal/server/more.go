package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"coconut/internal/journal"
	"coconut/internal/settings"
	"coconut/internal/titles"
)

// Players show a flat list, there are no folders in it. The nearest thing is a last row that is a link to a page of
// our own, and that page has all the results. It is experimental and off until somebody turns it on.

// overLimit is how many torrents "most per resolution" and "most in total" hid.
func overLimit(steps []journal.Step) (n int) {
	for _, s := range steps {
		if s.What == "perres" || s.What == "most" {
			n += s.Of - s.N
		}
	}
	return n
}

// pageLink makes a link that opens a page inside the player that asks. Nuvio does not open those of Stremio.
func pageLink(r *http.Request) func(id string) string {
	if strings.Contains(strings.ToLower(r.UserAgent()), "nuvio") {
		return func(id string) string { return "nuvio://meta?type=movie&id=" + url.QueryEscape(id) }
	}
	return func(id string) string {
		return "stremio:///detail/movie/" + url.PathEscape(id) + "/" + url.PathEscape(id)
	}
}

func moreRow(set settings.Options, r titles.Request, t titles.Title, n int, link func(string) string) Stream {
	id := r.ID
	if r.Series {
		id += fmt.Sprintf(":%d:%d", r.Season, r.Episode)
	}
	text := "Ďalšie výsledky"
	if set.Page == "en" {
		text = "More results"
	}
	return Stream{Name: "📁 Coconut", Title: fmt.Sprintf("%s (%d)", text, n), ExternalURL: link(titles.MoreID(id, r.Label(t)))}
}

// moreMeta is the page. It is always like a film: an episode has one list of results too.
func moreMeta(set settings.Options, id, name, base string) titles.Meta {
	m := titles.Meta{ID: titles.MoreID(id, name), Type: "movie", Name: name, Poster: base + "/web/icon-512.png",
		Description: "Všetky výsledky, ktoré prešli tvojimi nastaveniami, bez limitu na počet."}
	if set.Page == "en" {
		m.Description = "All results that passed your settings, without the limit on their number."
	}
	if imdb, _, _ := strings.Cut(id, ":"); strings.HasPrefix(imdb, "tt") {
		m.Poster, m.Background = "https://images.metahub.space/poster/medium/"+imdb+"/img", "https://images.metahub.space/background/medium/"+imdb+"/img"
	}
	return m
}
