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

	// A row at home for every chosen sort; without "best" the main list stays in Discover only.
	_, out = x.send(`{"token":"` + on[len("/u/"):] + `","options":{"page":"sk","catalogs":["tmdb_czsk"],"listRows":["new","votes","nonsense"]}}`)
	m = x.json(on + "/manifest.json")
	testkit.Want(t, each(m["catalogs"], "id"), "[tmdb_czsk tmdb_czsk.new tmdb_czsk.votes]")
	testkit.Want(t, each(m["catalogs"], "showInHome"), "[false true true]")
	testkit.Want(t, each(m["catalogs"], "name")[1], "SKTorrent: CZ/SK filmy – Najnovšie")
	testkit.Want(t, names(".votes"), "[Priemer Obľúbený Jeden hlas]")
}
