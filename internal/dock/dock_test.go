package dock

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

const tbJSON = `{
 "SPThunderboltDataType": [
  {
   "_name": "thunderboltusb4_bus_2",
   "device_name_key": "MacBook Pro",
   "receptacle_1_tag": {
    "current_speed_key": "Up to 40 Gb/s",
    "link_status_key": "0x100",
    "receptacle_id_key": "3",
    "receptacle_status_key": "receptacle_no_devices_connected"
   },
   "route_string_key": "0",
   "switch_uid_key": "0x05ACE8E4D616EE02",
   "vendor_name_key": "Apple Inc."
  },
  {
   "_items": [
    {
     "_name": "Prime Docking Station (14-in-1, 8K, Thunderbolt 5)",
     "device_id_key": "0x83B5",
     "device_name_key": "Prime Docking Station (14-in-1, 8K, Thunderbolt 5)",
     "device_revision_key": "0x1",
     "mode_key": "usb_four",
     "receptacle_2_tag": {
      "current_speed_key": "Up to 40 Gb/s",
      "link_status_key": "0x7",
      "micro_version_key": "1.9.0",
      "receptacle_status_key": "receptacle_no_devices_connected"
     },
     "receptacle_3_tag": {
      "current_speed_key": "Up to 40 Gb/s",
      "link_status_key": "0x7",
      "micro_version_key": "1.9.0",
      "receptacle_status_key": "receptacle_no_devices_connected"
     },
     "receptacle_4_tag": {
      "current_speed_key": "Up to 40 Gb/s",
      "link_status_key": "0x7",
      "micro_version_key": "1.9.0",
      "receptacle_status_key": "receptacle_no_devices_connected"
     },
     "receptacle_upstream_ambiguous_tag": {
      "current_speed_key": "40 Gb/s",
      "link_status_key": "0x2",
      "micro_version_key": "1.9.0",
      "receptacle_status_key": "receptacle_connected"
     },
     "route_string_key": "1",
     "switch_uid_key": "0x8087B48AA21C3400",
     "switch_version_key": "62.1",
     "vendor_id_key": "0x291A",
     "vendor_name_key": "Anker"
    }
   ],
   "_name": "thunderboltusb4_bus_0",
   "device_name_key": "MacBook Pro",
   "receptacle_1_tag": {
    "current_speed_key": "40 Gb/s",
    "link_status_key": "0x2",
    "micro_version_key": "0.0.0",
    "receptacle_id_key": "1",
    "receptacle_status_key": "receptacle_connected"
   },
   "route_string_key": "0",
   "switch_uid_key": "0x05ACE8E4D616EE00",
   "vendor_name_key": "Apple Inc."
  }
 ]
}`

const powerJSON = `{
 "SPPowerDataType": [
  {"_name": "spbattery_information"},
  {"_name": "sppower_ac_charger_information",
   "sppower_ac_charger_family": "0xe000400a",
   "sppower_ac_charger_ID": "0x0000",
   "sppower_ac_charger_watts": "140",
   "sppower_battery_charger_connected": "TRUE",
   "sppower_battery_is_charging": "FALSE"}
 ]
}`

func TestParseThunderboltKeepsAnkerDocks(t *testing.T) {
	docks := parseThunderbolt([]byte(tbJSON))
	if len(docks) != 1 {
		t.Fatalf("解析出 %d 台设备, want 1（只保留安克）", len(docks))
	}
	d := docks[0]
	if d.UID != "0x8087B48AA21C3400" || d.Name != "Prime Docking Station (14-in-1, 8K, Thunderbolt 5)" {
		t.Fatalf("UID/名称 = %q / %q", d.UID, d.Name)
	}
	if d.Vendor != "Anker" || d.Mode != "USB4" || d.Firmware != "62.1" {
		t.Fatalf("厂商/模式/固件 = %q / %q / %q", d.Vendor, d.Mode, d.Firmware)
	}
	if d.DeviceID != "0x83B5" || d.VendorID != "0x291A" || d.Route != "1" {
		t.Fatalf("设备/厂商 ID、路由 = %q / %q / %q", d.DeviceID, d.VendorID, d.Route)
	}
	if len(d.Ports) != 4 {
		t.Fatalf("端口数 = %d, want 4", len(d.Ports))
	}
	if !d.Ports[0].Upstream || d.Ports[0].Status != "已连接" || d.Ports[0].Speed != "40 Gb/s" {
		t.Fatalf("上行端口 = %+v, want 已连接 40 Gb/s", d.Ports[0])
	}
	for _, p := range d.Ports[1:] {
		if p.Upstream || p.Status != "空闲" || p.Micro != "1.9.0" {
			t.Fatalf("下行端口 = %+v, want 空闲 1.9.0", p)
		}
	}
	if got := d.UpstreamSpeed(); got != "40 Gb/s" {
		t.Fatalf("上行速率 = %q, want 40 Gb/s", got)
	}
}

