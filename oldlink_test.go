package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func oldLink(v map[string]any) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}

func TestOldLink(t *testing.T) {
	code := oldLink(map[string]any{"uid": "7", "pass": "hash", "debridProvider": "torbox", "torbox": "good", "realdebrid": "", "tmdb": "k", "show": []string{"title", "size", "lang"}, "lang": []string{"cz", "sk"},
		"cachedOnly": true, "precacheNextEpisode": true, "hdr": []string{"hdr", "dv", "hevc", "atmos"}, "adult": []string{}, "res": []string{"1080p", "720p"}, "exclude": []string{"CAM", "Disney+", "škaredé"},
		"maxResults": "3", "maxPerRes": 2, "maxSize": "25.5", "minSeeds": "", "sort": []string{"quality", "cached", "size"}, "catalogs": []string{"skt_sport", "nonsense"}, "catalogsDiscover": []string{"skt_sport"}, "sktHladanie": true, "tbKod": true, "cb": int64(1766800000000)})
	for _, link := range []string{code, "https://10-0-0-1.example.org:7443/" + code + "/manifest.json", "stremio://10.0.0.1/" + code + "/manifest.json", "http://10.0.0.1:7000/" + code + "/configure", "/" + code + "/configure"} {
		s, err := readOldLink(link)
		want(t, err, nil)
		want(t, []any{s.TorBox, s.Account.UID, s.Account.Pass}, "[good 7 hash]")
		want(t, s.look().About, "[[{title   false} {year ( ) true}] [{episode 📺   false}] [{flags 🔊   false}] [{size 💿   false} {pack (🧩  ) true}] [{torrent 🗂️ Torrent:   false}]]") // without quality and seeders
		s.Look = nil
		want(t, s.Options, "{sk torbox [quality ready size] [cz sk] false [1080p 720p] [CAM Disney+ škaredé] false true false true false 25.5 0 2 3 [skt_sport] [skt_sport] 24 true true [] <nil>}")
		want(t, s.TMDB, "k")
	}
	for _, link := range []string{"", "https://example.org/manifest.json", "http://10.0.0.1:7100/u/" + strings.Repeat("a", 32) + "/configure", strings.Repeat("x", 99)} {
		_, err := readOldLink(link)
		want(t, err, errOld)
	}
	s, _ := readOldLink(oldLink(map[string]any{"uid": "7; a=b", "pass": "x\r\ny", "torbox": "k"}))
	want(t, s.Account.ok(), false)
}

func TestOldSwitchesBecomeWords(t *testing.T) {
	s, _ := readOldLink(oldLink(map[string]any{"torbox": "k", "exclude": []string{"cam"}, "hdr": []string{"hdr", "dv"}, "source": []string{"webdl", "bluray", "hdtv", "dvdrip", "webrip", "hdrip", "ppv", "remux", "vodrip", "tvrip"}}))
	want(t, s.Exclude, "[cam Atmos HEVC CAM Screener]")
	for _, all := range [][]string{nil, {}, {"hdr", "dv", "hevc", "atmos"}} {
		s, _ = readOldLink(oldLink(map[string]any{"torbox": "k", "hdr": all}))
		want(t, s.Exclude, "[]")
	}
}

func TestOldLinkOnThePage(t *testing.T) {
	x := start(t, &world{})
	code := oldLink(map[string]any{"uid": "7", "pass": "hash", "torbox": "good", "maxResults": "3"})
	want(t, x.open(x.url+"/"+code+"/configure"), "200 ") // the old address with the new port
	want(t, x.open(x.url+"/nonsense/configure"), "404 ")

	status, out := x.post("/api/old", `{"old":"`+code+`"}`)
	b, _ := json.Marshal(out)
	want(t, status, 200)
	want(t, strings.Contains(string(b), "good") || strings.Contains(string(b), "hash"), false) // shown, but without the secrets
	want(t, len(x.app.store.all), 0)                                                           // nothing is saved by looking

	status, out = x.send(`{"old":"` + code + `","options":{"maxResults":5}}`)
	want(t, []any{status, out["torbox"], out["account"]}, "[200 true SKTorrent]")
	set, _ := x.app.store.get(out["token"].(string))
	want(t, []any{set.TorBox, set.Account.UID, set.MaxResults}, "[good 7 5]")
	status, _ = x.post("/api/old", `{"old":"https://example.org"}`)
	want(t, status, 422)
}
