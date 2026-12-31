// Package server answers Stremio and shows the settings and debug pages.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"coconut/internal/build"
	"coconut/internal/catalog"
	"coconut/internal/debrid"
	"coconut/internal/fetch"
	"coconut/internal/journal"
	"coconut/internal/live"
	"coconut/internal/search"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/titles"
)

func newApp(st *settings.Store, rt http.RoundTripper) *app {
	w := fetch.New(rt)
	s := sktorrent.New(w)
	a := &app{web: w, store: st, titles: titles.New(w), finder: search.New(s), skt: s, torbox: debrid.NewTorBox(w, s), realdebrid: debrid.NewRealDebrid(w, s), clicks: fetch.NewCache[string](1000), ahead: fetch.NewCache[bool](1000), live: &live.Videos{}, update: fetch.NewCache[string](2)}
	a.lists = catalog.NewLists(a.titles)
	a.shelf, a.discover, a.journal, a.seen = catalog.NewShelf(s, a.titles), catalog.NewDiscover(s, a.titles), journal.New(""), newSeen("")
	w.Told = func(l fetch.Limit) { a.journal.Limit(l) }
	s.Asked = func(why, what string, found int, err error) {
		a.journal.Asked(journal.Ask{Why: why, What: what, Found: found, Error: journal.ErrorCode(err)})
	}
	return a
}

func (a *app) handler() http.Handler {
	files, _ := fs.Sub(build.Source, "web")
	static := http.FileServerFS(files)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/configure", http.StatusFound) })
	mux.Handle("GET /web/", http.StripPrefix("/web/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The browser asks every time, but downloads a file only when it has changed.
		if b, err := fs.ReadFile(files, r.URL.Path); err == nil {
			sum := sha256.Sum256(b)
			w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:8])+`"`)
			w.Header().Set("Cache-Control", "no-cache")
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		static.ServeHTTP(w, r)
	})))
	page := func(w http.ResponseWriter, r *http.Request) { sendPage(w, "web/settings.html") }
	a.debugRoutes(mux)
	mux.HandleFunc("GET /configure", page)
	mux.HandleFunc("GET /u/{token}/configure", page)
	mux.HandleFunc("GET /source.zip", build.SendSource)
	mux.HandleFunc("GET /live/{id}/video.mkv", func(w http.ResponseWriter, r *http.Request) { a.live.Serve(w, r) })
	mux.HandleFunc("GET /api/info", a.info)
	mux.HandleFunc("GET /api/update", a.updateRoute)
	mux.HandleFunc("POST /api/update", a.updateNow)
	mux.HandleFunc("POST /api/beta", a.setBeta)
	mux.HandleFunc("POST /api/update/check", a.checkNow)
	mux.HandleFunc("GET /api/settings/{token}", a.getSettings)
	mux.HandleFunc("POST /api/settings", a.saveSettings)
	mux.HandleFunc("POST /api/preview", a.preview)
	mux.HandleFunc("POST /api/import", importSettings)
	mux.HandleFunc("POST /api/export-keys", a.exportKeys)
	mux.HandleFunc("GET /manifest.json", a.manifest)
	mux.HandleFunc("GET /u/{token}/manifest.json", a.manifest)
	mux.HandleFunc("GET /u/{token}/catalog/{kind}/{id}", a.catalogRoute)
	mux.HandleFunc("GET /u/{token}/catalog/{kind}/{id}/{extra}", a.catalogRoute)
	mux.HandleFunc("GET /u/{token}/meta/{kind}/{id}", a.metaRoute)
	mux.HandleFunc("GET /picture/{id}/{try}", a.pictureRoute)
	mux.HandleFunc("GET /u/{token}/stream/{kind}/{id}", a.streamRoute)
	mux.HandleFunc("GET /u/{token}/play/{kind}/{hash}/{s}/{e}", a.playRoute)
	return mux
}

