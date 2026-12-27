package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Settings live on the server, so the addon link never changes and holds no password or key.

type Settings struct {
	Account    Account `json:"account"`
	TorBox     string  `json:"torbox"`
	RealDebrid string  `json:"realdebrid,omitempty"`
	TMDB       string  `json:"tmdb,omitempty"`
	TVDB       string  `json:"tvdb,omitempty"`
	Options
}

// Options are the part the settings page may see and change.
type Options struct {
	Page           string   `json:"page"`    // language of the page and the notes: sk or en
	Service        string   `json:"service"` // torbox, realdebrid or p2p
	Sort           []string `json:"sort"`
	Lang           []string `json:"lang"`
	LangOnly       bool     `json:"langOnly"`
	Res            []string `json:"res"`
	Exclude        []string `json:"exclude"`
	HideAdult      bool     `json:"hideAdult"`
	ReadyOnly      bool     `json:"readyOnly"`
	SkipDead       bool     `json:"skipDead,omitempty"` // only in older settings, the same as MinSeeds 1
	NextEpisode    bool     `json:"nextEpisode"`
	Anonymous      bool     `json:"anonymous"`
	MaxSize        float64  `json:"maxSize"` // GB, 0 = any
	MinSeeds       int      `json:"minSeeds"`
	MaxPerRes      int      `json:"maxPerRes"`
	MaxResults     int      `json:"maxResults"`
	Catalogs       []string `json:"catalogs"`       // in the chosen order
	CatalogsHidden []string `json:"catalogsHidden"` // only in Discover, not on the home page
	CatalogHours   int      `json:"catalogHours"`   // how old a list may be: 6, 12 or 24
	SearchRow      bool     `json:"searchRow"`
	Trackers       bool     `json:"trackers"`       // P2P: Stremio gets the tracker addresses too
	Show           []string `json:"show,omitempty"` // only in older settings: details that were on
	Look           *Look    `json:"look"`           // nil = the usual one
}

var (
	allSort = []string{"ready", "quality", "lang", "seeds", "size"}
	allLang = []string{"sk", "cz", "en", "multi"}
	allRes  = []string{"2160p", "1080p", "720p", "sd"}
	allShow = []string{"lang", "quality", "size", "seeds"}
)

func defaults() Options {
	return Options{Page: "sk", Service: "torbox", Sort: slices.Clone(allSort), Lang: []string{"sk", "cz"}, Res: slices.Clone(allRes), Exclude: []string{}, Catalogs: []string{"skt_movies_new", "skt_series_new"}, CatalogsHidden: []string{}, CatalogHours: 24, HideAdult: true, Trackers: true}
}

func known(list, all []string) []string {
	return unique(filter(list, func(x string) bool { return contains(all, x) }))
}

// clean keeps only values that make sense, whatever the page or an old file sent.
func (o Options) clean() Options {
	if o.Page != "en" {
		o.Page = "sk"
	}
	if !contains(allServices, o.Service) {
		o.Service = "torbox"
	}
	o.Sort, o.Lang, o.Res = known(o.Sort, allSort), known(o.Lang, allLang), known(o.Res, allRes)
	o.Catalogs, o.CatalogsHidden = known(o.Catalogs, catalogIDs()), known(o.CatalogsHidden, catalogIDs())
	if o.CatalogHours != 6 && o.CatalogHours != 12 {
		o.CatalogHours = 24
	}
	if len(o.Res) == 0 {
		o.Res = slices.Clone(allRes)
	}
	if o.Show = known(o.Show, allShow); len(o.Show) > 0 && o.Look == nil {
		l := classic(o.Page).without(o.Show)
		o.Look = &l
	}
	o.Show, o.Look = nil, o.Look.clean(o.Page)
	words := []string{}
	for _, w := range o.Exclude {
		if w = strings.TrimSpace(w); len(w) > 1 && len(w) <= 60 {
			words = append(words, w)
		}
	}
	words = unique(words)
	o.Exclude = words[:min(len(words), 50)]
	o.MaxSize = min(max(o.MaxSize, 0), 10000)
	if o.SkipDead {
		o.MinSeeds, o.SkipDead = max(o.MinSeeds, 1), false
	}
	o.MinSeeds = min(max(o.MinSeeds, 0), 10000)
	o.MaxPerRes = min(max(o.MaxPerRes, 0), 100)
	o.MaxResults = min(max(o.MaxResults, 0), 200)
	return o
}

type store struct {
	mu   sync.RWMutex
	file string
	all  map[string]Settings
}

var tokenRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &store{file: filepath.Join(dir, "settings.json"), all: map[string]Settings{}}
	b, err := os.ReadFile(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.all); err != nil {
		return nil, err
	}
	for token, v := range s.all { // a file from an older version lacks the newer settings
		v.Options = v.Options.clean()
		s.all[token] = v
	}
	return s, nil
}

func (s *store) get(token string) (Settings, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.all[token]
	return v, ok
}

var errFull = errors.New("this server holds too many settings")

// save writes the settings under the token, or under a new one when it is empty.
func (s *store) save(token string, v Settings) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == "" {
		if len(s.all) >= 500 {
			return "", errFull
		}
		b := make([]byte, 16)
		rand.Read(b)
		token = hex.EncodeToString(b)
	}
	old, had := s.all[token]
	s.all[token] = v
	if err := s.write(); err != nil {
		if delete(s.all, token); had {
			s.all[token] = old
		}
		return "", err
	}
	return token, nil
}

func (s *store) write() error {
	b, err := json.MarshalIndent(s.all, "", " ")
	if err != nil {
		return err
	}
	return writeFile(s.file, b)
}
