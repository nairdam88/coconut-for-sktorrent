package settings

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"

	"coconut/internal/disk"
	"coconut/internal/sktorrent"
)

const mostLogins = 3

// Logins are the different SKTorrent logins saved on this server.
func (s *Store) Logins() []sktorrent.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := map[string]sktorrent.Account{}
	for _, v := range s.all {
		if v.Account.OK() {
			seen[v.Account.Key()] = v.Account
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := []sktorrent.Account{}
	for _, k := range keys[:min(len(keys), mostLogins)] {
		out = append(out, seen[k])
	}
	return out
}

type Store struct {
	mu   sync.RWMutex
	file string
	all  map[string]Settings
}

var tokenRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{file: filepath.Join(dir, "settings.json"), all: map[string]Settings{}}
	b, err := os.ReadFile(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.all); err != nil {
		return nil, err
	}
	for token, v := range s.all { // a file from an older version lacks the newer settings
		v.Options = v.Options.Clean()
		s.all[token] = v
	}
	return s, nil
}

func (s *Store) Get(token string) (Settings, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.all[token]
	return v, ok
}

var errFull = errors.New("this server holds too many settings")

// Save writes the settings under the token, or under a new one when it is empty.
func (s *Store) Save(token string, v Settings) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == "" {
		if len(s.all) >= 500 {
			return "", errFull
		}
		b := make([]byte, 16)
		rand.Read(b)
		token = hex.EncodeToString(b)
	}
	old, had := s.all[token]
	s.all[token] = v
	if err := s.write(); err != nil {
		if delete(s.all, token); had {
			s.all[token] = old
		}
		return "", err
	}
	return token, nil
}

func (s *Store) write() error {
	b, err := json.MarshalIndent(s.all, "", " ")
	if err != nil {
		return err
	}
	return disk.WriteFile(s.file, b)
}
