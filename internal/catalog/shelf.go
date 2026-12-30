// Package catalog makes the lists for the home page and the row in Stremio's search.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"coconut/internal/disk"
	"coconut/internal/fetch"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// A rough filter, not a parental lock.
var (
	notForKids  = regexp.MustCompile(`south park|rick (?:and|&|a) morty|family guy|griffinovi|futurama|bojack|sausage party|klobasy|\barcher\b|big mouth|harley quinn|invincible|neporazitelny|hazbin|helluva|castlevania|chainsaw|attack on titan|\b1[58]\s?\+`)
	grownGenres = regexp.MustCompile(`horor|thriller|valecny|vojnovy|psycholog`)
)

func suitable(r torrent.Result, kids bool) bool {
	return !torrent.Adult(r) && !(kids && (notForKids.MatchString(text.Fold(r.Name)) || grownGenres.MatchString(text.Fold(strings.Join(r.Genres, " ")))))
}

// ---- The lists ----

const (
	perPage     = 24
	catalogPage = 5
	fullList    = 20              // fewer items than this and the next page is added
	freshWait   = 3 * time.Second // for a newer list; then the old one is shown
	AnswerTime  = 4 * time.Second // Nuvio gives up after 5
)

type Shelf struct {
	skt    *sktorrent.Client
	titles *titles.Finder
	mu     sync.Mutex
	pages  map[string]*shelfPage
	pace   *fetch.Limiter // lists come second to searches: at most 3 a minute, and only when nobody needs the place
	file   string         // the lists stay after a restart; an old list is better than none
}

type shelfPage struct {
	metas  []titles.Meta
	loaded time.Time
	retry  time.Time // after an error not sooner
	busy   chan struct{}
	waits  bool // nothing was asked yet, there is no free place
	wanted bool // somebody waits for it; otherwise it only fills a short list
}

func NewShelf(s *sktorrent.Client, t *titles.Finder) *Shelf {
	return &Shelf{skt: s, titles: t, pages: map[string]*shelfPage{}, pace: &fetch.Limiter{Max: 3, Window: 65 * time.Second, Pause: &fetch.Pause{}}}
}

type savedPage struct {
	Loaded   time.Time
	Metas    []titles.Meta
	Torrents map[string]*torrent.Result // by the id of the item
}

func (s *Shelf) Read(file string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.file = file
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	saved := map[string]savedPage{}
	json.Unmarshal(b, &saved) // a broken file only means loading again
	for key, p := range saved {
		if p.Metas == nil || settings.CatalogByID(strings.TrimRight(key, "0123456789")) == nil {
			continue
		}
		for i := range p.Metas {
			p.Metas[i].Torrent = p.Torrents[p.Metas[i].ID]
		}
		s.pages[key] = &shelfPage{metas: p.Metas, loaded: p.Loaded}
	}
}

// write is called with the lock held.
func (s *Shelf) write() {
	if s.file == "" {
		return
	}
	out := map[string]savedPage{}
	for key, x := range s.pages {
		if x.metas == nil {
			continue
		}
		p := savedPage{x.loaded, x.metas, map[string]*torrent.Result{}}
		for _, m := range x.metas {
			if m.Torrent != nil {
				p.Torrents[m.ID] = m.Torrent
			}
		}
		out[key] = p
	}
	b, err := json.Marshal(out)
	if err == nil {
		err = disk.WriteFile(s.file, b)
	}
	if err != nil {
		log.Printf("the lists were not saved: %v", err)
	}
}

// turn waits for a place. A page that only fills a short list starts when places stay free for the lists
// that people open: one here, and 3 of the 4 that guests have at SKTorrent. If somebody opens it meanwhile, it goes at once.
func (s *Shelf) turn(ctx context.Context, account sktorrent.Account, key string) error {
	ready := func() bool {
		s.mu.Lock()
		wanted := s.pages[key].wanted
		s.mu.Unlock()
		return wanted || s.pace.Free() > 1 && s.skt.Limits(account).Search.Free() > 3
	}
	for !ready() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	_, err := s.pace.Wait(ctx)
	return err
}

