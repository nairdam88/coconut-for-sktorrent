package titles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/text"
	"coconut/internal/torrent"
)

// TMDB and TVDB are asked only when the user has a key. They help with new or local titles
// that Wikidata does not have yet.

type Keys struct{ TMDB, TVDB string }

type keyed struct {
	web    *fetch.Client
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

// TMDB asks TMDB with the user's key, a short one or a long token.
func (k *keyed) TMDB(ctx context.Context, key, path string, out any, pairs ...string) error {
	return k.tmdbGet(ctx, key, path, out, pairs...)
}

func (k *keyed) tmdbGet(ctx context.Context, key, path string, out any, pairs ...string) error {
	h := map[string]string{}
	if strings.Contains(key, ".") { // TMDB has a short key and a long token, both work
		h = fetch.Bearer(key)
	} else {
		pairs = append(pairs, "api_key", key)
	}
	return k.web.GetJSON(ctx, 4*time.Second, fetch.Query(tmdbURL+path, pairs...), h, out)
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
		if err := k.tmdbGet(ctx, key, "find/"+fetch.PathEscape(id), &found, "external_source", from); err != nil {
			return out, err
		}
		list := found.Movie
		if series {
			list = found.TV
		}
		if len(list) == 0 {
			return out, nil
		}
		number = text.Itoa(list[0].ID)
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
	out.names = []string{text.First(d.Name, d.Title)}
	for _, lang := range []string{"cs", "sk", "en"} {
		for _, t := range d.Translations.Translations {
			if t.Lang == lang {
				out.names = append(out.names, text.First(t.Data.Name, t.Data.Title))
			}
		}
	}
	out.names = append(out.names, text.First(d.OriginalName, d.OriginalTitle))
	out.year = text.Atoi(torrent.YearRe.FindString(text.First(d.First, d.Release)))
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
	b, _, err := k.web.Send(ctx, "POST", tvdbURL+"login", map[string]string{"Content-Type": "application/json"}, bytes.NewReader(body))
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
	h, part := fetch.Bearer(token), "movies"
	if series {
		part = "series"
	}
	if source != "tvdb" {
		var found struct {
			Data []struct{ Series, Movie *struct{ ID int } }
		}
		if err := k.web.GetJSON(ctx, 5*time.Second, tvdbURL+"search/remoteid/"+fetch.PathEscape(id), h, &found); err != nil && !notFound(err) {
			return out, err
		}
		number = ""
		for _, x := range found.Data {
			if hit := x.Movie; !series && hit != nil && number == "" {
				number = text.Itoa(hit.ID)
			} else if hit := x.Series; series && hit != nil && number == "" {
				number = text.Itoa(hit.ID)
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
			if errs[i] = k.web.GetJSON(ctx, 5*time.Second, tvdbURL+part+"/"+number+"/translations/"+lang, h, &t); notFound(errs[i]) {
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
	var h fetch.StatusError
	return errors.As(err, &h) && h.Code == 404
}

// refusedKey is fetch.ErrKey only when the server says so, not when it cannot be reached.
func refusedKey(err error) error {
	var h fetch.StatusError
	if errors.As(err, &h) && (h.Code == 401 || h.Code == 403) {
		return fetch.ErrKey
	}
	return nil
}

func (k *keyed) CheckTMDB(ctx context.Context, key string) error {
	return refusedKey(k.tmdbGet(ctx, key, "configuration", &struct{}{}))
}

func (k *keyed) CheckTVDB(ctx context.Context, key string) error {
	_, err := k.token(ctx, key)
	return refusedKey(err)
}
