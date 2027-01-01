package titles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"sync"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/text"
	"coconut/internal/torrent"
)

// Meta is one item for Stremio and Nuvio.
type Meta struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Name        string          `json:"name"`
	Poster      string          `json:"poster,omitempty"`
	Background  string          `json:"background,omitempty"`
	Logo        string          `json:"logo,omitempty"`
	Description string          `json:"description,omitempty"`
	ReleaseInfo string          `json:"releaseInfo,omitempty"`
	Genres      []string        `json:"genres,omitempty"`
	Director    []string        `json:"director,omitempty"`
	Writer      []string        `json:"writer,omitempty"`
	Cast        []string        `json:"cast,omitempty"`
	Runtime     string          `json:"runtime,omitempty"`
	Country     string          `json:"country,omitempty"`
	IMDbRating  string          `json:"imdbRating,omitempty"`
	Videos      []Video         `json:"videos,omitzero"` // an empty list is kept: a show without episodes yet
	Extras      *Extras         `json:"app_extras,omitempty"`
	Torrent     *torrent.Result `json:"-"` // when it is only a torrent, without a film database
}

type Video struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Season   int    `json:"season"`
	Episode  int    `json:"episode"`
	Overview string `json:"overview,omitempty"`
}

// Extras are the people with their photos and the age rating, which Nuvio shows and Stremio passes over.
type Extras struct {
	Cast      []Person `json:"cast,omitempty"`
	Directors []Person `json:"directors,omitempty"`
	Writers   []Person `json:"writers,omitempty"`

	Certification string `json:"certification,omitempty"` // the age rating
}

type Person struct {
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
	Photo     string `json:"photo,omitempty"`
}

// ByID is what Cinemeta knows of a film by its IMDb number, empty when nothing. It must not be changed.
func (t *Finder) ByID(ctx context.Context, id string) *Meta {
	if m := t.item(ctx, id); m != nil {
		return m
	}
	return &Meta{}
}

// ---- Cinemeta by name ----

type cineItem struct {
	ID, Name, Poster, ReleaseInfo string
	Year                          json.RawMessage
}

// chooseItem wants the exact name and a fitting year. Better nothing than the poster of another film.
func chooseItem(items []cineItem, name string, year int, kind string) *cineItem {
	for i, x := range items {
		if strings.HasPrefix(x.ID, "tt") && text.Letters(x.Name) == text.Letters(name) && x.yearFits(year, kind) {
			return &items[i]
		}
	}
	return nil
}

func (x cineItem) yearFits(year int, kind string) bool {
	years := torrent.YearRe.FindAllString(text.First(x.ReleaseInfo, string(x.Year)), 2)
	if year == 0 || len(years) == 0 {
		return true
	}
	from := text.Atoi(years[0])
	if kind == "series" {
		// The year in a torrent's name is often the year of the season. A show that ended long ago is another one.
		return from <= year+1 && (len(years) == 1 || year <= text.Atoi(years[1])+1)
	}
	return from >= year-1 && from <= year+1
}

const otherNames = 3

// byOtherName: the search of Cinemeta often says only the English name ("The Feather Fairy"). The item itself
// sometimes has the original one ("Perinbaba"), Wikidata has the Czech and Slovak names of the very same film.
func (t *Finder) byOtherName(ctx context.Context, items []cineItem, name string, year int, kind string) (*cineItem, error) {
	var likely []cineItem
	for _, x := range items {
		if year > 0 && len(likely) < otherNames && strings.HasPrefix(x.ID, "tt") && text.First(x.ReleaseInfo, string(x.Year)) != "" && x.yearFits(year, kind) {
			likely = append(likely, x)
		}
	}
	var failed error
	for _, x := range likely {
		var data struct{ Meta struct{ Name string } }
		if err := t.Web.GetJSON(ctx, 4*time.Second, "https://v3-cinemeta.strem.io/meta/"+kind+"/"+x.ID+".json", nil, &data); err != nil {
			failed = err
		} else if n := html.UnescapeString(data.Meta.Name); text.Letters(n) == text.Letters(name) {
			x.Name = n
			return &x, nil
		}
	}
	for _, x := range likely {
		d, err := t.Wiki.find(ctx, x.ID, kind == "series")
		if err != nil {
			failed = err
		}
		for _, n := range d.Names {
			if text.Letters(n) == text.Letters(name) {
				x.Name = n
				return &x, nil
			}
		}
	}
	return nil, failed
}

