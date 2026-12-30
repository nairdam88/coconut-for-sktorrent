// Package sktorrent reads the pages of SKTorrent.
package sktorrent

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
	"sync/atomic"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/text"
	"coconut/internal/torrent"
)

var errTypedOn = errors.New("the text has changed")

const URL = "https://sktorrent.eu/torrent/"

// Account is an SKTorrent login. The password itself is never kept, only the cookie the site gives.
type Account struct {
	UID  string `json:"uid"`
	Pass string `json:"pass"`
	Name string `json:"name"`
}

func (a Account) OK() bool { return a.UID != "" && a.Pass != "" }

var cookieRe = regexp.MustCompile(`^[\w%.+/=-]{1,200}$`)

// Clean is for a login from a file: only what can be a cookie, so nothing else gets into a request.
func (a Account) Clean() Account {
	if !cookieRe.MatchString(a.UID) || !cookieRe.MatchString(a.Pass) {
		return Account{}
	}
	if a.Name = strings.TrimSpace(a.Name); a.Name == "" || len(a.Name) > 100 {
		a.Name = a.UID
	}
	return a
}

func (a Account) Key() string {
	if !a.OK() {
		return ""
	}
	sum := sha256.Sum256([]byte(a.UID + ":" + a.Pass))
	return hex.EncodeToString(sum[:])
}

type Page struct {
	Items []torrent.Result
	Full  bool // there may be more on the next page
}

type Client struct {
	Web      *fetch.Client
	guests   *limits
	mu       sync.Mutex
	accounts map[string]*limits
	login    *fetch.Limiter
	pages    *fetch.Cache[Page]
	torrents *fetch.Cache[*torrent.Torrent]
	about    *fetch.Cache[*Details]
	health   *fetch.Cache[Health]
	names    *fetch.Cache[[]string]
	suggest  *fetch.Limiter
	Asked    func(why, what string, found int, err error) // for the debug page
	noNames  atomic.Int64                                 // until when the suggestions are not asked
}

func New(w *fetch.Client) *Client {
	s := &Client{Web: w, guests: newLimits(4), accounts: map[string]*limits{}, login: &fetch.Limiter{Gap: 2 * time.Second, Max: 20, Window: 10 * time.Minute, Pause: &fetch.Pause{}},
		pages: fetch.NewCache[Page](2000), torrents: fetch.NewCache[*torrent.Torrent](300), about: fetch.NewCache[*Details](1000), health: fetch.NewCache[Health](100), names: fetch.NewCache[[]string](300)}
	s.suggest = &fetch.Limiter{Gap: SuggestGap, Pause: s.guests.Search.Pause}
	s.explain(s.guests, false)
	s.login.Told = func(_ bool, wait time.Duration) { w.Tell(fetch.Limit{Who: "SKTorrent", Why: "login", Wait: wait}) }
	return s
}

