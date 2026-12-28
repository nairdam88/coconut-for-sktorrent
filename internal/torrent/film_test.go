package torrent

import (
	"fmt"
	"strings"
	"testing"

	"coconut/internal/testkit"
)

type sized struct {
	path string
	gb   float64
}

func sizedFiles(files []sized) (list []File) {
	for i, f := range files {
		list = append(list, File{Path: f.path, Size: int64(f.gb * 1e9), ID: i})
	}
	return list
}

func pickFilm(film Film, torrent string, files ...sized) string {
	if f := PickFilm(sizedFiles(files), film, torrent); f != nil {
		return f.Path
	}
	return ""
}

// Names of files as they are in packs on SKTorrent.
func TestFilmFromPack(t *testing.T) {
	matrix := Film{[]string{"The Matrix", "Matrix"}, 1999}
	reloaded := Film{[]string{"The Matrix Reloaded", "Matrix Reloaded"}, 2003}
	revolutions := Film{[]string{"The Matrix Revolutions", "Matrix Revolutions"}, 2003}
	name := "Matrix 1-3  filmů / The Matrix 1-3  movie (1999-2003)(CZ/EN)[1080p]"
	dated := []sized{{"Matrix Reloaded.2003.BDRip.CZ.EN.1080p.mkv", 4.3}, {"Matrix Revolutions.2003.BDRip.CZ.EN.1080p.mkv", 4.5}, {"Matrix.1999.BDRip.CZ.EN.1080p.mkv", 4.4}}
	numbered := []sized{{"Matrix 2 Reloaded (2003)HD cz.dab.mp4", 3.1}, {"Matrix 3 Revolutions (2003)HD cz.dab.mp4", 2.8}, {"Matrix 1 (1999)HD cz.dab.mp4", 2.7}}
	bare := []sized{{"Matrix-Revolutions-.CZ.avi", 1.5}, {"Matrix-2-Reloaded-(2003) CZ.avi", 1.5}, {"Matrix CZ.avi", 0.7}}
	swapped := []sized{{"Matrix,The-Revolutions - Matrix-Revoluce.avi", 2.3}, {"Matrix Reloaded,The - Matrix Reloaded.avi", 2.0}, {"Matrix,The - Matrix.avi", 1.4}}
	for _, files := range [][]sized{dated, numbered} {
		testkit.Want(t, pickFilm(matrix, name, files...), files[2].path)
		testkit.Want(t, pickFilm(reloaded, name, files...), files[0].path)
		testkit.Want(t, pickFilm(revolutions, name, files...), files[1].path)
	}
	testkit.Want(t, pickFilm(matrix, name, bare...), "Matrix CZ.avi")
	testkit.Want(t, pickFilm(reloaded, name, bare...), bare[1].path)
	testkit.Want(t, pickFilm(revolutions, name, bare...), bare[0].path)
	testkit.Want(t, pickFilm(matrix, name, swapped...), "Matrix,The - Matrix.avi")
	testkit.Want(t, pickFilm(reloaded, name, swapped...), swapped[1].path)

	kmotr := []sized{{"Kmotr 3.avi", 2.0}, {"Kmotr 2.avi", 1.9}, {"Kmotr 1.avi", 1.6}}
	name = "Kmotr 1.-3 filmů / The Godfather 1.-3 movie (CZ)"
	testkit.Want(t, pickFilm(Film{[]string{"The Godfather", "Kmotr"}, 1972}, name, kmotr...), "Kmotr 1.avi")
	testkit.Want(t, pickFilm(Film{[]string{"The Godfather Part II", "Kmotr II"}, 1974}, name, kmotr...), "Kmotr 2.avi")
	testkit.Want(t, pickFilm(Film{[]string{"The Godfather Part III", "Kmotr III"}, 1990}, name, kmotr...), "Kmotr 3.avi")

	ice := []sized{{"Doba ledová 3 - Úsvit dinosaurů (2009).avi", 1.4}, {"Doba ledová 2 - Obleva (2006).avi", 1.3}, {"Doba ledová (2002).avi", 1.2}, {"Doba ledová 4 - Země v pohybu (2012).avi", 1.1}}
	name = "Doba ledová 1 - 4 (2002-2012)(CZ)"
	testkit.Want(t, pickFilm(Film{[]string{"Ice Age", "Doba ledová"}, 2002}, name, ice...), ice[2].path)
	testkit.Want(t, pickFilm(Film{[]string{"Ice Age: The Meltdown", "Doba ledová 2: Obleva"}, 2006}, name, ice...), ice[1].path)

	testkit.Want(t, pickFilm(Film{[]string{"Grapes", "Bobule"}, 2008}, "Bobule 1 , Bobule 2 / Grapes 1 , Grapes 2 (2008-2009)(CZ)", sized{"bobule.avi", 1.3}, sized{"2Bobule.avi", 1.3}), "bobule.avi")

	name = "Pan Prstenu Trilogie / The Lord of the Rings Trilogy (2001-2003)"
	first := Film{[]string{"The Lord of the Rings: The Fellowship of the Ring", "Pán prstenů: Společenstvo Prstenu"}, 2001}
	towers := Film{[]string{"The Lord of the Rings: The Two Towers", "Pán prstenů: Dvě věže"}, 2002}
	for _, files := range [][]sized{
		{{"1.Pán prstenů - Společenstvo Prstenu Prodloužená verze.mkv", 12.7}, {"2.Pán prstenů - Dvě veže Prodloužená verze.mkv", 15.4}, {"3.Pán prstenů - Návrat krále Prodloužená verze.mkv", 17.3}},
		{{"Pán Prstenu 1 Společenstvo Prstenu.mkv", 31}, {"Pán Prstenu 2 Dve Veze.mkv", 30}, {"Pán Prstenu 3 Navrat Krale.mkv", 29}},
		{{"LOTR 1 - The Fellowship Of The Ring (2001).1080p.Cz.Eng 6ch.mkv", 4.3}, {"LOTR 2 - The Two Towers (2002).1080p.Cz.Eng 6ch.mkv", 4.3}, {"LOTR 3 - Return of the King (2003).1080p.Cz.Eng 6ch.mkv", 4.4}},
	} {
		testkit.Want(t, pickFilm(first, name, files...), files[0].path)
		testkit.Want(t, pickFilm(towers, name, files...), files[1].path)
	}

	asterix := []sized{{"Asterix a Obelix a Olympijské hry (2008) 1080p.mkv", 5.4}, {"Asterix a Obelix (1999) 1080p.mkv", 5.1}, {"Asterix a Obelix Mise Kleopatra (2002) 1080p.mkv", 4.1}}
	testkit.Want(t, pickFilm(Film{[]string{"Asterix and Obelix vs. Caesar", "Asterix a Obelix"}, 1999}, "Asterix a Obelix 1-4. filmů (1999-2012)(CZ)", asterix...), asterix[1].path)

	episodes := []sized{{"Star Wars Despecialized Edition - Episode VI.mkv", 3.0}, {"Star Wars Despecialized Edition - Episode IV.mkv", 2.9}, {"Star Wars Despecialized Edition - Episode V.mkv", 2.8}}
	hope := Film{[]string{"Star Wars: Episode IV - A New Hope", "Star Wars: Epizoda IV – Nová naděje"}, 1977}
	testkit.Want(t, pickFilm(hope, "Star Wars: Harmy's Despecialized Edition IV - VI (1977-1981)(CZ/EN)[1080p]", episodes...), episodes[1].path)

	folders := []sized{{"Matrix (1999)/film.avi", 1}, {"Matrix Reloaded (2003)/film.avi", 2}, {"Matrix Revolutions (2003)/film.avi", 3}}
	testkit.Want(t, pickFilm(matrix, "Matrix trilogie", folders...), folders[0].path)
	testkit.Want(t, pickFilm(revolutions, "Matrix trilogie", folders...), folders[2].path)

	// Not certain: better nothing than another film.
	testkit.Want(t, pickFilm(hope, "Star Wars Trilogy (1977-1983)", sized{"disc-a.mkv", 3}, sized{"disc-b.mkv", 2.9}, sized{"disc-c.mkv", 2.8}), "")
	testkit.Want(t, pickFilm(matrix, "Matrix 1-3", sized{"Matrix Reloaded.avi", 3}, sized{"Matrix Revolutions.avi", 2.9}), "")
	testkit.Want(t, pickFilm(towers, name, sized{"Pán Prstenu 1 Společenstvo Prstenu.mkv", 31}, sized{"Pán Prstenu 3 Navrat Krale.mkv", 29}), "")
}

