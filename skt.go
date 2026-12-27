package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html"
	"io"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const sktURL = "https://sktorrent.eu/torrent/"

// Account is an SKTorrent login. The password itself is never kept, only the cookie the site gives.
type Account struct {
	UID  string `json:"uid"`
	Pass string `json:"pass"`
	Name string `json:"name"`
}

func (a Account) ok() bool { return a.UID != "" && a.Pass != "" }

func (a Account) key() string {
	if !a.ok() {
		return ""
	}
	sum := sha256.Sum256([]byte(a.UID + ":" + a.Pass))
	return hex.EncodeToString(sum[:])
}

// Result is one torrent from the search page.
type Result struct {
	Hash     string
	Name     string
	Category string
	Genres   []string
	Size     int64
	Seeds    int
}

type page struct {
	items []Result
	full  bool // there may be more on the next page
}

type skt struct {
	web      *web
	guests   *limits
	mu       sync.Mutex
	accounts map[string]*limits
	login    *limiter
	pages    *cache[page]
	torrents *cache[*Torrent]
	about    *cache[*details]
	health   *cache[health]
}

func newSKT(w *web) *skt {
	s := &skt{web: w, guests: newLimits(4), accounts: map[string]*limits{}, login: &limiter{gap: 2 * time.Second, max: 20, window: 10 * time.Minute, pause: &pause{}},
		pages: newCache[page](2000), torrents: newCache[*Torrent](300), about: newCache[*details](1000), health: newCache[health](100)}
	s.explain(s.guests, false)
	s.login.told = func(_ bool, wait time.Duration) { w.tell(limit{who: "SKTorrent", why: "login", wait: wait}) }
	return s
}

func (s *skt) limits(a Account) *limits {
	if !a.ok() {
		return s.guests
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.accounts[a.key()]
	if l == nil {
		l = newLimits(9)
		s.explain(l, true)
		s.accounts[a.key()] = l
	}
	return l
}

// explain tells the debug page about the limits, with a word for the advice that fits.
func (s *skt) explain(l *limits, account bool) {
	who := "guest"
	if account {
		who = "account"
	}
	if searchLimit >= 0 {
		who = "own" // set by the owner of the server, a login does not change it
	}
	told := func(limited bool, wait time.Duration) {
		why := who
		if limited {
			why += "429"
		}
		s.web.tell(limit{who: "SKTorrent", why: why, wait: wait, most: l.search.max})
	}
	l.search.told, l.files.told = told, told
}

func (s *skt) header(a Account) map[string]string {
	h := map[string]string{"Referer": sktURL}
	if a.ok() {
		h["Cookie"] = "uid=" + a.UID + "; pass=" + a.Pass
	}
	return h
}

var (
	cellRe     = regexp.MustCompile(`(?i)<td\b`)
	linkRe     = regexp.MustCompile(`(?i)<a\s[^>]*?href="?details\.php\?[^">]*?\bid=([a-f0-9]{40})\b[^">]*"?[^>]*?\stitle="([^"]*)"`)
	boldRe     = regexp.MustCompile(`(?is)<b>(.*?)</b>`)
	genreRe    = regexp.MustCompile(`(?is)<a\s[^>]*zaner=[^>]*>(.*?)</a>`)
	cellSizeRe = regexp.MustCompile(`(?i)Velkost\s([^|<]+)`)
	seedsRe    = regexp.MustCompile(`(?i)Odosielaju\s*:\s*(\d+)`)
	prefixRe   = regexp.MustCompile(`(?i)^Stiahni si\s*`)
)

var videoCategories = []string{"film", "seri", "dokum", "tv"}

func isVideo(r Result) bool {
	cat := fold(r.Category)
	return len(filter(videoCategories, func(x string) bool { return strings.Contains(cat, x) })) > 0
}

func parsePage(b []byte) page {
	var p page
	seen := map[string]bool{}
	cells := cellRe.Split(string(b), -1)
	for _, cell := range cells {
		m := linkRe.FindStringSubmatch(cell)
		// The box with the latest comments links to torrents too, but without these words.
		if m == nil || seen[m[1]] || !prefixRe.MatchString(m[2]) {
			continue
		}
		hash := strings.ToLower(m[1])
		seen[hash] = true
		r := Result{Hash: hash, Name: strings.TrimSpace(prefixRe.ReplaceAllString(html.UnescapeString(m[2]), ""))}
		if c := boldRe.FindStringSubmatch(cell); c != nil {
			r.Category = htmlText(c[1])
		}
		if len(r.Name) >= len(r.Category) && strings.EqualFold(r.Name[:len(r.Category)], r.Category) {
			r.Name = strings.TrimSpace(r.Name[len(r.Category):])
		}
		for _, g := range genreRe.FindAllStringSubmatch(cell, -1) {
			r.Genres = append(r.Genres, htmlText(g[1]))
		}
		if v := cellSizeRe.FindStringSubmatch(cell); v != nil {
			r.Size = parseSize(v[1])
		}
		if v := seedsRe.FindStringSubmatch(cell); v != nil {
			r.Seeds = atoi(v[1])
		}
		p.items = append(p.items, r)
	}
	p.full = len(seen) >= 20 // a page holds 24
	return p
}

var exactQuery = regexp.MustCompile(` S\d{2,3}E\d{2,4}$`)

func (s *skt) page(ctx context.Context, a Account, v url.Values, ttl time.Duration) (page, error) {
	return s.pages.get(ctx, a.key()+"|"+strings.ToLower(v.Encode()), 25*time.Second, func(ctx context.Context) (page, time.Duration, error) {
		var p page
		err := s.limits(a).search.do(ctx, func() error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			b, _, err := s.web.send(ctx, "GET", sktURL+"torrents_v2.php?"+v.Encode(), s.header(a), nil)
			p = parsePage(b)
			s.limits(a).note(b, err)
			return err
		})
		return p, ttl, err
	})
}

