package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCoverLibraryPersistenceAndIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	s := Open(path)
	first := Cover{Name: "first.jpg", Data: []byte("first")}
	second := Cover{Name: "second.jpg", Data: []byte("second")}
	if err := s.SaveCovers("device-a", []Cover{first, second}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCovers("device-b", []Cover{second}); err != nil {
		t.Fatal(err)
	}
	s = Open(path)
	got, err := s.LoadCovers("device-a")
	if err != nil || len(got) != 2 || !bytes.Equal(got[0].Data, first.Data) {
		t.Fatalf("reopen: %v %v", got, err)
	}
	if err := s.SaveCovers("device-a", got[1:]); err != nil {
		t.Fatal(err)
	}
	other, err := s.LoadCovers("device-b")
	if err != nil || len(other) != 1 || other[0].Key() != second.Key() {
		t.Fatalf("device isolation: %v %v", other, err)
	}
	if err := s.SaveCovers("device-a", []Cover{first, first}); err == nil {
		t.Fatal("accepted duplicate")
	}
	got, err = s.LoadCovers("device-a")
	if err != nil || len(got) != 1 || got[0].Key() != second.Key() {
		t.Fatal("failed save damaged library")
	}
	if err := s.SaveCovers("device-a", nil); err != nil {
		t.Fatal(err)
	}
	got, err = Open(path).LoadCovers("device-a")
	if err != nil || len(got) != 0 {
		t.Fatal("remove was not persisted")
	}
}

func TestCoverLibraryCorruptionAndLimit(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "prefs.json"))
	var covers []Cover
	for i := 0; i <= CoverLimit; i++ {
		covers = append(covers, Cover{Name: "test", Data: []byte{byte(i)}})
	}
	if err := s.SaveCovers("device", covers); err == nil {
		t.Fatal("accepted oversized library")
	}
	if err := s.SaveCovers("device", covers[:1]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.coverPath("device"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadCovers("device"); err == nil {
		t.Fatal("corruption treated as empty library")
	}
	if filepath.Dir(s.coverPath("../../elsewhere")) != filepath.Join(filepath.Dir(s.path), "screensavers") {
		t.Fatal("unsafe device path")
	}
}
