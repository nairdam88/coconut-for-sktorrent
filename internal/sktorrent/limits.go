package sktorrent

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"time"

	"coconut/internal/fetch"
)

// note remembers what an answer to a list or a search says about SKTorrent. A 429 is remembered by the pause.
func (l *limits) note(b []byte, err error) {
	h := &Health{State: "ok", Time: time.Now().UnixMilli()}
	var status fetch.StatusError
	switch {
	case fetch.Waiting(err) || errors.Is(err, context.Canceled):
		return
	case errors.As(err, &status) && status.Code >= 500:
		h.State, h.Code = "broken", status.Code
	case errors.As(err, &status):
		h.State, h.Code = "refused", status.Code
	case errors.Is(err, context.DeadlineExceeded):
		h.State = "slow"
	case err != nil:
		h.State = "down"
	case !bytes.Contains(b, []byte("details.php?")): // every real page links to some torrents
		h.State = "odd"
	}
	l.seen.Store(h)
}

// Known is what we know about SKTorrent without asking it.
func (l *limits) Known() Health {
	h := Health{State: "unknown"}
	if x := l.seen.Load(); x != nil {
		h = *x
	}
	if since, last, until := l.Search.Pause.Refusals(); !last.IsZero() && last.UnixMilli() >= h.Time {
		h = Health{State: "limited", Time: last.UnixMilli(), Since: since.UnixMilli(), Until: until.UnixMilli()}
	}
	return h
}

// Measured: guests get a 429 on the 5th to 7th search in a minute, an account did 9 in 48 s without one.
type limits struct {
	Search, Files *fetch.Limiter
	pages, minute *fetch.Limiter         // for Picture: two at once, then as slowly as the files, and only a few in a minute
	seen          atomic.Pointer[Health] // the last answer that was not a 429
}

// SearchLimit replaces both numbers when it is not negative; 0 means no limit.
var SearchLimit = -1

// mostSearches is as far as a login tries in a minute, however well it goes.
const mostSearches = 30

// FilesGap is the pause between two pages or files of an account. Tests make it shorter.
var FilesGap = 2 * time.Second

const (
	PagesAtOnce    = 2
	pagesPerMinute = 6
)

func newLimits(perWindow int) *limits {
	if SearchLimit >= 0 {
		perWindow = SearchLimit
	}
	p := &fetch.Pause{}
	return &limits{
		Search: &fetch.Limiter{Max: perWindow, Window: 65 * time.Second, Gap: 500 * time.Millisecond, Pause: p},
		Files:  &fetch.Limiter{Gap: FilesGap, Pause: p},
		pages:  &fetch.Limiter{Max: PagesAtOnce, Window: PagesAtOnce * FilesGap, Pause: p},
		minute: &fetch.Limiter{Max: pagesPerMinute, Window: 65 * time.Second, Pause: p},
	}
}
