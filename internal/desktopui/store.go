package desktopui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

// TokenStore persists the session JWT between launches.
type TokenStore interface {
	Get() string
	Set(token string)
	Clear()
}

// MemoryTokenStore keeps the token in process memory (tests, fallback).
type MemoryTokenStore struct {
	mu    sync.Mutex
	token string
}

func (s *MemoryTokenStore) Get() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token
}

func (s *MemoryTokenStore) Set(token string) {
	s.mu.Lock()
	s.token = token
	s.mu.Unlock()
}

func (s *MemoryTokenStore) Clear() { s.Set("") }

// SecretsTokenStore keeps the token in the OS credential store via
// mygo.Secrets, falling back to a 0600 file when no credential store
// is available (e.g. Linux without a Secret Service).
type SecretsTokenStore struct {
	fallbackPath string
	mu           sync.Mutex
}

// NewSecretsTokenStore returns the default desktop token store.
func NewSecretsTokenStore() *SecretsTokenStore {
	dir, err := os.UserConfigDir()
	path := ""
	if err == nil {
		path = filepath.Join(dir, "fyom", "native-token")
	}
	return &SecretsTokenStore{fallbackPath: path}
}

const tokenKey = "session-token"

func (s *SecretsTokenStore) Get() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if data, err := mygo.Secrets.Get(tokenKey); err == nil {
		return string(data)
	}
	if s.fallbackPath != "" {
		if data, err := os.ReadFile(s.fallbackPath); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

func (s *SecretsTokenStore) Set(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == "" {
		s.ClearLocked()
		return
	}
	if err := mygo.Secrets.Set(tokenKey, []byte(token)); err == nil {
		return
	}
	if s.fallbackPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.fallbackPath), 0o700); err == nil {
		_ = os.WriteFile(s.fallbackPath, []byte(token), 0o600)
	}
}

func (s *SecretsTokenStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ClearLocked()
}

func (s *SecretsTokenStore) ClearLocked() {
	_ = mygo.Secrets.Delete(tokenKey)
	if s.fallbackPath != "" {
		_ = os.Remove(s.fallbackPath)
	}
}
