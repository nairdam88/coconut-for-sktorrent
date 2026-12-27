package main

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"sort"
	"strings"
	"time"
)

type app struct {
	port       string // http, told to the settings page
	store      *store
	titles     *titles
	finder     *finder
	skt        *skt
	torbox     *torbox
	realdebrid *realdebrid
	clicks     *cache[string]
	ahead      *cache[bool] // episodes already prepared
	update     *cache[string]
	tls        *homeTLS
	live       *live
	shelf      *shelf
	discover   *discover
	seen       *seen
	journal    *journal
	id         string // lets the page check that an address leads to this very server
}

type Stream struct {
	Name          string         `json:"name"`
	Title         string         `json:"title"`
	URL           string         `json:"url,omitempty"`
	InfoHash      string         `json:"infoHash,omitempty"`
	FileIdx       *int           `json:"fileIdx,omitempty"`
	Sources       []string       `json:"sources,omitempty"`
	ExternalURL   string         `json:"externalUrl,omitempty"`
	BehaviorHints map[string]any `json:"behaviorHints,omitempty"`
}

type offer struct {
	Result
	size    int64
	guess   bool
	quality int
	ready   bool
	refused bool // Real-Debrid will most likely not take it
}

// offers finds the torrents and applies the user's settings.
func (a *app) offers(ctx context.Context, set Settings, r Request) ([]offer, Title, []Step, error) {
	title, err := a.titles.of(ctx, r)
	if err != nil {
		return nil, title, nil, err
	}
	if r.Only != nil { // someone who opens one match wants that match, the filters would only hide it
		o := offer{Result: *r.Only, size: r.Only.Size, quality: quality(r.Only.Name)}
		ready, err := a.ready(ctx, set, []string{o.Hash})
		o.ready = ready[o.Hash]
		return []offer{o}, title, []Step{{What: "names", Text: o.Name, Error: errorCode(err)}}, nil
	}
	got := a.finder.find(ctx, set.Account, title, r.Season, r.Episode)
	notes := []Step{{What: "names", Text: strings.Join(title.Names, " / ")}}
	notes = append(notes, title.Trouble...)
	notes = append(notes, got.log...)
	if publicURL == "" {
		a.seen.add(got.items)
	}
	if len(got.items) == 0 {
		return nil, title, notes, got.err
	}
	hashes := make([]string, len(got.items))
	for i, x := range got.items {
		hashes[i] = x.Hash
	}
	ready, err := a.ready(ctx, set, hashes)
	if err != nil {
		notes = append(notes, Step{What: set.Service, Error: errorCode(err)})
	}
	list := make([]offer, len(got.items))
	for i, x := range got.items {
		o := offer{Result: x, quality: quality(x.Name), ready: ready[x.Hash], refused: set.Service == "realdebrid" && !ready[x.Hash] && rdRefusedRe.MatchString(x.Name)}
		o.size, o.guess = episodeSize(x, r.Series, title.Counts)
		list[i] = o
	}
	if set.Service == "p2p" { // nothing is ever ready there
		set.ReadyOnly = false
	}
	list, why := choose(list, set.Options)
	return list, title, append(notes, why...), nil
}

func (a *app) ready(ctx context.Context, set Settings, hashes []string) (map[string]bool, error) {
	s, key := a.service(set)
	if s == nil {
		return nil, nil
	}
	return s.cached(ctx, key, hashes)
}

func resName(q int) string {
	return map[int]string{uhd4k: "2160p", hd1080: "1080p", hd720: "720p"}[q]
}

