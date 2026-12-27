package fetch

import (
	"context"
	"errors"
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
	if l.Max == 0 {
		return 1 << 20
	}
	l.mu.Lock()
	defer l.mu.Unlock()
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
			}
			return err
		}
		l.Pause.stop(limited.After, epoch)
		l.Tell()
		if refused = err; try > 0 {
			return err
		}
	}
}
