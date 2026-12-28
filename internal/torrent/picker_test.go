package torrent

import (
	"fmt"
	"slices"
	"testing"

	"coconut/internal/testkit"
	"coconut/internal/text"
)

func pick(s, e int, names []string, paths ...string) string {
	files := make([]File, len(paths))
	for i, p := range paths {
		files[i] = File{Path: p, ID: i}
	}
	if f := PickEpisode(files, nil, s, e, names...); f != nil {
		return f.Path
	}
	return ""
}

// Every way of naming files that the tracker uses: 10 seasons of 22 episodes, each must be found exactly.
func TestPackFormats(t *testing.T) {
	formats := map[string]func(s, e int) string{
		"S08E01": func(s, e int) string {
			return fmt.Sprintf("Simpsons/S%02d/Simpsons.S%02dE%02d.1080p.x264.mkv", s, s, e)
		},
		"underscores":    func(s, e int) string { return fmt.Sprintf("Simpsons_S%02dE%02d_CZ.avi", s, e) },
		"8x01":           func(s, e int) string { return fmt.Sprintf("Simpsonovi %dx%02d CZ.avi", s, e) },
		"08x01":          func(s, e int) string { return fmt.Sprintf("Simpsonovi/%02dx%02d - Nazov.avi", s, e) },
		"8. serie/01":    func(s, e int) string { return fmt.Sprintf("Simpsonovi/%d. serie/%02d - Nazov.avi", s, e) },
		"1. epizoda":     func(s, e int) string { return fmt.Sprintf("Simpsonovi/%d. série/%d. epizoda.avi", s, e) },
		"Séria 8/Diel 1": func(s, e int) string { return fmt.Sprintf("Séria %d/Diel %d.avi", s, e) },
		"Season 08/01":   func(s, e int) string { return fmt.Sprintf("Simpsons/Season %02d/%02d.mkv", s, e) },
		"S08/E01":        func(s, e int) string { return fmt.Sprintf("Simpsons/S%02d/E%02d.mkv", s, e) },
		"08-01": func(s, e int) string {
			return fmt.Sprintf("Horná Dolná - Sezóna %02d. (2015)/Horná-Dolná---%02d-%02d---Volby-byTT.mkv", s, s, e)
		},
		"08/01":       func(s, e int) string { return fmt.Sprintf("Simpsonovi/%02d/%02d Nazov.avi", s, e) },
		"name - 01 -": func(s, e int) string { return fmt.Sprintf("%d. serie/Simpsonovi - %02d - Nazov.avi", s, e) },
		"8. serie 01": func(s, e int) string { return fmt.Sprintf("Simpsonovi %d. serie %02d.avi", s, e) },
		"801":         func(s, e int) string { return fmt.Sprintf("Simpsonovi/%d%02d - Nazov.avi", s, e) },
		"own folder":  func(s, e int) string { return fmt.Sprintf("Simpsons.S%02dE%02d.720p/abcdef.mkv", s, e) },
	}
	name := []string{"Simpsonovi 1. - 10. serie"}
	for label, path := range formats {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			var all []string
			for s := 1; s <= 10; s++ {
				for e := 1; e <= 22; e++ {
					all = append(all, path(s, e))
				}
			}
			for s := 1; s <= 10; s++ {
				for e := 1; e <= 22; e++ {
					testkit.Want(t, pick(s, e, name, all...), path(s, e))
				}
			}
			testkit.Want(t, pick(11, 1, name, all...), "")
			testkit.Want(t, pick(8, 23, name, all...), "")
		})
	}
}

