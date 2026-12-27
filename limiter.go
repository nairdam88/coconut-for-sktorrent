package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// A gentle pace for SKTorrent. Guests share one limit because the tracker sees one address,
// every logged-in account has its own. After a 429 nothing is sent until the pause is over.

var errBusy = errors.New("SKTorrent limit: the request would wait too long")

// waiting is true when nothing more should be asked for now.
func waiting(err error) bool {
	var limited rateError
	return errors.Is(err, errBusy) || errors.As(err, &limited)
}

// rateError is what a request returns when the server answered 429.
type rateError struct{ after string }

func (rateError) Error() string { return "SKTorrent answered 429, too many requests" }

func retryAfter(v string) time.Duration {
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return min(time.Duration(n)*time.Second, time.Hour)
	}
	if t, err := http.ParseTime(v); err == nil && time.Until(t) > 0 {
		return min(time.Until(t), time.Hour)
	}
	return 0
}

type pause struct {
	mu     sync.Mutex
	until  time.Time
	epoch  int // changes with every pause
	errors int

	since, last time.Time // the first refusal without a success after it, and the latest one
}

func (p *pause) state() (time.Time, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.until, p.epoch
}

func (p *pause) stop(after string, epoch int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last = time.Now()
	if epoch == p.epoch { // several 429s at once are still one mistake
		if p.errors == 0 {
			p.since = p.last
		}
		p.errors++
		p.epoch++
	}
	base := retryAfter(after)
	if base == 0 {
		base = time.Minute
	}
	// "Retry-After: 60" is not always true, so each further 429 doubles the wait.
	d := max(base, min(base<<min(p.errors-1, 10), 10*time.Minute))
	if t := time.Now().Add(d); t.After(p.until) {
		p.until = t
	}
}

func (p *pause) ok(epoch int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if epoch == p.epoch {
		p.errors = 0
	}
}

type limiter struct {
	mu          sync.Mutex
	max         int // requests per window, 0 = no limit
	window, gap time.Duration
	pause       *pause
	starts      []time.Time
	told        func(limited bool, wait time.Duration) // tells the debug page why somebody waits
}

func (l *limiter) next(now time.Time) time.Time {
	keep := l.starts[:0]
	for _, t := range l.starts {
		if t.After(now.Add(-l.window)) || t.After(now.Add(-l.gap)) {
			keep = append(keep, t)
		}
	}
	l.starts = keep
	at, _ := l.pause.state()
	if at.Before(now) {
		at = now
	}
	if n := len(keep); n > 0 {
		if t := keep[n-1].Add(l.gap); t.After(at) {
			at = t
		}
		if l.max > 0 && n >= l.max {
			if t := keep[n-l.max].Add(l.window); t.After(at) {
				at = t
			}
		}
	}
	return at
}

// wait takes a place in the queue. It fails at once when the turn would come after the deadline.
func (l *limiter) wait(ctx context.Context) (epoch int, err error) {
	for {
		l.mu.Lock()
		at := l.next(time.Now())
		if d, ok := ctx.Deadline(); ok && at.After(d) {
			l.mu.Unlock()
			return 0, errBusy
		}
		_, epoch = l.pause.state()
		l.starts = append(l.starts, at)
		l.mu.Unlock()
		timer := time.NewTimer(time.Until(at))
		select {
		case <-ctx.Done():
			timer.Stop()
			l.release(at)
			return 0, ctx.Err()
		case <-timer.C:
		}
		if _, now := l.pause.state(); now == epoch {
			return epoch, nil
		}
		l.release(at) // a pause came meanwhile, take a new place
	}
}

// free is how many requests could go out right now.
func (l *limiter) free() int {
	now := time.Now()
	if until, _ := l.pause.state(); until.After(now) {
		return 0
	}
	if l.max == 0 {
		return 1 << 20
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.max
	for _, t := range l.starts {
		if t.After(now.Add(-l.window)) {
			n--
		}
	}
	return max(n, 0)
}

func (l *limiter) release(at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, t := range l.starts {
		if t.Equal(at) {
			l.starts = append(l.starts[:i], l.starts[i+1:]...)
			return
		}
	}
}

const longWait = 2 * time.Second

// tell reports a wait that people notice: after a 429, or because all places of this minute are used.
func (l *limiter) tell() {
	if l.told == nil {
		return
	}
	now := time.Now()
	l.mu.Lock()
	at := l.next(now)
	full := l.max > 0 && len(l.starts) >= l.max
	l.mu.Unlock()
	if until, _ := l.pause.state(); until.After(now) {
		l.told(true, until.Sub(now))
	} else if full && at.Sub(now) >= longWait {
		l.told(false, at.Sub(now))
	}
}

// do runs fn when its turn comes. After a 429 it tries once more, if that fits before the deadline.
func (l *limiter) do(ctx context.Context, fn func() error) error {
	var refused error
	l.tell()
	for try := 0; ; try++ {
		epoch, err := l.wait(ctx)
		if refused != nil && errors.Is(err, errBusy) {
			return refused // the pause is too long to wait for
		}
		if err != nil {
			return err
		}
		err = fn()
		var limited rateError
		if !errors.As(err, &limited) {
			if err == nil {
				l.pause.ok(epoch)
			}
			return err
		}
		l.pause.stop(limited.after, epoch)
		l.tell()
		if refused = err; try > 0 {
			return err
		}
	}
}

// Measured: guests get a 429 on the 5th to 7th search in a minute, an account did 9 in 48 s without one.
type limits struct {
	search, files *limiter
	seen          atomic.Pointer[health] // the last answer that was not a 429
}

var noLimits bool // only for the comparison build

// searchLimit replaces both numbers when it is not negative; 0 means no limit.
var searchLimit = -1

func newLimits(perWindow int) *limits {
	if searchLimit >= 0 {
		perWindow = searchLimit
	}
	p := &pause{}
	if noLimits {
		return &limits{search: &limiter{pause: p}, files: &limiter{pause: p}}
	}
	return &limits{
		search: &limiter{max: perWindow, window: 65 * time.Second, gap: 500 * time.Millisecond, pause: p},
		files:  &limiter{gap: 2 * time.Second, pause: p},
	}
}
