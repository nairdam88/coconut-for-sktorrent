package server

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"coconut/internal/journal"
	"coconut/internal/sktorrent"
)

// asked are the logins to look at, or the guest when there is none, with the number of the first one.
func (a *app) asked() ([]sktorrent.Account, int) {
	if who := a.store.Logins(); len(who) > 0 {
		return who, 1
	}
	return []sktorrent.Account{{}}, 0
}

func (a *app) checkSKT(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !readJSON(w, r, &in) { // another website cannot send this type, so it cannot press the button
		return
	}
	who, first := a.asked()
	out := make([]sktorrent.Health, len(who))
	var wg sync.WaitGroup
	for i, x := range who {
		wg.Go(func() {
			out[i] = a.skt.Check(r.Context(), x)
			out[i].Login = first + i
		})
	}
	wg.Wait()
	reply(w, 200, out)
}

// knownSKT is the line at the bottom of the debug page. It sends nothing to SKTorrent.
func (a *app) knownSKT(w http.ResponseWriter, _ *http.Request) {
	who, first := a.asked()
	out := make([]sktorrent.Health, len(who))
	for i, x := range who {
		out[i] = a.skt.Limits(x).Known()
		out[i].Login = first + i
	}
	reply(w, 200, map[string]any{"now": time.Now().UnixMilli(), "list": out})
}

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
		number, keep, list := a.journal.Now()
		version := fmt.Sprintf("%s-%d", a.id, number)
		if r.URL.Query().Get("version") == version { // the page asks every 3 seconds, mostly nothing is new
			w.WriteHeader(http.StatusNoContent)
			return
		}
		reply(w, 200, map[string]any{"version": version, "keep": keep, "choices": journal.KeepChoices, "list": list, "asked": a.journal.Requests()})
	}))
	mux.HandleFunc("POST /debug/check", home(a.checkSKT))
	mux.HandleFunc("GET /debug/known", home(a.knownSKT))
	mux.HandleFunc("POST /debug/keep", home(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Keep int }
		if !readJSON(w, r, &in) {
			return
		}
		if !a.journal.SetKeep(in.Keep) {
			reply(w, http.StatusBadRequest, map[string]string{"error": "keep"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
