package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// The debug page: the latest searches and why something was not found. It lives in memory and never holds
// a key, a login or an addon link. Only the number of kept searches is written to the disk.

type Step struct {
	What  string   `json:"what"` // names, search, title, episode, or a setting that hid something
	Text  string   `json:"text,omitempty"`
	N     int      `json:"n"`
	Of    int      `json:"of"`
	Error string   `json:"error,omitempty"`
	Names []string `json:"names,omitempty"` // some of the torrents that were left out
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

var keepChoices = []int{0, 20, 100, 500}

type journal struct {
	mu      sync.Mutex
	list    []Entry // the newest first
	version int
	keep    int
	file    string
}

func newJournal(file string) *journal {
	j := &journal{keep: 100, file: file}
	var saved struct{ Keep *int }
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &saved) == nil && saved.Keep != nil && allowedKeep(*saved.Keep) {
		j.keep = *saved.Keep
	}
	return j
}

func allowedKeep(n int) bool {
	for _, x := range keepChoices {
		if x == n {
			return true
		}
	}
	return false
}

func (j *journal) add(e Entry) {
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

// limit is when a server refused, or Coconut waits so that it does not. "why" picks the explanation and the advice.
type limit struct {
	who, why string
	wait     time.Duration
	most     int
}

const sameLimit = 10 * time.Minute // repeated sooner it is one entry with a count

func (j *journal) limit(l limit) {
	e := Entry{Kind: "limit", Title: l.who, Why: l.why, Count: 1, Wait: int(l.wait.Round(time.Second).Seconds()), Most: l.most}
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
	j.add(e)
}

func (j *journal) setKeep(n int) bool {
	if !allowedKeep(n) {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if n != j.keep {
		j.keep, j.version = n, j.version+1
		j.list = append([]Entry{}, j.list[:min(len(j.list), n)]...)
		if j.file != "" {
			os.WriteFile(j.file, []byte(fmt.Sprintf(`{"keep":%d}`, n)), 0o600) // without it the choice lasts until a restart
		}
	}
	return true
}

// errorCode is a short word the page can translate. The text of an error is for the server's log.
func errorCode(err error) string {
	var limited rateError
	var status httpError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errBusy):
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

// why explains an empty result from its steps.
func why(steps []Step, names []string, err error) string {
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
	if waiting(err) {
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

func few(names []string) []string { return names[:min(len(names), 8)] }

func (a *app) debugRoutes(mux *http.ServeMux) {
	home := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !fromHome(r) {
				http.NotFound(w, r)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /debug", home(func(w http.ResponseWriter, r *http.Request) { sendPage(w, "web/debug.html") }))
	mux.HandleFunc("GET /debug/data", home(func(w http.ResponseWriter, r *http.Request) {
		a.journal.mu.Lock()
		defer a.journal.mu.Unlock()
		version := fmt.Sprintf("%s-%d", a.id, a.journal.version)
		if r.URL.Query().Get("version") == version { // the page asks every 3 seconds, mostly nothing is new
			w.WriteHeader(http.StatusNoContent)
			return
		}
		reply(w, 200, map[string]any{"version": version, "keep": a.journal.keep, "choices": keepChoices, "list": append([]Entry{}, a.journal.list...)})
	}))
	mux.HandleFunc("POST /debug/check", home(a.checkSKT))
	mux.HandleFunc("GET /debug/known", home(a.knownSKT))
	mux.HandleFunc("POST /debug/keep", home(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Keep int }
		if !readJSON(w, r, &in) {
			return
		}
		if !a.journal.setKeep(in.Keep) {
			reply(w, http.StatusBadRequest, map[string]string{"error": "keep"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

func (r Request) label(t Title) string {
	name := r.ID
	if len(t.Names) > 0 {
		name = t.Names[0]
	}
	if r.Series {
		return fmt.Sprintf("%s S%sE%s", name, pad(r.Season), pad(r.Episode))
	}
	if t.Year > 0 {
		name += fmt.Sprintf(" (%d)", t.Year)
	}
	return name
}

func joinSteps(steps []Step) string {
	out := make([]string, len(steps))
	for i, s := range steps {
		out[i] = s.String()
	}
	return strings.Join(out, "; ")
}
