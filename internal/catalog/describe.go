package catalog

import (
	"slices"
	"strings"

	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// The lists are shared by all setups, so the descriptions get their language when they are sent.
func InLanguage(metas []titles.Meta, page string) []titles.Meta {
	out := slices.Clone(metas)
	for i, m := range out {
		if m.Torrent != nil {
			out[i].Description = m.Torrent.About(page)
		}
	}
	return out
}

func DirectMeta(r torrent.Result, kind, page string) titles.Meta {
	return titles.Meta{ID: titles.TorrentID(r), Type: kind, Name: torrent.WithoutLabels(r.Name), Poster: titles.Poster(r.Hash), Background: titles.Poster(r.Hash),
		Description: r.About(page), Torrent: &r}
}

// Describe fills the item: first from the torrent's page (in Czech or Slovak), the rest from IMDb.
// The stories people write for films are often poor, so a film takes the IMDb one first.
func Describe(m titles.Meta, d *sktorrent.Details, imdb *titles.Meta, page, note string) titles.Meta {
	known := d != nil
	if d == nil {
		d = &sktorrent.Details{}
	}
	if imdb == nil {
		imdb = &titles.Meta{}
	}
	list := func(a, b []string) []string {
		if len(a) > 0 {
			return a
		}
		return b
	}
	m.Genres, m.Director = list(d.Genres, imdb.Genres), list(d.Director, imdb.Director)
	m.Writer, m.Cast = list(d.Writer, imdb.Writer), list(d.Cast, imdb.Cast)
	m.Runtime, m.Country = text.First(d.Length, imdb.Runtime), text.First(d.Country, imdb.Country)
	m.ReleaseInfo, m.IMDbRating = text.First(d.Year, imdb.ReleaseInfo), imdb.IMDbRating
	m.Logo, m.Background = imdb.Logo, text.First(imdb.Background, m.Background)
	if imdb.Extras != nil { // a film of a list: its whole cast, with photos
		m.Cast, m.Extras = imdb.Cast, imdb.Extras
	}
	story := text.First(d.Story, imdb.Description)
	if m.Type == "movie" {
		story = text.First(imdb.Description, d.Story)
	}
	none := "Popis sa teraz nepodarilo načítať."
	switch {
	case known && page == "en":
		none = "There is no description."
	case known:
		none = "Popis nemáme."
	case page == "en":
		none = "The description could not be loaded now."
	}
	parts := []string{text.First(story, none), note}
	if d.CSFD != "" {
		parts = append([]string{"ČSFD " + d.CSFD + " %"}, parts...)
	}
	m.Description = strings.Join(text.Filter(parts, func(s string) bool { return s != "" }), "\n\n")
	return m
}
