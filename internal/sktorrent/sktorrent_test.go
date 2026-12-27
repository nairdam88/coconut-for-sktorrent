package sktorrent

import (
	"fmt"
	"os"
	"testing"

	"coconut/internal/fakenet"
	"coconut/internal/testkit"
	"coconut/internal/text"
	"coconut/internal/torrent"
)

func TestDetails(t *testing.T) {
	d := parseDetails([]byte(fakenet.DetailsPage(`<b>Chata</b><br>Jazyk: česky<br>Titulky: žádné<br>Komedie<br>Česko, 2026, 90 min<br>Režie: Jana Nová, Petr Malý<br>Scénář: Iva Krátká<br>Kamera: Kto Vie<br>Hrají: Eva Stará, Jan Mladý<br><a href=x>https://www.csfd.cz/film/1-chata/prehled/</a><br><img src=x><br>` + fakenet.Story)))
	testkit.Want(t, *d, "{"+fakenet.Story+" Česko 2026 58 90 min [Komedie Drama] [Jana Nová Petr Malý] [Iva Krátká] [Eva Stará Jan Mladý] { Chata (2026)(CZ)[1080p] = CSFD 58%  [] 0 -1} []}")
	testkit.Want(t, parseDetails([]byte("<html></html>")) == nil, true)
	d = parseDetails([]byte(fakenet.DetailsPage("Jazyk: CZ<br>Titulky: CZ Forced ke stažení, CZ full, SK full, EN full, a ještě pár dalších jazyků")))
	testkit.Want(t, d.Story, "")
	links := parseDetails([]byte(fakenet.DetailsPage("Odkaz na CSFD: http://www.csfd.cz/film/273760-kriminalka-stare-mesto/ Odkaz na ČT: http://www.ceskatelevize.cz/porady/10251833556-kriminalka-stare-mesto/<br>" + fakenet.Story)))
	testkit.Want(t, links.Story, fakenet.Story)
	d = parseDetails([]byte(fakenet.DetailsPage("USA&nbsp; 2026 &nbsp;140 min<br>Režie: Jana Nová<br>" + fakenet.Story)))
	testkit.Want(t, []any{d.CSFD, d.Country, d.Length, d.Director, d.Story == fakenet.Story}, "[58 USA 140 min [Jana Nová] true]")
}

// Real pages, when they are at hand: PAGES=folder go test -run RealPages -v
func TestRealPages(t *testing.T) {
	dir := os.Getenv("PAGES")
	if dir == "" {
		t.Skip("no pages")
	}
	list, _ := os.ReadDir(dir)
	for _, f := range list {
		b, _ := os.ReadFile(dir + "/" + f.Name())
		if d := parseDetails(b); d != nil {
			t.Logf("%s: %+v", f.Name(), *d)
		}
		if p := parsePage(b); len(p.Items) > 0 {
			t.Logf("%s: %d torrents, first %q", f.Name(), len(p.Items), p.Items[0].Name)
		}
	}
}

func TestVideoCategories(t *testing.T) {
	for _, c := range []string{"Dokument", "TV Pořad", "Seriál", "UHD Filmy"} {
		testkit.Want(t, isVideo(torrent.Result{Category: c}), true)
	}
}

func TestRealTorrentPage(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("DETAILS_PAGE"))
	if err != nil {
		t.Skip("no saved page")
	}
	d := parseDetails(b)
	testkit.Want(t, fmt.Sprint(d.Torrent.Name, "|", d.Torrent.Category, "|", text.FormatSize(d.Torrent.Size), "|", d.Files[0].Path, "|", len(d.Files)), "Zrození svatovítských varhan (2026)(CZ)[WebRip][1080p] = CSFD 81%|Dokument|1.6 GB|Zrozeni svatovitskych varhan (2026)(CZ)[WebRip][1080p].mp4|1")
}
