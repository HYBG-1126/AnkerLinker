// Package store keeps the preferences that survive launches: the added
// chargers and their local names, the per-device display settings last sent
// and per-port countdown preferences.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Device is one charger the user added.
type Device struct {
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	CustomName string `json:"customName,omitempty"`
}

// Display is the display settings last sent to one charger; -1 means unknown.
type Display struct {
	Brightness int `json:"brightness"`
	ScreenOff  int `json:"screenOff"`
	Rotation   int `json:"rotation"`
}

// Prefs is the persisted state.
type Prefs struct {
	HideLaunchWindow bool     `json:"hideLaunchWindow,omitempty"`
	HideTrayPower    bool     `json:"hideTrayPower,omitempty"`
	Devices          []Device `json:"devices,omitempty"`
	// PortTimers is keyed "<deviceID>/C1".."<deviceID>/C3".
	PortTimers map[string]bool `json:"portTimers,omitempty"`
	// Displays is keyed by device ID.
	Displays map[string]Display `json:"displays,omitempty"`
	// WukongEditions is keyed by device ID and controls the local 3D stage
	// appearance. It never changes a physical device setting.
	WukongEditions map[string]bool `json:"wukongEditions,omitempty"`
	// Legacy single-device fields, migrated on Open.
	RememberedID   string            `json:"rememberedId,omitempty"`
	RememberedName string            `json:"rememberedName,omitempty"`
	Forgotten      bool              `json:"forgotten,omitempty"`
	CustomNames    map[string]string `json:"customNames,omitempty"`
	Brightness     int               `json:"brightness"`
	ScreenOff      int               `json:"screenOff"`
	Rotation       int               `json:"rotation"`
}

// Device returns the added device with this identifier.
func (p Prefs) Device(id string) (Device, bool) {
	for _, d := range p.Devices {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

// DeviceDisplay returns one device's display settings, unknown when unset.
func (p Prefs) DeviceDisplay(id string) Display {
	if d, ok := p.Displays[id]; ok {
		return d
	}
	return Display{Brightness: -1, ScreenOff: -1, Rotation: -1}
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
	s := &Store{path: path, p: defaults()}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	loaded := defaults()
	if json.Unmarshal(data, &loaded) == nil {
		migrate(&loaded)
		s.p = loaded
	}
	return s
}

func defaults() Prefs {
	return Prefs{Brightness: -1, ScreenOff: -1, Rotation: -1}
}

// migrate folds the old single-device preferences into the device list.
func migrate(p *Prefs) {
	if len(p.Devices) == 0 && p.RememberedID != "" && !p.Forgotten {
		custom := p.CustomNames[p.RememberedID]
		if custom == "" && len(p.CustomNames) == 1 {
			for _, name := range p.CustomNames {
				custom = name
			}
		}
		p.Devices = []Device{{ID: p.RememberedID, Name: p.RememberedName, CustomName: custom}}
		if p.Brightness >= 0 || p.ScreenOff >= 0 || p.Rotation >= 0 {
			if p.Displays == nil {
				p.Displays = make(map[string]Display)
			}
			p.Displays[p.RememberedID] = Display{
				Brightness: p.Brightness, ScreenOff: p.ScreenOff, Rotation: p.Rotation,
			}
		}
	}
	if p.RememberedID != "" {
		for key, on := range p.PortTimers {
			if !strings.Contains(key, "/") {
				delete(p.PortTimers, key)
				if p.PortTimers == nil {
					p.PortTimers = make(map[string]bool)
				}
				p.PortTimers[p.RememberedID+"/"+key] = on
			}
		}
	}
	p.RememberedID = ""
	p.RememberedName = ""
	p.Forgotten = false
	p.CustomNames = nil
	p.Brightness = -1
	p.ScreenOff = -1
	p.Rotation = -1
}

// Prefs returns a copy of the current preferences.
func (s *Store) Prefs() Prefs {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.p
	p.Devices = append([]Device(nil), p.Devices...)
	p.PortTimers = copyMap(p.PortTimers)
	p.Displays = copyMap(p.Displays)
	p.WukongEditions = copyMap(p.WukongEditions)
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
