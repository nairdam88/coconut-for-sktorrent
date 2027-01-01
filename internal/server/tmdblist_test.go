package server

import (
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/testkit"
)

func TestTMDBList(t *testing.T) {
	x := start(t, &fakenet.World{})
	_, out := x.send(`{"torbox":"good","options":{"page":"sk","catalogs":["tmdb_czsk"]}}`)
	testkit.Want(t, x.json("/u/" + out["token"].(string) + "/manifest.json")["catalogs"], "[]") // no TMDB key, no list
	testkit.Want(t, out["options"].(map[string]any)["catalogs"], "[]")                          // and it is not kept as chosen
	status, out := x.send(`{"torbox":"good","tmdb":"wrong","options":{"page":"sk","catalogs":["tmdb_czsk"]}}`)
	testkit.Want(t, []any{status, out["error"]}, "[422 tmdb]") // a key TMDB refuses saves nothing

	_, out = x.send(`{"torbox":"good","tmdb":"tmgood","options":{"page":"sk","catalogs":["tmdb_czsk"]}}`)
	on := "/u/" + out["token"].(string)
	m := x.json(on + "/manifest.json")
	testkit.Want(t, each(m["catalogs"], "name"), "[SKTorrent: CZ/SK filmy]")
	testkit.Want(t, each(m["catalogs"].([]any)[0].(map[string]any)["extra"], "name"), "[genre skip]")
	names := func(extra string) []any {
		return each(x.json(on + "/catalog/movie/tmdb_czsk" + extra + ".json")["metas"], "name")
	}
	testkit.Want(t, names(""), "[Obľúbený Jeden hlas Priemer]")                 // one vote of 10 is not the best
	testkit.Want(t, names("/genre=Najnovšie"), "[Jeden hlas Obľúbený Priemer]") // a date in the future is at the end
	testkit.Want(t, names("/genre=Najstaršie"), "[Obľúbený Jeden hlas Priemer]")
	testkit.Want(t, names("/genre=Najviac%20hlasov"), "[Priemer Obľúbený Jeden hlas]")
	testkit.Want(t, names("/genre=Populárne"), "[Obľúbený Priemer Jeden hlas]")
	testkit.Want(t, len(names("/skip=3")), 0)
	// TMDB's wide picture first, then the one from the file, then the poster. The file also fills missing posters.
	metas := func() any { return x.json(on + "/catalog/movie/tmdb_czsk.json")["metas"] }
	for range 100 { // the file is read after the list
		if each(metas(), "poster")[2] != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	testkit.Want(t, each(metas(), "background"), "[https://image.tmdb.org/t/p/w1280/wide.jpg https://p/1.jpg https://p/3.jpg]")
	testkit.Want(t, each(metas(), "poster")[2], "https://p/3.jpg")
	var ids []any
	for range 100 { // the IMDb numbers come after the list
		if ids = each(x.json(on + "/catalog/movie/tmdb_czsk.json")["metas"], "id"); ids[0] == "tt2" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	testkit.Want(t, ids, "[tt2 tmdb:1 tmdb:3]")

	// The films of the list have a page, under either number; anything else is left to other addons.
	meta := x.json(on + "/manifest.json")["resources"].([]any)[1].(map[string]any)
	testkit.Want(t, meta["idPrefixes"], "[cot: con: tt tmdb:]")
	full := x.json(on + "/meta/movie/tt2.json")["meta"].(map[string]any)
	testkit.Want(t, []any{full["id"], full["description"], full["runtime"], full["genres"], full["director"]}, "[tt2 O filme 89 min [Komédia] [Režisér]]")
	testkit.Want(t, []any{full["background"], full["logo"]}, "[https://image.tmdb.org/t/p/w1280/wide.jpg https://image.tmdb.org/t/p/w500/cs.png]")
	testkit.Want(t, each(full["app_extras"].(map[string]any)["cast"], "photo"), "[https://image.tmdb.org/t/p/w185/h.jpg]")
	testkit.Want(t, full["app_extras"].(map[string]any)["certification"], "12+")                                      // the Slovak rating first
	testkit.Want(t, x.json(on + "/meta/movie/tmdb:1.json")["meta"].(map[string]any)["background"], "https://p/1.jpg") // TMDB has no page: what the list knows
	testkit.Want(t, x.json(on + "/meta/movie/tt999.json")["meta"], "<nil>")
	testkit.Want(t, x.json(on + "/meta/series/tt2.json")["meta"], "<nil>")

	// With an age limit the films rated for older ones are left out: ČSFD's rating from the file counts first,
	// else TMDB's. Unrated ones stay, as film 3.
	limit := func(age string) []any {
		x.send(`{"token":"` + on[len("/u/"):] + `","options":{"page":"sk","catalogs":["tmdb_czsk"],"listAge":"` + age + `"}}`)
		return names("")
	}
	testkit.Want(t, limit("12"), "[Obľúbený Priemer]")
	testkit.Want(t, limit("15"), "[Obľúbený Jeden hlas Priemer]")
	testkit.Want(t, len(limit("nonsense")), 3)

	// A row at home for every chosen sort; without "best" the main list stays in Discover only.
	_, out = x.send(`{"token":"` + on[len("/u/"):] + `","options":{"page":"sk","catalogs":["tmdb_czsk"],"listRows":["new","votes","nonsense"]}}`)
	m = x.json(on + "/manifest.json")
	testkit.Want(t, each(m["catalogs"], "id"), "[tmdb_czsk tmdb_czsk.new tmdb_czsk.votes]")
	testkit.Want(t, each(m["catalogs"], "showInHome"), "[false true true]")
	testkit.Want(t, each(m["catalogs"], "name")[1], "SKTorrent: CZ/SK filmy – Najnovšie")
	testkit.Want(t, names(".votes"), "[Priemer Obľúbený Jeden hlas]")
}
