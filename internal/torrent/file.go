package torrent

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"coconut/internal/text"
)

// Reads .torrent files. SKTorrent puts the user's personal code into the tracker addresses,
// so the file is cleaned before it goes to a debrid service.

var errBencode = errors.New("not a torrent file")

type bdecoder struct {
	b     []byte
	i     int
	info  []byte // the "info" part exactly as it came, its SHA-1 is the torrent's ID
	depth int
}

func (d *bdecoder) str() (string, error) {
	c := bytes.IndexByte(d.b[d.i:min(len(d.b), d.i+12)], ':')
	if c < 1 {
		return "", errBencode
	}
	n, err := strconv.Atoi(string(d.b[d.i : d.i+c]))
	start := d.i + c + 1
	if err != nil || n < 0 || n > len(d.b)-start {
		return "", errBencode
	}
	d.i = start + n
	return string(d.b[start:d.i]), nil
}

func (d *bdecoder) value() (any, error) {
	if d.i >= len(d.b) || d.depth > 32 {
		return nil, errBencode
	}
	d.depth++
	defer func() { d.depth-- }()
	switch d.b[d.i] {
	case 'i':
		e := bytes.IndexByte(d.b[d.i:], 'e')
		if e < 0 {
			return nil, errBencode
		}
		n, err := strconv.ParseInt(string(d.b[d.i+1:d.i+e]), 10, 64)
		d.i += e + 1
		return n, err
	case 'l':
		list := []any{}
		for d.i++; ; {
			if d.i < len(d.b) && d.b[d.i] == 'e' {
				d.i++
				return list, nil
			}
			v, err := d.value()
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
	case 'd':
		m := map[string]any{}
		for d.i++; ; {
			if d.i < len(d.b) && d.b[d.i] == 'e' {
				d.i++
				return m, nil
			}
			if d.i >= len(d.b) {
				return nil, errBencode
			}
			k, err := d.str()
			if err != nil {
				return nil, err
			}
			start := d.i
			v, err := d.value()
			if err != nil {
				return nil, err
			}
			if k == "info" && d.depth == 1 {
				d.info = d.b[start:d.i]
			}
			m[k] = v
		}
	}
	return d.str()
}

type Torrent struct {
	Hash     string
	Name     string
	Files    []File
	Trackers []string
	Raw      []byte
	info     []byte
}

func str(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func ParseTorrent(b []byte) (*Torrent, error) {
	d := &bdecoder{b: b}
	v, err := d.value()
	if err != nil {
		return nil, err
	}
	top, _ := v.(map[string]any)
	info, _ := top["info"].(map[string]any)
	if info == nil {
		return nil, errBencode
	}
	sum := sha1.Sum(d.info)
	t := &Torrent{Hash: hex.EncodeToString(sum[:]), Name: str(info, "name.utf-8", "name"), Raw: b, info: d.info}
	if files, ok := info["files"].([]any); ok {
		for i, f := range files {
			m, _ := f.(map[string]any)
			parts, ok := m["path.utf-8"].([]any)
			if !ok {
				parts, _ = m["path"].([]any)
			}
			var path []string
			for _, p := range parts {
				s, _ := p.(string)
				path = append(path, s)
			}
			size, _ := m["length"].(int64)
			t.Files = append(t.Files, File{Path: strings.Join(path, "/"), Size: size, ID: i})
		}
	} else {
		size, _ := info["length"].(int64)
		t.Files = []File{{Path: t.Name, Size: size}}
	}
	list := []string{str(top, "announce")}
	tiers, _ := top["announce-list"].([]any)
	for _, tier := range tiers {
		urls, _ := tier.([]any)
		for _, u := range urls {
			s, _ := u.(string)
			list = append(list, s)
		}
	}
	t.Trackers = text.Filter(text.Unique(list), trackerRe.MatchString)
	return t, nil
}

var (
	trackerRe  = regexp.MustCompile(`(?i)^(?:https?|udp)://\S+$`)
	announceRe = regexp.MustCompile(`^/?(?:announce/?)?$`)
)

// WithoutCode is true only for an address that certainly holds no personal code.
func WithoutCode(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.RawQuery == "" && u.Fragment == "" && u.User == nil && announceRe.MatchString(u.Path)
}

// Anonymous is the same torrent with nothing personal in it, or nil when no tracker is left.
func (t *Torrent) Anonymous() []byte {
	open := text.Filter(t.Trackers, WithoutCode)
	if len(open) == 0 {
		return nil
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "d8:announce%d:%s13:announce-listl", len(open[0]), open[0])
	for _, a := range open {
		fmt.Fprintf(&b, "l%d:%se", len(a), a)
	}
	b.WriteString("e4:info")
	b.Write(t.info)
	b.WriteString("e")
	return b.Bytes()
}
