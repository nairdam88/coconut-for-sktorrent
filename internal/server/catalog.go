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
		metas, _ := a.discover.Results(ctx, token, set.Account, m[1], kind)
		answer(w, false, "metas", catalog.InLanguage(metas, set.Page))
		return
	}
	c := settings.CatalogByID(id)
	if c == nil || c.Kind != kind || !text.Contains(set.Catalogs, id) {
		reply(w, 200, map[string]any{"metas": []titles.Meta{}})
		return
	}
	metas, done := a.shelf.List(ctx, set.Account, c, skip, time.Duration(set.CatalogHours)*time.Hour)
	answer(w, done, "metas", catalog.InLanguage(metas, set.Page))
}

func (a *app) metaRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, set, ok := a.settings(w, r)
	if !ok {
		return
	}
	req, ok := titles.ParseOwnID(strings.TrimSuffix(r.PathValue("id"), ".json"))
	if !ok {
		reply(w, http.StatusNotFound, map[string]any{"meta": nil})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), catalog.AnswerTime)
	defer cancel()
	kind := r.PathValue("kind")
	if req.Only == nil {
		if kind != "series" {
			kind = "movie"
		}
		m, done := a.discover.Meta(ctx, set.Account, set.Page, req, kind)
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
