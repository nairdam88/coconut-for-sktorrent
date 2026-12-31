package catalog

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

const guessed = 20 // a whole season in one pack that does not say how many episodes it has

var (
	episodeMark = regexp.MustCompile(`(?i)\bS(\d{1,2})[._-]?E(\d{1,3})(?:\s*-\s*E?(\d{1,3})\b)?`)
	crossMark   = regexp.MustCompile(`\b(\d{1,2})x(\d{2,3})\b`)
	bareRange   = regexp.MustCompile(`(?i)\bE(\d{1,3})\s*-\s*E?(\d{1,3})\b`) // "E01-E47" without a season
)

type Discover struct {
	skt       *sktorrent.Client
	titles    *titles.Finder
	mu        sync.Mutex
	latest    map[string]typing // what each link typed last
	complete  []typed           // searches that fitted on one page
	suggested []suggested       // suggestions that were not cut
	wanted    map[string]picture
	hashes    map[string]string  // the torrent that has the picture of a title
	rows      *fetch.Cache[bool] // searches for pictures
	secret    string             // in the addresses of pictures, new at every start
	groups    map[string]*knownGroup
	older     map[string]*olderSeasons
	searches  *fetch.Cache[sktorrent.Page]
	Typing    time.Duration
	Quiet     time.Duration // no letter for so long, or longer for who types slowly: the text is finished
}

type typed struct {
	account, text string
	page          sktorrent.Page
	at            time.Time
}

type knownGroup struct {
	*group
	full      bool // there are more torrents than the page showed
	suggested bool // SKTorrent's suggestions know it
	at        time.Time
}

const freshTime = 10 * time.Minute

func NewDiscover(s *sktorrent.Client, t *titles.Finder) *Discover {
	return &Discover{skt: s, titles: t, latest: map[string]typing{}, wanted: map[string]picture{}, hashes: map[string]string{}, rows: fetch.NewCache[bool](200), secret: rand.Text(), groups: map[string]*knownGroup{}, older: map[string]*olderSeasons{}, searches: fetch.NewCache[sktorrent.Page](200), Typing: 300 * time.Millisecond, Quiet: time.Second}
}

// torrents searches once there is a free place. An answer that comes too late is ready the next time.
func (d *Discover) torrents(ctx context.Context, a sktorrent.Account, typing string, still func() bool) (sktorrent.Page, error) {
	low, all := strings.ToLower(typing), text.Letters(typing)
	d.mu.Lock()
	for _, x := range d.complete { // while a word is being typed, a shorter search may have found everything
		if x.account == a.Key() && time.Since(x.at) < freshTime && strings.HasPrefix(low, x.text) {
			d.mu.Unlock()
			return sktorrent.Page{Items: text.Filter(x.page.Items, func(r torrent.Result) bool { return strings.Contains(text.Letters(r.Name), all) })}, nil
		}
	}
	d.mu.Unlock()
	return d.searches.Get(ctx, a.Key()+"|"+low, 2*time.Minute, func(ctx context.Context) (sktorrent.Page, time.Duration, error) {
		for try := 0; ; try++ {
			d.skt.Limits(a).Search.Tell()
			if err := d.skt.Free(ctx, a, 1, still); err != nil {
				return sktorrent.Page{}, 0, err
			}
			p, err := d.skt.Search(ctx, a, typing, "0")
			if try == 0 && fetch.Waiting(err) {
				continue // not the same as "nothing found"
			}
			if err != nil {
				return p, 0, err
			}
			if p.Full && still() {
				p = d.second(ctx, a, typing, p)
			}
			d.remember(p.Items)
			d.mu.Lock()
			if !p.Full {
				d.complete = append(d.complete, typed{a.Key(), low, p, time.Now()})
				d.complete = d.complete[max(0, len(d.complete)-100):]
			}
			d.mu.Unlock()
			return p, freshTime, nil
		}
	})
}

const secondWait = 2500 * time.Millisecond

