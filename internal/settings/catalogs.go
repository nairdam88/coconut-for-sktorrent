package settings

import (
	"net/url"
	"slices"
	"strings"

	"coconut/internal/text"
)

// Catalogues for the Stremio home page: what is new and popular on SKTorrent. New users start with the two lists of what is new.
// A title found in Cinemeta opens as usual, the rest gets our own id.

type Catalog struct {
	ID, Kind, sk, en string
	Kids             bool
	Direct           bool // every torrent is a thing of its own, nothing is looked up
	Params           url.Values
	TMDB             string // made from this TMDB list instead of SKTorrent, needs the TMDB key
}

func listParams(category, order, active, genre string) url.Values {
	v := url.Values{"search": {""}, "category": {category}, "order": {order}, "active": {active}, "by": {"DESC"}}
	if genre != "" {
		v.Set("zaner", genre)
	}
	return v
}

// The ids stay the same, saved settings hold them.
var catalogs = []Catalog{
	{ID: "skt_movies_trending", Kind: "movie", sk: "Populárne filmy", en: "Popular films", Params: listParams("1", "seeds", "1", "")},
	{ID: "skt_movies_new", Kind: "movie", sk: "Nové filmy", en: "New films", Params: listParams("1", "data", "0", "")},
	{ID: "skt_movies_popular", Kind: "movie", sk: "Najsťahovanejšie filmy", en: "Most downloaded films", Params: listParams("1", "finished", "0", "")},
	{ID: "skt_series_trending", Kind: "series", sk: "Populárne seriály", en: "Popular shows", Params: listParams("16", "seeds", "0", "")},
	{ID: "skt_series_new", Kind: "series", sk: "Nové seriály", en: "New shows", Params: listParams("16", "data", "0", "")},
	{ID: "skt_series_popular", Kind: "series", sk: "Najsťahovanejšie seriály", en: "Most downloaded shows", Params: listParams("16", "finished", "0", "")},
	{ID: "skt_docs_trending", Kind: "movie", Direct: true, sk: "Populárne dokumenty", en: "Popular documentaries", Params: listParams("17", "seeds", "0", "")},
	{ID: "skt_docs", Kind: "movie", Direct: true, sk: "Nové dokumenty", en: "New documentaries", Params: listParams("17", "data", "0", "")},
	{ID: "skt_docs_popular", Kind: "movie", Direct: true, sk: "Najsťahovanejšie dokumenty", en: "Most downloaded documentaries", Params: listParams("17", "finished", "0", "")},
	{ID: "skt_kids", Kind: "movie", Kids: true, sk: "Rozprávky", en: "Fairy tales", Params: listParams("5", "seeds", "0", "")},
	{ID: "skt_kids_series", Kind: "series", Kids: true, sk: "Detské seriály", en: "Kids' shows", Params: listParams("16", "data", "0", "Animovany")},
	{ID: "skt_sport", Kind: "other", Direct: true, sk: "Šport", en: "Sport", Params: listParams("44", "data", "0", "")},
	// The list holds Czech and Slovak films that are on SKTorrent. A script outside Coconut keeps it up to date.
	{ID: "tmdb_czsk", Kind: "movie", sk: "CZ/SK filmy", en: "CZ/SK films", TMDB: "8744430"},
}

// ListRowIDs name the sorts of ListSorts, in the same order, in saved settings and in catalogue ids.
var ListRowIDs = []string{"best", "new", "old", "votes", "popular"}

// CatalogRow takes "tmdb_czsk.new" apart: the catalogue and the sort it is fixed to, -1 when it is not.
func CatalogRow(id string) (base string, sort int) {
	base, row, _ := strings.Cut(id, ".")
	return base, slices.Index(ListRowIDs, row)
}

// ListSorts are the choices of a TMDB list, the first is the usual one: best, newest, oldest, most votes, popular.
var ListSorts = map[string][]string{
	"sk": {"Najlepšie", "Najnovšie", "Najstaršie", "Najviac hlasov", "Populárne"},
	"en": {"Best", "Newest", "Oldest", "Most votes", "Popular"},
}

func catalogIDs() (out []string) {
	for _, c := range catalogs {
		out = append(out, c.ID)
	}
	return out
}

func CatalogByID(id string) *Catalog {
	for i := range catalogs {
		if catalogs[i].ID == id {
			return &catalogs[i]
		}
	}
	return nil
}

func (c Catalog) name(page string) string {
	if page == "en" {
		return "SKTorrent: " + c.en
	}
	return "SKTorrent: " + c.sk
}

// Usable leaves out the lists that need a TMDB key when there is none.
func Usable(ids []string, tmdbKey string) []string {
	out := []string{} // never null, the settings page reads it
	for _, id := range ids {
		if c := CatalogByID(id); tmdbKey != "" || c == nil || c.TMDB == "" {
			out = append(out, id)
		}
	}
	return out
}

// ---- The manifest ----

func (set Options) ManifestCatalogs() (list []map[string]any, kinds []string) {
	list, kinds = []map[string]any{}, []string{"movie", "series"}
	for _, id := range set.Catalogs {
		c := CatalogByID(id)
		hidden := text.Contains(set.CatalogsHidden, id)
		extra := []map[string]any{}
		if c.TMDB != "" {
			extra = append(extra, map[string]any{"name": "genre", "isRequired": hidden, "options": ListSorts[set.Page]})
		} else if hidden { // Stremio leaves a list with a required choice out of the home page; Nuvio looks at showInHome
			all := "Všetko"
			if set.Page == "en" {
				all = "All"
			}
			extra = append(extra, map[string]any{"name": "genre", "isRequired": true, "options": []string{all}})
		}
		extra = append(extra, map[string]any{"name": "skip", "isRequired": false})
		main := map[string]any{"type": c.Kind, "id": id, "name": c.name(set.Page), "showInHome": !hidden, "extra": extra}
		list = append(list, main)
		if c.TMDB != "" && !hidden {
			list = append(list, set.listRows(c, main)...)
		}
		if !slices.Contains(kinds, c.Kind) {
			kinds = append(kinds, c.Kind)
		}
	}
	if set.SearchRow {
		for _, kind := range []string{"series", "movie"} {
			list = append(list, map[string]any{"type": kind, "id": SearchCatalog, "name": "SKTorrent", "extra": []map[string]any{{"name": "search", "isRequired": true}}})
		}
	}
	return list, kinds
}

// listRows names the main list after its usual sort and returns one more list for every other chosen sort.
// Without "best" among them the main list stays in Discover only.
func (set Options) listRows(c *Catalog, main map[string]any) (more []map[string]any) {
	chosen := func(i int) bool { return slices.Contains(set.ListRows, ListRowIDs[i]) }
	name := func(i int) string { return c.name(set.Page) + " – " + ListSorts[set.Page][i] }
	for i := 1; i < len(ListRowIDs); i++ {
		if chosen(i) {
			more = append(more, map[string]any{"type": c.Kind, "id": c.ID + "." + ListRowIDs[i], "name": name(i), "showInHome": true,
				"extra": []map[string]any{{"name": "skip", "isRequired": false}}})
		}
	}
	switch {
	case !chosen(0) && len(more) > 0:
		main["showInHome"] = false
		main["extra"] = []map[string]any{{"name": "genre", "isRequired": true, "options": ListSorts[set.Page]}, {"name": "skip", "isRequired": false}}
	case len(more) > 0:
		main["name"] = name(0)
	}
	return more
}

const SearchCatalog = "skt_search"
