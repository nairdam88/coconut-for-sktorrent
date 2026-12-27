// Package testkit is what every test uses.
package testkit

import (
	"fmt"
	"strings"
	"testing"
)

func Hash(c string) string { return strings.Repeat(c, 40) }

func Want(t *testing.T, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func bstr(s string) string { return fmt.Sprintf("%d:%s", len(s), s) }

// File builds a file like SKTorrent's: a tracker with a personal code and an open one.
func File(name, code string, paths ...string) []byte {
	files := ""
	for _, p := range paths {
		path := ""
		for _, x := range strings.Split(p, "/") {
			path += bstr(x)
		}
		files += "d6:lengthi100e4:pathl" + path + "ee"
	}
	private := "http://tracker.test:2710/announce.php?pid=" + code
	return []byte("d8:announce" + bstr(private) + "13:announce-listll" + bstr(private) + "el" + bstr("udp://open.test:1337/announce") +
		"el" + bstr("wss://web.test") + "ee7:comment" + bstr("made for "+code) + "4:infod5:filesl" + files + "e4:name" + bstr(name) + "ee")
}
