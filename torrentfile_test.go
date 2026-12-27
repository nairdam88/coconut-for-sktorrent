package main

import (
	"fmt"
	"strings"
	"testing"
)

func bstr(s string) string { return fmt.Sprintf("%d:%s", len(s), s) }

// makeTorrent builds a file like SKTorrent's: a tracker with a personal code and an open one.
func makeTorrent(name, code string, paths ...string) []byte {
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

func TestAnonymousTorrent(t *testing.T) {
	a, err := parseTorrent(makeTorrent("Farma", "SECRET", "S01/S01E01.mkv", "S01/S01E02.mkv"))
	want(t, err, nil)
	want(t, a.Files, "[{S01/S01E01.mkv 100 0} {S01/S01E02.mkv 100 1}]")
	want(t, len(a.Trackers), 2)
	clean := a.anonymous()
	want(t, strings.Contains(string(clean), "SECRET"), false)
	b, err := parseTorrent(clean)
	want(t, err, nil)
	want(t, b.Hash, a.Hash)
	want(t, b.Trackers, "[udp://open.test:1337/announce]")
}

func TestWithoutCode(t *testing.T) {
	for u, ok := range map[string]bool{
		"udp://a.test:1337/announce": true, "udp://a.test:80": true, "http://a.test/announce": true,
		"http://a.test/announce?pid=1": false, "http://a.test/0123abc/announce": false, "http://me:pw@a.test/announce": false,
	} {
		want(t, fmt.Sprint(u, withoutCode(u)), fmt.Sprint(u, ok))
	}
}

func TestBrokenTorrent(t *testing.T) {
	good := makeTorrent("x", "c", "a.mkv")
	for i := range good {
		if _, err := parseTorrent(good[:i]); err == nil {
			t.Fatalf("cut at %d was accepted", i)
		}
	}
	for _, s := range []string{"<html></html>", "d4:infoi1ee", "99999999999:x", "d-1:xe", strings.Repeat("l", 9999)} {
		if _, err := parseTorrent([]byte(s)); err == nil {
			t.Errorf("%.20q was accepted", s)
		}
	}
}
