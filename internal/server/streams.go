package server

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"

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
	"coconut/internal/torrent"
)

type app struct {
	web        *fetch.Client
	port       string // http, told to the settings page
	store      *settings.Store
	titles     *titles.Finder
	finder     *search.Finder
	skt        *sktorrent.Client
	torbox     *debrid.TorBox
	realdebrid *debrid.RealDebrid
	clicks     *fetch.Cache[string]
	ahead      *fetch.Cache[bool] // episodes already prepared
	update     *fetch.Cache[string]
	updating   atomic.Bool
	beta       betaSwitch
	checked    atomic.Int64 // when the owner last asked GitHub by hand
	program    string       // the file an update replaces
	restart    func()       // starts it again
	tls        *homeTLS
	live       *live.Videos
	shelf      *catalog.Shelf
	lists      *catalog.Lists
	discover   *catalog.Discover
	seen       *seen
	journal    *journal.Journal
	pictures   pictures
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
	torrent.Result
	size    int64
	guess   bool
	each    int64 // about one film, when the whole pack was opened: the largest size counts for one film
	quality int
	ready   bool
	refused bool           // Real-Debrid will most likely not take it
	film    torrent.Choice // one film from a pack that was opened as a whole
}

// offers finds the torrents and applies the user's settings.
func (a *app) offers(ctx context.Context, set settings.Settings, r titles.Request) ([]offer, titles.Title, []journal.Step, error) {
	title, err := a.titles.Of(ctx, r)
	if err != nil {
		return nil, title, nil, err
	}
	if r.Only != nil { // someone who opens one match wants that match, the filters would only hide it
		o := offer{Result: *r.Only, size: r.Only.Size, quality: torrent.Quality(r.Only.Name)}
		ready, err := a.ready(ctx, set, []string{o.Hash})
		o.ready = ready[o.Hash]
		list := []offer{o}
		if wholePack(r, nil) {
			list = a.eachFilm(ctx, set, list)
		}
		return list, title, []journal.Step{{What: "names", Text: o.Name, Error: journal.ErrorCode(err)}}, nil
	}
	got := a.finder.Find(ctx, set.Account, title, r.Season, r.Episode)
	notes := []journal.Step{{What: "names", Text: strings.Join(title.Names, " / ")}}
	notes = append(notes, title.Trouble...)
	notes = append(notes, got.Log...)
	if publicURL == "" {
		a.seen.add(got.Items)
	}
	if len(got.Items) == 0 {
		return nil, title, notes, got.Err
	}
	hashes := make([]string, len(got.Items))
	for i, x := range got.Items {
		hashes[i] = x.Hash
	}
	ready, err := a.ready(ctx, set, hashes)
	if err != nil {
		notes = append(notes, journal.Step{What: set.Service, Error: journal.ErrorCode(err)})
	}
	whole := wholePack(r, got.Items)
	list := make([]offer, len(got.Items))
	for i, x := range got.Items {
		o := offer{Result: x, quality: torrent.Quality(x.Name), ready: ready[x.Hash], refused: set.Service == "realdebrid" && !ready[x.Hash] && debrid.OftenRefused.MatchString(x.Name)}
		if o.size = x.Size; r.Series || len(torrent.OneFilm(title.Names)) > 0 { // otherwise a whole pack is opened
			o.size, o.guess = torrent.EpisodeSize(x, r.Series, title.Counts)
		} else {
			o.each, _ = torrent.EpisodeSize(x, false, nil)
		}
		list[i] = o
	}
	if set.Service == "p2p" { // nothing is ever ready there
		set.ReadyOnly = false
	}
	notes = append(notes, a.pictures.fill(ctx, a.skt, set, list)...)
	list, why := choose(list, set.Options)
	if whole {
		list = a.eachFilm(ctx, set, list)
	}
	return list, title, append(notes, why...), nil
}

func (a *app) ready(ctx context.Context, set settings.Settings, hashes []string) (map[string]bool, error) {
	s, key := a.service(set)
	if s == nil {
		return nil, nil
	}
	return s.Cached(ctx, key, hashes)
}

func resName(q int) string {
	return map[int]string{torrent.UHD4K: "2160p", torrent.HD1080: "1080p", torrent.HD720: "720p"}[q]
}

