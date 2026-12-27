package catalog

import (
	"fmt"
	"maps"
	"strings"

	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// Our own row in Stremio's search. Small local shows are in no database, so they could not be opened at all.
// Here they get an id with their name, and a list of episodes put together from the names of torrents.

type season struct {
	last  int
	guess bool
}

type group struct {
	key, kind string
	names     []string
	year      int
	hash      string // its picture and description are used
	seasons   map[int]season
}

func (g *group) id() string { return titles.NameID(g.names, g.year) }

func (g *group) meta() titles.Meta {
	name := g.names[0]
	if g.year > 0 {
		name += fmt.Sprintf(" (%d)", g.year)
	}
	m := titles.Meta{ID: g.id(), Type: g.kind, Name: name}
	if g.hash != "" {
		m.Poster, m.Background = titles.Poster(g.hash), titles.Poster(g.hash)
	}
	return m
}

// seasonsOf tells which seasons a torrent holds and how many episodes; nil = not a show.
func seasonsOf(name string) map[int]season {
	if m := episodeMark.FindStringSubmatch(name); m != nil {
		return map[int]season{text.Atoi(m[1]): {last: max(text.Atoi(m[2]), text.Atoi(m[3]))}}
	}
	if m := crossMark.FindStringSubmatch(name); m != nil {
		return map[int]season{text.Atoi(m[1]): {last: text.Atoi(m[2])}}
	}
	s := torrent.SeasonsIn(text.Fold(name))
	if s == nil {
		if m := bareRange.FindStringSubmatch(name); m != nil {
			return map[int]season{1: {last: text.Atoi(m[2])}}
		}
		return nil
	}
	x := season{last: torrent.EpisodesInName(name)}
	if x.last == 0 {
		x = season{guessed, true}
	}
	out := map[int]season{}
	for i := s.From; i <= min(s.To, s.From+40); i++ {
		out[i] = x
	}
	return out
}

// addSeason: a real episode number is better than a guess from a pack.
func addSeason(to map[int]season, n int, x season) {
	if old, ok := to[n]; !ok || old.guess && !x.guess || old.guess == x.guess && x.last > old.last {
		to[n] = x
	}
}

// with adds seasons to a copy.
func (g *group) with(seasons map[int]season) *group {
	x := *g
	x.seasons = maps.Clone(g.seasons)
	for n, y := range seasons {
		addSeason(x.seasons, n, y)
	}
	return &x
}

func groupKey(kind string, names []string, year int) string {
	if kind == "series" {
		year = 0
	}
	return fmt.Sprintf("%s:%s:%d", kind, text.Letters(text.Last(names)), year)
}

func groups(items []torrent.Result) []*group {
	var out []*group
	byKey := map[string]*group{}
	for _, r := range items {
		names, year, _ := torrent.SplitName(r.Name)
		if !suitable(r, false) || text.Letters(text.Last(names)) == "" {
			continue
		}
		seasons, kind := seasonsOf(r.Name), "series"
		if seasons == nil {
			if strings.Contains(text.Fold(r.Category), "seri") {
				continue // a show, but no episode can be found in it
			}
			kind = "movie"
		} else {
			year = 0
		}
		key := groupKey(kind, names, year)
		g := byKey[key]
		if g == nil {
			g = &group{key: key, kind: kind, names: text.Unique([]string{names[0], text.Last(names)}), year: year, hash: r.Hash, seasons: map[int]season{}}
			byKey[key] = g
			out = append(out, g)
		}
		for n, x := range seasons {
			addSeason(g.seasons, n, x)
		}
	}
	return out
}
