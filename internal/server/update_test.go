package server

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
		{"", "0.1.0", false}, {"v2", "0.1.0", false}, {"v0.2.0-beta.1", "0.1.10", true}, {"v0.2.0-beta.10", "0.2.0-beta.9", true}, {"v0.2.0", "0.2.0-beta.3", true},
		{"v0.2.0-beta.3", "0.2.0", false}, {"v0.1.11", "0.2.0-beta.1", false}, {"v0.2.0-rc1", "0.1.0", false}, {"v0.2.0<script>", "0.1.0", false}} {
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
		{"0.1.0", `{"tag_name":"v0.2.0"}`, "", 200, "map[beta:false mine:0.1.0 version:0.2.0]", 1},
		{"0.2.0", `{"tag_name":"v0.2.0"}`, "", 200, "map[beta:false current:true mine:0.2.0]", 1},
		{"0.3.0", `{"tag_name":"v0.2.0"}`, "", 200, "map[beta:false current:true mine:0.3.0]", 1}, // a build from the newest source
		{"0.1.0", `{"message":"Not Found"}`, "", 404, "map[beta:false mine:0.1.0]", 1},
		{"0.1.0", `no`, "", 200, "map[beta:false mine:0.1.0]", 1},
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

func TestUpdateNow(t *testing.T) {
	old := build.Version
	defer func() { build.Version = old }()
	build.Version = "0.1.0"
	tag, asked := "v0.2.0", []string{}
	x := startOn(t, &fakenet.World{}, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
		status, body := 404, "no"
		if r.URL.String() == latestURL {
			status, body = 200, `{"tag_name":"`+tag+`"}`
		} else {
			asked = append(asked, r.URL.String())
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}))
	x.app.program = filepath.Join(t.TempDir(), "coconut")
	os.WriteFile(x.app.program, []byte("before"), 0o755)
	x.app.restart = func() { t.Error("restarted after a failed update") }
	press := func(kind, from string) string {
		r, _ := http.NewRequest("POST", x.url+"/api/update", strings.NewReader("{}"))
		r.Header.Set("Content-Type", kind)
		if from != "" {
			r.Header.Set("X-Forwarded-For", from)
		}
		res, err := http.DefaultClient.Do(r)
		testkit.Want(t, err, nil)
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return fmt.Sprint(res.StatusCode, " ", strings.TrimSpace(string(b)))
	}
	testkit.Want(t, press("application/json", "8.8.8.8"), "404 404 page not found") // from the internet
	testkit.Want(t, press("text/plain", ""), `415 {"error":"type"}`)                // from another website
	testkit.Want(t, len(asked), 0)
	x.app.updating.Store(true)
	testkit.Want(t, press("application/json", ""), `409 {"error":"busy"}`)
	x.app.updating.Store(false)
	testkit.Want(t, press("application/json", ""), `502 {"error":"download"}`)
	testkit.Want(t, asked, "["+releasesURL+"v0.2.0/checksums.txt]")
	testkit.Want(t, x.app.updating.Load(), false) // it can be tried again
	build.Version = "0.2.0"
	testkit.Want(t, press("application/json", ""), `409 {"error":"none"}`)
	build.Version = "0.1.0"
	t.Setenv("UPDATE_CHECK", "0")
	testkit.Want(t, press("application/json", ""), `409 {"error":"none"}`)
	testkit.Want(t, len(asked), 1)
}

func TestTestVersions(t *testing.T) {
	old := build.Version
	defer func() { build.Version = old }()
	build.Version = "0.1.10"
	x := startOn(t, &fakenet.World{}, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
		body := `{"tag_name":"v0.1.10"}`
		if r.URL.String() == allURL {
			body = `[{"tag_name":"v0.3.0-beta.1","draft":true},{"tag_name":"v0.1.10"},{"tag_name":"v0.2.0-beta.2","prerelease":true},{"tag_name":"v0.2.0-beta.1","prerelease":true},{"tag_name":"nightly"}]`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}))
	x.app.beta = betaSwitch{filepath.Join(t.TempDir(), "beta")}
	usual := "map[beta:false current:true mine:0.1.10]"
	testkit.Want(t, x.json("/api/update"), usual)
	for range 2 { // pressing it twice does no harm
		_, out := x.post("/api/beta", `{"on":true}`)
		testkit.Want(t, out, "map[beta:true mine:0.1.10 version:0.2.0-beta.2]")
	}
	r, _ := http.NewRequest("POST", x.url+"/api/beta", strings.NewReader(`{"on":false}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", "8.8.8.8") // from the internet
	res, _ := http.DefaultClient.Do(r)
	testkit.Want(t, []any{res.StatusCode, x.app.beta.on()}, "[404 true]")
	for range 2 {
		_, out := x.post("/api/beta", `{"on":false}`)
		testkit.Want(t, out, usual)
	}
}

func TestCheckNow(t *testing.T) {
	old := build.Version
	defer func() { build.Version = old }()
	build.Version = "0.1.10"
	tag, status, asked := "v0.1.10", 200, 0
	x := startOn(t, &fakenet.World{}, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
		asked++
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"tag_name":"` + tag + `"}`)), Request: r}, nil
	}))
	check := func() string { return fmt.Sprint(x.post("/api/update/check", "{}")) }
	x.json("/api/update")
	tag = "v0.2.0"
	testkit.Want(t, x.json("/api/update"), "map[beta:false current:true mine:0.1.10]") // remembered for 12 hours
	status = 500
	testkit.Want(t, check(), "502 map[error:github]")
	testkit.Want(t, x.json("/api/update"), "map[beta:false current:true mine:0.1.10]") // still known
	status = 200
	testkit.Want(t, check(), "200 map[beta:false mine:0.1.10 version:0.2.0]")
	testkit.Want(t, x.json("/api/update"), "map[beta:false mine:0.1.10 version:0.2.0]")
	before := asked
	testkit.Want(t, check(), "200 map[beta:false mine:0.1.10 version:0.2.0]") // too soon, nobody is asked
	testkit.Want(t, asked, before)
	r, _ := http.NewRequest("POST", x.url+"/api/update/check", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", "8.8.8.8") // from the internet
	res, _ := http.DefaultClient.Do(r)
	testkit.Want(t, res.StatusCode, 404)
}
