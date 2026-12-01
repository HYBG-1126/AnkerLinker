// Package store keeps the preferences that survive launches: the remembered
// charger, local device names and the display settings last sent.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Prefs is the persisted state.
type Prefs struct {
	RememberedID   string            `json:"rememberedId,omitempty"`
	RememberedName string            `json:"rememberedName,omitempty"`
	Forgotten      bool              `json:"forgotten,omitempty"`
	CustomNames    map[string]string `json:"customNames,omitempty"`
	PortTimers     map[string]bool   `json:"portTimers,omitempty"`
	Brightness     int               `json:"brightness"`
	ScreenOff      int               `json:"screenOff"`
	Rotation       int               `json:"rotation"`
}

// Store reads and writes Prefs to one JSON file.
type Store struct {
	mu   sync.Mutex
	path string
	p    Prefs
}

// Open loads the preferences at path, creating the directory when needed. A
// missing or unreadable file starts from the defaults.
func Open(path string) *Store {
	s := &Store{path: path, p: Prefs{Brightness: -1, ScreenOff: -1, Rotation: -1}}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	loaded := Prefs{Brightness: -1, ScreenOff: -1, Rotation: -1}
	if json.Unmarshal(data, &loaded) == nil {
		s.p = loaded
	}
	return s
}

// Prefs returns a copy of the current preferences.
func (s *Store) Prefs() Prefs {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.p
	p.CustomNames = copyMap(p.CustomNames)
	p.PortTimers = copyMap(p.PortTimers)
	return p
}

// Update mutates the preferences and saves them.
func (s *Store) Update(f func(*Prefs)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.p)
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.p, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func copyMap[T any](m map[string]T) map[string]T {
	if m == nil {
		return nil
	}
	out := make(map[string]T, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
