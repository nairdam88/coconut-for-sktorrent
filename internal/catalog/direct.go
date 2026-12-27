package catalog

import (
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// Any torrent can be opened by its ID, also one that no database knows. In the search of the player people write
// "skt-" and the ID (the end of the torrent's address on SKTorrent), or paste the whole address.

var directRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^skt[\s:_-]*([a-f0-9]{40})$`),
	regexp.MustCompile(`(?i)sktorrent\.eu/.*[?&]id=([a-f0-9]{40})\b`),
	regexp.MustCompile(`(?i)^([a-f0-9]{40})$`),
}

func directHash(text string) string {
	for _, re := range directRes {
		if m := re.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
			return strings.ToLower(m[1])
		}
	}
	return ""
}

// direct gives the one torrent as a film, or as a show when it holds more episodes.
func (d *Discover) direct(ctx context.Context, a sktorrent.Account, hash, kind string) (metas []titles.Meta, done bool) {
	x, _ := d.skt.Details(ctx, a, hash)
	if x == nil || x.Torrent.Name == "" {
		return []titles.Meta{}, false
	}
	pack := episodesIn(x.Files)
	if len(x.Files) > 0 && len(torrent.Videos(x.Files, nil)) == 0 || (len(pack) > 0) != (kind == "series") {
		return []titles.Meta{}, true
	}
	r := x.Torrent
	r.Hash = hash
	return []titles.Meta{DirectMeta(r, kind, "sk")}, true
}

// episodesIn reads the episodes from the names of the files. One episode alone is played like a film.
func episodesIn(files []torrent.File) map[int][]int {
	found, n := map[int][]int{}, 0
	for _, x := range torrent.Videos(files, nil) {
		name := path.Base(strings.ReplaceAll(x.File.Path, "\\", "/"))
		m := episodeMark.FindStringSubmatch(name)
		if m == nil {
			if m = crossMark.FindStringSubmatch(name); m == nil {
				continue
			}
			m = append(m, "")
		}
		s, from := text.Atoi(m[1]), text.Atoi(m[2])
		for e := from; e <= max(from, min(text.Atoi(m[3]), from+50)); e++ {
			if !slices.Contains(found[s], e) {
				found[s], n = append(found[s], e), n+1
			}
		}
	}
	if n < 2 {
		return nil
	}
	return found
}

// PackMeta is the page of a torrent with more episodes.
func (d *Discover) PackMeta(ctx context.Context, a sktorrent.Account, r titles.Request, lang string) (titles.Meta, bool) {
	m := DirectMeta(*r.Only, "series", lang)
	m.ID, m.Videos = r.ID, []titles.Video{}
	x, _ := d.skt.Details(ctx, a, r.Only.Hash)
	if x == nil {
		return m, false
	}
	word := "Epizóda"
	if lang == "en" {
		word = "Episode"
	}
	pack := episodesIn(x.Files)
	for _, s := range slices.Sorted(maps.Keys(pack)) {
		slices.Sort(pack[s])
		for _, e := range pack[s] {
			m.Videos = append(m.Videos, titles.Video{ID: fmt.Sprintf("%s:%d:%d", r.ID, s, e), Title: fmt.Sprintf("%s %d", word, e), Season: s, Episode: e})
		}
	}
	return m, true
}
