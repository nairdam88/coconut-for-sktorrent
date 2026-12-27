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
// SKTorrent is asked for a few of them. The list waits only for the first two, which go out together:
// what comes later is there when the film is opened again. It is kept only in memory, so nobody can read from it what was searched for.

const picturesAtOnce = 5 // for one opened film

var picturesWait = 2 * time.Second

type pictures struct {
	mu    sync.Mutex
	known map[string]int // by hash; also "unknown" when the page does not say it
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
		first := make(chan struct{}, len(ask))
		next := make(chan string, len(ask))
		for _, hash := range ask {
			next <- hash
		}
		close(next)
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		var workers sync.WaitGroup
		for range sktorrent.PagesAtOnce {
			workers.Go(func() {
				for hash := range next {
					more := p.ask(work, skt, set.Account, hash)
					first <- struct{}{}
					if !more {
						return
					}
				}
			})
		}
		done := make(chan struct{})
		go func() { workers.Wait(); cancel(); close(done) }()
		late := time.After(picturesWait)
	wait:
		for range min(len(ask), sktorrent.PagesAtOnce) {
			select {
			case <-first:
			case <-done: // it gave up early
				break wait
			case <-late:
				break wait
			case <-ctx.Done():
				break wait
			}
		}
		added += apply()
	}
	return []journal.Step{{What: "picture", N: added, Of: missing}}
}

// ask returns false when SKTorrent should be left alone now.
func (p *pictures) ask(ctx context.Context, skt *sktorrent.Client, a sktorrent.Account, hash string) bool {
	if _, known := p.get(hash); known {
		return true
	}
	quality, err := skt.Picture(ctx, a, hash)
	if err != nil {
		return !fetch.Waiting(err) && ctx.Err() == nil
	}
	p.set(hash, quality)
	return true
}