func TestPickEdgeCases(t *testing.T) {
	// Two episodes in one file, not season 1
	testkit.Want(t, pick(1, 3, nil, "Show/1. serie/01-02.avi", "Show/1. serie/03-04.avi"), "Show/1. serie/03-04.avi")
	testkit.Want(t, pick(1, 2, nil, "Show/1. serie/Show 01-02.avi", "Show/1. serie/Show 03-04.avi", "Show/1. serie/Show 05-06.avi"), "Show/1. serie/Show 01-02.avi")
	two := []string{"01 - A.avi", "02 - B.avi"}
	testkit.Want(t, pick(8, 2, []string{"Simpsonovi 8. serie"}, two...), "02 - B.avi")
	testkit.Want(t, pick(7, 2, []string{"Simpsonovi 8. serie"}, two...), "")
	testkit.Want(t, pick(8, 2, []string{"Simpsonovi 1.-10. serie"}, two...), "")
	testkit.Want(t, pick(1, 2, []string{"Simpsonovi komplet"}, two...), "02 - B.avi")

	testkit.Want(t, pick(8, 1, nil, "simpsons.avi"), "simpsons.avi")
	testkit.Want(t, pick(8, 1, nil, "Simpsons.S01E01.mkv"), "")
	testkit.Want(t, pick(8, 1, nil, "Simpsonovi 5. epizoda.avi"), "")
	testkit.Want(t, pick(8, 2, nil, "S08E01-E02.mkv"), "S08E01-E02.mkv")

	testkit.Want(t, pick(1, 24, nil, "24 - 05.avi", "24 - 06.avi", "24 - 24.avi"), "24 - 24.avi")
	testkit.Want(t, pick(1, 24, nil, "24 - 05.avi", "24 - 06.avi"), "")
	testkit.Want(t, pick(1, 2, nil, "S01E01.DD5.1x264.mkv", "S01E02.DD5.1x264.mkv"), "S01E02.DD5.1x264.mkv")
	testkit.Want(t, pick(1, 2, nil, "1. serie/01 - Pribeh 2. cast.avi", "1. serie/02 - Iny.avi"), "1. serie/02 - Iny.avi")
	testkit.Want(t, pick(0, 1, nil, "Specials/01 - Bonus.avi", "1. serie/01 - Prva.avi"), "Specials/01 - Bonus.avi")
	testkit.Want(t, pick(1, 1, nil, "Specials/01 - Bonus.avi", "1. serie/01 - Prva.avi"), "1. serie/01 - Prva.avi")
	testkit.Want(t, pick(1, 1, nil, "readme.txt"), "")

	var long []string
	for i := 1; i <= 900; i++ {
		long = append(long, fmt.Sprintf("%03d - x.avi", i))
	}
	testkit.Want(t, pick(8, 1, nil, long...), "")
	testkit.Want(t, pick(1, 5, nil, long...), "005 - x.avi")

	f := PickEpisode([]File{{Path: "sample-S01E01.mkv", Size: 9}, {Path: "S01E01.mkv", Size: 1}}, nil, 1, 1)
	testkit.Want(t, f.Path, "S01E01.mkv")
	testkit.Want(t, PickFilm([]File{{Path: "bonus.mkv", Size: 1}, {Path: "film.mkv", Size: 9}, {Path: "film-sample.mkv", Size: 50}, {Path: "x.iso", Size: 99}}, Film{}).Path, "film.mkv")
}

func TestSeasonsIn(t *testing.T) {
	for name, w := range map[string]string{
		"Simpsonovi / The Simpsons 1. - 4. série (1989)": "&{1 4}",
		"Simpsons S01-S10 1080p":                         "&{1 10}",
		"Seria 1-13":                                     "&{1 13}",
		"Simpsons S08 - 1080p":                           "&{8 8}",
		"Season 8 10bit":                                 "&{8 8}",
		"8. serie 1. diel":                               "&{8 8}",
		"Simpsons S08E01-E10":                            "&{8 8}",
		"Simpsonovi komplet (1989-2020)":                 "<nil>",
	} {
		t.Run(name, func(t *testing.T) { testkit.Want(t, SeasonsIn(text.Fold(name)), w) })
	}
	testkit.Want(t, outsideRange("Simpsonovi 1. - 4. serie Pack", 8), true)
	testkit.Want(t, outsideRange("Simpsonovi 1. - 10. serie Pack", 8), false)
	testkit.Want(t, outsideRange("Simpsonovi komplet", 8), false)
	testkit.Want(t, EpisodesInName("Farma S01E41 - E80"), 40)
	testkit.Want(t, EpisodesInName("Farma S01"), 0)
}

