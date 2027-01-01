package catalog

// A catalogue made from a public TMDB list, sorted here: TMDB sorts no list by all that is wanted.

import (
	"cmp"
	"context"
	"encoding/json"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"coconut/internal/settings"
	"coconut/internal/text"
	"coconut/internal/titles"
)

const (
	listPage  = 100
	listSaved = 3               // goes up when more of a film is kept, so a saved copy is read again
	listRetry = 5 * time.Minute // after a failed read
	listAtOne = 6               // requests at once
)

type listFilm struct {
	ID         int     `json:"id"`
	Title      string  `json:"title"`
	Overview   string  `json:"overview"`
	Poster     string  `json:"poster_path"`
	Backdrop   string  `json:"backdrop_path"`
	Date       string  `json:"release_date"`
	Vote       float64 `json:"vote_average"`
	Votes      int     `json:"vote_count"`
	Popularity float64 `json:"popularity"`
}

type listCopy struct {
	films   []listFilm
	read    time.Time
	tried   time.Time
	reading chan struct{} // closed when the read ends, nil when none runs
}

// Lists keeps a copy of each list and the IMDb numbers of its films. Both are written to disk, so they are there at once
// after a restart.
type Lists struct {
	Titles *titles.Finder
	Hours  time.Duration // how old a copy may get

	mu    sync.Mutex
	lists map[string]*listCopy // by list and page language
	imdb  map[int]string       // "" is a film without a number
	more  map[int]pictures     // what TMDB lacks, from the file beside the list
	full  map[string]filmPage  // pages of single films, by page language and number
	ages  map[int]string       // TMDB's age rating, "" is a film without one
	file  string
}

func NewLists(t *titles.Finder) *Lists {
	return &Lists{Titles: t, Hours: 24 * time.Hour, lists: map[string]*listCopy{}, imdb: map[int]string{}, more: map[int]pictures{}, full: map[string]filmPage{}, ages: map[int]string{}}
}

type savedLists struct {
	Version int                  `json:"version"`
	IMDb    map[int]string       `json:"imdb"`
	More    map[int]pictures     `json:"pictures"`
	Ages    map[int]string       `json:"ages"`
	Lists   map[string]savedList `json:"lists"`
}

type savedList struct {
	Read  time.Time  `json:"read"`
	Films []listFilm `json:"films"`
}

// Read sets the file and reads it.
func (l *Lists) Read(file string) {
	l.file = file
	var saved savedLists
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &saved) != nil {
		return
	}
	for id, n := range saved.IMDb {
		l.imdb[id] = n
	}
	for id, a := range saved.Ages {
		l.ages[id] = a
	}
	for id, p := range saved.More {
		l.more[id] = p
	}
	for key, x := range saved.Lists {
		if saved.Version != listSaved {
			x.Read = time.Time{} // shown at once and read again
		}
		l.lists[key] = &listCopy{films: x.Films, read: x.Read}
	}
}

func (l *Lists) write() {
	l.mu.Lock()
	defer l.mu.Unlock()
	saved := savedLists{Version: listSaved, IMDb: l.imdb, More: l.more, Ages: l.ages, Lists: map[string]savedList{}}
	for key, c := range l.lists {
		if c.films != nil {
			saved.Lists[key] = savedList{c.read, c.films}
		}
	}
	if b, err := json.Marshal(saved); err == nil && l.file != "" {
		if err := os.WriteFile(l.file, b, 0o600); err != nil {
			log.Printf("TMDB list: %v", err)
		}
	}
}

// films gives the copy of a list and reads it when it is old. Only the first read is waited for.
func (l *Lists) films(ctx context.Context, key, id, page string) []listFilm {
	l.mu.Lock()
	c := l.lists[id+page]
	if c == nil {
		c = &listCopy{}
		l.lists[id+page] = c
	}
	if c.reading == nil && time.Since(c.read) > l.Hours && time.Since(c.tried) > listRetry {
		c.reading, c.tried = make(chan struct{}), time.Now()
		go l.read(c, key, id, page)
	}
	reading, films := c.reading, c.films
	l.mu.Unlock()
	if films == nil && reading != nil { // the first time: wait for it; later the old copy is shown meanwhile
		select {
		case <-reading:
		case <-ctx.Done():
		}
		l.mu.Lock()
		films = c.films
		l.mu.Unlock()
	}
	return films
}