func (t *Finder) byName(ctx context.Context, name string, year int, kind string) (*cineItem, error) {
	return t.found.Get(ctx, fmt.Sprint(kind, year, text.Letters(name)), 20*time.Second, func(ctx context.Context) (*cineItem, time.Duration, error) {
		var data struct{ Metas []cineItem }
		if err := t.Web.GetJSON(ctx, 6*time.Second, "https://v3-cinemeta.strem.io/catalog/"+kind+"/top/search="+fetch.PathEscape(name)+".json", nil, &data); err != nil {
			return nil, 0, err
		}
		if x := chooseItem(data.Metas, name, year, kind); x != nil {
			return x, 24 * time.Hour, nil
		}
		x, err := t.byOtherName(ctx, data.Metas, name, year, kind)
		return x, 24 * time.Hour, err
	})
}

// AnyName tries the original name first (it is the last one, and Cinemeta knows mostly that), then the local one.
func (t *Finder) AnyName(ctx context.Context, names []string, year int, kind string) *cineItem {
	for _, n := range text.Unique([]string{text.Last(names), names[0]}) {
		if x, err := t.byName(ctx, n, year, kind); err == nil && x != nil {
			return x
		}
	}
	return nil
}

// PosterOf finds the picture of a film by its name, only when exactly that name of that year is known.
func (t *Finder) PosterOf(ctx context.Context, names []string, year int) string {
	if year == 0 {
		return ""
	}
	x, err := t.posters.Get(ctx, fmt.Sprint(year, names), 6*time.Second, func(ctx context.Context) (string, time.Duration, error) {
		for _, n := range text.Unique([]string{text.Last(names), names[0]}) {
			var data struct{ Metas []cineItem }
			if err := t.Web.GetJSON(ctx, 3*time.Second, "https://v3-cinemeta.strem.io/catalog/movie/top/search="+fetch.PathEscape(n)+".json", nil, &data); err != nil {
				return "", 0, err
			}
			if x := chooseItem(data.Metas, n, year, "movie"); x != nil && strings.HasPrefix(x.Poster, "https://") {
				return x.Poster, 24 * time.Hour, nil
			}
		}
		return "", 24 * time.Hour, nil
	})
	if err != nil {
		return ""
	}
	return x
}

// Film reads the whole IMDb item. Without a year it could be another film of the same name. The two names of a torrent
// can lead to two films ("Unos / Kidnapping" of 2017), then the one that is known under more of the names is right.
func (t *Finder) Film(ctx context.Context, names []string, year int) *Meta {
	if year == 0 {
		return nil
	}
	try := text.Unique([]string{text.Last(names), names[0]})
	films, points := make([]*Meta, len(try)), make([]int, len(try))
	each := func(fn func(i int)) {
		var wg sync.WaitGroup
		for i := range try {
			wg.Go(func() { fn(i) })
		}
		wg.Wait()
	}
	each(func(i int) {
		if x, err := t.byName(ctx, try[i], year, "movie"); err == nil && x != nil {
			films[i] = t.item(ctx, x.ID)
		}
	})
	if len(try) == 1 || films[1] == nil || films[0] != nil && films[0].ID == films[1].ID {
		return films[0]
	}
	if films[0] == nil {
		return films[1]
	}
	each(func(i int) {
		d, _ := t.Wiki.find(ctx, films[i].ID, false)
		known := map[string]bool{text.Letters(try[i]): true, text.Letters(films[i].Name): true}
		for _, n := range d.Names {
			known[text.Letters(n)] = true
		}
		for _, n := range names {
			if known[text.Letters(n)] {
				points[i] += 2
			}
		}
		if films[i].Description != "" {
			points[i]++
		}
	})
	if points[1] > points[0] {
		return films[1]
	}
	return films[0]
}

func (t *Finder) item(ctx context.Context, id string) *Meta {
	m, _ := t.films.Get(ctx, id, 8*time.Second, func(ctx context.Context) (*Meta, time.Duration, error) {
		var data struct{ Meta Meta }
		err := t.Web.GetJSON(ctx, 6*time.Second, "https://v3-cinemeta.strem.io/meta/movie/"+id+".json", nil, &data)
		if data.Meta.Name != "" { // one odd field does not spoil the rest
			data.Meta.ID = id
			return &data.Meta, 24 * time.Hour, nil
		}
		return nil, 0, errors.Join(err, errors.New("no such film"))
	})
	return m
}
