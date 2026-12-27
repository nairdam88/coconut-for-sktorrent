package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"time"
)

// Is there a newer Coconut? GitHub is asked only when somebody opens the settings page, at most every 12 hours.
// It only tells, nothing is downloaded or changed. UPDATE_CHECK=0 turns it off.

const latestURL = "https://api.github.com/repos/nairdam88/coconut-for-sktorrent/releases/latest"

var versionRe = regexp.MustCompile(`^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})$`)

// newer compares versions such as v0.2.0. What is not a version is never newer.
func newer(a, b string) bool {
	x, y := versionRe.FindStringSubmatch(a), versionRe.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		if atoi(x[i]) != atoi(y[i]) {
			return atoi(x[i]) > atoi(y[i])
		}
	}
	return false
}

func (a *app) latest(ctx context.Context) string {
	v, _ := a.update.get(ctx, "", 10*time.Second, func(ctx context.Context) (string, time.Duration, error) {
		b, _, err := a.skt.web.send(ctx, "GET", latestURL, map[string]string{"Accept": "application/vnd.github+json"}, nil)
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

// updateRoute tells the owner at home which version runs, and the newer one or that there is none.
func (a *app) updateRoute(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{}
	if fromHome(r) && version != "0.0.0" { // a build without a version is not compared
		out["mine"] = version
		if os.Getenv("UPDATE_CHECK") != "0" {
			v := a.latest(r.Context())
			if m := versionRe.FindStringSubmatch(v); m != nil && newer(v, version) {
				out["version"] = m[1] + "." + m[2] + "." + m[3]
			} else if m != nil {
				out["current"] = true
			}
		}
	}
	reply(w, 200, out)
}