// second adds the next page. The first one holds only the 24 newest torrents, and episodes of one show can fill
// it: Únos (2017) was the 38th. One place stays free for opening what was found.
func (d *Discover) second(ctx context.Context, a sktorrent.Account, typing string, p sktorrent.Page) sktorrent.Page {
	if d.skt.Limits(a).Search.Free() < 2 {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, secondWait)
	defer cancel()
	next, err := d.skt.Search(ctx, a, typing, "1")
	if err != nil {
		return p // the first page alone is better than nothing
	}
	items := slices.Clone(p.Items)
	for _, r := range next.Items {
		if !slices.ContainsFunc(items, func(x torrent.Result) bool { return x.Hash == r.Hash }) {
			items = append(items, r)
		}
	}
	return sktorrent.Page{Items: items, Full: next.Full}
}

func (d *Discover) keep(list []*group, full, suggested bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.groups) > 1000 {
		clear(d.groups)
	}
	for _, g := range list {
		x, key := &knownGroup{g, full, suggested, time.Now()}, g.kind+"|"+g.id()
		if old := d.groups[key]; old != nil && suggested { // a suggestion only adds episodes
			x = &knownGroup{old.with(g.seasons), old.full || full, true, old.at}
		} else if old != nil && old.suggested {
			x = &knownGroup{g.with(old.seasons), old.full || full, true, x.at}
		}
		d.groups[key] = x
	}
}

// Results answers a search. Stremio asks for films and shows separately, some players after every letter.
func (d *Discover) Results(ctx context.Context, token string, a sktorrent.Account, typing, kind string) (metas []titles.Meta, done bool) {
	ctx = sktorrent.For(ctx, "typing")
	if hash := directHash(typing); hash != "" {
		return d.direct(ctx, a, hash, kind)
	}
	typing = strings.TrimSpace(text.SpaceRe.ReplaceAllString(typing, " "))
	if r := []rune(typing); len(r) > 80 {
		typing = string(r[:80])
	}
	typing = text.Plain(typing)
	x := d.typed(token, typing)
	if len(text.Letters(typing)) < 3 {
		return []titles.Meta{}, true
	}
	still := func() bool { return d.still(token, typing) }
	if !x.letters { // more letters may come. Suggestions need no waiting, the older questions are dropped there
		select {
		case <-time.After(d.Typing):
		case <-ctx.Done():
		}
		if !still() {
			return []titles.Meta{}, false
		}
	}
	ofKind := func(list []*group) []*group { return text.Filter(list, func(g *group) bool { return g.kind == kind }) }
	var list []*group
	if x.letters {
		names, all := d.names(ctx, typing)
		found := suggestedGroups(names)
		d.keep(found, !all, true)
		if list = ofKind(found); len(found) > 0 && len(list) == 0 {
			return []titles.Meta{}, true // everything is of the other kind
		}
		if len(found) == 0 && !d.quiet(ctx, token, x) {
			return []titles.Meta{}, false
		}
	}
	if len(list) == 0 {
		var more []*group
		var wg sync.WaitGroup
		if !x.letters {
			wg.Go(func() {
				names, all := d.names(ctx, typing)
				more = suggestedGroups(names)
				d.keep(more, !all, true)
			})
		}
		p, err := d.torrents(ctx, a, typing, still)
		list = groups(p.Items)
		if err == nil {
			d.keep(list, p.Full, false)
		}
		wg.Wait()
		for _, g := range more {
			if !slices.ContainsFunc(list, func(x *group) bool { return x.key == g.key }) {
				list = append(list, g)
			}
		}
		if list = ofKind(list); err != nil && len(list) == 0 {
			return []titles.Meta{}, false
		}
	}
	wanted := text.Letters(typing)
	rank := func(g *group) int {
		best := 2
		for _, n := range g.names {
			if l := text.Letters(n); l == wanted {
				best = 0
			} else if strings.HasPrefix(l, wanted) {
				best = min(best, 1)
			}
		}
		return best
	}
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i]) < rank(list[j]) })
	metas = []titles.Meta{}
	for _, g := range list {
		m := g.meta()
		if g.hash == "" {
			m.Poster = d.pictureOf(picture{g: g, account: a, token: token, typed: x})
		}
		metas = append(metas, m)
	}
	return metas, true
}

// ---- Seasons that did not fit on the first page ----