func (s *Shelf) load(ctx context.Context, account sktorrent.Account, c *settings.Catalog, number int) ([]titles.Meta, error) {
	if err := s.turn(ctx, account, c.ID+text.Itoa(number)); err != nil {
		return nil, err
	}
	if err := s.skt.Free(ctx, account, 3, func() bool { return true }); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.pages[c.ID+text.Itoa(number)].waits = false
	s.mu.Unlock()
	v := url.Values{}
	for k, x := range c.Params {
		v[k] = x
	}
	v.Set("page", text.Itoa(number))
	p, err := s.skt.Quiet(ctx, account, v, 3)
	if err != nil {
		return nil, err
	}
	if len(p.Items) == 0 && number == 0 {
		return nil, errors.New("empty page")
	}
	seen, items := map[string]bool{}, []torrent.Result{}
	for _, r := range p.Items { // more qualities of a film or episodes of a show are one item
		names, _, _ := torrent.SplitName(r.Name)
		key := text.First(text.Letters(text.Last(names)), r.Hash)
		if c.Direct {
			key = r.Hash
		}
		if suitable(r, c.Kids) && !seen[key] {
			seen[key] = true
			items = append(items, r)
		}
	}
	metas := make([]*titles.Meta, len(items))
	var wg sync.WaitGroup
	room := make(chan struct{}, 4)
	for i, r := range items {
		wg.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			metas[i] = s.item(ctx, c, r)
		})
	}
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	have, out := map[string]bool{}, []titles.Meta{}
	for n := range number {
		if x := s.pages[c.ID+text.Itoa(n)]; x != nil {
			for _, m := range x.metas {
				have[m.ID] = true
			}
		}
	}
	for _, m := range metas {
		if m != nil && !have[m.ID] {
			have[m.ID] = true
			out = append(out, *m)
		}
	}
	return out, nil
}

func (s *Shelf) item(ctx context.Context, c *settings.Catalog, r torrent.Result) *titles.Meta {
	names, year, episode := torrent.SplitName(r.Name)
	if !c.Direct && len(names) > 0 {
		if x := s.titles.AnyName(ctx, names, year, c.Kind); x != nil {
			return &titles.Meta{ID: x.ID, Type: c.Kind, Name: x.Name, Poster: text.First(x.Poster, titles.Poster(r.Hash)), ReleaseInfo: x.ReleaseInfo}
		}
		if c.Kind == "series" {
			if !episode {
				return nil // a whole season would play a random file
			}
			m := DirectMeta(r, "movie", "sk")
			return &m
		}
	}
	m := DirectMeta(r, c.Kind, "sk")
	return &m
}

// page returns what it has at once and loads a newer list in the background. Nothing is loaded until somebody opens it.
// The lists are shared by all setups; keep says how old this one accepts.
func (s *Shelf) page(account sktorrent.Account, c *settings.Catalog, number int, keep time.Duration, wanted bool) *shelfPage {
	key := c.ID + text.Itoa(number)
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.pages[key]
	if x == nil {
		x = &shelfPage{}
		s.pages[key] = x
	}
	x.wanted = wanted || x.wanted && x.busy != nil
	if x.busy == nil && time.Now().After(x.retry) && time.Since(x.loaded) >= keep {
		busy := make(chan struct{})
		x.busy, x.waits = busy, true
		go func() {
			ctx, cancel := context.WithTimeout(sktorrent.For(context.Background(), "list"), 15*time.Minute)
			defer cancel()
			metas, err := s.load(ctx, account, c, number)
			s.mu.Lock()
			if err != nil {
				log.Printf("catalogue %s: %v", key, err)
				x.retry = time.Now().Add(time.Minute)
			} else {
				x.metas, x.loaded = metas, time.Now()
				s.write()
			}
			x.busy = nil
			s.mu.Unlock()
			close(busy)
		}()
	}
	return &shelfPage{metas: x.metas, busy: x.busy}
}

// List answers in time for the players; done is false when the list is not ready yet.
func (s *Shelf) List(ctx context.Context, account sktorrent.Account, c *settings.Catalog, skip int, keep time.Duration) (metas []titles.Meta, done bool) {
	number, sum := 0, 0
	s.mu.Lock()
	for ; number < catalogPage && sum < skip; number++ { // the players send how many items they already have
		if x := s.pages[c.ID+text.Itoa(number)]; x != nil && x.metas != nil {
			sum += len(x.metas)
		} else {
			sum += perPage
		}
	}
	s.mu.Unlock()
	if number >= catalogPage {
		return []titles.Meta{}, true
	}
	x := s.page(account, c, number, keep, true)
	if x.busy != nil {
		if x.metas != nil {
			short, cancel := context.WithTimeout(ctx, freshWait)
			defer cancel()
			ctx = short
		}
		select {
		case <-x.busy:
			x = s.page(account, c, number, keep, true)
		case <-ctx.Done():
			s.mu.Lock()
			waits := s.pages[c.ID+text.Itoa(number)].waits
			s.mu.Unlock()
			if waits && x.metas == nil {
				s.skt.Web.Tell(fetch.Limit{Who: "SKTorrent", Why: "list"})
			}
		}
	}
	if x.metas == nil {
		return []titles.Meta{}, false
	}
	// One page can be all episodes of a few shows. Then the next pages fill the list, in the background when they are not there yet.
	metas, done = slices.Clone(x.metas), true
	for number++; len(metas) < fullList && number < catalogPage; number++ {
		next := s.page(account, c, number, keep, false)
		if next.metas == nil {
			return metas, false
		}
		for _, m := range next.metas { // a page loaded at another time can repeat an item
			if !slices.ContainsFunc(metas, func(x titles.Meta) bool { return x.ID == m.ID }) {
				metas = append(metas, m)
			}
		}
	}
	return metas, done
}