func (s *Client) Limits(a Account) *limits {
	if !a.OK() {
		return s.guests
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.accounts[a.Key()]
	if l == nil {
		l = newLimits(9)
		if SearchLimit < 0 {
			l.Search.Top = mostSearches // a login looks for its own limit
		}
		s.explain(l, true)
		s.accounts[a.Key()] = l
	}
	return l
}

// explain tells the debug page about the limits, with a word for the advice that fits.
func (s *Client) explain(l *limits, account bool) {
	who := "guest"
	if account {
		who = "account"
	}
	if SearchLimit >= 0 {
		who = "own" // set by the owner of the server, a login does not change it
	}
	told := func(limited bool, wait time.Duration) {
		why := who
		if limited {
			why += "429"
		}
		s.Web.Tell(fetch.Limit{Who: "SKTorrent", Why: why, Wait: wait, Most: l.Search.Most()})
	}
	l.Search.Told, l.Files.Told = told, told
}

func (s *Client) header(a Account) map[string]string {
	h := map[string]string{"Referer": URL}
	if a.OK() {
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

func isVideo(r torrent.Result) bool {
	cat := text.Fold(r.Category)
	return len(text.Filter(videoCategories, func(x string) bool { return strings.Contains(cat, x) })) > 0
}

func parsePage(b []byte) Page {
	var p Page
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
		r := torrent.Result{Hash: hash, Name: strings.TrimSpace(prefixRe.ReplaceAllString(html.UnescapeString(m[2]), ""))}
		if c := boldRe.FindStringSubmatch(cell); c != nil {
			r.Category = text.HTMLText(c[1])
		}
		if len(r.Name) >= len(r.Category) && strings.EqualFold(r.Name[:len(r.Category)], r.Category) {
			r.Name = strings.TrimSpace(r.Name[len(r.Category):])
		}
		for _, g := range genreRe.FindAllStringSubmatch(cell, -1) {
			r.Genres = append(r.Genres, text.HTMLText(g[1]))
		}
		if v := cellSizeRe.FindStringSubmatch(cell); v != nil {
			r.Size = text.ParseSize(v[1])
		}
		if v := seedsRe.FindStringSubmatch(cell); v != nil {
			r.Seeds = text.Atoi(v[1])
		}
		p.Items = append(p.Items, r)
	}
	p.Full = len(seen) >= 20 // a page holds 24
	return p
}

var exactQuery = regexp.MustCompile(` S\d{2,3}E\d{2,4}$`)

func (s *Client) page(ctx context.Context, a Account, v url.Values, ttl time.Duration) (Page, error) {
	return s.pages.Get(ctx, a.Key()+"|"+strings.ToLower(v.Encode()), 25*time.Second, func(ctx context.Context) (Page, time.Duration, error) {
		var p Page
		err := s.Limits(a).Search.Do(ctx, func() error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			b, _, err := s.Web.Send(ctx, "GET", URL+"torrents_v2.php?"+v.Encode(), s.header(a), nil)
			p = parsePage(b)
			s.Limits(a).note(b, err)
			return err
		})
		what := v.Get("search")
		if what == "" {
			what = "category " + v.Get("category") + ", " + v.Get("order")
		}
		if n := v.Get("page"); n != "" && n != "0" {
			what += " · +" + n
		}
		s.ask(ctx, "", what, len(p.Items), err)
		return p, ttl, err
	})
}

// Search returns one page of films and shows, the newest first.
func (s *Client) Search(ctx context.Context, a Account, what string, number string) (Page, error) {
	if len(strings.TrimSpace(what)) < 2 {
		return Page{}, nil
	}
	ttl := 10 * time.Minute
	if exactQuery.MatchString(what) {
		ttl = 2 * time.Hour
	}
	p, err := s.page(ctx, a, url.Values{"search": {what}, "category": {"0"}, "active": {"0"}, "order": {"data"}, "by": {"DESC"}, "page": {number}}, ttl)
	p.Items = text.Filter(p.Items, isVideo)
	return p, err
}

// Free waits until n more searches could go out. It gives up when the answer is no longer wanted.
func (s *Client) Free(ctx context.Context, a Account, n int, still func() bool) error {
	for l := s.Limits(a).Search; l.Free() < n; {
		select {
		case <-ctx.Done():
			return fetch.ErrBusy
		case <-time.After(500 * time.Millisecond):
		}
		if !still() {
			return errTypedOn
		}
	}
	return nil
}

// Quiet is for work in the background: it starts only when more places than it needs are free,
// so it does not hold up the searches people wait for.
func (s *Client) Quiet(ctx context.Context, a Account, v url.Values, places int) (Page, error) {
	for try := 0; ; try++ {
		if err := s.Free(ctx, a, places, func() bool { return true }); err != nil {
			return Page{}, err
		}
		p, err := s.page(ctx, a, v, 10*time.Minute)
		if try == 0 && fetch.Waiting(err) {
			continue
		}
		if v.Get("search") != "" {
			p.Items = text.Filter(p.Items, isVideo)
		}
		return p, err
	}
}

var ErrNotTorrent = errors.New("SKTorrent did not give this .torrent file")

// Torrent downloads the .torrent file. SKTorrent gives it only to people who are logged in.
func (s *Client) Torrent(ctx context.Context, a Account, hash string) (*torrent.Torrent, error) {
	if !a.OK() {
		return nil, ErrNotTorrent
	}
	return s.torrents.Get(ctx, a.Key()+"|"+hash, 20*time.Second, func(ctx context.Context) (*torrent.Torrent, time.Duration, error) {
		var t *torrent.Torrent
		err := s.Limits(a).Files.Do(ctx, func() error {
			b, _, err := s.Web.Send(ctx, "GET", fetch.Query(URL+"download.php", "id", hash), s.header(a), nil)
			if err != nil {
				return err
			}
			if t, err = torrent.ParseTorrent(b); err != nil || t.Hash != hash {
				return ErrNotTorrent // a login page or another file
			}
			return nil
		})
		return t, 24 * time.Hour, err
	})
}

var ErrLogin = errors.New("wrong SKTorrent name or password")

func (s *Client) SignIn(ctx context.Context, name, password string) (Account, error) {
	a := Account{Name: name}
	err := s.login.Do(ctx, func() error {
		form := url.Values{"uid": {name}, "pwd": {password}}
		h := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Referer": URL}
		_, res, err := s.Web.Send(context.WithValue(ctx, fetch.NoRedirect{}, true), "POST", URL+"login.php", h, io.Reader(strings.NewReader(form.Encode())))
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
	if err == nil && !a.OK() {
		err = ErrLogin
	}
	return a, err
}