type olderSeasons struct {
	seasons map[int]season
	at      time.Time
	busy    bool
	started chan struct{} // closed when the first season is known
}

// fill finds the older seasons of a long show. One search from the oldest torrent tells where the show begins,
// so all seasons can be shown at once with a guessed length; the exact one comes later, one search per season.
func (d *Discover) fill(a sktorrent.Account, g *knownGroup) *olderSeasons {
	d.mu.Lock()
	defer d.mu.Unlock()
	x := d.older[g.key]
	if x != nil && (x.busy || time.Since(x.at) < 24*time.Hour) {
		return x
	}
	before := map[int]season{}
	if x != nil {
		before = x.seasons
	}
	if len(d.older) > 200 {
		clear(d.older)
	}
	x = &olderSeasons{seasons: before, busy: true, started: make(chan struct{})}
	d.older[g.key] = x
	go func() {
		ctx, cancel := context.WithTimeout(sktorrent.For(context.Background(), "page"), time.Hour)
		defer cancel()
		err := d.findOlder(ctx, a, g, x)
		d.mu.Lock()
		defer d.mu.Unlock()
		if x.busy, x.at = false, time.Now(); err != nil {
			log.Printf("episodes of %s: %v", g.names[0], err)
			x.at = time.Now().Add(-24*time.Hour + 10*time.Minute) // try again in 10 minutes
		}
	}()
	return x
}

func (d *Discover) findOlder(ctx context.Context, a sktorrent.Account, g *knownGroup, x *olderSeasons) error {
	started := sync.OnceFunc(func() { close(x.started) })
	defer started()
	find := func(name, by string, places int) (map[int]season, error) {
		p, err := d.skt.Quiet(ctx, a, url.Values{"search": {text.Plain(name)}, "category": {"0"}, "active": {"0"}, "order": {"data"}, "by": {by}, "page": {"0"}}, places)
		for _, o := range groups(p.Items) {
			if o.key == g.key {
				return o.seasons, err
			}
		}
		return nil, err
	}
	// Suggestions know a whole season and cost no search, but only when it has fewer names than they give at most.
	suggest := func(s int) (seasons map[int]season, all bool) {
		names, err := d.skt.Suggest(ctx, text.Plain(g.names[0])+" S"+text.Pad(s), func() bool { return true })
		for _, o := range suggestedGroups(names) {
			if o.key == g.key {
				seasons = o.seasons
			}
		}
		return seasons, err == nil && len(names) < sktorrent.SuggestMost
	}
	var old map[int]season
	var err error
	if g.suggested {
		old, _ = suggest(1)
	}
	if old == nil && (a.OK() || !g.suggested) { // guests have too few searches
		old, err = find(g.names[0], "ASC", 1) // the open page waits for this one
	}
	if err != nil {
		return err
	}
	newest, length := slices.Max(slices.Collect(maps.Keys(g.seasons))), 0
	for _, s := range g.seasons {
		length = max(length, s.last)
	}
	begin, sure := 1, len(old) > 0
	if sure {
		begin = slices.Min(slices.Collect(maps.Keys(old)))
	}
	var missing []int
	d.mu.Lock()
	for s := newest - 1; s >= begin && len(missing) < 30; s-- {
		if _, ok := g.seasons[s]; ok {
			continue
		}
		missing = append(missing, s)
		if _, ok := x.seasons[s]; sure && !ok {
			x.seasons[s] = season{length, true}
		}
	}
	d.mu.Unlock()
	started()
	empty := 0
	for _, s := range missing {
		var got map[int]season
		all := false
		if g.suggested {
			select {
			case <-time.After(2 * sktorrent.SuggestGap): // somebody may be typing
			case <-ctx.Done():
			}
			got, all = suggest(s)
		}
		if !all {
			got, err = find(g.names[0]+" S"+text.Pad(s), "DESC", 3)
		}
		if err != nil {
			return err
		}
		d.mu.Lock()
		if y, ok := got[s]; ok {
			x.seasons[s], empty = y, 0
		} else {
			delete(x.seasons, s)
			empty++
		}
		d.mu.Unlock()
		if empty >= 3 && !sure {
			break
		}
	}
	return nil
}

// ---- The page of a film or show ----

