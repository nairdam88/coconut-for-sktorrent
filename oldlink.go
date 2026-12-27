package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The older addon keeps every setting inside its link. This reads such a link, so nobody has to set it all again.

var (
	oldHDR    = map[string]string{"hdr": "HDR", "dv": "Dolby Vision", "hevc": "HEVC", "atmos": "Atmos"}
	oldSource = map[string]string{"webdl": "WEB-DL", "bluray": "BluRay", "hdtv": "HDTV", "dvdrip": "DVDRip", "webrip": "WEBRip", "hdrip": "HDRip", "ppv": "PPV",
		"remux": "Remux", "cam": "CAM", "screener": "Screener", "vodrip": "VODRip", "tvrip": "TVRip"}
)

var errOld = errors.New("not a link of the older addon")

// loose accepts "3", 3 and "" where the older pages were not consistent.
type loose float64

func (l *loose) UnmarshalJSON(b []byte) error {
	v, _ := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	*l = loose(v)
	return nil
}

type oldConfig struct {
	UID, Pass                                          string
	User_ID, Password                                  string
	TorBox, Tb_Key                                     string
	P2PTrackery                                        bool
	P2PKod                                             *bool
	RealDebrid, TMDB, TVDB, DebridProvider             string
	Lang, Res, Sort, Exclude, Adult, Hdr, Source, Show []string
	Catalogs, CatalogsDiscover                         []string
	LangOnly, CachedOnly, PrecacheNextEpisode, TbKod   bool
	SktHladanie                                        bool
	MaxSize, MinSeeds, MaxPerRes, MaxResults           loose
}

func first(list ...string) string {
	for _, x := range list {
		if x != "" {
			return x
		}
	}
	return ""
}

func readOldLink(link string) (Settings, error) {
	link = strings.TrimSpace(link)
	for _, part := range strings.Split(link, "/") {
		b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(part, "="))
		var old oldConfig
		if err != nil || len(b) == 0 || b[0] != '{' || json.Unmarshal(b, &old) != nil {
			continue
		}
		return old.settings(), nil
	}
	return Settings{}, errOld
}

func (old oldConfig) settings() Settings {
	o := defaults()
	o.LangOnly, o.ReadyOnly, o.NextEpisode = old.LangOnly, old.CachedOnly, old.PrecacheNextEpisode
	o.Anonymous, o.HideAdult = !old.TbKod, contains(old.Adult, "hide")
	o.MaxSize, o.MinSeeds, o.MaxPerRes, o.MaxResults = float64(old.MaxSize), int(old.MinSeeds), int(old.MaxPerRes), int(old.MaxResults)
	if old.Lang != nil {
		o.Lang = old.Lang
	}
	if old.Res != nil {
		o.Res = old.Res
	}
	if old.Show != nil {
		o.Show = old.Show
	}
	if old.Exclude != nil {
		o.Exclude = old.Exclude
	}
	o.Catalogs, o.CatalogsHidden, o.SearchRow = old.Catalogs, old.CatalogsDiscover, old.SktHladanie
	if len(old.Sort) > 0 {
		o.Sort = slices.Clone(old.Sort)
		for i, x := range o.Sort {
			if x == "cached" {
				o.Sort[i] = "ready"
			}
		}
	}
	// Its switches for HDR and the source of the video are blocked words here.
	for _, x := range []struct {
		on    []string
		words map[string]string
	}{{old.Hdr, oldHDR}, {old.Source, oldSource}} {
		for _, k := range slices.Sorted(maps.Keys(x.words)) {
			if len(x.on) > 0 && !contains(x.on, k) {
				o.Exclude = append(slices.Clone(o.Exclude), x.words[k])
			}
		}
	}
	o.Service = old.DebridProvider
	if o.Service == "" && old.TorBox == "" && old.Tb_Key == "" && old.RealDebrid != "" {
		o.Service = "realdebrid"
	}
	if o.Service == "p2p" {
		o.Trackers = old.P2PTrackery
		o.Anonymous = !o.Trackers || old.P2PKod != nil && !*old.P2PKod
	}
	set := Settings{TorBox: strings.TrimSpace(first(old.TorBox, old.Tb_Key)), RealDebrid: strings.TrimSpace(old.RealDebrid), TMDB: strings.TrimSpace(old.TMDB), TVDB: strings.TrimSpace(old.TVDB), Options: o.clean()}
	set.Account = Account{UID: first(old.UID, old.User_ID), Pass: first(old.Pass, old.Password), Name: "SKTorrent"}
	if !set.Account.ok() || !cookieRe.MatchString(set.Account.UID+set.Account.Pass) {
		set.Account = Account{}
	}
	return set
}

var cookieRe = regexp.MustCompile(`^[A-Za-z0-9%._~+/=-]+$`) // nothing that could break out of the Cookie header