// choose filters and sorts. The steps tell how many torrents each setting left.
func choose(list []offer, set Options) ([]offer, []Step) {
	var notes []Step
	keep := func(label string, on bool, ok func(offer) bool) {
		if !on {
			return
		}
		before := list
		if list = filter(before, ok); len(list) < len(before) {
			gone := []string{}
			for _, o := range before {
				if !ok(o) {
					gone = append(gone, o.Name)
				}
			}
			notes = append(notes, Step{What: label, N: len(list), Of: len(before), Names: few(gone)})
		}
	}
	keep("words", len(set.Exclude) > 0, func(o offer) bool {
		return len(filter(set.Exclude, func(w string) bool { return blocked(w, o.Name, o.Category) })) == 0
	})
	keep("adult", set.HideAdult, func(o offer) bool { return !adult(o.Result) })
	keep("lang", set.LangOnly, func(o offer) bool { return languageFits(set.Lang, languages(o.Name)) })
	keep("res", len(set.Res) < len(allRes), func(o offer) bool {
		if r := resName(o.quality); r != "" {
			return contains(set.Res, r)
		}
		return contains(set.Res, "sd") // old rips rarely say their resolution
	})
	keep("size", set.MaxSize > 0, func(o offer) bool { return o.size > 0 && float64(o.size) <= set.MaxSize*(1<<30) })
	keep("seeds", set.MinSeeds > 0, func(o offer) bool { return o.ready || o.Seeds >= set.MinSeeds })
	keep("ready", set.ReadyOnly, func(o offer) bool { return o.ready })

	score := map[string]func(offer) float64{
		"ready": func(o offer) float64 {
			if o.ready {
				return 1
			}
			return 0
		},
		"quality": func(o offer) float64 { return float64(o.quality) },
		"lang":    func(o offer) float64 { return languageScore(set.Lang, languages(o.Name)) },
		"seeds":   func(o offer) float64 { return float64(o.Seeds) },
		"size":    func(o offer) float64 { return float64(o.size) },
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].refused != list[j].refused {
			return list[j].refused
		}
		for _, by := range set.Sort {
			if a, b := score[by](list[i]), score[by](list[j]); a != b {
				return a > b
			}
		}
		return false
	})
	all := list
	if set.MaxPerRes > 0 {
		used := map[int]int{}
		list = filter(list, func(o offer) bool { used[o.quality]++; return used[o.quality] <= set.MaxPerRes })
	}
	if set.MaxResults > 0 && len(list) > set.MaxResults {
		list = list[:set.MaxResults]
	}
	if len(list) < len(all) {
		gone := []string{}
		for _, o := range all {
			if len(filter(list, func(x offer) bool { return x.Hash == o.Hash && x.Name == o.Name })) == 0 {
				gone = append(gone, o.Name)
			}
		}
		notes = append(notes, Step{What: "most", N: len(list), Of: len(all), Names: few(gone)})
	}
	return list, notes
}

var shownMarks = []struct{ key, text string }{
	{"dv", "Dolby Vision"}, {"hdr10p", "HDR10+"}, {"hdr10", "HDR"}, {"av1", "AV1"}, {"hevc", "HEVC"},
	{"remux", "Remux"}, {"bluray", "BluRay"}, {"webdl", "WEB-DL"}, {"cam", "CAM"}, {"3d", "3D"},
	{"atmos", "Atmos"}, {"ch71", "7.1"}, {"ch51", "5.1"},
}

func (o offer) stream(base, token string, set Options, r Request, t Title) Stream {
	name, about := o.written(set, r, t)
	group := "coconut-" + strings.ReplaceAll(strings.ToLower(strings.Join(o.qualities(), "-")), " ", "")
	return Stream{
		Name:          name,
		Title:         about,
		URL:           base + "/u/" + token + "/play/" + playPath(r, o.Hash) + "?" + url.Values{"id": {r.ID}, "n": {o.Name}}.Encode(),
		BehaviorHints: map[string]any{"bingeGroup": group, "notWebReady": true},
	}
}

func playPath(r Request, hash string) string {
	return fmt.Sprintf("%s/%s/%d/%d", kind(r.Series), hash, r.Season, r.Episode)
}

func note(set Options, base, token, sk, en string) []Stream {
	if set.Page == "en" {
		sk = en
	}
	return []Stream{{Name: "Coconut", Title: sk, ExternalURL: base + "/u/" + token + "/configure"}}
}

