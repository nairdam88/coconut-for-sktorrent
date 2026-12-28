package titles

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"

	"coconut/internal/text"
	"coconut/internal/torrent"
)

// Sport, documentaries and small local shows are often in no database. They get our own ids,
// which hold everything needed, so they work after a restart too:
//   cot:<hash>.<data>       one torrent
//   con:<data>[:s:e]        a film or show known only by its name
//   con:more.<data>         the page with all results of a film or an episode

var (
	torrentIDRe = regexp.MustCompile(`^(cot:([a-f0-9]{40})\.([\w-]+))(?::(\d{1,3}):(\d{1,4}))?$`)
	nameIDRe    = regexp.MustCompile(`^(con:([\w-]+))(?::(\d{1,3}):(\d{1,4}))?$`)
)

func pack(v ...any) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}

func unpack(s string, v ...any) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && json.Unmarshal(b, &v) == nil
}

func TorrentID(r torrent.Result) string {
	return "cot:" + r.Hash + "." + pack(r.Name, r.Category, r.Size)
}

const moreID = "con:more." // it begins like the others, so players that know the addon need no new manifest

// MoreID is the page with all results of what the first id says; name is only shown.
func MoreID(id, name string) string { return moreID + pack(id, name) }

// ParseMoreID gives back both.
func ParseMoreID(s string) (id, name string, ok bool) {
	data, ok := strings.CutPrefix(s, moreID)
	if !ok || len(s) > 3000 || !unpack(data, &id, &name) {
		return "", "", false
	}
	_, ok = ParseID(id)
	return id, name, ok
}

func NameID(names []string, year int) string { return "con:" + pack(names, year) }

// ParseOwnID reads both kinds of our ids.
func ParseOwnID(id string) (Request, bool) {
	if len(id) > 2000 {
		return Request{}, false
	}
	if m := torrentIDRe.FindStringSubmatch(id); m != nil {
		x := torrent.Result{Hash: m[2], Seeds: -1}
		if !unpack(m[3], &x.Name, &x.Category, &x.Size) || x.Name == "" {
			return Request{}, false
		}
		return Request{ID: m[1], Only: &x, Series: m[4] != "", Season: text.Atoi(m[4]), Episode: text.Atoi(m[5])}, true
	}
	m := nameIDRe.FindStringSubmatch(id)
	if m == nil {
		return Request{}, false
	}
	r := Request{ID: m[1], Series: m[3] != "", Season: text.Atoi(m[3]), Episode: text.Atoi(m[4])}
	var names []string
	if !unpack(m[2], &names, &r.Year) {
		return Request{}, false
	}
	r.Names = text.Unique(names)
	r.Names = r.Names[:min(len(r.Names), 2)]
	return r, len(r.Names) > 0 && text.Letters(r.Names[0]) != ""
}

func Poster(hash string) string { return "https://cdn.sktorrent.eu/obrazky/" + hash + ".jpg" }
