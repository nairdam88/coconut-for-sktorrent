package catalog

// The full page of a film of a TMDB list. Without it only an addon that knows IMDb numbers could show the film, and
// none of those has the pictures from the file beside the list.

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"coconut/internal/settings"
	"coconut/internal/text"
	"coconut/internal/titles"
)

const tmdbImage = "https://image.tmdb.org/t/p/"

type filmPage struct {
	meta titles.Meta
	at   time.Time
}

type tmdbName struct {
	Name string `json:"name"`
}

type tmdbPerson struct {
	Name       string `json:"name"`
	Character  string `json:"character"`
	Job        string `json:"job"`
	Department string `json:"department"`
	Photo      string `json:"profile_path"`
}

type tmdbFilm struct {
	Overview  string     `json:"overview"`
	Runtime   int        `json:"runtime"`
	Genres    []tmdbName `json:"genres"`
	Countries []tmdbName `json:"production_countries"`
	Credits   struct {
		Cast []tmdbPerson `json:"cast"`
		Crew []tmdbPerson `json:"crew"`
	} `json:"credits"`
	Images struct {
		Logos []struct {
			Path     string `json:"file_path"`
			Language string `json:"iso_639_1"`
		} `json:"logos"`
	} `json:"images"`
	Releases struct {
		Results []releases `json:"results"`
	} `json:"release_dates"`
}

type releases struct {
	Country string `json:"iso_3166_1"`
	Dates   []struct {
		Certification string `json:"certification"`
	} `json:"release_dates"`
}

// ageRating is the Slovak rating, else the Czech one, written one way: "U" or "12+". TMDB's other countries
// rate by other scales, and what is not an age ("Yes", "PG-13") is a mistake there.
func ageRating(all []releases) string {
	for _, country := range []string{"SK", "CZ"} {
		for _, r := range all {
			if r.Country != country {
				continue
			}
			for _, d := range r.Dates {
				if d.Certification == "U" {
					return "U"
				}
				if age, err := strconv.Atoi(strings.TrimSuffix(d.Certification, "+")); err == nil {
					if age == 0 {
						return "U"
					}
					return strconv.Itoa(age) + "+"
				}
			}
		}
	}
	return ""
}

// find looks up a film of the list by "tmdb:<number>" or by its IMDb number.
func (l *Lists) find(ctx context.Context, key, id, page, item string) (listFilm, string, bool) {
	films := l.films(ctx, key, id, page)
	number, _ := strconv.Atoi(strings.TrimPrefix(item, "tmdb:"))
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, f := range films {
		if f.ID == number && strings.HasPrefix(item, "tmdb:") || strings.HasPrefix(item, "tt") && l.imdb[f.ID] == item {
			return f, l.imdb[f.ID], true
		}
	}
	return listFilm{}, "", false
}

// Film is the page of one film. on is false when the list does not have it, done when something is still missing.
func (l *Lists) Film(ctx context.Context, key, id, page, item string) (m titles.Meta, on, done bool) {
	f, imdb, on := l.find(ctx, key, id, page, item)
	if !on {
		return m, false, false
	}
	saved := page + "|" + item
	l.mu.Lock()
	if x, ok := l.full[saved]; ok && time.Since(x.at) < l.Hours {
		l.mu.Unlock()
		return x.meta, true, true
	}
	m = l.entry(f)
	age := l.more[f.ID].Age
	l.mu.Unlock()
	m.ID = item // the number it was asked under, the streams are asked with it
	language := "sk-SK"
	if page == "en" {
		language = "en-US"
	}
	var d tmdbFilm
	if err := l.Titles.Keyed.TMDB(ctx, key, "movie/"+strconv.Itoa(f.ID), &d, "language", language, "append_to_response", "credits,images,release_dates", "include_image_language", "sk,cs,en,null"); err != nil {
		return m, true, false
	}
	m.Description = text.First(d.Overview, f.Overview)
	if d.Runtime > 0 {
		m.Runtime = strconv.Itoa(d.Runtime) + " min"
	}
	names := func(list []tmdbName) (out []string) {
		for _, x := range list {
			out = append(out, x.Name)
		}
		return out
	}
	m.Genres, m.Country = names(d.Genres), strings.Join(names(d.Countries), ", ")
	extras := &titles.Extras{Certification: cmp.Or(age, ageRating(d.Releases.Results))}
	photo := func(path string) string {
		if path == "" {
			return ""
		}
		return tmdbImage + "w185" + path
	}
	for _, p := range d.Credits.Cast[:min(len(d.Credits.Cast), 20)] {
		m.Cast = append(m.Cast, p.Name)
		extras.Cast = append(extras.Cast, titles.Person{Name: p.Name, Character: p.Character, Photo: photo(p.Photo)})
	}
	for _, p := range d.Credits.Crew {
		person := titles.Person{Name: p.Name, Photo: photo(p.Photo)}
		if p.Job == "Director" {
			m.Director = append(m.Director, p.Name)
			extras.Directors = append(extras.Directors, person)
		} else if p.Department == "Writing" && !slices.Contains(m.Writer, p.Name) {
			m.Writer = append(m.Writer, p.Name)
			extras.Writers = append(extras.Writers, person)
		}
	}
	m.Extras = extras
	logos := []string{"sk", "cs", "", "en"}
	if page == "en" {
		logos = []string{"en", ""}
	}
	for _, language := range logos {
		for _, x := range d.Images.Logos {
			if m.Logo == "" && x.Language == language && strings.HasSuffix(x.Path, ".png") {
				m.Logo = tmdbImage + "w500" + x.Path
			}
		}
	}
	// The list carries TMDB's own rating, the page shows it as IMDb's: so it is IMDb's here, or none.
	m.IMDbRating = ""
	if imdb != "" {
		x := l.Titles.ByID(ctx, imdb)
		m.IMDbRating, m.Runtime = x.IMDbRating, text.First(m.Runtime, x.Runtime)
	}
	l.mu.Lock()
	l.full[saved] = filmPage{m, time.Now()}
	l.mu.Unlock()
	return m, true, true
}

// Better puts what the list's page of a film has into what is known of it from elsewhere.
func (l *Lists) Better(ctx context.Context, key, id, page string, known *titles.Meta) {
	m, on, _ := l.Film(ctx, key, id, page, known.ID)
	if !on {
		return
	}
	known.Background = text.First(m.Background, known.Background)
	known.Logo = text.First(m.Logo, known.Logo)
	if page != "en" {
		known.Description = text.First(m.Description, known.Description)
	}
	if m.Extras != nil && len(m.Cast) > 0 {
		known.Cast, known.Extras = m.Cast, m.Extras
	} else if m.Extras != nil && m.Extras.Certification != "" {
		extras := titles.Extras{} // what is known is shared, so it is copied
		if known.Extras != nil {
			extras = *known.Extras
		}
		extras.Certification = m.Extras.Certification
		known.Extras = &extras
	}
}

// IDs of the lists these settings show.
func ListIDs(catalogs []string) (out []string) {
	for _, id := range catalogs {
		if c := settings.CatalogByID(id); c != nil && c.TMDB != "" {
			out = append(out, c.TMDB)
		}
	}
	return out
}