func TestFilmsInName(t *testing.T) {
	for name, n := range map[string]int{
		"Matrix 1-3  filmů / The Matrix 1-3  movie (1999-2003)(CZ/EN)[BDRip] = CSFD 90%": 3,
		"Kmotr 1.-3 filmů / The Godfather 1.-3 movie (CZ)":                               3,
		"Doba ledová 1 - 4 (2002-2012)(CZ)":                                              4,
		"Shrek 1,2,3 (CZ)":                                                               3,
		"James Bond 24 filmů (1962-2015)":                                                24,
		"Pan Prstenu Trilogie (2001-2003)":                                               3,
		"Matrix (1999)(CZ/EN)[1080p] = CSFD 90%":                                         0,
		"Kolja (1996)(CZ) DD5.1 [2160p]":                                                 0,
		"Rocky 2 (1979)(CZ)":                                                             0,
		"Film 2026-12-28 (CZ)":                                                           0,
		"Návrat do budoucnosti I,II,III / Back to the Future I,II,III (1985/89/90)(CZ/EN)[1080p][BDRip] = CSFD 89%": 3,
		"Navrat do budoucnosti I, II, III / Back to the Future I, II, III (1985/1989/1990)(2xCZ)":                   3,
		"Rocky I-VI (1976-2006)(CZ)":                                  6,
		"Smrtonosná past / Die Hard (1988-2013)(5 dílů)(1080p/2160p)": 5,
		"Smrtonosna past 4.0 (2007)(1995)(CZ)[2160p]":                 0,
		"Vojna a mier (1966)(2 časti)(CZ)":                            0,
		"Henry V (1989)(CZ)":                                          0,
		"Shrek: The Collection (2001-2010)(CZ)[720p] = CSFD 87%":      0,
		"Harry Potter kolekce (2001-2011)":                            0, // a pack, but of how many
	} {
		if got := FilmsInName(name); got != n {
			t.Errorf("%s: got %d, want %d", name, got, n)
		}
	}
	size, guess := EpisodeSize(Result{Name: "Matrix 1-3 (1999-2003)", Size: 12}, false, nil)
	testkit.Want(t, []any{size, guess}, "[4 true]")
	size, guess = EpisodeSize(Result{Name: "Shrek: The Collection (2001-2010)(CZ)", Size: 12}, false, nil)
	testkit.Want(t, []any{size, guess}, "[12 true]") // of a pack, but how many films is not known
	size, guess = EpisodeSize(Result{Name: "The Twilight Saga: New Moon (2009)", Size: 12}, false, nil)
	testkit.Want(t, []any{size, guess}, "[12 false]")
	// A whole pack opened from the search: no film is wanted more than the others.
	testkit.Want(t, pickFilm(Film{[]string{"Matrix 1-3 filmů"}, 1999}, "Matrix 1-3 filmů", sized{"Matrix.avi", 1}, sized{"Matrix 2.avi", 2}), "Matrix 2.avi")
}