func TestParseThunderboltIgnoresBadData(t *testing.T) {
	if docks := parseThunderbolt([]byte("not json")); docks != nil {
		t.Fatalf("坏数据应返回 nil, got %+v", docks)
	}
}

func TestParsePower(t *testing.T) {
	watts, charging := parsePower([]byte(powerJSON))
	if watts != 140 || charging {
		t.Fatalf("供电 = %d W, charging = %v, want 140 W 未充电", watts, charging)
	}
	if w, _ := parsePower([]byte(`{"SPPowerDataType":[{"_name":"spbattery_information"}]}`)); w != 0 {
		t.Fatalf("无充电器时瓦数 = %d, want 0", w)
	}
	battery := []byte(`{"SPPowerDataType":[{"_name":"sppower_ac_charger_information","sppower_ac_charger_watts":"96","sppower_battery_charger_connected":"FALSE","sppower_battery_is_charging":"TRUE"}]}`)
	if w, c := parsePower(battery); w != 0 || c {
		t.Fatalf("未接充电器时 = %d W %v, want 0 W false", w, c)
	}
}

func TestReadMergesPowerIntoDocks(t *testing.T) {
	docks := Read()
	if len(docks) == 0 {
		t.Skip("当前没有接入扩展坞")
	}
	for _, d := range docks {
		if d.Watts <= 0 {
			t.Skipf("macOS 当前没有报告 %q 的充电器瓦数", d.Name)
		}
	}
}

func TestParseHardware(t *testing.T) {
	data := []byte(`{"SPHardwareDataType":[{"_name":"hardware_overview","machine_name":"MacBook Pro","machine_model":"Mac16,6","chip_type":"Apple M4 Max"}]}`)
	if got := parseHardware(data); got != "MacBook Pro · Apple M4 Max" {
		t.Fatalf("机型 = %q, want MacBook Pro · Apple M4 Max", got)
	}
	if got := parseHardware([]byte(`{"SPHardwareDataType":[]}`)); got != "" {
		t.Fatalf("空数据机型 = %q, want 空", got)
	}
}

// TestReadProbesDockDetailsConcurrently requires one independent query per detail source.
func TestReadProbesDockDetailsConcurrently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		started := make(chan struct{}, 4)
		release := make(chan struct{})
		p := probe(func(ctx context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "SPThunderboltDataType" {
				return []byte(tbJSON), nil
			}
			started <- struct{}{}
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if args[0] == "SPPowerDataType" {
				return []byte(powerJSON), nil
			}
			return nil, errors.New("detail unavailable")
		})
		result := make(chan []Info, 1)
		go func() {
			docks, err := p.read(ctx)
			if err != nil {
				t.Error(err)
			}
			result <- docks
		}()
		synctest.Wait()
		if got := len(started); got != cap(started) {
			t.Errorf("started %d dock detail probes, want %d", got, cap(started))
		}
		close(release)
		if docks := <-result; len(docks) != 1 || docks[0].Watts != 140 {
			t.Fatalf("unexpected merged snapshot: %+v", docks)
		}
	})
}

// TestControllerCancelsPollAndRestarts checks the polling lifecycle without hardware.
func TestControllerCancelsPollAndRestarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New()
		c.interval = time.Hour
		probing := make(chan struct{})
		c.probe = func(ctx context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "SPHardwareDataType" {
				close(probing)
				<-ctx.Done()
				return nil, ctx.Err()
			}
			t.Error("started a dock probe after cancellation")
			return nil, nil
		}

		c.Start()
		<-probing
		c.Stop()

		c.probe = func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "SPThunderboltDataType" {
				return []byte(tbJSON), nil
			}
			return nil, errors.New("detail unavailable")
		}
		c.Start()
		defer c.Stop()
		<-c.Ready()
		docks := c.Snapshot()
		if len(docks) != 1 || len(docks[0].Ports) == 0 {
			t.Fatalf("unexpected dock snapshot after restart: %+v", docks)
		}
		docks[0].Ports[0].Speed = "changed by caller"
		if got := c.Snapshot()[0].Ports[0].Speed; got == "changed by caller" {
			t.Fatal("snapshot exposes controller-owned port data")
		}
	})
}