func sendPage(w http.ResponseWriter, name string) {
	b, _ := fs.ReadFile(build.Source, name)
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'self'; connect-src *; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
	w.Write(b)
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// publicURL is set for a server open to everybody: no debug page, no home addresses.
var publicURL string

// baseURL is the address the visitor used, so links work at home and behind a proxy.
func baseURL(r *http.Request) string {
	if publicURL != "" {
		return publicURL
	}
	scheme := "http"
	if r.TLS != nil || strings.HasPrefix(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); hostRe.MatchString(h) {
		host = h
	}
	return scheme + "://" + host
}

var hostRe = regexp.MustCompile(`^[a-zA-Z0-9.-]+(?::\d{1,5})?$`)

// settings reads the token from the address; an unknown one ends with 404.
func (a *app) settings(w http.ResponseWriter, r *http.Request) (string, settings.Settings, bool) {
	token := r.PathValue("token")
	set, ok := a.store.Get(token)
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"error": "unknown link"})
	}
	return token, set, ok
}

func (a *app) manifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	configured, set := r.PathValue("token") != "", settings.Settings{}
	if configured {
		var ok bool
		if _, set, ok = a.settings(w, r); !ok {
			return
		}
	}
	shown := set.Options
	shown.Catalogs = settings.Usable(shown.Catalogs, set.TMDB)
	lists, kinds := shown.ManifestCatalogs()
	ids, resources := []string{"tt", "tmdb:", "tvdb:", "tvdb-"}, []any{"stream"}
	if len(lists) > 0 {
		ids = append(ids, "cot:", "con:")
		own := []string{"cot:", "con:"}
		if len(catalog.ListIDs(shown.Catalogs)) > 0 {
			own = append(own, "tt", "tmdb:") // the films of a list have their pages here too
		}
		resources = []any{"catalog", map[string]any{"name": "meta", "types": []string{"movie", "series", "other"}, "idPrefixes": own},
			map[string]any{"name": "stream", "types": kinds, "idPrefixes": ids}}
	}
	base := baseURL(r)
	reply(w, 200, map[string]any{
		"id": "community.coconut.sktorrent", "version": build.Version, "name": "Coconut for SKTorrent",
		"description": "Czech and Slovak torrents from SKTorrent, played through TorBox, Real-Debrid or P2P. Unofficial addon.",
		"logo":        base + "/web/icon-512.png",
		"types":       kinds, "catalogs": lists, "resources": resources,
		"idPrefixes":    ids,
		"behaviorHints": map[string]bool{"configurable": true, "configurationRequired": !configured, "p2p": set.Service == "p2p"},
	})
}

func (a *app) streamRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	token, set, ok := a.settings(w, r)
	if !ok {
		return
	}
	id, json := strings.CutSuffix(r.PathValue("id"), ".json")
	req, known := titles.ParseID(id)
	fits := r.PathValue("kind") == titles.Kind(req.Series) || req.Only != nil
	if !json || !known || !fits {
		reply(w, 200, map[string]any{"streams": []Stream{}})
		return
	}
	req.Keys = set.Keys()
	ctx, cancel := context.WithTimeout(r.Context(), search.SearchTime)
	defer cancel()
	reply(w, 200, map[string]any{"streams": a.streams(ctx, baseURL(r), token, set, req)})
}

var hashRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (a *app) playRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "no-store")
	token, set, ok := a.settings(w, r)
	if !ok {
		return
	}
	service, key := a.service(set)
	hash, s, e := r.PathValue("hash"), r.PathValue("s"), r.PathValue("e")
	if !hashRe.MatchString(hash) || !titles.DigitsOnly.MatchString(s) || !titles.DigitsOnly.MatchString(e) || service == nil || key == "" {
		http.Error(w, "bad link", http.StatusBadRequest)
		return
	}
	req := titles.Request{Series: r.PathValue("kind") == "series", Season: text.Atoi(s), Episode: text.Atoi(e), Keys: set.Keys()}
	if id, ok := titles.ParseID(r.URL.Query().Get("id")); ok {
		req.ID, req.Names, req.Year, req.Only = id.ID, id.Names, id.Year, id.Only
	}
	// A player asks for the same video several times; the service is asked only once.
	c := newClick(set, req, hash, r.URL.Query().Get("n"))
	c.File = r.URL.Query().Get("f")
	asked := strings.Join([]string{token, c.Key, playPath(req, hash), req.ID, c.File}, "|") // with the ID, a pack holds more films
	to, err := a.clicks.Get(r.Context(), asked, 45*time.Second, func(ctx context.Context) (string, time.Duration, error) {
		if req.ID != "" && (req.Series || req.Only == nil) {
			if t, err := a.titles.Of(ctx, req); err == nil { // known from the list, so it costs nothing
				c.Titles, c.Year = t.Names, t.Year
			}
		}
		to, err := service.Play(ctx, c)
		state := to
		switch {
		case errors.Is(err, debrid.ErrNoFile):
			state = "nofile"
		case errors.Is(err, debrid.ErrRefused):
			state = "refused"
		case err != nil:
			state = "failed"
		case strings.HasPrefix(to, "http"):
			state = "link"
		case !text.Contains([]string{"rad", "nove", "pridany", "subor", "hlada"}, to):
			state = "busy"
		}
		e := journal.Entry{Kind: "play", Title: text.First(c.Name, hash), Why: state}
		if err != nil {
			e.Error = err.Error()
		}
		a.journal.Add(e)
		if strings.HasPrefix(to, "http") {
			return to, 10 * time.Minute, err
		}
		return to, 5 * time.Second, err
	})
	switch {
	case errors.Is(err, debrid.ErrNoFile):
		http.Error(w, "V torrente sa s istotou nenašiel tento film alebo epizóda. This torrent does not certainly hold this film or episode.", http.StatusNotFound)
		return
	case errors.Is(err, debrid.ErrRefused):
		http.Error(w, service.Name()+" tento torrent odmieta, vyber iný. "+service.Name()+" refuses this torrent, pick another one.", http.StatusBadGateway)
		return
	case err != nil:
		log.Printf("play %s: %v", hash[:8], err)
		http.Error(w, service.Name()+": "+strings.TrimPrefix(err.Error(), service.Name()+": "), http.StatusBadGateway)
		return
	}
	go a.prepareNext(context.WithoutCancel(r.Context()), token, set, req)
	if !strings.HasPrefix(to, "http") {
		if at := a.live.Add(live.Video{Page: set.Page, Service: service.Name(), LoggedIn: set.Account.OK(), Load: func(ctx context.Context) (*debrid.Torrent, bool, error) {
			return service.State(ctx, c.Key, c.Hash)
		}}); at != "" {
			to = at
		} else {
			to = "/web/video/" + to + ".mp4"
		}
	}
	http.Redirect(w, r, to, http.StatusFound)
}

func (a *app) info(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*") // the page tests other addresses of this server
	out := map[string]any{"id": a.id, "version": build.Version, "defaults": settings.Defaults(), "looks": map[string]any{"sk": settings.Presets("sk"), "en": settings.Presets("en")}, "addresses": []string{}, "home": fromHome(r)}
	if fromHome(r) {
		out["addresses"], out["suggested"], out["http"] = a.tls.addresses(), a.seen.common(), a.port
		if a.tls != nil {
			out["domain"], out["https"] = homeDomain, a.tls.port
		}
	}
	reply(w, 200, out)
}

// view is what the page gets: never the key or the login itself, only whether they are there. Only exportKeys gives them out.
func view(token string, s settings.Settings) map[string]any {
	return map[string]any{"token": token, "options": s.Options, "torbox": s.TorBox != "", "realdebrid": s.RealDebrid != "", "tmdb": s.TMDB != "", "tvdb": s.TVDB != "", "account": s.Account.Name}
}

func (a *app) getSettings(w http.ResponseWriter, r *http.Request) {
	if token, set, ok := a.settings(w, r); ok {
		reply(w, 200, view(token, set))
	}
}

// readJSON accepts only JSON: another website cannot send this type without asking first, and it is never allowed.
func readJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"error": "type"})
		return false
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(out) != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "data"})
		return false
	}
	return true
}

