package server

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"coconut/internal/catalog"
	"coconut/internal/settings"
	"coconut/internal/text"
	"coconut/internal/titles"
)

// ---- Addresses ----

var (
	searchExtra = regexp.MustCompile(`(?s)^search=(.*?)((?:&(?:skip|genre)=[^&]*)*)$`)
	skipExtra   = regexp.MustCompile(`(?:^|&)skip=(\d{1,6})`)
)

func answer(w http.ResponseWriter, done bool, key string, v any) {
	if done {
		w.Header().Set("Cache-Control", "max-age=1800")
	}
	reply(w, 200, map[string]any{key: v})
}

func (a *app) catalogRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	token, set, ok := a.settings(w, r)
	if !ok {
		return
	}
	id, extra := r.PathValue("id"), r.PathValue("extra")
	if extra == "" {
		id = strings.TrimSuffix(id, ".json")
	}
	extra = strings.TrimSuffix(extra, ".json")
	ctx, cancel := context.WithTimeout(r.Context(), catalog.AnswerTime)
	defer cancel()
	kind := r.PathValue("kind")
	skip := 0
	if m := skipExtra.FindStringSubmatch(extra); m != nil {
		skip = text.Atoi(m[1])
	}
	if id == settings.SearchCatalog {
		m := searchExtra.FindStringSubmatch(extra)
		if !set.SearchRow || m == nil || skip > 0 {
			reply(w, 200, map[string]any{"metas": []titles.Meta{}})
			return
		}
		if strings.HasPrefix(r.UserAgent(), "NuvioTV/") { // it waits a minute, the others about 5 seconds
			longer, stop := context.WithTimeout(r.Context(), searchTimeTV)
			defer stop()
			ctx = longer
		}
		metas, _ := a.discover.Results(ctx, token, set.Account, m[1], kind)
		metas = catalog.InLanguage(metas, set.Page)
		for i, x := range metas {
			if strings.HasPrefix(x.Poster, catalog.PicturePath) {
				metas[i].Poster = baseURL(r) + x.Poster
			}
		}
		answer(w, false, "metas", metas)
		return
	}
	id, row := settings.CatalogRow(id)
	c := settings.CatalogByID(id)
	if c == nil || c.Kind != kind || !text.Contains(set.Catalogs, id) || row >= 0 && c.TMDB == "" {
		reply(w, 200, map[string]any{"metas": []titles.Meta{}})
		return
	}
	if c.TMDB != "" {
		sorted := genreOf(extra)
		if row >= 0 {
			sorted = settings.ListSorts[set.Page][row]
		}
		metas, done := a.lists.List(ctx, set.TMDB, c.TMDB, set.Page, sorted, set.ListAge, skip)
		answer(w, done, "metas", metas)
		return
	}
	metas, done := a.shelf.List(ctx, set.Account, c, skip, time.Duration(set.CatalogHours)*time.Hour)
	answer(w, done, "metas", catalog.InLanguage(metas, set.Page))
}

// genreOf is the chosen sort of a TMDB list.
func genreOf(extra string) string {
	for _, part := range strings.Split(extra, "&") {
		if v, ok := strings.CutPrefix(part, "genre="); ok {
			return v
		}
	}
	return ""
}

const searchTimeTV = 10 * time.Second

// pictureRoute leads to the picture of a title from the search row, or draws a card with its name.
func (a *app) pictureRoute(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4500*time.Millisecond) // Nuvio waits 5 s for a picture
	defer cancel()
	address, name, year := a.discover.Picture(ctx, r.PathValue("id"))
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	switch {
	case address != "":
		http.Redirect(w, r, address, http.StatusFound)
	case name == "":
		http.NotFound(w, r)
	default:
		h.Set("Content-Type", "image/svg+xml")
		h.Set("Content-Security-Policy", "default-src 'none'")
		w.Write(catalog.Card(name, year))
	}
}

func (a *app) metaRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, set, ok := a.settings(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), catalog.AnswerTime)
	defer cancel()
	kind, id := r.PathValue("kind"), strings.TrimSuffix(r.PathValue("id"), ".json")
	var lists []string
	if set.TMDB != "" {
		lists = catalog.ListIDs(set.Catalogs)
	}
	req, ok := titles.ParseOwnID(id)
	if !ok {
		if kind == "movie" {
			for _, list := range lists {
				if m, on, done := a.lists.Film(ctx, set.TMDB, list, set.Page, id); on {
					answer(w, done, "meta", m)
					return
				}
			}
		}
		reply(w, http.StatusNotFound, map[string]any{"meta": nil}) // the player asks the next addon
		return
	}
	if req.Only == nil {
		if kind != "series" {
			kind = "movie"
		}
		m, done := a.discover.Meta(ctx, set.Account, set.Page, req, kind, func(known *titles.Meta) {
			for _, list := range lists {
				a.lists.Better(ctx, set.TMDB, list, set.Page, known)
			}
		})
		answer(w, done, "meta", m)
		return
	}
	if kind == "series" {
		m, done := a.discover.PackMeta(ctx, set.Account, req, set.Page)
		answer(w, done, "meta", m)
		return
	}
	if kind != "other" {
		answer(w, true, "meta", catalog.DirectMeta(*req.Only, "movie", set.Page))
		return
	}
	m := catalog.DirectMeta(*req.Only, kind, set.Page)
	d, _ := a.skt.Details(ctx, set.Account, req.Only.Hash)
	if d != nil && d.Story != "" {
		m = catalog.Describe(m, d, nil, set.Page, m.Description)
	}
	answer(w, d != nil, "meta", m)
}