// A torrent with one film plays its biggest video, whatever the files are called.
func TestOneFilm(t *testing.T) {
	kolja := Film{[]string{"Kolya", "Kolja"}, 1997}
	testkit.Want(t, pickFilm(kolja, "Kolja (1996)(CZ)[1080p]", sized{"film.mkv", 4}, sized{"sample.mkv", .1}, sized{"Making of.mkv", .6}), "film.mkv")
	testkit.Want(t, pickFilm(kolja, "Kolja (1996)(CZ)[DVDRip]", sized{"cd1.avi", .70}, sized{"cd2.avi", .69}), "cd1.avi")
	testkit.Want(t, pickFilm(kolja, "Kolja (1996)(CZ)[DVDRip]", sized{"cd1.avi", .70}, sized{"cd2.avi", .69}, sized{"cd3.avi", .68}), "cd1.avi")
	testkit.Want(t, pickFilm(kolja, "Kolja (1996)(CZ)", sized{"xyz.mkv", 3.6}), "xyz.mkv")
	testkit.Want(t, pickFilm(kolja, "Kolja (1996)(CZ)", sized{"kolja.1990.mkv", 3.6}), "kolja.1990.mkv")
	testkit.Want(t, pickFilm(kolja, "Kolja (1996)(CZ) DD5.1", sized{"Kolja.DD.5.1.CZ.avi", 3.6}, sized{"bonus.avi", 3.7}), "Kolja.DD.5.1.CZ.avi")
	testkit.Want(t, pickFilm(kolja, "Kolja Blu-ray (1996)", sized{"BDMV/STREAM/00001.m2ts", 30}, sized{"BDMV/STREAM/00002.m2ts", 29}, sized{"BDMV/STREAM/00003.m2ts", 28}), "BDMV/STREAM/00001.m2ts")
	testkit.Want(t, pickFilm(Film{}, "Matrix 1-3", sized{"b.mkv", 2}, sized{"a.mkv", 1}), "b.mkv") // opened by ID, the film is not known
	testkit.Want(t, pickFilm(kolja, "x", sized{"readme.txt", 1}), "")
}

