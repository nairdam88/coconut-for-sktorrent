package server

import (
	"context"
	"sync"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/journal"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/torrent"
)

// Some names do not say the resolution. The page of the torrent mostly has MediaInfo, which does.
// SKTorrent is asked for a few of them, one after another, and the list does not wait long:
// what comes later is there when the film is opened again. It is kept only in memory, so nobody can read from it what was searched for.

const (
	picturesAtOnce = 5
	guestsKeep     = 2 // searches a minute that stay free for a guest, whose pages are counted too
)

var picturesWait = 1500 * time.Millisecond

type pictures struct {
	mu    sync.Mutex
	known map[string]int // by hash; also "unknown" when the page does not say it
	turn  sync.Mutex     // one page at a time
}

func (p *pictures) get(hash string) (int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	q, ok := p.known[hash]
	return q, ok
}

func (p *pictures) set(hash string, quality int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.known == nil || len(p.known) > 5000 {
		p.known = map[string]int{}
	}
	p.known[hash] = quality
}

// fill adds the missing resolutions to the list.
func (p *pictures) fill(ctx context.Context, skt *sktorrent.Client, set settings.Settings, list []offer) []journal.Step {
	missing := 0
	apply := func() (added int) {
		for i, o := range list {
			if o.quality != torrent.UnknownQuality {
				continue
			}
			if q, _ := p.get(o.Hash); q != torrent.UnknownQuality {
				list[i].quality = q
				added++
			}
		}
		return added
	}
	for _, o := range list {
		if o.quality == torrent.UnknownQuality {
			missing++
		}
	}
	if missing == 0 {
		return nil
	}
	added := apply()
	// Only for those that the other settings leave, the best first.
	rest := set.Options
	rest.Res, rest.MaxPerRes, rest.MaxResults = settings.AllRes, 0, 0
	left, _ := choose(append([]offer{}, list...), rest)
	var ask []string
	for _, o := range left {
		if _, known := p.get(o.Hash); !known && o.quality == torrent.UnknownQuality && len(ask) < picturesAtOnce {
			ask = append(ask, o.Hash)
		}
	}
	if len(ask) > 0 {
		done := make(chan struct{})
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		go func() {
			defer cancel()
			defer close(done)
			for _, hash := range ask {
				if !p.ask(work, skt, set.Account, hash) {
					return
				}
			}
		}()
		select {
		case <-done:
		case <-time.After(picturesWait):
		case <-ctx.Done():
		}
		added += apply()
	}
	return []journal.Step{{What: "picture", N: added, Of: missing}}
}

// ask returns false when SKTorrent should be left alone now.
func (p *pictures) ask(ctx context.Context, skt *sktorrent.Client, a sktorrent.Account, hash string) bool {
	p.turn.Lock()
	defer p.turn.Unlock()
	if _, known := p.get(hash); known {
		return true
	}
	// It takes a place only when one is free right now, so a film that somebody starts meanwhile goes first.
	for wait := time.Until(skt.Limits(a).Files.Turn()); a.OK() && wait > 0; wait = time.Until(skt.Limits(a).Files.Turn()) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(wait):
		}
	}
	if ctx.Err() != nil || skt.Limits(a).Search.Free() == 0 || !a.OK() && skt.Limits(a).Search.Free() <= guestsKeep {
		return false
	}
	d, err := skt.Details(ctx, a, hash)
	if err != nil {
		return !fetch.Waiting(err)
	}
	if d == nil {
		p.set(hash, torrent.UnknownQuality)
	} else {
		p.set(hash, d.Quality)
	}
	return true
}
