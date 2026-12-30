// Package journal remembers the latest searches for the debug page, and why something was not found.
package journal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"coconut/internal/fetch"
)

// The debug page: the latest searches and why something was not found. It lives in memory and never holds
// a key, a login or an addon link. Only the number of kept searches is written to the disk.

type Step struct {
	What  string   `json:"what"` // names, search, title, episode, or a setting that hid something
	Text  string   `json:"text,omitempty"`
	N     int      `json:"n"`
	Of    int      `json:"of"`
	Error string   `json:"error,omitempty"`
	Names []string `json:"names,omitempty"` // the torrents that were left out; of "all" those that were found, of "order" all in their new order
	// Values are what the left out torrents have where the step looked, one for each name.
	Values []string `json:"values,omitempty"`
}

func (s Step) String() string {
	out := s.What
	if s.Text != "" {
		out += fmt.Sprintf(" %q", s.Text)
	}
	if s.Error != "" {
		return out + ": " + s.Error
	}
	if s.What == "names" {
		return out
	}
	return fmt.Sprintf("%s: %d of %d", out, s.N, s.Of)
}

type Entry struct {
	ID      int     `json:"id"`
	Time    int64   `json:"time"`
	Kind    string  `json:"kind"` // search, play, next or limit
	Title   string  `json:"title"`
	Shown   int     `json:"shown"`
	Seconds float64 `json:"seconds"`
	Why     string  `json:"why,omitempty"`
	Error   string  `json:"error,omitempty"`
	Steps   []Step  `json:"steps"`
	Count   int     `json:"count,omitempty"` // of a limit: how many times
	Wait    int     `json:"wait,omitempty"`  // seconds
	Most    int     `json:"most,omitempty"`  // searches a minute
}

// Ask is one request that counted in SKTorrent's limit of searches. They are kept apart, so they push no search out.
type Ask struct {
	Time  int64  `json:"time"`
	Why   string `json:"why"` // play, typing, page, picture, list or check
	What  string `json:"what"`
	Found int    `json:"found"` // -1: not a list
	Error string `json:"error,omitempty"`
}

const keepAsked = 100

var KeepChoices = []int{0, 20, 100, 500}

type Journal struct {
	mu      sync.Mutex
	list    []Entry // the newest first
	asked   []Ask   // the newest first
	version int
	keep    int
	file    string
}

func New(file string) *Journal {
	j := &Journal{keep: 100, file: file}
	var saved struct{ Keep *int }
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &saved) == nil && saved.Keep != nil && allowedKeep(*saved.Keep) {
		j.keep = *saved.Keep
	}
	return j
}

func allowedKeep(n int) bool {
	for _, x := range KeepChoices {
		if x == n {
			return true
		}
	}
	return false
}

func (j *Journal) Add(e Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.keep == 0 {
		return
	}
	j.version++
	e.ID, e.Time = j.version, time.Now().UnixMilli()
	if e.Steps == nil {
		e.Steps = []Step{}
	}
	j.list = append([]Entry{e}, j.list[:min(len(j.list), j.keep-1)]...)
}

func (j *Journal) Asked(a Ask) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.keep == 0 {
		return
	}
	j.version++
	a.Time = time.Now().UnixMilli()
	j.asked = append([]Ask{a}, j.asked[:min(len(j.asked), keepAsked-1)]...)
}

// Requests are what was asked of SKTorrent.
func (j *Journal) Requests() []Ask {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]Ask{}, j.asked...)
}

const sameLimit = 10 * time.Minute // repeated sooner it is one entry with a count

func (j *Journal) Limit(l fetch.Limit) {
	e := Entry{Kind: "limit", Title: l.Who, Why: l.Why, Count: 1, Wait: int(l.Wait.Round(time.Second).Seconds()), Most: l.Most}
	j.mu.Lock()
	for i, x := range j.list {
		if x.Kind == e.Kind && x.Title == e.Title && x.Why == e.Why && time.Since(time.UnixMilli(x.Time)) < sameLimit {
			e.Count = x.Count + 1
			j.list = append(append([]Entry{}, j.list[:i]...), j.list[i+1:]...)
			break
		}
	}
	j.mu.Unlock()
	if e.Count == 1 {
		log.Printf("limit: %s, %s, wait %d s", e.Title, e.Why, e.Wait)
	}
	j.Add(e)
}

// Now is what the debug page shows, with a number that grows with every change.
func (j *Journal) Now() (version, keep int, list []Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.version, j.keep, append([]Entry{}, j.list...)
}

func (j *Journal) SetKeep(n int) bool {
	if !allowedKeep(n) {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if n != j.keep {
		j.keep, j.version = n, j.version+1
		j.list = append([]Entry{}, j.list[:min(len(j.list), n)]...)
		if n == 0 {
			j.asked = nil
		}
		if j.file != "" {
			os.WriteFile(j.file, []byte(fmt.Sprintf(`{"keep":%d}`, n)), 0o600) // without it the choice lasts until a restart
		}
	}
	return true
}

// ErrorCode is a short word the page can translate. The text of an error is for the server's log.
func ErrorCode(err error) string {
	var limited fetch.RateError
	var status fetch.StatusError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, fetch.ErrBusy):
		return "busy"
	case errors.As(err, &limited):
		return "limited"
	case errors.As(err, &status):
		return status.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return "slow"
	}
	return "down"
}

// Why explains an empty result from its steps.
func Why(steps []Step, names []string, err error) string {
	at := func(what string) *Step {
		for i := range steps {
			if steps[i].What == what {
				return &steps[i]
			}
		}
		return nil
	}
	if len(names) == 0 {
		return "noname"
	}
	if fetch.Waiting(err) {
		return "limit"
	}
	if err != nil { // an unfinished search might have found more
		return "error"
	}
	title, episode := at("title"), at("episode")
	switch {
	case at("wikidata") != nil && (title == nil || title.N == 0):
		return "names"
	case title == nil || title.Of == 0:
		return "nothing"
	case title.N == 0:
		return "title"
	case episode != nil && episode.N == 0:
		return "episode"
	}
	if files := at("files"); files != nil {
		return "files"
	}
	if at("inside") != nil {
		return "inside"
	}
	return "settings"
}

func JoinSteps(steps []Step) string {
	out := make([]string, len(steps))
	for i, s := range steps {
		out[i] = s.String()
	}
	return strings.Join(out, "; ")
}