func (a *app) streams(ctx context.Context, base, token string, set Settings, r Request) []Stream {
	service, key := a.service(set)
	if service != nil && key == "" {
		return note(set.Options, base, token, "Chýba kľúč služby "+service.name()+".\nDoplň ho v nastaveniach.", "The "+service.name()+" key is missing.\nAdd it in the settings.")
	}
	start := time.Now()
	list, title, notes, err := a.offers(ctx, set, r)
	out := make([]Stream, len(list))
	if service == nil {
		var more []Step
		out, more = a.p2pStreams(ctx, set, r, title, list)
		notes = append(notes, more...)
	} else {
		for i, o := range list {
			out[i] = o.stream(base, token, set.Options, r, title)
		}
	}
	seconds := time.Since(start).Seconds()
	entry := Entry{Kind: "search", Title: r.label(title), Shown: len(out), Seconds: seconds, Steps: notes}
	if len(out) == 0 {
		entry.Why = why(notes, title.Names, err)
	}
	a.journal.add(entry)
	log.Printf("%.20s S%dE%d: %d shown in %.1fs [%s] %v", r.ID, r.Season, r.Episode, len(out), seconds, joinSteps(notes), orEmpty(err))
	if len(list) == 0 {
		if err != nil && len(title.Names) > 0 {
			return note(set.Options, base, token, "SKTorrent teraz neodpovedá alebo má veľa hľadaní.\nSkús to znova o minútu.", "SKTorrent is not answering or has too many searches.\nTry again in a minute.")
		}
		if len(title.Trouble) > 0 && entry.Why == "names" {
			return note(set.Options, base, token, "Služba s českými a slovenskými názvami teraz neodpovedá.\nSkús to znova o minútu.", "The service with Czech and Slovak names is not answering.\nTry again in a minute.")
		}
		return []Stream{}
	}
	if len(out) == 0 && !set.Account.ok() {
		return note(set.Options, base, token, "Našli sa len balíky epizód.\nPri P2P sa pre ne prihlás na SKTorrent.", "Only packs of episodes were found.\nWith P2P they need an SKTorrent login.")
	}
	return out
}

func orEmpty(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (set Settings) click(r Request, hash, name string) click {
	key := set.TorBox
	if set.Service == "realdebrid" {
		key = set.RealDebrid
	}
	return click{hash: hash, name: name, series: r.Series, s: r.Season, e: r.Episode, account: set.Account, key: key, private: !set.Anonymous}
}

// prepareNext adds the next episode to the service while this one plays, so it is ready in time.
func (a *app) prepareNext(ctx context.Context, token string, set Settings, r Request) {
	service, _ := a.service(set)
	if service == nil || !set.NextEpisode || !r.Series || r.ID == "" || r.Only != nil {
		return
	}
	title, err := a.titles.of(ctx, r)
	if err != nil {
		return
	}
	s, e, ok := title.next(r.Season, r.Episode)
	if !ok {
		return
	}
	next := Request{ID: r.ID, Series: true, Season: s, Episode: e, Names: r.Names, Year: r.Year, Keys: r.Keys}
	a.ahead.get(ctx, fmt.Sprint(token, next), time.Minute, func(ctx context.Context) (bool, time.Duration, error) {
		set.ReadyOnly = false
		list, _, _, err := a.offers(ctx, set, next)
		if err != nil || len(list) == 0 || len(filter(list, func(o offer) bool { return o.ready })) > 0 {
			return false, time.Hour, err
		}
		alive := filter(list, func(o offer) bool { return o.Seeds > 0 && !o.refused })
		if len(alive) == 0 {
			return false, time.Hour, nil
		}
		c := set.click(next, alive[0].Hash, alive[0].Name)
		added, err := service.prepare(ctx, c)
		if err == nil && !added {
			return false, time.Hour, nil
		}
		a.journal.add(Entry{Kind: "next", Title: next.label(title), Error: errorCode(err), Steps: []Step{{What: "names", Text: alive[0].Name}}})
		log.Printf("next episode %s S%dE%d: %s %s", r.ID, s, e, alive[0].Name, orEmpty(err))
		return true, 12 * time.Hour, err
	})
}
