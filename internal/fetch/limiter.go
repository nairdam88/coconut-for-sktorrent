package fetch

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// A gentle pace for SKTorrent. Guests share one limit because the tracker sees one address,
// every logged-in account has its own. After a 429 nothing is sent until the pause is over.

var ErrBusy = errors.New("SKTorrent limit: the request would wait too long")

// Waiting is true when nothing more should be asked for now.
func Waiting(err error) bool {
	var limited RateError
	return errors.Is(err, ErrBusy) || errors.As(err, &limited)
}

// RateError is what a request returns when the server answered 429.
type RateError struct{ After string }

func (RateError) Error() string { return "SKTorrent answered 429, too many requests" }

func RetryAfter(v string) time.Duration {
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return min(time.Duration(n)*time.Second, time.Hour)
	}
	if t, err := http.ParseTime(v); err == nil && time.Until(t) > 0 {
		return min(time.Until(t), time.Hour)
	}
	return 0
}

type Pause struct {
	mu     sync.Mutex
	until  time.Time
	epoch  int // changes with every pause
	errors int

	since, last time.Time // the first refusal without a success after it, and the latest one
}

func (p *Pause) state() (time.Time, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.until, p.epoch
}

func (p *Pause) stop(after string, epoch int) {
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
	base := RetryAfter(after)
	if base == 0 {
		base = time.Minute
	}
	// "Retry-After: 60" is not always true, so each further 429 doubles the wait.
	d := max(base, min(base<<min(p.errors-1, 10), 10*time.Minute))
	if t := time.Now().Add(d); t.After(p.until) {
		p.until = t
	}
}

// Refusals are the first 429 without a success after it, the latest one, and the end of the pause.
func (p *Pause) Refusals() (since, last, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.since, p.last, p.until
}

func (p *Pause) ok(epoch int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if epoch == p.epoch {
		p.errors = 0
	}
}

type Limiter struct {
	mu          sync.Mutex
	Max         int // requests per window, 0 = no limit
	Window, Gap time.Duration
	Pause       *Pause
	starts      []time.Time
	Told        func(limited bool, wait time.Duration) // tells the debug page why somebody waits

	// With Top above 0, Max looks for what the server allows: a full window without a refusal adds one,
	// a refusal goes back below the number that was refused. Max never goes above Top.
	Top              int
	refused          int // how many requests were in the window at the last refusal
	refusedAt, moved time.Time
}

func (l *Limiter) next(now time.Time) time.Time {
	keep := l.starts[:0]
	for _, t := range l.starts {
		if t.After(now.Add(-l.Window)) || t.After(now.Add(-l.Gap)) {
			keep = append(keep, t)
		}
	}
	l.starts = keep
	at, _ := l.Pause.state()
	if at.Before(now) {
		at = now
	}
	if n := len(keep); n > 0 {
		if t := keep[n-1].Add(l.Gap); t.After(at) {
			at = t
		}
		if l.Max > 0 && n >= l.Max {
			if t := keep[n-l.Max].Add(l.Window); t.After(at) {
				at = t
			}
		}
	}
	return at
}

// Wait takes a place in the queue. It fails at once when the turn would come after the deadline.
func (l *Limiter) Wait(ctx context.Context) (epoch int, err error) {
	for {
		l.mu.Lock()
		at := l.next(time.Now())
		if d, ok := ctx.Deadline(); ok && at.After(d) {
			l.mu.Unlock()
			return 0, ErrBusy
		}
		_, epoch = l.Pause.state()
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
		if _, now := l.Pause.state(); now == epoch {
			return epoch, nil
		}
		l.release(at) // a pause came meanwhile, take a new place
	}
}

// Turn is when the next request could go out.
func (l *Limiter) Turn() time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.next(time.Now())
}

// Free is how many requests could go out right now.
func (l *Limiter) Free() int {
	now := time.Now()
	if until, _ := l.Pause.state(); until.After(now) {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.Max == 0 {
		return 1 << 20
	}
	n := l.Max
	for _, t := range l.starts {
		if t.After(now.Add(-l.Window)) {
			n--
		}
	}
	return max(n, 0)
}

func (l *Limiter) release(at time.Time) {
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

// Tell reports a wait that people notice: after a 429, or because all places of this minute are used.
func (l *Limiter) Tell() {
	if l.Told == nil {
		return
	}
	now := time.Now()
	l.mu.Lock()
	at := l.next(now)
	full := l.Max > 0 && len(l.starts) >= l.Max
	l.mu.Unlock()
	if until, _ := l.Pause.state(); until.After(now) {
		l.Told(true, until.Sub(now))
	} else if full && at.Sub(now) >= longWait {
		l.Told(false, at.Sub(now))
	}
}

const (
	lowest   = 4             // Max does not go under this
	tryAgain = 6 * time.Hour // so long the refused number is not tried again
)

// Most is how many requests a window has now.
func (l *Limiter) Most() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Max
}

func (l *Limiter) inWindow(now time.Time) (n int) {
	for _, t := range l.starts {
		if t.After(now.Add(-l.Window)) && !t.After(now) {
			n++
		}
	}
	return n
}

// grow adds one when the window was used to the end and nothing was refused, once in a window.
func (l *Limiter) grow() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.Max >= l.Top || l.inWindow(now) < l.Max || now.Sub(l.moved) < l.Window ||
		l.refused > 0 && l.Max+1 >= l.refused && now.Sub(l.refusedAt) < tryAgain {
		return
	}
	l.Max, l.moved = l.Max+1, now
	log.Printf("searches: trying %d in %v", l.Max, l.Window)
}

// shrink goes two under the number that was refused.
func (l *Limiter) shrink() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	n := l.inWindow(now)
	// Several refusals at once are one. A refusal after very few requests is not ours: others use the account too.
	if l.Top == 0 || n < lowest || now.Sub(l.refusedAt) < l.Window {
		return
	}
	l.refused, l.refusedAt, l.moved = n, now, now
	l.Max = max(lowest, min(l.Max, l.refused)-2)
	log.Printf("searches: refused at %d, now %d in %v", l.refused, l.Max, l.Window)
}

// Do runs fn when its turn comes. After a 429 it tries once more, if that fits before the deadline.
func (l *Limiter) Do(ctx context.Context, fn func() error) error {
	var refused error
	l.Tell()
	for try := 0; ; try++ {
		epoch, err := l.Wait(ctx)
		if refused != nil && errors.Is(err, ErrBusy) {
			return refused // the pause is too long to wait for
		}
		if err != nil {
			return err
		}
		err = fn()
		var limited RateError
		if !errors.As(err, &limited) {
			if err == nil {
				l.Pause.ok(epoch)
				l.grow()
			}
			return err
		}
		l.shrink()
		l.Pause.stop(limited.After, epoch)
		l.Tell()
		if refused = err; try > 0 {
			return err
		}
	}
}
