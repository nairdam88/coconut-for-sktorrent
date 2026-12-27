package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

// TMDB and TVDB are asked only when the user has a key. They help with new or local titles
// that Wikidata does not have yet.

type titleKeys struct{ TMDB, TVDB string }

func (set Settings) keys() titleKeys { return titleKeys{set.TMDB, set.TVDB} }

type keyed struct {
	web    *web
	mu     sync.Mutex
	tokens map[string]tvdbToken
}

type tvdbToken struct {
	value string
	until time.Time
}

type extra struct {
	names  []string
	year   int
	counts map[int]int
	imdb   string
}

const (
	tmdbURL = "https://api.themoviedb.org/3/"
	tvdbURL = "https://api4.thetvdb.com/v4/"
)

func (k *keyed) tmdbGet(ctx context.Context, key, path string, out any, pairs ...string) error {
	h := map[string]string{}
	if strings.Contains(key, ".") { // TMDB has a short key and a long token, both work
		h = bearer(key)
	} else {
		pairs = append(pairs, "api_key", key)
	}
	return k.web.getJSON(ctx, 4*time.Second, query(tmdbURL+path, pairs...), h, out)
}

func (k *keyed) tmdb(ctx context.Context, key, id string, series bool) (extra, error) {
	out, part := extra{}, "movie"
	if series {
		part = "tv"
	}
	source, number, _ := strings.Cut(id, ":")
	if source != "tmdb" {
		from := "imdb_id"
		if source == "tvdb" {
			from, id = "tvdb_id", number
		}
		type item struct{ ID int }
		var found struct {
			Movie []item `json:"movie_results"`
			TV    []item `json:"tv_results"`
		}
		if err := k.tmdbGet(ctx, key, "find/"+pathEscape(id), &found, "external_source", from); err != nil {
			return out, err
		}
		list := found.Movie
		if series {
			list = found.TV
		}
		if len(list) == 0 {
			return out, nil
		}
		number = itoa(list[0].ID)
	}
	var d struct {
		Name, Title   string
		OriginalName  string `json:"original_name"`
		OriginalTitle string `json:"original_title"`
		First         string `json:"first_air_date"`
		Release       string `json:"release_date"`
		Seasons       []struct {
			N     int `json:"season_number"`
			Count int `json:"episode_count"`
		}
		Last struct {
			Season  int `json:"season_number"`
			Episode int `json:"episode_number"`
		} `json:"last_episode_to_air"`
		External struct {
			IMDb string `json:"imdb_id"`
		} `json:"external_ids"`
		Translations struct {
			Translations []struct {
				Lang string `json:"iso_639_1"`
				Data struct{ Name, Title string }
			}
		}
	}
	if err := k.tmdbGet(ctx, key, part+"/"+number, &d, "append_to_response", "translations,external_ids"); err != nil {
		return out, err
	}
	out.names = []string{first(d.Name, d.Title)}
	for _, lang := range []string{"cs", "sk", "en"} {
		for _, t := range d.Translations.Translations {
			if t.Lang == lang {
				out.names = append(out.names, first(t.Data.Name, t.Data.Title))
			}
		}
	}
	out.names = append(out.names, first(d.OriginalName, d.OriginalTitle))
	out.year = atoi(yearRe.FindString(first(d.First, d.Release)))
	if idRe.MatchString(d.External.IMDb) {
		out.imdb = d.External.IMDb
	}
	out.counts = map[int]int{}
	for _, s := range d.Seasons { // only what has been on air
		switch {
		case s.N > 0 && s.N < d.Last.Season:
			out.counts[s.N] = s.Count
		case s.N > 0 && s.N == d.Last.Season:
			out.counts[s.N] = d.Last.Episode
		}
	}
	return out, nil
}

func (k *keyed) token(ctx context.Context, key string) (string, error) {
	k.mu.Lock()
	t := k.tokens[key]
	k.mu.Unlock()
	if time.Now().Before(t.until) {
		return t.value, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"apikey": key})
	b, _, err := k.web.send(ctx, "POST", tvdbURL+"login", map[string]string{"Content-Type": "application/json"}, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	var a struct{ Data struct{ Token string } }
	if json.Unmarshal(b, &a) != nil || a.Data.Token == "" {
		return "", errors.New("TVDB gave no token")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.tokens) > 500 {
		clear(k.tokens)
	}
	k.tokens[key] = tvdbToken{a.Data.Token, time.Now().Add(24 * time.Hour)} // it lasts a month
	return a.Data.Token, nil
}

func (k *keyed) tvdb(ctx context.Context, key, id string, series bool) (extra, error) {
	out := extra{}
	source, number, _ := strings.Cut(id, ":")
	if source == "tmdb" {
		return out, nil
	}
	token, err := k.token(ctx, key)
	if err != nil {
		return out, err
	}
	h, part := bearer(token), "movies"
	if series {
		part = "series"
	}
	if source != "tvdb" {
		var found struct {
			Data []struct{ Series, Movie *struct{ ID int } }
		}
		if err := k.web.getJSON(ctx, 5*time.Second, tvdbURL+"search/remoteid/"+pathEscape(id), h, &found); err != nil && !notFound(err) {
			return out, err
		}
		number = ""
		for _, x := range found.Data {
			if hit := x.Movie; !series && hit != nil && number == "" {
				number = itoa(hit.ID)
			} else if hit := x.Series; series && hit != nil && number == "" {
				number = itoa(hit.ID)
			}
		}
		if number == "" {
			return out, nil
		}
	}
	names, errs := make([]string, 3), make([]error, 3)
	var wg sync.WaitGroup
	for i, lang := range []string{"ces", "slk", "eng"} {
		wg.Go(func() {
			var t struct{ Data struct{ Name string } }
			if errs[i] = k.web.getJSON(ctx, 5*time.Second, tvdbURL+part+"/"+number+"/translations/"+lang, h, &t); notFound(errs[i]) {
				errs[i] = nil // there is no such translation
			}
			names[i] = t.Data.Name
		})
	}
	wg.Wait()
	out.names = names
	return out, errors.Join(errs...)
}

func notFound(err error) bool {
	var h httpError
	return errors.As(err, &h) && h.status == 404
}

// refusedKey is errKey only when the server says so, not when it cannot be reached.
func refusedKey(err error) error {
	var h httpError
	if errors.As(err, &h) && (h.status == 401 || h.status == 403) {
		return errKey
	}
	return nil
}

func (k *keyed) checkTMDB(ctx context.Context, key string) error {
	return refusedKey(k.tmdbGet(ctx, key, "configuration", &struct{}{}))
}

func (k *keyed) checkTVDB(ctx context.Context, key string) error {
	_, err := k.token(ctx, key)
	return refusedKey(err)
}