// exportKeys gives the saved keys and the SKTorrent login for a backup file, when the person ticks it.
// Only at home: who has just the link from the player must not get them through the internet.
func (a *app) exportKeys(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !fromHome(r) {
		http.NotFound(w, r)
		return
	}
	if !readJSON(w, r, &in) { // another website cannot send this type
		return
	}
	set, ok := a.store.Get(in.Token)
	if !ok {
		reply(w, http.StatusNotFound, map[string]string{"error": "link"})
		return
	}
	out := map[string]any{}
	for k, v := range map[string]string{"torbox": set.TorBox, "realdebrid": set.RealDebrid, "tmdb": set.TMDB, "tvdb": set.TVDB} {
		if v != "" {
			out[k] = v
		}
	}
	if set.Account.OK() {
		out["account"] = set.Account
	}
	reply(w, 200, out)
}

// importSettings checks the options from a file and gives them back for the page to show. Nothing is saved, the person presses Save.
func importSettings(w http.ResponseWriter, r *http.Request) {
	in := struct{ Options settings.Options }{settings.Defaults()} // what an older file lacks stays as usual
	if readJSON(w, r, &in) {
		reply(w, 200, map[string]any{"options": in.Options.Clean()})
	}
}

func (a *app) saveSettings(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, code string) { reply(w, status, map[string]string{"error": code}) }
	in := struct {
		Token      string
		Options    settings.Options
		TorBox     *string // missing = keep, empty = remove
		RealDebrid *string
		TMDB, TVDB *string
		User       string
		Password   string
		Account    *sktorrent.Account // from a backup file
		Logout     bool
	}{Options: settings.Defaults()}
	if !readJSON(w, r, &in) {
		return
	}
	set := settings.Settings{}
	if in.Token != "" {
		var ok bool
		if set, ok = a.store.Get(in.Token); !ok {
			fail(http.StatusNotFound, "link")
			return
		}
	}
	set.Options = in.Options.Clean()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	for _, x := range []struct {
		code    string
		check   func(context.Context, string) error
		in, key *string
	}{{"torbox", a.torbox.CheckKey, in.TorBox, &set.TorBox}, {"realdebrid", a.realdebrid.CheckKey, in.RealDebrid, &set.RealDebrid},
		{"tmdb", a.titles.Keyed.CheckTMDB, in.TMDB, &set.TMDB}, {"tvdb", a.titles.Keyed.CheckTVDB, in.TVDB, &set.TVDB}} {
		if x.in == nil {
			continue
		}
		if *x.key = strings.TrimSpace(*x.in); *x.key != "" && x.check(ctx, *x.key) != nil {
			fail(http.StatusUnprocessableEntity, x.code)
			return
		}
	}
	set.Catalogs = settings.Usable(set.Catalogs, set.TMDB) // checked above: a TMDB list only with a working key
	if in.Logout {
		set.Account = sktorrent.Account{}
	}
	if in.Account != nil {
		if set.Account = in.Account.Clean(); !set.Account.OK() {
			fail(http.StatusUnprocessableEntity, "login")
			return
		}
	}
	if in.User != "" && in.Password != "" {
		account, err := a.skt.SignIn(ctx, in.User, in.Password)
		if errors.Is(err, sktorrent.ErrLogin) {
			fail(http.StatusUnprocessableEntity, "login")
			return
		}
		if err != nil {
			fail(http.StatusBadGateway, "sktorrent")
			return
		}
		set.Account = account
	}
	token, err := a.store.Save(in.Token, set)
	if err != nil {
		log.Printf("settings: %v", err)
		fail(http.StatusInternalServerError, "save")
		return
	}
	reply(w, 200, view(token, set))
}

// service returns the chosen service and its key; nil for P2P, where Stremio downloads by itself.
func (a *app) service(set settings.Settings) (debrid.Service, string) {
	switch set.Service {
	case "p2p":
		return nil, ""
	case "realdebrid":
		return a.realdebrid, set.RealDebrid
	}
	return a.torbox, set.TorBox
}
