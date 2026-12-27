package fakenet

const Story = "Štyria kamaráti sa po rokoch stretnú na chate a zistia, že si každý pamätá niečo iné."

func DetailsPage(text string) string {
	return `<title>Chata (2026)(CZ)[1080p] = CSFD 58%</title><table><tr><td>Zaner:</td><td><font>Komedie,Drama</font></td></tr>
<tr itemprop="description"><td>` + text + `<br><div align="left"><a name="#expand" href="#expand">Mediainfo</a></div><div>General Unique ID : 123 Writing library : libebml v1.4.7 + libmatroska v1.7.2 / Lavf60.16.100</div></td></tr></table>`
}

func PageOf(name string, files ...string) string {
	rows := ""
	for _, f := range files {
		rows += "<tr>\n<td align=\"left\" class=\"lista\">" + f + "</td>\n<td align=\"right\" class=\"lista\">1.6 GB</td>\n"
	}
	return `<title>` + name + ` | SkTorrent.eu</title><table><tr><td class="lista" width=70>Kategória:</td><td class="lista" align="left"><a href=x>Dokument - <img src=y> </a></td>
<td class="lista">Velikost:</td><td class="lista"><font color=black>3.2 GB</font></td><td>Zaner:</td><td></td></tr></table>
<div id="files"><table class="lista"><tr><td align="center">Nazov</td><td align="center">Velkost</td></tr>` + rows + `</table></div>`
}