func (d *Discover) Meta(ctx context.Context, a sktorrent.Account, page string, r titles.Request, kind string, better func(*titles.Meta)) (m titles.Meta, done bool) {
	ctx = sktorrent.For(ctx, "page")
	key := kind + "|" + r.ID
	wanted := groupKey(kind, r.Names, r.Year)
	found := func(p sktorrent.Page, known *knownGroup) bool {
		d.remember(p.Items)
		for _, g := range groups(p.Items) {
			if g.key == wanted {
				x := &knownGroup{g, p.Full, false, time.Now()}
				if known != nil {
					x = &knownGroup{g.with(known.seasons), p.Full || known.full, true, time.Now()}
				}
				d.mu.Lock()
				d.groups[key] = x
				d.mu.Unlock()
				return true
			}
		}
		return false
	}
	name := text.Plain(r.Names[0])
	load := func(ctx context.Context) {
		if p, err := d.torrents(ctx, a, name, func() bool { return true }); err == nil {
			found(p, nil)
		}
	}
	read := func() *knownGroup { d.mu.Lock(); defer d.mu.Unlock(); return d.groups[key] }
	g := read()
	if g == nil {
		load(ctx)
		g = read()
	} else if g.hash == "" { // only suggested so far. Playing asks for the same pages, so they are not lost
		if kind == "series" && g.full {
			d.fill(a, g)
		}
		for _, what := range []string{name, name + " " + text.Itoa(r.Year)} {
			p, err := d.skt.Search(ctx, a, what, "0")
			if err != nil || found(p, g) || !p.Full || r.Year == 0 {
				break
			}
		}
		if x := read(); x != nil {
			g = x
		}
	} else if time.Since(g.at) > freshTime {
		go load(context.WithoutCancel(ctx)) // a new episode shows the next time
	}
	if g == nil {
		m = (&group{kind: kind, names: r.Names, year: r.Year}).meta()
		if m.ID = r.ID; kind == "series" {
			m.Videos = []titles.Video{}
		}
		return m, false
	}
	m = g.meta()
	m.ID = r.ID
	var about *sktorrent.Details
	var imdb *titles.Meta
	var wg sync.WaitGroup
	if g.hash != "" && (a.OK() || d.skt.Limits(a).Search.Free() > 1) { // the last place of a guest is for playing
		wg.Go(func() { about, _ = d.skt.Details(ctx, a, g.hash) })
	}
	if kind == "movie" {
		wg.Go(func() { imdb = d.titles.Film(ctx, r.Names, r.Year) })
		wg.Wait()
		done := about != nil && imdb != nil
		if imdb != nil {
			x := *imdb // the kept one is not changed
			better(&x)
			imdb = &x
		}
		return Describe(m, about, imdb, page, ""), done
	}
	seasons, done := maps.Clone(g.seasons), true
	if g.full {
		x := d.fill(a, g)
		select {
		case <-x.started:
		case <-ctx.Done():
		}
		d.mu.Lock()
		for n, y := range x.seasons {
			addSeason(seasons, n, y)
		}
		done = !x.busy
		d.mu.Unlock()
	}
	wg.Wait()
	m.Videos = videosOf(r.ID, seasons, page)
	note := "Zoznam epizód je poskladaný zo SKTorrentu, niektoré tam byť nemusia."
	if page == "en" {
		note = "The list of episodes is put together from SKTorrent, some may not be there."
	}
	return Describe(m, about, nil, page, note), done && about != nil
}

func videosOf(id string, seasons map[int]season, page string) []titles.Video {
	out := []titles.Video{}
	name, guess := "Epizóda", "Počet epizód v tejto sérii je len odhad."
	if page == "en" {
		name, guess = "Episode", "The number of episodes in this season is only a guess."
	}
	for _, s := range slices.Sorted(maps.Keys(seasons)) {
		x := seasons[s]
		for e := 1; e <= x.last; e++ {
			v := titles.Video{ID: fmt.Sprintf("%s:%d:%d", id, s, e), Title: fmt.Sprintf("%s %d", name, e), Season: s, Episode: e}
			if x.guess {
				v.Overview = guess
			}
			out = append(out, v)
		}
	}
	return out
}
