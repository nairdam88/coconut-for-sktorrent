package server

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"coconut/internal/build"
	"coconut/internal/fakenet"
	"coconut/internal/testkit"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v0.1.1", "0.1.0", true}, {"v0.1.10", "0.1.9", true}, {"1.0.0", "0.9.9", true}, {"v0.1.0", "0.1.0", false}, {"v0.1.0", "0.2.0", false},
		{"", "0.1.0", false}, {"v2", "0.1.0", false}, {"v0.2.0<script>", "0.1.0", false}} {
		testkit.Want(t, newer(c.a, c.b), c.want)
	}
}

func TestUpdateIsShown(t *testing.T) {
	old := build.Version
	defer func() { build.Version = old }()
	for _, c := range []struct {
		mine, body, off string
		status          int
		want            string
		asked           int
	}{
		{"0.1.0", `{"tag_name":"v0.2.0"}`, "", 200, "map[mine:0.1.0 version:0.2.0]", 1},
		{"0.2.0", `{"tag_name":"v0.2.0"}`, "", 200, "map[current:true mine:0.2.0]", 1},
		{"0.3.0", `{"tag_name":"v0.2.0"}`, "", 200, "map[current:true mine:0.3.0]", 1}, // a build from the newest source
		{"0.1.0", `{"message":"Not Found"}`, "", 404, "map[mine:0.1.0]", 1},
		{"0.1.0", `no`, "", 200, "map[mine:0.1.0]", 1},
		{"0.0.0", `{"tag_name":"v0.2.0"}`, "", 200, "map[]", 0},
		{"0.1.0", `{"tag_name":"v0.2.0"}`, "0", 200, "map[mine:0.1.0]", 0},
	} {
		build.Version = c.mine
		t.Setenv("UPDATE_CHECK", c.off)
		asked := 0
		x := startOn(t, &fakenet.World{}, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
			testkit.Want(t, r.URL.String(), latestURL)
			asked++
			return &http.Response{StatusCode: c.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(c.body)), Request: r}, nil
		}))
		x.json("/api/update")
		testkit.Want(t, []any{fmt.Sprint(x.json("/api/update")), asked}, "["+c.want+" "+fmt.Sprint(c.asked)+"]") // opened twice, asked once
		// Visitors from the internet do not see it and do not make it ask.
		r, _ := http.NewRequest("GET", x.url+"/api/update", nil)
		r.Header.Set("X-Forwarded-For", "8.8.8.8")
		res, _ := http.DefaultClient.Do(r)
		b, _ := io.ReadAll(res.Body)
		testkit.Want(t, strings.TrimSpace(string(b)), "{}")
	}
}
