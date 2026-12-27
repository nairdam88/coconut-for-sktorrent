package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"coconut/internal/testkit"
)

func TestAsset(t *testing.T) {
	for _, c := range [][3]string{{"linux", "amd64", "coconut-linux-amd64.tar.gz"}, {"linux", "arm", "coconut-linux-armv7.tar.gz"},
		{"darwin", "arm64", "coconut-macos-arm64.tar.gz"}, {"windows", "amd64", "coconut-windows-amd64.zip"}} {
		testkit.Want(t, Asset(c[0], c[1]), c[2])
	}
}

func pack(name, program string) []byte {
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	w := tar.NewWriter(g)
	w.WriteHeader(&tar.Header{Name: "LICENSE", Typeflag: tar.TypeReg, Size: 2})
	w.Write([]byte("ok"))
	w.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(program))})
	w.Write([]byte(program))
	w.Close()
	g.Close()
	return b.Bytes()
}

func TestUnpackZip(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.Create("coconut.exe")
	f.Write([]byte("program"))
	z.Close()
	got, err := unpack(b.Bytes(), "coconut-windows-amd64.zip")
	testkit.Want(t, []any{string(got), err}, "[program <nil>]")
}

func TestInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the programs of this test are shell scripts")
	}
	name := Asset(runtime.GOOS, runtime.GOARCH)
	says := func(v string) string { return "#!/bin/sh\n[ \"$1\" = version ] && echo " + v + "\n" }
	good := pack("coconut", says("0.2.0"))
	sum := func(b []byte) string { return fmt.Sprintf("%x  %s\n", sha256.Sum256(b), name) }
	for _, c := range []struct {
		what, sums string
		file       []byte
		want       error
	}{
		{"works", sum(good), good, nil},
		{"damaged", sum(good), good[:len(good)-5], ErrSum},
		{"no file for this system", "abc  coconut-other.zip\n", good, ErrDownload},
		{"no answer", "", nil, ErrDownload},
		{"no program inside", sum(pack("other", "x")), pack("other", "x"), ErrSum},
		{"another version", sum(pack("coconut", says("0.1.9"))), pack("coconut", says("0.1.9")), ErrStart},
		{"not for this system", sum(pack("coconut", "\x7fELFno")), pack("coconut", "\x7fELFno"), ErrStart},
	} {
		dir := t.TempDir()
		exe := filepath.Join(dir, "coconut")
		os.WriteFile(exe, []byte("before"), 0o750)
		os.WriteFile(exe+".old", []byte("much older"), 0o750)
		err := Install(context.Background(), func(_ context.Context, address string) ([]byte, error) {
			switch {
			case c.file == nil:
				return nil, errors.New("no internet")
			case address == "https://x.test/v0.2.0/checksums.txt":
				return []byte(c.sums), nil
			case address == "https://x.test/v0.2.0/"+name:
				return c.file, nil
			}
			return nil, errors.New("unexpected " + address)
		}, "https://x.test/v0.2.0", "0.2.0", exe)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.what, err, c.want)
		}
		now, _ := os.ReadFile(exe)
		old, _ := os.ReadFile(exe + ".old")
		info, _ := os.Stat(exe)
		left, _ := os.ReadDir(dir)
		want := []any{"before", "much older"}
		if c.want == nil {
			want = []any{says("0.2.0"), "before"}
		}
		testkit.Want(t, []any{string(now), string(old), info.Mode().Perm(), len(left)}, append(want, os.FileMode(0o750), 2))
	}
}

func TestFolderWithoutWriting(t *testing.T) {
	err := Install(context.Background(), func(context.Context, string) ([]byte, error) {
		t.Error("nothing should be downloaded")
		return nil, nil
	}, "", "0.2.0", filepath.Join(t.TempDir(), "missing", "coconut"))
	testkit.Want(t, errors.Is(err, ErrWrite), true)
}
