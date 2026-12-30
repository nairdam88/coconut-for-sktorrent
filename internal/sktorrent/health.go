package sktorrent

import (
	"context"
	"net/url"
	"time"
)

// "Check SKTorrent" on the debug page: does it refuse this server right now? It asks only when somebody
// presses the button, with the login when there is one, and never while SKTorrent is refusing.

type Health struct {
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
)

func (s *Client) Check(ctx context.Context, a Account) Health {
	h, err := s.health.Get(ctx, a.Key(), 12*time.Second, func(ctx context.Context) (Health, time.Duration, error) {
		all, now := s.Limits(a), time.Now()
		l, h := all.Search, all.Known()
		if h.State == "limited" && h.Until > now.UnixMilli() {
			return h, 0, nil // asking now makes the wait only longer
		}
		if h.State == "ok" && now.Sub(time.UnixMilli(h.Time)) < sameHealth {
			return h, 0, nil // a search has just worked, no need to ask
		}
		if l.Free() == 0 {
			return Health{State: "used", Time: now.UnixMilli(), Until: l.Turn().UnixMilli()}, 0, nil
		}
		l.Do(ctx, func() error {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			v := url.Values{"search": {""}, "category": {"0"}, "active": {"0"}, "order": {"data"}, "by": {"DESC"}, "page": {"0"}}
			b, _, err := s.Web.Send(ctx, "GET", URL+"torrents_v2.php?"+v.Encode(), s.header(a), nil)
			all.note(b, err)
			s.ask(ctx, "check", "", -1, err)
			return err
		})
		h = all.Known()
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
		return Health{State: "slow", Time: time.Now().UnixMilli()}
	}
	return h
}
