package torrent

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"coconut/internal/testkit"
	"coconut/internal/text"
)

func TestSplitName(t *testing.T) {
	for name, wanted := range map[string]string{
		"Další (ne)zdary Cliffa / The Further Mis-Adventures (2026)(CZ)[1080p]": "The Further Mis-Adventures 2026 false",
		"Fallout S02E03 (2025)(CZ/EN)[1080p] = CSFD 83%":                        "Fallout 2025 true",
		"Fallout S02E01-E03 (2025)(CZ/EN)":                                      "Fallout 2025 false",
		"Příběhy z Arkádie / Trollhunters 1-3. serie (2016-2018)(EN)":           "Trollhunters 2016 false",
		"South Park 29. série [2160p]":                                          "South Park 0 false",
		"Bluey Seria 1,2,3  MP4 , SK":                                           "Bluey 0 false",
		"Toy Story 5: Příběh hraček (2026)(CZ)":                                 "Toy Story 5: Příběh hraček 2026 false",
	} {
		names, year, episode := SplitName(name)
		testkit.Want(t, fmt.Sprint(text.Last(names), " ", year, " ", episode), wanted)
	}
}

func TestCategoryNames(t *testing.T) {
	r := Result{Hash: testkit.Hash("1"), Name: "Relácia (2025)(CZ)", Category: "TV Pořad", Size: 2 << 30}
	testkit.Want(t, []string{r.About("sk"), r.About("en")}, "[Relácia (2025)(CZ)\nTV relácia, 2.0 GB Relácia (2025)(CZ)\nTV show, 2.0 GB]")
	testkit.Want(t, Result{Name: "X", Category: "Hudba"}.About("sk"), "X\nHudba, ?") // others stay as they are
	for name := range categoryNames {
		testkit.Want(t, name, text.Fold(name))
	}
}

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
		{"VisionQuest 1 série (2026)", 1, 8, true},
		{"VisionQuest 1 série (2026)", 2, 8, false},
		{"Relácia 6. séria (SK)", 6, 3, true},
		{"Relácia 06. séria (SK)", 6, 3, true},
		{"Relácia 06. séria (SK)", 5, 3, false},
		{"Relácia 16. séria (SK)", 6, 3, false},
		{"Relácia 1. - 4. séria", 3, 1, true},
		{"Relácia 1. - 4. séria", 5, 1, false},
		{"Show 24 serie 3", 3, 1, true},
		{"South Park: The Streaming Wars, Part 2 (2022)", 25, 2, false},
		{"South Park: The Streaming Wars, Part 2 (2022)", 1, 2, false},
		{"Relácia Časť 2 (2022)", 3, 5, false},
		{"Relácia Časť 2 (2022)", 1, 2, true},
		{"Relácia Časť 2 (2022)", 1, 1, false},
		{"Relácia 1. a 2. časť", 1, 1, true},
		{"Relácia časti 1-3", 1, 2, true},
	} {
		if got := NewEpisodeMatcher(c.s, c.e).Match(c.name); got != c.ok {
			t.Errorf("%s for S%dE%d: got %v", c.name, c.s, c.e, got)
		}
	}
}

func TestLanguageScore(t *testing.T) {
	s := func(name string, chosen ...string) float64 { return LanguageScore(chosen, Languages(name)) }
	testkit.Want(t, s("x (SK)", "sk", "cz") > s("x (CZ)", "sk", "cz"), true)
	testkit.Want(t, s("x (CZ)", "sk") > s("x (EN)", "sk"), true)
	testkit.Want(t, s("x (CZ/EN)", "cz", "multi") > s("x (CZ)", "cz", "multi"), true)
}

func props(name, category string) string {
	var out []string
	for k := range Properties(name, category) {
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
		testkit.Want(t, props("x ("+word+")", ""), id)
	}
	testkit.Want(t, props("Avatar (2009)", "3D Filmy"), "3d")
	testkit.Want(t, props("Cam (2018)", ""), "")
}

func TestBlocked(t *testing.T) {
	n := "Pelíšky (1999)(CZ)[2160p][x265][HDR10+][Disney+] = hu"
	for w, ok := range map[string]bool{"x265": true, "hevc": true, "hu": true, "HDR": true, "4K": true, "disney+": true, "pelisky": true, "cz": true,
		"EN": false, "CAM": false, "disn": false, "1080p": false, "?!": false, "H265 5.1": false} {
		if Blocked(w, n, "") != ok {
			t.Errorf("%s: want %v", w, ok)
		}
	}
	testkit.Want(t, Adult(Result{Name: "Essex (2020)"}), false)
	testkit.Want(t, Adult(Result{Name: "x", Genres: []string{"Eroticky"}}), true)
}