func TestNumberedThrough(t *testing.T) {
	var show []string
	n := 0
	for s, count := range []int{24, 24, 24, 25, 24} {
		for range count {
			n++
			show = append(show, fmt.Sprintf("MASH_1080 %02d. série (%03d-%03d)/%03d.Názov.mkv", s+1, n, n, n))
		}
	}
	testkit.Want(t, pick(4, 5, []string{"MASH 1-11. serie"}, show...), "MASH_1080 04. série (077-077)/077.Názov.mkv")
	testkit.Want(t, pick(5, 1, nil, show...), "MASH_1080 05. série (098-098)/098.Názov.mkv")
	testkit.Want(t, pick(1, 7, nil, show...), "MASH_1080 01. série (007-007)/007.Názov.mkv")
	testkit.Want(t, pick(4, 26, nil, show...), "")                                         // the season has only 25
	testkit.Want(t, pick(4, 5, nil, append(slices.Clone(show[:75]), show[76:]...)...), "") // one number is missing
	testkit.Want(t, pick(4, 5, nil, append(slices.Clone(show[:71]), show[72:]...)...), "") // the seasons do not follow each other
	testkit.Want(t, pick(4, 5, nil, append(slices.Clone(show), show[76])...), "")          // one number is there twice
	testkit.Want(t, pick(4, 5, nil, show[72:97]...), "")                                   // nothing tells where the season begins
}

func TestMoreShowsInOneTorrent(t *testing.T) {
	var files []File
	add := func(size int64, f string, x ...any) {
		files = append(files, File{Path: fmt.Sprintf(f, x...), Size: size, ID: len(files)})
	}
	for s := 1; s <= 5; s++ {
		for e := 1; e <= 20; e++ {
			add(900, "Pack/Atlantida/Season %d/Stargate Atlantis - S%02dE%02d.mp4", s, s, e)
		}
	}
	for s := 1; s <= 10; s++ {
		for e := 1; e <= 20; e++ {
			add(100, "Pack/S%02d/Stargate SG-1 S%02dE%02d Rite.mkv", s, s, e)
		}
	}
	testkit.Want(t, PickEpisode(files, []string{"Stargate SG-1", "Hvězdná brána"}, 5, 6).Path, "Pack/S05/Stargate SG-1 S05E06 Rite.mkv")
	testkit.Want(t, PickEpisode(files, []string{"Hvězdná brána"}, 5, 6).Path, "Pack/S05/Stargate SG-1 S05E06 Rite.mkv") // no name fits: the bigger part
	testkit.Want(t, PickEpisode(files, []string{"Stargate Atlantis"}, 5, 6).Path, "Pack/Atlantida/Season 5/Stargate Atlantis - S05E06.mp4")

	files = nil
	for i := 1; i <= 24; i++ {
		add(900, "After MASH - 1983 - Cz -/S01/After MASH - %02d - Nazov.avi", i)
	}
	for i := 1; i <= 48; i++ {
		add(100, "MASH_1080 %02d. série (001-024)/%03d.Nazov.mkv", (i-1)/24+1, i)
	}
	testkit.Want(t, PickEpisode(files, []string{"M*A*S*H", "MASH"}, 1, 5).Path, "MASH_1080 01. série (001-024)/005.Nazov.mkv")
	testkit.Want(t, PickEpisode(files, []string{"After MASH"}, 1, 5).Path, "After MASH - 1983 - Cz -/S01/After MASH - 05 - Nazov.avi")
}

func TestPairs(t *testing.T) {
	var flat, brackets, days, doubles []string
	for s := 1; s <= 4; s++ {
		for e := 1; e <= 24; e++ {
			flat = append(flat, fmt.Sprintf("Akta X %02d-%02d - Nazov.mkv", s, e))
			brackets = append(brackets, fmt.Sprintf("S%02d/Akta X %02d (%02d) - Nazov (1996).mp4", s, s, e))
			days = append(days, fmt.Sprintf("Relacia 2019-%02d-%02d.mkv", s, e))
			doubles = append(doubles, fmt.Sprintf("Show %02d-%02d.avi", 2*len(doubles)+1, 2*len(doubles)+2))
		}
	}
	name := []string{"Akta X / The X-Files 1-10. serie"}
	testkit.Want(t, pick(4, 8, name, flat...), "Akta X 04-08 - Nazov.mkv")
	testkit.Want(t, pick(4, 25, name, flat...), "")
	testkit.Want(t, pick(4, 8, name, brackets...), "S04/Akta X 04 (08) - Nazov (1996).mp4")
	testkit.Want(t, pick(4, 8, nil, days...), "") // the 8th of April
	testkit.Want(t, pick(3, 4, []string{"Show 1-3. serie"}, doubles...), "")
	testkit.Want(t, pick(3, 2, nil, "Poirot_s03/Poirot_S03xE01_A.avi", "Poirot_s03/Poirot_S03xE02_B.avi"), "Poirot_s03/Poirot_S03xE02_B.avi")
}