// entry is a film as the list shows it. l.mu is held.
func (l *Lists) entry(f listFilm) titles.Meta {
	x := l.more[f.ID]
	m := titles.Meta{ID: cmp.Or(l.imdb[f.ID], "tmdb:"+strconv.Itoa(f.ID)), Type: "movie", Name: f.Title, Description: f.Overview}
	if f.Poster != "" {
		m.Poster = tmdbImage + "w500" + f.Poster
		m.Background = tmdbImage + "w780" + f.Poster // better than a black screen
	}
	m.Poster = text.First(m.Poster, x.Poster)
	m.Background = text.First(x.Background, m.Background, x.Poster)
	if f.Backdrop != "" {
		m.Background = tmdbImage + "w1280" + f.Backdrop
	}
	if len(f.Date) >= 4 {
		m.ReleaseInfo = f.Date[:4]
	}
	if f.Votes > 0 {
		m.IMDbRating = strconv.FormatFloat(f.Vote, 'f', 1, 64)
	}
	return m
}

// allowed tells whether a film may be shown with this limit: rated at most that, or without a rating (about half of the
// films, the user wants them kept). l.mu is held.
func (l *Lists) allowed(film int, limit string) bool {
	rating := cmp.Or(l.more[film].Age, l.ages[film])
	if rating == "" || rating == "U" {
		return true
	}
	age, err := strconv.Atoi(strings.TrimSuffix(rating, "+"))
	most, _ := strconv.Atoi(limit)
	return err == nil && age <= most
}

// List is one page of the sorted list, with a limit without the films rated for older ones. It is false when the list could
// not be read yet, or the ratings a limit needs are still coming.
func (l *Lists) List(ctx context.Context, key, id, page, sorted, limit string, skip int) ([]titles.Meta, bool) {
	films := l.films(ctx, key, id, page)
	out := []titles.Meta{}
	if films == nil {
		return out, false
	}
	films = sortList(films, slices.Index(settings.ListSorts[page], sorted))
	l.mu.Lock()
	defer l.mu.Unlock()
	done := true
	if limit != "" {
		films = slices.DeleteFunc(films, func(f listFilm) bool { // films is sortList's own copy
			if _, known := l.ages[f.ID]; !known {
				done = false
			}
			return !l.allowed(f.ID, limit)
		})
	}
	for _, f := range films[min(skip, len(films)):min(skip+listPage, len(films))] {
		out = append(out, l.entry(f))
	}
	return out, done
}

// sortList returns a sorted copy; how is the place in settings.ListSorts, anything else is "best".
func sortList(films []listFilm, how int) []listFilm {
	out := slices.Clone(films)
	// Best: a rating counts as much as the votes behind it, with few votes it stays near the average.
	const weight = 25.0
	sum, rated := 0.0, 0
	for _, f := range out {
		if f.Votes > 0 {
			sum, rated = sum+f.Vote, rated+1
		}
	}
	mean := sum / float64(max(rated, 1))
	score := func(f listFilm) float64 { return (float64(f.Votes)*f.Vote + weight*mean) / (float64(f.Votes) + weight) }
	today := time.Now().Format(time.DateOnly)
	known := func(f listFilm) int { // without a date, or dated in the future: at the end
		if f.Date != "" && f.Date <= today {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b listFilm) int {
		switch how {
		case 1:
			return cmp.Or(cmp.Compare(known(a), known(b)), cmp.Compare(b.Date, a.Date))
		case 2:
			return cmp.Or(cmp.Compare(known(a), known(b)), cmp.Compare(a.Date, b.Date))
		case 3:
			return cmp.Compare(b.Votes, a.Votes)
		case 4:
			return cmp.Compare(b.Popularity, a.Popularity)
		}
		return cmp.Compare(score(b), score(a))
	})
	return out
}