// search returns one page of films and shows, the newest first.
func (s *skt) search(ctx context.Context, a Account, text string, number string) (page, error) {
	if len(strings.TrimSpace(text)) < 2 {
		return page{}, nil
	}
	ttl := 10 * time.Minute
	if exactQuery.MatchString(text) {
		ttl = 2 * time.Hour
	}
	p, err := s.page(ctx, a, url.Values{"search": {text}, "category": {"0"}, "active": {"0"}, "order": {"data"}, "by": {"DESC"}, "page": {number}}, ttl)
	p.items = filter(p.items, isVideo)
	return p, err
}

// free waits until n more searches could go out. It gives up when the answer is no longer wanted.
func (s *skt) free(ctx context.Context, a Account, n int, still func() bool) error {
	for l := s.limits(a).search; l.free() < n; {
		select {
		case <-ctx.Done():
			return errBusy
		case <-time.After(500 * time.Millisecond):
		}
		if !still() {
			return errTypedOn
		}
	}
	return nil
}

// quiet is for work in the background: it starts only when more places than it needs are free,
// so it does not hold up the searches people wait for.
func (s *skt) quiet(ctx context.Context, a Account, v url.Values, places int) (page, error) {
	for try := 0; ; try++ {
		if err := s.free(ctx, a, places, func() bool { return true }); err != nil {
			return page{}, err
		}
		p, err := s.page(ctx, a, v, 10*time.Minute)
		if try == 0 && waiting(err) {
			continue
		}
		if v.Get("search") != "" {
			p.items = filter(p.items, isVideo)
		}
		return p, err
	}
}

var errNotTorrent = errors.New("SKTorrent did not give this .torrent file")

// torrent downloads the .torrent file. SKTorrent gives it only to people who are logged in.
func (s *skt) torrent(ctx context.Context, a Account, hash string) (*Torrent, error) {
	if !a.ok() {
		return nil, errNotTorrent
	}
	return s.torrents.get(ctx, a.key()+"|"+hash, 20*time.Second, func(ctx context.Context) (*Torrent, time.Duration, error) {
		var t *Torrent
		err := s.limits(a).files.do(ctx, func() error {
			b, _, err := s.web.send(ctx, "GET", query(sktURL+"download.php", "id", hash), s.header(a), nil)
			if err != nil {
				return err
			}
			if t, err = parseTorrent(b); err != nil || t.Hash != hash {
				return errNotTorrent // a login page or another file
			}
			return nil
		})
		return t, 24 * time.Hour, err
	})
}

var errLogin = errors.New("wrong SKTorrent name or password")

func (s *skt) signIn(ctx context.Context, name, password string) (Account, error) {
	a := Account{Name: name}
	err := s.login.do(ctx, func() error {
		form := url.Values{"uid": {name}, "pwd": {password}}
		h := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Referer": sktURL}
		_, res, err := s.web.send(context.WithValue(ctx, noRedirect{}, true), "POST", sktURL+"login.php", h, io.Reader(strings.NewReader(form.Encode())))
		if err != nil {
			return err
		}
		for _, c := range res.Cookies() {
			switch c.Name {
			case "uid":
				a.UID = c.Value
			case "pass":
				a.Pass = c.Value
			}
		}
		return nil
	})
	if err == nil && !a.ok() {
		err = errLogin
	}
	return a, err
}
