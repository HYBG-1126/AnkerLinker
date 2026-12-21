package store

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const CoverLimit = 6

type Cover struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

func (c Cover) Key() string { return fmt.Sprintf("%x", sha256.Sum256(c.Data)) }

func (s *Store) coverPath(deviceID string) string {
	return filepath.Join(filepath.Dir(s.path), "screensavers", fmt.Sprintf("%x.json", sha256.Sum256([]byte(deviceID))))
}

func (s *Store) LoadCovers(deviceID string) ([]Cover, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.coverPath(deviceID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var covers []Cover
	if err := json.Unmarshal(data, &covers); err != nil {
		return nil, err
	}
	return covers, validateCovers(covers)
}

func validateCovers(covers []Cover) error {
	if len(covers) > CoverLimit {
		return fmt.Errorf("本机图库最多保存 %d 张图片", CoverLimit)
	}
	seen := make(map[string]bool)
	for _, cover := range covers {
		if len(cover.Data) == 0 || len(cover.Data) > 1<<20 {
			return errors.New("屏保图片大小无效")
		}
		key := cover.Key()
		if seen[key] {
			return errors.New("屏保图片重复")
		}
		seen[key] = true
	}
	return nil
}

func (s *Store) SaveCovers(deviceID string, covers []Cover) error {
	if deviceID == "" {
		return errors.New("未选择设备")
	}
	if err := validateCovers(covers); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.coverPath(deviceID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(covers)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
