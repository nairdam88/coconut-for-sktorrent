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
	testkit.Want(t, *d, "{"+fakenet.Story+" Česko 2026 58 90 min [Komedie Drama] [Jana Nová Petr Malý] [Iva Krátká] [Eva Stará Jan Mladý] { Chata (2026)(CZ)[1080p] = CSFD 58%  [] 0 -1} [] 0}")
	testkit.Want(t, parseDetails([]byte("<html></html>")) == nil, true)
	d = parseDetails([]byte(fakenet.DetailsPage("Jazyk: CZ<br>Titulky: CZ Forced ke stažení, CZ full, SK full, EN full, a ještě pár dalších jazyků")))
	testkit.Want(t, d.Story, "")
	links := parseDetails([]byte(fakenet.DetailsPage("Odkaz na CSFD: http://www.csfd.cz/film/273760-kriminalka-stare-mesto/ Odkaz na ČT: http://www.ceskatelevize.cz/porady/10251833556-kriminalka-stare-mesto/<br>" + fakenet.Story)))
	testkit.Want(t, links.Story, fakenet.Story)
	d = parseDetails([]byte(fakenet.DetailsPage("USA&nbsp; 2026 &nbsp;140 min<br>Režie: Jana Nová<br>" + fakenet.Story)))
	testkit.Want(t, []any{d.CSFD, d.Country, d.Length, d.Director, d.Story == fakenet.Story}, "[58 USA 140 min [Jana Nová] true]")
}

func TestQualityFromMediaInfo(t *testing.T) {
	for info, want := range map[string]int{
		"Width : 640 pixels<br />\r\nHeight : 480 pixels<br />":                                          torrent.SD,
		"Width: 1 436 pixels <br />\r\nHeight: 1 080 pixels <br />":                                      torrent.HD1080,
		"Width : 1&nbsp;920 pixels<br />\r\nHeight : 800 pixels<br />":                                   torrent.HD1080,
		"Width : 1 280 pixels<br />\r\nHeight : 536 pixels<br />":                                        torrent.HD720,
		"Width : 3 840 pixels<br />\r\nHeight : 1 600 pixels<br />\r\nOriginal width : 640 pixels":       torrent.UHD4K,
		"Original width : 640 pixels<br />\r\nWidth : 1 920 pixels<br />\r\nHeight : 1 080 pixels<br />": torrent.HD1080,
		"Width : 640 pixels<br />":   torrent.UnknownQuality,
		"Bandwidth : 9 pixels<br />": torrent.UnknownQuality,
		"\nŠírka \u00a0 \u00a0: 1 920 pixelov<br />\nVýška \u00a0 \u00a0: 796 pixelov<br />":                                         torrent.HD1080, // as on the page of Matrix 1-3
		"\nŠířka : 1 280 pixelů<br />\nVýška : 536 pixelů<br />":                                                                     torrent.HD720,
		"\nWidth \u00a0: 3 840 pixels<br />\nHeight \u00a0: 1 600 pixels<br />":                                                      torrent.UHD4K,
		`<div id="files"><table><tr><td>Film.2003.1080p.mkv</td><td>4.3 GB</td></tr><tr><td>Film.nfo</td><td>1 KB</td></tr></table>`: torrent.HD1080,
	} {
		d := parseDetails([]byte(fakenet.DetailsPage("Film<br />\r\nVideo<br />\r\n" + info)))
		testkit.Want(t, fmt.Sprint(info, d.Quality), fmt.Sprint(info, want))
	}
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
