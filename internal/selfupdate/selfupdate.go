// Package selfupdate replaces the running program with a newer release and starts it again.
package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// What went wrong; the settings page explains each. The running program stays as it was after any of them.
var (
	ErrWrite    = errors.New("the folder of the program cannot be written to")
	ErrDownload = errors.New("the download failed")
	ErrSum      = errors.New("the downloaded file is damaged")
	ErrStart    = errors.New("the new version does not start on this system")
)

const maxProgram = 200 << 20

// Get downloads one address.
type Get func(ctx context.Context, address string) ([]byte, error)

// Asset is the name of the file in a release for a system, as build.sh makes it.
func Asset(system, arch string) string {
	end := ".tar.gz"
	switch system {
	case "windows":
		end = ".zip"
	case "darwin":
		system = "macos"
	}
	if arch == "arm" {
		arch = "armv7"
	}
	return "coconut-" + system + "-" + arch + end
}

// Program is where the running program is. Ask at the start: Linux follows the file when it is renamed.
func Program() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real
	}
	return exe
}

// Install puts the version from a release (base is the address of its files) in the place of exe. The old program stays beside it as .old.
func Install(ctx context.Context, get Get, base, version, exe string) error {
	old, err := os.Stat(exe)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrWrite, err)
	}
	// It must be in the same folder, only so the last step is a mere rename. Windows starts only .exe files.
	f, err := os.CreateTemp(filepath.Dir(exe), "coconut-new-*"+filepath.Ext(exe))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrWrite, err)
	}
	fresh := f.Name()
	defer os.Remove(fresh) // after a success it is not there any more
	defer f.Close()
	program, err := download(ctx, get, base, Asset(runtime.GOOS, runtime.GOARCH))
	if err != nil {
		return err
	}
	_, err = f.Write(program)
	if err := errors.Join(err, f.Sync(), f.Close(), os.Chmod(fresh, old.Mode().Perm())); err != nil {
		return fmt.Errorf("%w: %v", ErrWrite, err)
	}
	if err := try(ctx, fresh, version); err != nil {
		return err
	}
	return swap(fresh, exe)
}

func download(ctx context.Context, get Get, base, name string) ([]byte, error) {
	sums, err := get(ctx, base+"/checksums.txt")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDownload, err)
	}
	want := ""
	for line := range strings.Lines(string(sums)) {
		if x := strings.Fields(line); len(x) == 2 && strings.TrimPrefix(x[1], "*") == name {
			want = x[0]
		}
	}
	if want == "" {
		return nil, fmt.Errorf("%w: the release has no %s", ErrDownload, name)
	}
	b, err := get(ctx, base+"/"+name)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDownload, err)
	}
	if sum := sha256.Sum256(b); !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
		return nil, fmt.Errorf("%w: the checksum of %s is different", ErrSum, name)
	}
	program, err := unpack(b, name)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSum, err)
	}
	return program, nil
}

func unpack(b []byte, name string) ([]byte, error) {
	if strings.HasSuffix(name, ".zip") {
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, err
		}
		f, err := z.Open("coconut.exe")
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readProgram(f)
	}
	g, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	for t := tar.NewReader(g); ; {
		h, err := t.Next()
		if err != nil {
			return nil, fmt.Errorf("no program in %s: %w", name, err)
		}
		if h.Name == "coconut" && h.Typeflag == tar.TypeReg {
			return readProgram(t)
		}
	}
}

func readProgram(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxProgram+1))
	if err == nil && len(b) > maxProgram {
		err = errors.New("the program is too big")
	}
	return b, err
}

// try asks the new program for its version, so a file for another system never replaces one that works.
func try(ctx context.Context, program, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, "version").Output()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStart, err)
	}
	if got := strings.TrimSpace(string(out)); got != version {
		return fmt.Errorf("%w: it says version %.40q, not %s", ErrStart, got, version)
	}
	return nil
}

// swap renames the running program, which Windows allows too; it could not be overwritten or deleted there.
func swap(fresh, exe string) error {
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("%w: %v", ErrWrite, err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		return fmt.Errorf("%w: %v", ErrWrite, errors.Join(err, os.Rename(old, exe)))
	}
	return nil
}
