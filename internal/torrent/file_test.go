package torrent

import (
	"fmt"
	"strings"
	"testing"

	"coconut/internal/testkit"
)

func TestAnonymousTorrent(t *testing.T) {
	a, err := ParseTorrent(testkit.File("Farma", "SECRET", "S01/S01E01.mkv", "S01/S01E02.mkv"))
	testkit.Want(t, err, nil)
	testkit.Want(t, a.Files, "[{S01/S01E01.mkv 100 0} {S01/S01E02.mkv 100 1}]")
	testkit.Want(t, len(a.Trackers), 2)
	clean := a.Anonymous()
	testkit.Want(t, strings.Contains(string(clean), "SECRET"), false)
	b, err := ParseTorrent(clean)
	testkit.Want(t, err, nil)
	testkit.Want(t, b.Hash, a.Hash)
	testkit.Want(t, b.Trackers, "[udp://open.test:1337/announce]")
}

func TestWithoutCode(t *testing.T) {
	for u, ok := range map[string]bool{
		"udp://a.test:1337/announce": true, "udp://a.test:80": true, "http://a.test/announce": true,
		"http://a.test/announce?pid=1": false, "http://a.test/0123abc/announce": false, "http://me:pw@a.test/announce": false,
	} {
		testkit.Want(t, fmt.Sprint(u, WithoutCode(u)), fmt.Sprint(u, ok))
	}
}

func TestBrokenTorrent(t *testing.T) {
	good := testkit.File("x", "c", "a.mkv")
	for i := range good {
		if _, err := ParseTorrent(good[:i]); err == nil {
			t.Fatalf("cut at %d was accepted", i)
		}
	}
	for _, s := range []string{"<html></html>", "d4:infoi1ee", "99999999999:x", "d-1:xe", strings.Repeat("l", 9999)} {
		if _, err := ParseTorrent([]byte(s)); err == nil {
			t.Errorf("%.20q was accepted", s)
		}
	}
}