// The names of files are from real packs.
func TestFilmChoices(t *testing.T) {
	choices := func(files ...sized) string {
		out := []string{}
		for _, c := range FilmChoices(sizedFiles(files)) {
			out = append(out, fmt.Sprintf("%s (%d)", c.Film, c.Year))
		}
		return strings.Join(out, ", ")
	}
	testkit.Want(t, choices(sized{"Matrix Reloaded.2003.BDRip.CZ.EN.1080p.mkv", 4.3}, sized{"Matrix Revolutions.2003.BDRip.CZ.EN.1080p.mkv", 4.5}, sized{"Matrix.1999.BDRip.CZ.EN.1080p.mkv", 4.5}),
		"Matrix (1999), Matrix Reloaded (2003), Matrix Revolutions (2003)")
	testkit.Want(t, choices(sized{"Shrek/Shrek.2.2004.1080p.BluRay.HEVC.mkv", 4.8}, sized{"Shrek/Shrek.2001.1080p.BluRay.mkv", 4.7}, sized{"Shrek bonus filmy/Shrek.the.Halls.2007.mkv", .8}, sized{"Shrek/Shrek 1.txt", .001}),
		"Shrek (2001), Shrek 2 (2004)")
	testkit.Want(t, choices(sized{"Hobit Smaugova pustatina.mp4", 4.2}, sized{"Hobit Bitka piatich armád.mp4", 3.8}), "Hobit Bitka piatich armád (0), Hobit Smaugova pustatina (0)")
	testkit.Want(t, choices(sized{"Die Hard 4.0.2007.CZ.1080p.kom.mkv", 11.5}, sized{"Die.Hard.1988.CZ.1080p.kom.mkv", 10.5}), "Die Hard (1988), Die Hard 4.0 (2007)")
	testkit.Want(t, choices(sized{"Indiana Jones a Chrám zkázy (1984) CZ EN.mkv", 2}, sized{"Rocky II CZ dabing.avi", 2}), "Indiana Jones a Chrám zkázy (1984), Rocky II (0)")
	testkit.Want(t, choices(sized{"Matrix.1999.mkv", 4}), "") // nothing to choose from
	testkit.Want(t, choices(sized{"BDMV/STREAM/00001.m2ts", 30}, sized{"BDMV/STREAM/00002.m2ts", 29}), "")
}

func TestFindFile(t *testing.T) {
	files := []File{{Path: "Pack/A/film.mkv", ID: 1}, {Path: "Pack/B/film.mkv", ID: 2}, {Path: "Pack/Hobit Bitka piatich armád.mp4", ID: 3}, {Path: "Pack/Matrix.mkv", ID: 4}, {Path: "Pack/Matrix.avi", ID: 5}}
	find := func(path string) int {
		if f := FindFile(files, path); f != nil {
			return f.ID
		}
		return 0
	}
	testkit.Want(t, []any{find("B/film.mkv"), find("film.mkv"), find("Hobit Bitka piatich armad.mp4"), find("matrix.avi"), find("Matrix 2.avi")}, "[2 0 3 5 0]")
}