// choose filters and sorts. The steps tell how many torrents each setting left.
// With "last resort", when nothing is left, the fewest seeders and the resolution give way, for one result.
// What nobody shares and is not ready still stays out, and every other setting holds.
func choose(list []offer, set settings.Options) ([]offer, []journal.Step) {
	left, notes := filter(list, set)
	if len(left) > 0 || !set.LastResort {
		return left, notes
	}
	set.MinSeeds, set.Res, set.MaxResults = 1, settings.AllRes, 1
	left, again := filter(list, set)
	if len(left) == 0 {
		return left, notes // the usual steps say why
	}
	return left, append([]journal.Step{{What: "lastresort", N: len(list), Of: len(list)}}, again...)
}

func filter(list []offer, set settings.Options) ([]offer, []journal.Step) {
	var notes []journal.Step
	// fact is what a torrent has where the setting looks, so the debug page shows why it was left out.
	keep := func(label, value string, on bool, ok func(offer) bool, fact ...func(offer) string) {
		if !on {
			return
		}
		before, gone, has := list, []string{}, []string(nil)
		list = text.Filter(before, func(o offer) bool { // asks once for each, the last two count
			fits := ok(o)
			if !fits {
				gone = append(gone, o.Name)
				for _, f := range fact {
					has = append(has, f(o))
				}
			}
			return fits
		})
		if len(gone) > 0 {
			notes = append(notes, journal.Step{What: label, Text: value, N: len(list), Of: len(before), Names: gone, Values: has})
		}
	}
	keep("words", strings.Join(set.Exclude, ", "), len(set.Exclude) > 0, func(o offer) bool {
		return len(text.Filter(set.Exclude, func(w string) bool { return torrent.Blocked(w, o.Name, o.Category) })) == 0
	})
	keep("adult", "", set.HideAdult, func(o offer) bool { return !torrent.Adult(o.Result) })
	keep("lang", strings.Join(set.Lang, ", "), set.LangOnly, func(o offer) bool { return torrent.LanguageFits(set.Lang, torrent.Languages(o.Name)) },
		func(o offer) string { return strings.ToUpper(strings.Join(torrent.Languages(o.Name), ", ")) })
	keep("res", strings.Join(set.Res, ", "), len(set.Res) < len(settings.AllRes), func(o offer) bool {
		if r := resName(o.quality); r != "" {
			return text.Contains(set.Res, r)
		}
		return text.Contains(set.Res, "sd") // old rips rarely say their resolution
	}, func(o offer) string { return cmp.Or(resName(o.quality), "SD / ?") })
	keep("size", fmt.Sprint(set.MaxSize, " GB"), set.MaxSize > 0, func(o offer) bool {
		size := cmp.Or(o.each, o.size)
		return size > 0 && float64(size) <= set.MaxSize*(1<<30)
	}, func(o offer) string {
		if size := cmp.Or(o.each, o.size); size > 0 {
			return fmt.Sprintf("%.1f GB", float64(size)/(1<<30))
		}
		return "? GB"
	})
	keep("seeds", fmt.Sprint(set.MinSeeds), set.MinSeeds > 0, func(o offer) bool { return o.ready || o.Seeds >= set.MinSeeds },
		func(o offer) string {
			if o.Seeds < 0 {
				return "👥 ?"
			}
			return fmt.Sprint("👥 ", o.Seeds)
		})
	keep("ready", "", set.ReadyOnly, func(o offer) bool { return o.ready })

	score := map[string]func(offer) float64{
		"ready": func(o offer) float64 {
			if o.ready {
				return 1
			}
			return 0
		},
		"quality": func(o offer) float64 { return float64(o.quality) },
		"lang":    func(o offer) float64 { return torrent.LanguageScore(set.Lang, torrent.Languages(o.Name)) },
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
	if len(list) > 1 {
		names := make([]string, len(list))
		for i, o := range list {
			names[i] = o.Name
		}
		notes = append(notes, journal.Step{What: "order", Text: strings.Join(set.Sort, ", "), N: len(list), Of: len(list), Names: names})
	}
	used, place := map[int]int{}, 0
	keep("perres", fmt.Sprint(set.MaxPerRes), set.MaxPerRes > 0, func(o offer) bool { used[o.quality]++; return used[o.quality] <= set.MaxPerRes })
	keep("most", fmt.Sprint(set.MaxResults), set.MaxResults > 0, func(offer) bool { place++; return place <= set.MaxResults })
	return list, notes
}

var shownMarks = []struct{ key, text string }{
	{"dv", "Dolby Vision"}, {"hdr10p", "HDR10+"}, {"hdr10", "HDR"}, {"av1", "AV1"}, {"hevc", "HEVC"},
	{"remux", "Remux"}, {"bluray", "BluRay"}, {"webdl", "WEB-DL"}, {"cam", "CAM"}, {"3d", "3D"},
	{"atmos", "Atmos"}, {"ch71", "7.1"}, {"ch51", "5.1"},
}

func (o offer) stream(base, token string, set settings.Options, r titles.Request, t titles.Title) Stream {
	name, about := o.written(set, r, t)
	group := "coconut-" + strings.ReplaceAll(strings.ToLower(strings.Join(o.qualities(), "-")), " ", "")
	hints := map[string]any{"bingeGroup": group, "notWebReady": true, "filename": o.fileName(r, t)}
	if o.size > 0 && !o.guess {
		hints["videoSize"] = o.size
	}
	query := url.Values{"id": {r.ID}, "n": {o.Name}}
	if o.film.Film != "" {
		query.Set("f", o.film.File.Path)
	}
	return Stream{
		Name:          name,
		Title:         about, // never "description" too, for Stremio they are one field and it would refuse the result
		URL:           base + "/u/" + token + "/play/" + playPath(r, o.Hash) + "?" + query.Encode(),
		BehaviorHints: hints,
	}
}

// badgeWords are written the way Nuvio's badges ("Fusion style") look for them. What the names always write so is not here.
var badgeWords = []struct{ key, text string }{
	{"remux", "REMUX"}, {"bluray", "BluRay"}, {"bdrip", "BluRay"}, {"webdl", "WEB-DL"}, {"webrip", "WEBRip"}, {"hdtv", "HDTV"},
	{"dv", "DV"}, {"hdr10p", "HDR10+"}, {"hevc", "HEVC"}, {"avc", "AVC"}, {"atmos", "Atmos"}, {"truehd", "TrueHD"}, {"ddp", "DDP"}, {"ch71", "7.1"}, {"ch51", "5.1"},
}

var (
	rating    = regexp.MustCompile(`(?i)\s*=\s*[CČ]SFD.*$`)
	notInFile = regexp.MustCompile(`[\\:*?"<>|\x00-\x1f]+`)
)

// fileName is not shown. Nuvio looks for its badges there, so they do not depend on what the person chose to see,
// and it finds the next episode of the same torrent by it.
func (o offer) fileName(r titles.Request, t titles.Title) string {
	name := strings.ReplaceAll(rating.ReplaceAllString(o.Name, ""), "/", "-")
	if o.film.Film != "" {
		name = torrent.FileName(o.film.File.Path)
	}
	if r.Series {
		name = fmt.Sprintf("%s S%sE%s %s", t.Names[0], text.Pad(r.Season), text.Pad(r.Episode), name)
	}
	words := []string{}
	if q := map[int]string{torrent.UHD4K: "2160p", torrent.HD1080: "1080p", torrent.HD720: "720p", torrent.SD: "480p"}[o.quality]; q != "" {
		words = append(words, q)
	}
	has := torrent.Properties(o.Name, o.Category)
	for _, b := range badgeWords {
		if has[b.key] {
			words = append(words, b.text)
		}
	}
	if len(words) > 0 {
		name += " [" + strings.Join(text.Unique(words), " ") + "]"
	}
	return strings.Join(strings.Fields(notInFile.ReplaceAllString(name, " ")), " ")
}

func playPath(r titles.Request, hash string) string {
	return fmt.Sprintf("%s/%s/%d/%d", titles.Kind(r.Series), hash, r.Season, r.Episode)
}

func note(set settings.Options, base, token, sk, en string) []Stream {
	if set.Page == "en" {
		sk = en
	}
	return []Stream{{Name: "Coconut", Title: sk, ExternalURL: base + "/u/" + token + "/configure"}}
}

func (a *app) streams(ctx context.Context, base, token string, set settings.Settings, r titles.Request) []Stream {
	service, key := a.service(set)
	if service != nil && key == "" {
		return note(set.Options, base, token, "Chýba kľúč služby "+service.Name()+".\nDoplň ho v nastaveniach.", "The "+service.Name()+" key is missing.\nAdd it in the settings.")
	}
	start := time.Now()
	list, title, notes, err := a.offers(ctx, set, r)
	out := make([]Stream, len(list))
	if service == nil {
		var more []journal.Step
		out, more = a.p2pStreams(ctx, set, r, title, list)
		notes = append(notes, more...)
	} else {
		for i, o := range list {
			out[i] = o.stream(base, token, set.Options, r, title)
		}
	}
	seconds := time.Since(start).Seconds()
	entry := journal.Entry{Kind: "search", Title: r.Label(title), Shown: len(out), Seconds: seconds, Steps: notes}
	if len(out) == 0 {
		entry.Why = journal.Why(notes, title.Names, err)
	}
	a.journal.Add(entry)
	log.Printf("%.20s S%dE%d: %d shown in %.1fs [%s] %v", r.ID, r.Season, r.Episode, len(out), seconds, journal.JoinSteps(notes), orEmpty(err))
	if len(list) == 0 {
		if err != nil && len(title.Names) > 0 {
			return note(set.Options, base, token, "SKTorrent teraz neodpovedá alebo má veľa hľadaní.\nSkús to znova o minútu.", "SKTorrent is not answering or has too many searches.\nTry again in a minute.")
		}
		if len(title.Trouble) > 0 && entry.Why == "names" {
			return note(set.Options, base, token, "Služba s českými a slovenskými názvami teraz neodpovedá.\nSkús to znova o minútu.", "The service with Czech and Slovak names is not answering.\nTry again in a minute.")
		}
		return []Stream{}
	}
	if len(out) == 0 && !set.Account.OK() {
		return note(set.Options, base, token, "Našli sa len balíky.\nPri P2P sa pre ne prihlás na SKTorrent.", "Only packs were found.\nWith P2P they need an SKTorrent login.")
	}
	return out
}

func orEmpty(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func newClick(set settings.Settings, r titles.Request, hash, name string) debrid.Click {
	key := set.TorBox
	if set.Service == "realdebrid" {
		key = set.RealDebrid
	}
	return debrid.Click{Hash: hash, Name: name, Series: r.Series, Season: r.Season, Episode: r.Episode, Account: set.Account, Key: key, Private: !set.Anonymous}
}

// prepareNext adds the next episode to the service while this one plays, so it is ready in time.
func (a *app) prepareNext(ctx context.Context, token string, set settings.Settings, r titles.Request) {
	service, _ := a.service(set)
	if service == nil || !set.NextEpisode || !r.Series || r.ID == "" || r.Only != nil {
		return
	}
	title, err := a.titles.Of(ctx, r)
	if err != nil {
		return
	}
	s, e, ok := title.Next(r.Season, r.Episode)
	if !ok {
		return
	}
	next := titles.Request{ID: r.ID, Series: true, Season: s, Episode: e, Names: r.Names, Year: r.Year, Keys: r.Keys}
	a.ahead.Get(ctx, fmt.Sprint(token, next), time.Minute, func(ctx context.Context) (bool, time.Duration, error) {
		set.ReadyOnly = false
		list, _, _, err := a.offers(ctx, set, next)
		if err != nil || len(list) == 0 || len(text.Filter(list, func(o offer) bool { return o.ready })) > 0 {
			return false, time.Hour, err
		}
		alive := text.Filter(list, func(o offer) bool { return o.Seeds > 0 && !o.refused })
		if len(alive) == 0 {
			return false, time.Hour, nil
		}
		c := newClick(set, next, alive[0].Hash, alive[0].Name)
		added, err := service.Prepare(ctx, c)
		if err == nil && !added {
			return false, time.Hour, nil
		}
		a.journal.Add(journal.Entry{Kind: "next", Title: next.Label(title), Error: journal.ErrorCode(err), Steps: []journal.Step{{What: "names", Text: alive[0].Name}}})
		log.Printf("next episode %s S%dE%d: %s %s", r.ID, s, e, alive[0].Name, orEmpty(err))
		return true, 12 * time.Hour, err
	})
}
