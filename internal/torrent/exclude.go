package torrent

import (
	"regexp"
	"strings"

	"coconut/internal/text"
)

// Blocked words. Known terms go by meaning (x265 is HEVC, KINO is CAM), others must be a whole word in the name.

const (
	before = `(?:^|[^\d.]|(?:^|\D)\.)` // channel numbers must not be a part of 15.1 or 5.5.1
	after  = `(?:$|[^\d.]|\.(?:$|\D))`
)

func table(m map[string]string) map[string]*regexp.Regexp {
	out := map[string]*regexp.Regexp{}
	for k, v := range m {
		out[k] = regexp.MustCompile(v)
	}
	return out
}

var (
	// Looked for only after the title: the film "Cam (2018)" is not a cinema recording.
	byDetails = table(map[string]string{
		"cz": `\bcz\b`, "sk": `\bsk\b`, "en": `\ben\b`,
		"dv": `\b(?:dv|dovi|dolby[ ._-]?vision)\b`, "hdr10p": `\bhdr10(?:\+|p\b|plus\b)`, "hdr10": `\bhdr(?:10)?(?:[^a-z0-9_+]|$)`, "hlg": `\bhlg\b`, "sdr": `\bsdr\b`,
		"av1": `\bav1\b`, "hevc": `\b(?:hevc|[xh][ .]?265)\b`, "avc": `\b(?:avc|[xh][ .]?264)\b`,
		"remux": `remux\b`, "bluray": `\b(?:blu-?ray|bdremux|bdmv)\b`, "bdrip": `\b(?:bd|br)-?rip\b`, "webdl": `\bweb[ ._-]?dl\b`, "webrip": `\bweb[ ._-]?rip\b`,
		"hdtv": `\bhdtv`, "hdrip": `\bhd-?rip\b`, "dvd": `\bdvd(?:[ ._-]?rip|[59])?\b`, "tvrip": `\b(?:tv|sat|dvb)-?rip\b`, "vodrip": `\bvod[ ._-]?rip\b`, "ppv": `\bppv\b`,
		"screener": `\b(?:(?:dvd|bd)?scr|(?:dvd)?screener)\b`, "cam": `\b(?:(?:hd)?cam(?:rip)?|(?:hd)?ts(?:rip)?|tele(?:sync|cine)|kino(?:rip)?)\b`,
		"atmos": `\batmos\b`, "truehd": `\btrue-?hd`, "dtsx": `\bdts[ :._-]?x\b`, "dtshd": `\bdts[ ._-]?(?:hd|ma\b)`,
		"ddp": `\b(?:ddp|dd\+|e-?ac-?3|dolby digital plus)`, "dd": `\bdd(?:[\d\s.\])]|$)|(?:^|[^a-z-])ac-?3|\bdolby digital(?:[^ ]| [^p]| ?$)`, "flac": `\bflac`, "aac": `\b(?:aac|mp3)`,
		"ch71": before + `7\.1` + after, "ch51": before + `5\.1` + after, "ch20": before + `2\.0` + after,
	})
	byWords = table(map[string]string{
		"3d": `\b(?:3d|h ?sbs|h ?ou|half (?:sbs|ou))\b`, "imax": `\bimax\b`, "openmatte": `\bopen ?matte\b`, "bw": `\b(?:b ?& ?w|black (?:and|&) white|c[ie]rnobiel)`,
		"theatrical": `\btheatrical\b|\bkino(?:va)? (?:verz|strih)`, "extended": `\bextended\b|\brozsiren|\bprodlouzen`, "directors": `\bdirector\W?s? cut\b|\breziser?sk`,
		"uncut": `\buncut(?:$| [^g]|[^ a-z0-9])|\bunrated\b|\bne(?:s|se)strihan|\bnecenzur`, "remastered": `\bremaster`,
		"special": `\bspecial edition\b|\bspecialn[ai] edic`, "collectors": `\bcollector\W?s? edition\b|\b[sz]beratelsk`, "limited": `\blimited edition\b|\blimitovan`,
		"ultimate": `\bultimate (?:edition|cut)\b`, "definitive": `\bdefinitive edition\b`, "anniversary": `\banniversary\b|\bvyrocn`,
	})
	detailsRe  = regexp.MustCompile(`[(\[]|\b(?:19|20)\d\d\b|\bs\d\d|\b\d{3,4}p\b`)
	separators = regexp.MustCompile(`[\s._-]+`)
	dtsRe      = regexp.MustCompile(`\bdts(.{0,4})`)
	dtsOther   = regexp.MustCompile(`^[ :._-]?(?:x|hd|ma)\b`)
	notPlain   = regexp.MustCompile(`[^a-z0-9+]+`)
	fourK      = regexp.MustCompile(` (?:4k|uhd|2160p) `)
)

func Properties(name, category string) map[string]bool {
	all, has := text.Fold(name), map[string]bool{}
	details := all
	if loc := detailsRe.FindStringIndex(all); loc != nil && loc[0] > 0 {
		details = all[loc[0]:]
	}
	for k, re := range byDetails {
		if re.MatchString(details) {
			has[k] = true
		}
	}
	for _, m := range dtsRe.FindAllStringSubmatch(details, -1) {
		if !dtsOther.MatchString(m[1]) {
			has["dts"] = true
		}
	}
	spaced := separators.ReplaceAllString(all, " ")
	for k, re := range byWords {
		if re.MatchString(spaced) {
			has[k] = true
		}
	}
	if strings.Contains(" "+text.Words(category)+" ", " 3d ") {
		has["3d"] = true
	}
	return has
}

// Blocked is true when the word fits the torrent.
func Blocked(word, name, category string) bool {
	clean := func(s string) string {
		return " " + strings.TrimSpace(notPlain.ReplaceAllString(text.Fold(s), " ")) + " "
	}
	w, t := clean(word), clean(name)
	switch strings.TrimSpace(w) {
	case "":
		return false
	case "hdr":
		return strings.Contains(t, " hdr")
	case "4k", "uhd":
		return fourK.MatchString(t)
	}
	if meaning := Properties("x ("+word+")", ""); len(meaning) > 0 {
		has := Properties(name, category)
		for k := range meaning {
			if !has[k] {
				return false
			}
		}
		return true
	}
	return strings.Contains(t, w)
}

func Adult(r Result) bool {
	if strings.Contains(text.Fold(r.Category), "xxx") || strings.Contains(text.Fold(strings.Join(r.Genres, " ")), "erotick") {
		return true
	}
	return adultRe.MatchString(text.Fold(r.Name))
}

var adultRe = regexp.MustCompile(`erotic|erotik|\bporn|\bxxx\b|\b18\s?\+|\bonlyfans`)
