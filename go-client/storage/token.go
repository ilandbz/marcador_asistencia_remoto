package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type TokenData struct {
	Token string          `json:"token"`
	User  json.RawMessage `json:"user,omitempty"`
}

type TokenStore struct {
	mu   sync.RWMutex
	path string
}

func NewTokenStore() *TokenStore {
	dir := os.Getenv("APPDATA")
	if dir == "" {
		exe, err := os.Executable()
		if err == nil {
			dir = filepath.Dir(exe)
		} else {
			dir = "."
		}
	} else {
		dir = filepath.Join(dir, "MarcadorAsistencia")
	}

	_ = os.MkdirAll(dir, 0700)
	return &TokenStore{
		path: filepath.Join(dir, "token.json"),
	}
}

func (s *TokenStore) Load() (*TokenData, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var data TokenData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, nil
	}
	if data.Token == "" {
		return nil, nil
	}
	return &data, nil
}

func (s *TokenStore) Save(data TokenData) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, raw, 0600)
}

func (s *TokenStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
} 
