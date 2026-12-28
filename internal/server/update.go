package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"coconut/internal/build"
	"coconut/internal/disk"
	"coconut/internal/selfupdate"
	"coconut/internal/text"
)

// Is there a newer Coconut? GitHub is asked only when somebody opens the settings page, at most every 12 hours,
// or when the owner holds the version button there.
// Nothing is downloaded until the owner presses "Update now". UPDATE_CHECK=0 turns both off.
// The owner can also ask for test versions, such as v0.2.0-beta.1. On GitHub they are pre-releases, which "latest" never gives.

const (
	latestURL   = "https://api.github.com/repos/nairdam88/coconut-for-sktorrent/releases/latest"
	allURL      = "https://api.github.com/repos/nairdam88/coconut-for-sktorrent/releases?per_page=30"
	releasesURL = "https://github.com/nairdam88/coconut-for-sktorrent/releases/download/"
)

var versionRe = regexp.MustCompile(`^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})(?:-beta\.(\d{1,4}))?$`)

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
	if x[4] == "" || y[4] == "" { // the finished version comes after its tests
		return x[4] == "" && y[4] != ""
	}
	return text.Atoi(x[4]) > text.Atoi(y[4])
}

const latestTime = 12 * time.Hour

// releases is the address to ask: only finished versions, or test versions too.
func (a *app) releases() string {
	if a.beta.on() {
		return allURL
	}
	return latestURL
}

func (a *app) latest(ctx context.Context) string {
	address := a.releases()
	v, _ := a.update.Get(ctx, address, 10*time.Second, func(ctx context.Context) (string, time.Duration, error) {
		v, err := a.newest(ctx, address)
		if err != nil {
			return "", time.Hour, nil // no internet or no answer: nobody has to know, later again
		}
		return v, latestTime, nil
	})
	return v
}

// newest asks GitHub.
func (a *app) newest(ctx context.Context, address string) (string, error) {
	b, _, err := a.web.Send(ctx, "GET", address, map[string]string{"Accept": "application/vnd.github+json"}, nil)
	if err != nil {
		return "", err
	}
	if address == latestURL { // one release, the other address gives a list
		b = slices.Concat([]byte("["), b, []byte("]"))
	}
	var list []struct {
		Tag   string `json:"tag_name"`
		Draft bool
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return "", err
	}
	best := ""
	for _, x := range list {
		if !x.Draft && versionRe.MatchString(x.Tag) && (best == "" || newer(x.Tag, best)) {
			best = x.Tag
		}
	}
	return best, nil
}

const checkGap = 10 * time.Second

// checkNow asks GitHub at once, when the owner at home holds the version button. What was known stays when GitHub does not answer.
func (a *app) checkNow(w http.ResponseWriter, r *http.Request) {
	var in struct{}
	if !fromHome(r) || build.Version == "0.0.0" || os.Getenv("UPDATE_CHECK") == "0" {
		http.NotFound(w, r)
		return
	}
	if !readJSON(w, r, &in) {
		return
	}
	last, now := a.checked.Load(), time.Now().UnixMilli()
	if now-last >= checkGap.Milliseconds() && a.checked.CompareAndSwap(last, now) { // GitHub allows 60 questions an hour
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		address := a.releases()
		v, err := a.newest(ctx, address)
		if err != nil {
			a.checked.Store(0) // it can be tried again at once
			log.Printf("asking GitHub for a new version: %v", err)
			reply(w, http.StatusBadGateway, map[string]string{"error": "github"})
			return
		}
		a.update.Set(address, v, latestTime)
	}
	a.updateRoute(w, r)
}

// betaSwitch is whether the owner wants test versions. It belongs to the server, not to one link: a file that is there or not.
type betaSwitch struct{ file string }

func (b betaSwitch) on() bool {
	if b.file == "" {
		return false
	}
	_, err := os.Stat(b.file)
	return err == nil
}

func (b betaSwitch) set(on bool) error {
	if on {
		return disk.WriteFile(b.file, []byte("Coconut offers test versions while this file is here.\n"))
	}
	if err := os.Remove(b.file); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// setBeta turns the test versions on or off. Only the owner at home can do it, and nothing is installed by it.
func (a *app) setBeta(w http.ResponseWriter, r *http.Request) {
	var in struct{ On bool }
	if !fromHome(r) {
		http.NotFound(w, r)
		return
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := a.beta.set(in.On); err != nil {
		log.Printf("test versions: %v", err)
		reply(w, http.StatusInternalServerError, map[string]string{"error": "write"})
		return
	}
	a.updateRoute(w, r)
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
		if os.Getenv("UPDATE_CHECK") != "0" {
			out["beta"] = a.beta.on()
		}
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
