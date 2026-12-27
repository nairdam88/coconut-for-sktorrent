package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

// "Check SKTorrent" on the debug page: does it refuse this server right now? It asks only when somebody
// presses the button, with the login when there is one, and never while SKTorrent is refusing.

type health struct {
	Login int    `json:"login"` // 0 = without a login, 1 = the first login of this server
	State string `json:"state"` // ok, limited, used, refused, broken, odd, slow, down or unknown
	Code  int    `json:"code,omitempty"`
	Time  int64  `json:"time"`
	Since int64  `json:"since,omitempty"` // the first refusal
	Until int64  `json:"until,omitempty"` // when Coconut may ask again
}

const (
	sameHealth    = time.Minute // pressed again sooner it shows the same answer
	refusedHealth = 5 * time.Minute
	mostLogins    = 3
)

// note remembers what an answer to a list or a search says about SKTorrent. A 429 is remembered by the pause.
func (l *limits) note(b []byte, err error) {
	h := &health{State: "ok", Time: time.Now().UnixMilli()}
	var status httpError
	switch {
	case waiting(err) || errors.Is(err, context.Canceled):
		return
	case errors.As(err, &status) && status.status >= 500:
		h.State, h.Code = "broken", status.status
	case errors.As(err, &status):
		h.State, h.Code = "refused", status.status
	case errors.Is(err, context.DeadlineExceeded):
		h.State = "slow"
	case err != nil:
		h.State = "down"
	case !bytes.Contains(b, []byte("details.php?")): // every real page links to some torrents
		h.State = "odd"
	}
	l.seen.Store(h)
}

// known is what we know about SKTorrent without asking it.
func (l *limits) known() health {
	h := health{State: "unknown"}
	if x := l.seen.Load(); x != nil {
		h = *x
	}
	p := l.search.pause
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.last.IsZero() && p.last.UnixMilli() >= h.Time {
		h = health{State: "limited", Time: p.last.UnixMilli(), Since: p.since.UnixMilli(), Until: p.until.UnixMilli()}
	}
	return h
}

func (s *skt) check(ctx context.Context, a Account) health {
	h, err := s.health.get(ctx, a.key(), 12*time.Second, func(ctx context.Context) (health, time.Duration, error) {
		all, now := s.limits(a), time.Now()
		l, h := all.search, all.known()
		if h.State == "limited" && h.Until > now.UnixMilli() {
			return h, 0, nil // asking now makes the wait only longer
		}
		if h.State == "ok" && now.Sub(time.UnixMilli(h.Time)) < sameHealth {
			return h, 0, nil // a search has just worked, no need to ask
		}
		if l.free() == 0 {
			l.mu.Lock()
			at := l.next(now)
			l.mu.Unlock()
			return health{State: "used", Time: now.UnixMilli(), Until: at.UnixMilli()}, 0, nil
		}
		l.do(ctx, func() error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			v := url.Values{"search": {""}, "category": {"0"}, "active": {"0"}, "order": {"data"}, "by": {"DESC"}, "page": {"0"}}
			b, _, err := s.web.send(ctx, "GET", sktURL+"torrents_v2.php?"+v.Encode(), s.header(a), nil)
			all.note(b, err)
			return err
		})
		h = all.known()
		switch h.State {
		case "limited":
			return h, 0, nil
		case "refused":
			h.Until = time.Now().Add(refusedHealth).UnixMilli()
			return h, refusedHealth, nil
		}
		return h, sameHealth, nil
	})
	if err != nil {
		return health{State: "slow", Time: time.Now().UnixMilli()}
	}
	return h
}

// logins are the different SKTorrent logins saved on this server.
func (s *store) logins() []Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := map[string]Account{}
	for _, v := range s.all {
		if v.Account.ok() {
			seen[v.Account.key()] = v.Account
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := []Account{}
	for _, k := range keys[:min(len(keys), mostLogins)] {
		out = append(out, seen[k])
	}
	return out
}

// asked are the logins to look at, or the guest when there is none, with the number of the first one.
func (a *app) asked() ([]Account, int) {
	if who := a.store.logins(); len(who) > 0 {
		return who, 1
	}
	return []Account{{}}, 0
}

func (a *app) checkSKT(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !readJSON(w, r, &in) { // another website cannot send this type, so it cannot press the button
		return
	}
	who, first := a.asked()
	out := make([]health, len(who))
	var wg sync.WaitGroup
	for i, x := range who {
		wg.Go(func() {
			out[i] = a.skt.check(r.Context(), x)
			out[i].Login = first + i
		})
	}
	wg.Wait()
	reply(w, 200, out)
}

// knownSKT is the line at the bottom of the debug page. It sends nothing to SKTorrent.
func (a *app) knownSKT(w http.ResponseWriter, _ *http.Request) {
	who, first := a.asked()
	out := make([]health, len(who))
	for i, x := range who {
		out[i] = a.skt.limits(x).known()
		out[i].Login = first + i
	}
	reply(w, 200, map[string]any{"now": time.Now().UnixMilli(), "list": out})
}
