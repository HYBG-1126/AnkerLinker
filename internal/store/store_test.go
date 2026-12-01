package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenMigratesLegacyPrefs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	legacy := `{
  "rememberedId": "dev-1",
  "rememberedName": "Anker Prime",
  "customNames": {"AA:BB:CC:DD:EE:FF": "我的充电器"},
  "portTimers": {"C1": true, "C2": false},
  "brightness": 70,
  "screenOff": 2,
  "rotation": 1
}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	p := Open(path).Prefs()
	if len(p.Devices) != 1 {
		t.Fatalf("devices = %+v", p.Devices)
	}
	dev := p.Devices[0]
	if dev.ID != "dev-1" || dev.Name != "Anker Prime" || dev.CustomName != "我的充电器" {
		t.Fatalf("device = %+v", dev)
	}
	if !p.PortTimers["dev-1/C1"] || p.PortTimers["dev-1/C2"] {
		t.Fatalf("portTimers = %+v", p.PortTimers)
	}
	d := p.DeviceDisplay("dev-1")
	if d.Brightness != 70 || d.ScreenOff != 2 || d.Rotation != 1 {
		t.Fatalf("display = %+v", d)
	}
	if p.RememberedID != "" || p.CustomNames != nil {
		t.Fatalf("legacy fields not cleared: %+v", p)
	}
}

func TestOpenDefaultsAndForgottenStaysEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	legacy := `{"rememberedId": "dev-1", "forgotten": true}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	p := Open(path).Prefs()
	if len(p.Devices) != 0 {
		t.Fatalf("devices = %+v, want empty after forget", p.Devices)
	}
	fresh := Open(filepath.Join(t.TempDir(), "prefs.json")).Prefs()
	if d := fresh.DeviceDisplay("x"); d.Brightness != -1 || d.ScreenOff != -1 || d.Rotation != -1 {
		t.Fatalf("fresh display = %+v", d)
	}
}

func TestRoundTripKeepsDevices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	s := Open(path)
	if err := s.Update(func(p *Prefs) {
		p.Devices = []Device{
			{ID: "dev-1", Name: "Anker Prime", CustomName: "书房"},
			{ID: "dev-2", Name: "Anker Prime"},
		}
		p.PortTimers = map[string]bool{"dev-1/C3": true}
		p.Displays = map[string]Display{"dev-2": {Brightness: 80}}
	}); err != nil {
		t.Fatal(err)
	}
	p := Open(path).Prefs()
	if len(p.Devices) != 2 || p.Devices[1].ID != "dev-2" {
		t.Fatalf("devices = %+v", p.Devices)
	}
	if !p.PortTimers["dev-1/C3"] {
		t.Fatalf("portTimers = %+v", p.PortTimers)
	}
	if p.DeviceDisplay("dev-2").Brightness != 80 {
		t.Fatalf("display = %+v", p.DeviceDisplay("dev-2"))
	}
	if _, ok := p.Device("dev-1"); !ok {
		t.Fatal("Device(dev-1) missing")
	}
}

func TestUSBCalibrationPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	s := Open(path)
	if err := s.Update(func(p *Prefs) {
		p.USBCalibration = map[string]string{
			"usb3:2.4.2.3": "usb-a-back-1",
			"usb2:1.4.2.2": "",
		}
	}); err != nil {
		t.Fatal(err)
	}
	got := Open(path).Prefs().USBCalibration
	if got["usb3:2.4.2.3"] != "usb-a-back-1" {
		t.Fatalf("usbCalibration = %+v", got)
	}
	if v, ok := got["usb2:1.4.2.2"]; !ok || v != "" {
		t.Fatalf("空覆盖应原样保留: %q %v", v, ok)
	}
}