// The script that keeps the list also collects from ČSFD the pictures TMDB lacks, and the age ratings.
var pictureFiles = map[string]string{"8744430": "https://raw.githubusercontent.com/nairdam88/coconut-for-sktorrent/data/czsk.json"}

type pictures struct {
	Poster     string `json:"poster,omitempty"`
	Background string `json:"background,omitempty"`
	Age        string `json:"age,omitempty"` // "U" or "12+"
}

// pictures reads that file. Without it the old pictures stay.
func (l *Lists) pictures(ctx context.Context, id string) {
	var file struct {
		Films map[int]pictures `json:"films"`
	}
	if pictureFiles[id] == "" {
		return
	}
	if err := l.Titles.Web.GetJSON(ctx, 20*time.Second, pictureFiles[id], nil, &file); err != nil || len(file.Films) == 0 {
		log.Printf("TMDB list %s: no extra pictures: %v", id, err)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.more = file.Films
}

// read gets the whole list, then the IMDb numbers and age ratings that are not known yet. It lives longer than a request.
func (l *Lists) read(c *listCopy, key, id, page string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	language := "sk-SK"
	if page == "en" {
		language = "en-US"
	}
	films, err := l.pages(ctx, key, id, language)
	l.mu.Lock()
	if err == nil {
		c.films, c.read = films, time.Now() // shown at once, the rest is added after
	} else {
		log.Printf("TMDB list %s not read: %v", id, err)
	}
	close(c.reading)
	c.reading = nil
	l.mu.Unlock()
	if err != nil {
		return
	}
	if page != "en" { // many films have no Slovak text, the Czech one reads as well
		if czech, err := l.pages(ctx, key, id, "cs-CZ"); err == nil {
			texts := map[int]string{}
			for _, f := range czech {
				texts[f.ID] = f.Overview
			}
			films = slices.Clone(films) // the shown copy is not changed
			for i := range films {
				films[i].Overview = text.First(films[i].Overview, texts[films[i].ID])
			}
		}
	}
	l.mu.Lock()
	c.films = films
	var missing []int
	for _, f := range films {
		_, number := l.imdb[f.ID]
		if _, rated := l.ages[f.ID]; !number || !rated {
			missing = append(missing, f.ID)
		}
	}
	l.mu.Unlock()
	l.pictures(ctx, id)
	defer l.write()
	if len(missing) == 0 {
		return
	}
	each(len(missing), func(i int) {
		var d struct {
			IMDb     string `json:"imdb_id"`
			Releases struct {
				Results []releases `json:"results"`
			} `json:"release_dates"`
		}
		if l.Titles.Keyed.TMDB(ctx, key, "movie/"+strconv.Itoa(missing[i]), &d, "append_to_response", "release_dates") == nil {
			l.mu.Lock()
			l.imdb[missing[i]] = d.IMDb
			l.ages[missing[i]] = ageRating(d.Releases.Results)
			l.mu.Unlock()
		}
	})
}

func (l *Lists) pages(ctx context.Context, key, id, language string) ([]listFilm, error) {
	get := func(page int) (films []listFilm, pages int, err error) {
		var data struct {
			Pages int        `json:"total_pages"`
			Items []listFilm `json:"items"`
		}
		err = l.Titles.Keyed.TMDB(ctx, key, "list/"+id, &data, "language", language, "page", strconv.Itoa(page))
		return data.Items, data.Pages, err
	}
	first, n, err := get(1)
	if err != nil {
		return nil, err
	}
	all := make([][]listFilm, max(n, 1))
	all[0] = first
	var mu sync.Mutex
	each(len(all)-1, func(i int) {
		films, _, e := get(i + 2)
		mu.Lock()
		defer mu.Unlock()
		all[i+1], err = films, cmp.Or(err, e)
	})
	return slices.Concat(all...), err
}

// each runs fn for 0..n-1, a few at once.
func each(n int, fn func(int)) {
	var wg sync.WaitGroup
	free := make(chan struct{}, listAtOne)
	for i := range n {
		free <- struct{}{}
		wg.Go(func() {
			defer func() { <-free }()
			fn(i)
		})
	}
	wg.Wait()
}
