package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"coconut/internal/build"
	"coconut/internal/selfupdate"
	"coconut/internal/text"
)

// Is there a newer Coconut? GitHub is asked only when somebody opens the settings page, at most every 12 hours.
// Nothing is downloaded until the owner presses "Update now". UPDATE_CHECK=0 turns both off.

const (
	latestURL   = "https://api.github.com/repos/nairdam88/coconut-for-sktorrent/releases/latest"
	releasesURL = "https://github.com/nairdam88/coconut-for-sktorrent/releases/download/"
)

var versionRe = regexp.MustCompile(`^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})$`)

// newer compares versions such as v0.2.0. What is not a version is never newer.
func newer(a, b string) bool {
	x, y := versionRe.FindStringSubmatch(a), versionRe.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		if text.Atoi(x[i]) != text.Atoi(y[i]) {
			return text.Atoi(x[i]) > text.Atoi(y[i])
		}
	}
	return false
}

func (a *app) latest(ctx context.Context) string {
	v, _ := a.update.Get(ctx, "", 10*time.Second, func(ctx context.Context) (string, time.Duration, error) {
		b, _, err := a.web.Send(ctx, "GET", latestURL, map[string]string{"Accept": "application/vnd.github+json"}, nil)
		var out struct {
			Tag string `json:"tag_name"`
		}
		if err != nil || json.Unmarshal(b, &out) != nil {
			return "", time.Hour, nil // no internet or no answer: nobody has to know, later again
		}
		return out.Tag, 12 * time.Hour, nil
	})
	return v
}

// offered is the newer version for the owner at home, "" when there is none.
func (a *app) offered(r *http.Request) (version string, known bool) {
	if !fromHome(r) || build.Version == "0.0.0" || os.Getenv("UPDATE_CHECK") == "0" { // a build without a version is not compared
		return "", false
	}
	v := a.latest(r.Context())
	if !versionRe.MatchString(v) {
		return "", false
	}
	if !newer(v, build.Version) {
		return "", true
	}
	return strings.TrimPrefix(v, "v"), true
}

// updateRoute tells the owner at home which version runs, and the newer one or that there is none.
func (a *app) updateRoute(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{}
	if fromHome(r) && build.Version != "0.0.0" {
		out["mine"] = build.Version
		if v, known := a.offered(r); v != "" {
			out["version"] = v
		} else if known {
			out["current"] = true
		}
	}
	reply(w, 200, out)
}

// updateNow replaces the program with the newer version and starts it again. Only the owner at home can do it.
func (a *app) updateNow(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !fromHome(r) {
		http.NotFound(w, r)
		return
	}
	if !readJSON(w, r, &in) { // another website cannot send this type, so it cannot press the button
		return
	}
	version, _ := a.offered(r)
	if version == "" {
		reply(w, http.StatusConflict, map[string]string{"error": "none"})
		return
	}
	if !a.updating.CompareAndSwap(false, true) {
		reply(w, http.StatusConflict, map[string]string{"error": "busy"})
		return
	}
	// It goes on when the page is closed.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	log.Printf("updating from %s to %s", build.Version, version)
	err := selfupdate.Install(ctx, func(ctx context.Context, address string) ([]byte, error) {
		b, _, err := a.web.Send(ctx, "GET", address, nil, nil)
		return b, err
	}, releasesURL+"v"+version, version, a.program)
	if err != nil {
		a.updating.Store(false)
		log.Printf("the update failed, %s keeps running: %v", build.Version, err)
		why := "download"
		for e, name := range map[error]string{selfupdate.ErrWrite: "write", selfupdate.ErrSum: "sum", selfupdate.ErrStart: "start"} {
			if errors.Is(err, e) {
				why = name
			}
		}
		reply(w, http.StatusBadGateway, map[string]string{"error": why})
		return
	}
	reply(w, 200, map[string]string{"version": version})
	time.AfterFunc(500*time.Millisecond, a.restart) // the page gets its answer first
}
