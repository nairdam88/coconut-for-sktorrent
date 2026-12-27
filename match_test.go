package main

import (
	"sort"
	"strings"
	"testing"
)

func TestEpisodeMatch(t *testing.T) {
	for _, c := range []struct {
		name string
		s, e int
		ok   bool
	}{
		{"Farma S18E01 (2026)(SK)[1080p]", 18, 1, true},
		{"Farma S18E01 (2026)(SK)[1080p]", 18, 2, false},
		{"Farma S18E01 (2026)(SK)[1080p]", 17, 1, false},
		{"Farma S01E10", 1, 1, false},
		{"Farma S13E01-E05", 13, 3, true},
		{"Farma S13E01-E05", 13, 6, false},
		{"Farma S13E41 - E80", 13, 60, true},
		{"Simpsonovi 1. - 4. série Pack", 8, 1, false},
		{"Simpsonovi 1. - 10. série", 8, 1, true},
		{"Simpsonovi 8. série (CZ)", 8, 5, true},
		{"Simpsonovi 7. série (CZ)", 8, 5, false},
		{"Simpsons S01-S10 1080p", 8, 1, true},
		{"Simpsons Season 8 Complete", 8, 1, true},
		{"Simpsons 8x05 CZ", 8, 5, true},
		{"Simpsons 08x05 CZ", 8, 5, true},
		{"Simpsons 8x05 CZ", 8, 6, false},
		{"Simpsonovi komplet", 3, 2, true},
		{"Relácia 5. epizóda", 1, 5, true},
		{"Relácia 5. časť", 1, 5, true},
		{"Farma S18E01-1080p", 18, 5, false},
	} {
		if got := newEpisodeMatcher(c.s, c.e).match(c.name); got != c.ok {
			t.Errorf("%s for S%dE%d: got %v", c.name, c.s, c.e, got)
		}
	}
}

func TestTitleMatch(t *testing.T) {
	names := titleWords(searchNames([]string{"What If...?", "Dunaj, k vašim službám", "Batman: Začiatok"}))
	for name, ok := range map[string]bool{
		"What.If.S01E01.1080p": true, "Dunaj, k vasim sluzbam S01": true, "Batman zaciatok (2005)(CZ)": true, "Batman (1989)": true,
		"Somewhat If": false, "Dunajska kronika": false,
	} {
		want(t, name+": "+map[bool]string{true: "yes", false: "no"}[titleMatches(name, names)], name+": "+map[bool]string{true: "yes", false: "no"}[ok])
	}
	want(t, languages("Film (CZ/EN)"), "[cz en]")
	want(t, languages("Film"), "[en]")
	want(t, quality("Film [2160p][HDR]"), uhd4k)
	want(t, quality("Film HDTV"), hd720)
	want(t, quality("Film HDR10"), unknownQuality)
	want(t, quality("Film TVRip"), sd)
}

func TestLanguageScore(t *testing.T) {
	s := func(name string, chosen ...string) float64 { return languageScore(chosen, languages(name)) }
	want(t, s("x (SK)", "sk", "cz") > s("x (CZ)", "sk", "cz"), true)
	want(t, s("x (CZ)", "sk") > s("x (EN)", "sk"), true)
	want(t, s("x (CZ/EN)", "cz", "multi") > s("x (CZ)", "cz", "multi"), true)
}

func props(name, category string) string {
	var out []string
	for k := range properties(name, category) {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// Every known word must be read back as exactly itself.
func TestKnownWords(t *testing.T) {
	for id, word := range map[string]string{
		"cz": "CZ", "sk": "SK", "en": "EN", "dv": "Dolby Vision", "hdr10p": "HDR10+", "hdr10": "HDR10", "hlg": "HLG", "sdr": "SDR", "3d": "3D",
		"av1": "AV1", "hevc": "HEVC", "avc": "x264", "remux": "Remux", "bluray": "BluRay", "bdrip": "BDRip", "webdl": "WEB-DL", "webrip": "WEBRip", "hdtv": "HDTV", "hdrip": "HDRip",
		"dvd": "DVDRip", "tvrip": "TVRip", "vodrip": "VODRip", "ppv": "PPV", "screener": "Screener", "cam": "CAM",
		"atmos": "Atmos", "truehd": "TrueHD", "dtsx": "DTS:X", "dtshd": "DTS-HD", "dts": "DTS", "ddp": "DD+", "dd": "AC3", "flac": "FLAC", "aac": "AAC", "ch71": "7.1", "ch51": "5.1", "ch20": "2.0",
		"theatrical": "Theatrical", "extended": "Extended", "directors": "Director's cut", "uncut": "Uncut", "remastered": "Remastered", "imax": "IMAX", "openmatte": "Open Matte", "bw": "Black and white",
		"special": "Special edition", "collectors": "Collector's edition", "limited": "Limited edition", "ultimate": "Ultimate edition", "definitive": "Definitive edition", "anniversary": "Anniversary",
	} {
		want(t, props("x ("+word+")", ""), id)
	}
	want(t, props("Avatar (2009)", "3D Filmy"), "3d")
	want(t, props("Cam (2018)", ""), "")
}

func TestBlocked(t *testing.T) {
	n := "Pelíšky (1999)(CZ)[2160p][x265][HDR10+][Disney+] = hu"
	for w, ok := range map[string]bool{"x265": true, "hevc": true, "hu": true, "HDR": true, "4K": true, "disney+": true, "pelisky": true, "cz": true,
		"EN": false, "CAM": false, "disn": false, "1080p": false, "?!": false, "H265 5.1": false} {
		if blocked(w, n, "") != ok {
			t.Errorf("%s: want %v", w, ok)
		}
	}
	want(t, adult(Result{Name: "Essex (2020)"}), false)
	want(t, adult(Result{Name: "x", Genres: []string{"Eroticky"}}), true)
}
