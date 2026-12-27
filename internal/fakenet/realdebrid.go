package fakenet

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"coconut/internal/text"
	"coconut/internal/torrent"
)

// RDItem is a torrent as Real-Debrid writes it.
type RDItem struct {
	ID       string
	Filename string
	Hash     string
	Bytes    float64
	Progress float64
	Speed    float64
	Seeders  float64
	Status   string
	Links    []string
	Files    []struct {
		ID       int
		Path     string
		Bytes    int64
		Selected int
	}
}

// RealDebrid answers like Real-Debrid's API.
type RealDebrid struct {
	List   []*RDItem
	Has    bool // Real-Debrid already has the torrent
	Refuse bool
	Paths  []string
}

func (d *RealDebrid) answer(res *httptest.ResponseRecorder, r *http.Request, path, body string, note func(string, ...any)) {
	fail := func(status, code int, text string) {
		res.WriteHeader(status)
		fmt.Fprintf(res, `{"error":%q,"error_code":%d}`, text, code)
	}
	if r.Header.Get("Authorization") != "Bearer rdgood" {
		fail(401, 8, "bad_token")
		return
	}
	last := path[strings.LastIndex(path, "/")+1:]
	find := func() *RDItem {
		for _, t := range d.List {
			if t.ID == last {
				return t
			}
		}
		return nil
	}
	add := func(hash, status string) {
		t := &RDItem{ID: fmt.Sprint("N", len(d.List)), Hash: hash, Status: status, Filename: "Farma"}
		for i, p := range d.Paths {
			t.Files = append(t.Files, struct {
				ID       int
				Path     string
				Bytes    int64
				Selected int
			}{i + 1, p, 100, 0})
		}
		d.List = append(d.List, t)
		res.WriteHeader(201)
		fmt.Fprintf(res, `{"id":%q,"uri":"x"}`, t.ID)
	}
	form, _ := url.ParseQuery(body)
	switch {
	case path == "user":
		fmt.Fprint(res, `{"id":1}`)
	case path == "torrents":
		if len(d.List) == 0 {
			res.WriteHeader(204)
			return
		}
		json.NewEncoder(res).Encode(d.List)
	case d.Refuse && strings.HasPrefix(path, "torrents/add"):
		fail(451, 35, "infringing_file")
	case path == "torrents/addTorrent":
		t, _ := torrent.ParseTorrent([]byte(body))
		note("rd file %s %v", r.Method, t.Trackers)
		add(t.Hash, "waiting_files_selection")
	case path == "torrents/addMagnet":
		note("rd magnet")
		add(strings.TrimPrefix(form.Get("magnet"), "magnet:?xt=urn:btih:"), "magnet_conversion")
	case strings.HasPrefix(path, "torrents/delete/"):
		note("rd delete %s", last)
		res.WriteHeader(204)
	case strings.HasPrefix(path, "torrents/info/"):
		t := find()
		json.NewEncoder(res).Encode(t)
		if t.Status == "magnet_conversion" { // the next question finds it further
			t.Status = "waiting_files_selection"
		}
	case strings.HasPrefix(path, "torrents/selectFiles/"):
		t := find()
		note("rd select %s", form.Get("files"))
		t.Status = "downloading"
		if d.Has {
			t.Status, t.Progress = "downloaded", 100
		}
		for i := range t.Files {
			if text.Contains(strings.Split(form.Get("files"), ","), fmt.Sprint(t.Files[i].ID)) {
				t.Files[i].Selected = 1
				if d.Has {
					t.Links = append(t.Links, "https://real-debrid.com/d/"+fmt.Sprint(t.Files[i].ID))
				}
			}
		}
		res.WriteHeader(204)
	case path == "unrestrict/link":
		note("rd link %s", form.Get("link"))
		fmt.Fprintf(res, `{"download":"https://cdn.test/rd%s"}`, form.Get("link")[strings.LastIndex(form.Get("link"), "/")+1:])
	default:
		fail(404, 7, "unknown_ressource")
	}
}
