package dock

import (
	"os"
	"strings"
	"testing"
)

// usbFixture is a trimmed dump of ioreg -r -c IOUSBHostDevice from a Mac
// with the A83B5 dock attached: the tunneled USB2 tree (VIA hubs, a
// mouse, the Anker billboard composite), the dock's Thunderbolt
// composites, the Intel USB3 hub with the tunneled USB3 tree (VIA hubs,
// a storage drive with its SCSI LUNs, the dock's 2.5G NIC) and a
// standalone keyboard on its own subtree.

func loadUSBFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/usb_ioreg.txt")
	if err != nil {
		t.Fatalf("读取夹具: %v", err)
	}
	return b
}

func TestParseUSBFindsDockAccessories(t *testing.T) {
	devices, nics := parseUSB(loadUSBFixture(t), true)
	want := []USBDevice{
		{Name: "G502 HERO Gaming Mouse", Speed: "USB 2.0", VID: 1133, HubPath: "usb2:1.4.2.1"},
		{Name: "USB Storage", Speed: "USB 3.x", VID: 1507,
			CardLUNsKnown: true, HubPath: "usb3:2.4.2.3"},
	}
	if len(devices) != len(want) {
		t.Fatalf("USB 设备 = %+v, want %+v", devices, want)
	}
	for i, d := range want {
		if devices[i] != d {
			t.Fatalf("USB 设备[%d] = %+v, want %+v", i, devices[i], d)
		}
	}
	if len(nics) != 1 || nics[0].displayName() != "USB 10_100_1G_2_5G LAN" {
		t.Fatalf("网卡 = %+v, want USB 10_100_1G_2_5G LAN", nics)
	}
}

func TestParseUSBMetadata(t *testing.T) {
	dump := `+-o Anker Prime Docking Station@00145000  <class IOUSBHostDevice, id 0x1, registered, matched, active, busy 0 (1 ms), retain 5>
  |   "USB Product Name" = "Anker Prime Docking Station"
  |   "USB Vendor Name" = "Anker"
  |   "idVendor" = 10522
  |   "idProduct" = 33717
  +-o Portable SSD@00110000  <class IOUSBHostDevice, id 0x2, registered, matched, active, busy 0 (1 ms), retain 5>
      "USB Product Name" = "Portable SSD"
      "USB Vendor Name" = "Example Storage"
      "USB Serial Number" = "SSD-0042"
      "UsbLinkSpeed" = 10000000000
      "idVendor" = 4660
      "idProduct" = 22136
`
	devices, _ := parseUSB([]byte(dump), true)
	if len(devices) != 1 {
		t.Fatalf("USB 设备 = %+v", devices)
	}
	got := devices[0]
	want := USBDevice{
		Name: "Portable SSD", Vendor: "Example Storage", Serial: "SSD-0042",
		Speed: "USB 2.0", LinkSpeed: "10 Gb/s", VID: 4660, PID: 22136,
		HubPath: "usb2:1.1",
	}
	if got != want {
		t.Fatalf("元数据 = %+v, want %+v", got, want)
	}
}

func TestParseUSBMediaPresence(t *testing.T) {
	dump := `+-o Anker Prime Docking Station@00145000  <class IOUSBHostDevice, id 0x1, registered, matched, active, busy 0 (1 ms), retain 5>
  |   "USB Product Name" = "Anker Prime Docking Station"
  |   "USB Vendor Name" = "Anker"
  |   "idVendor" = 10522
  +-o USB Storage@00142300  <class IOUSBHostDevice, id 0x2, registered, matched, active, busy 0 (1 ms), retain 5>
    |   "USB Product Name" = "USB Storage"
    |   "idVendor" = 1507
    +-o IOUSBMassStorageInterfaceNub  <class IOUSBMassStorageInterfaceNub, id 0x3, registered, matched, active, busy 0 (1 ms), retain 5>
      +-o IOUSBMassStorageDriverNub  <class IOUSBMassStorageDriverNub, id 0x4, registered, matched, active, busy 0 (1 ms), retain 5>
        +-o IOSCSILogicalUnitNub@0  <class IOSCSILogicalUnitNub, id 0x5, registered, matched, active, busy 0 (1 ms), retain 5>
          +-o IOMedia  <class IOMedia, id 0x6, registered, matched, active, busy 0 (1 ms), retain 5>
`
	devices, _ := parseUSB([]byte(dump), true)
	if len(devices) != 1 || !devices[0].Media {
		t.Fatalf("有介质时 USB Storage.Media 应为 true: %+v", devices)
	}
	if !devices[0].CardLUNsKnown || !devices[0].CardLUNMedia[0] {
		t.Fatalf("读卡器应上报 LUN 0 的介质: %+v", devices[0])
	}

	devices, _ = parseUSB(loadUSBFixture(t), true)
	for _, d := range devices {
		if d.Name == "USB Storage" && d.Media {
			t.Fatal("只有读卡器控制器、没有 IOMedia 时不应视为有存储卡")
		}
	}
}

func TestParseUSBCardReaderSeparatesTwoLUNs(t *testing.T) {
	dump := `+-o Anker Prime Docking Station@00145000  <class IOUSBHostDevice, id 0x1, registered, matched, active, busy 0 (1 ms), retain 5>
  |   "USB Product Name" = "Anker Prime Docking Station"
  |   "USB Vendor Name" = "Anker"
  |   "idVendor" = 10522
  +-o USB Storage@00242300  <class IOUSBHostDevice, id 0x2, registered, matched, active, busy 0 (1 ms), retain 5>
    |   "USB Product Name" = "USB Storage"
    |   "idVendor" = 1507
    +-o IOUSBMassStorageInterfaceNub  <class IOUSBMassStorageInterfaceNub, id 0x3, registered, matched, active, busy 0 (1 ms), retain 5>
      +-o IOUSBMassStorageDriverNub  <class IOUSBMassStorageDriverNub, id 0x4, registered, matched, active, busy 0 (1 ms), retain 5>
        +-o IOUSBMassStorageDriver  <class IOUSBMassStorageDriver, id 0x5, registered, matched, active, busy 0 (1 ms), retain 5>
          +-o IOSCSILogicalUnitNub@0  <class IOSCSILogicalUnitNub, id 0x6, registered, matched, active, busy 0 (1 ms), retain 5>
          |   "SCSI Logical Unit Number" = 0
          +-o IOSCSILogicalUnitNub@1  <class IOSCSILogicalUnitNub, id 0x7, registered, matched, active, busy 0 (1 ms), retain 5>
              |   "SCSI Logical Unit Number" = 1
              +-o Generic MassStorageClass Media  <class IOMedia, id 0x8, registered, matched, active, busy 0 (1 ms), retain 5>
                  "Size" = 249309429760
`
	devices, _ := parseUSB([]byte(dump), true)
	if len(devices) != 1 {
		t.Fatalf("USB 设备 = %+v", devices)
	}
	got := devices[0]
	if !got.CardLUNsKnown || got.CardLUNMedia[0] || !got.CardLUNMedia[1] {
		t.Fatalf("LUN 介质 = %+v, want SD 空、microSD 有卡", got)
	}
	if got.CardLUNSize[1] != 249309429760 {
		t.Fatalf("microSD 容量 = %d", got.CardLUNSize[1])
	}
}

func TestParseUSBKeepsOtherAnkerAccessories(t *testing.T) {
	dump := `+-o Anker Prime Docking Station@00145000  <class IOUSBHostDevice, id 0x1, registered, matched, active, busy 0 (1 ms), retain 5>
  |   "USB Product Name" = "Anker Prime Docking Station"
  |   "idVendor" = 10522
  +-o Anker Mouse@00110000  <class IOUSBHostDevice, id 0x2, registered, matched, active, busy 0 (1 ms), retain 5>
      "USB Product Name" = "Anker Mouse"
      "idVendor" = 10522
`
	devices, _ := parseUSB([]byte(dump), true)
	if len(devices) != 1 || devices[0].Name != "Anker Mouse" {
		t.Fatalf("安克外设不应被扩展坞自身过滤掉: %+v", devices)
	}
}

func TestLocPath(t *testing.T) {
	for loc, want := range map[string]string{
		"00142100": "1.4.2.1", // 鼠标：根口1 → VIA①口4 → VIA②口2 → 口1
		"00242300": "2.4.2.3", // U盘
		"00242400": "2.4.2.4", // 内置网卡
		"00150000": "1.5",     // 雷电控制器复合设备，深处的空层要丢掉
		"00110000": "1.1",
		"00000000": "", // 无效
		"zz":       "", // 非十六进制
	} {
		if got := locPath(loc); got != want {
			t.Fatalf("locPath(%q) = %q, want %q", loc, got, want)
		}
	}
}

func TestHubPathFollowsBus(t *testing.T) {
	roots := parseUSBTree(loadUSBFixture(t))
	var mouse, storage *usbNode
	var walk func(n *usbNode)
	walk = func(n *usbNode) {
		switch {
		case strings.HasPrefix(n.name, "G502"):
			mouse = n
		case strings.HasPrefix(n.name, "USB Storage"):
			storage = n
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	if mouse == nil || storage == nil {
		t.Fatal("夹具里找不到鼠标或 U盘")
	}
	if got := hubPath(mouse); got != "usb2:1.4.2.1" {
		t.Fatalf("鼠标 hubPath = %q, want usb2:1.4.2.1", got)
	}
	if got := hubPath(storage); got != "usb3:2.4.2.3" {
		t.Fatalf("U盘 hubPath = %q, want usb3:2.4.2.3", got)
	}
}

func TestParseUSBExcludesForeignTreesWithoutDock(t *testing.T) {
	// 没有雷电扩展坞时，独立 VIA 集线器树不应归给扩展坞；而 USB3 树挂
	// 在 Intel 集线器（0x8087）下，始终归属扩展坞。
	viaOnly := `+-o USB3.1 Hub@00400000  <class IOUSBHostDevice, id 0x1, registered, matched, active, busy 0 (1 ms), retain 5>
  |   "USB Product Name" = "USB3.1 Hub"
  |   "idVendor" = 8457
  | +-o AppleUSB30Hub@00400000  <class AppleUSB30Hub, id 0x2, registered, matched, active, busy 0 (1 ms), retain 5>
  | | +-o AppleUSB30HubPort@00410000  <class AppleUSB30HubPort, id 0x3, registered, matched, active, busy 0 (1 ms), retain 5>
  | | | +-o USB Drive@00411000  <class IOUSBHostDevice, id 0x4, registered, matched, active, busy 0 (1 ms), retain 5>
  | | |   "USB Product Name" = "USB Drive"
  | | |   "idVendor" = 9999
`
	devices, _ := parseUSB([]byte(viaOnly), false)
	if len(devices) != 0 {
		t.Fatalf("未接扩展坞时独立 VIA 树不应归属: %+v", devices)
	}
	devices, _ = parseUSB([]byte(viaOnly), true)
	if len(devices) != 1 || devices[0].Name != "USB Drive" {
		t.Fatalf("接扩展坞时 VIA 树应归属: %+v", devices)
	}
	devices, nics := parseUSB(loadUSBFixture(t), false)
	found := false
	for _, d := range devices {
		if d.Name == "USB Storage" {
			found = true
		}
	}
	if !found || len(nics) != 1 {
		t.Fatalf("Intel 集线器树应始终归属扩展坞: %+v / %+v", devices, nics)
	}
}

func TestParseUSBTreeLinksParents(t *testing.T) {
	roots := parseUSBTree(loadUSBFixture(t))
	if len(roots) != 3 {
		t.Fatalf("根节点数 = %d, want 3", len(roots))
	}
	var mouse *usbNode
	var walk func(n *usbNode)
	walk = func(n *usbNode) {
		if strings.HasPrefix(n.name, "G502") {
			mouse = n
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	if mouse == nil {
		t.Fatal("没找到 G502 鼠标节点")
	}
	chain := 0
	for p := mouse.parent; p != nil; p = p.parent {
		chain++
	}
	if chain != 9 {
		t.Fatalf("鼠标祖先层数 = %d, want 9", chain)
	}
}

const displaysJSON = `{
 "SPDisplaysDataType": [
  {"_name": "Apple M3 Max", "spdisplays_ndrvs": [
    {"_name": "Color LCD", "spdisplays_connection_type": "spdisplays_internal",
     "_spdisplays_resolution": "1728 x 1117 @ 120.00Hz"},
    {"_name": "M140F2", "_spdisplays_resolution": "1920 x 1200 @ 60.00Hz"}
  ]}
 ]
}`

func TestParseDisplaysSkipsInternal(t *testing.T) {
	d := parseDisplays([]byte(displaysJSON))
	if len(d) != 1 {
		t.Fatalf("显示器数 = %d, want 1（跳过内屏）", len(d))
	}
	if d[0].Name != "M140F2" || d[0].Resolution != "1920 × 1200 · 60 Hz" {
		t.Fatalf("显示器 = %+v", d[0])
	}
	if d := parseDisplays([]byte("not json")); d != nil {
		t.Fatalf("坏数据应返回 nil, got %+v", d)
	}
}

const lanPortsFixture = `Hardware Port: Wi-Fi
Device: en0

Hardware Port: Ethernet Adapter (en4)
Device: en4

Hardware Port: USB 10/100/1G/2.5G LAN
Device: en8

Hardware Port: bridge0
Device: bridge0
`

func TestMatchHardwarePort(t *testing.T) {
	dev, port := matchHardwarePort([]byte(lanPortsFixture), "USB 10_100_1G_2_5G LAN")
	if dev != "en8" || port != "USB 10/100/1G/2.5G LAN" {
		t.Fatalf("dev/port = %q / %q, want en8 / USB 10/100/1G/2.5G LAN", dev, port)
	}
	if dev, _ := matchHardwarePort([]byte(lanPortsFixture), "Unknown Adapter"); dev != "" {
		t.Fatalf("未知网卡不应匹配, got %q", dev)
	}
}

func TestParseVideoLinksReportsHardwareChannels(t *testing.T) {
	dump := []byte(`+-o IOThunderboltPort@7  <class IOThunderboltPort, id 0x1, registered, matched, active, busy 0 (0 ms), retain 6>
  |   "Description" = "Thunderbolt Native Host Interface Adapter"
  +-o IOThunderboltPort@5  <class IOThunderboltPort, id 0x2, registered, matched, active, busy 0 (0 ms), retain 6>
    |   "Description" = "DP or HDMI Adapter"
    |   "Port Number" = 5
    +-o AppleThunderboltDPOutAdapterOS2  <class AppleThunderboltDPOutAdapterOS2, id 0x3, registered, matched, active, busy 0 (0 ms), retain 6>
          "DP State" = 2
+-o IOThunderboltPort@7  <class IOThunderboltPort, id 0x4, registered, matched, active, busy 0 (0 ms), retain 6>
  |   "Description" = "Thunderbolt Native Host Interface Adapter"
  +-o IOThunderboltPort@1  <class IOThunderboltPort, id 0x5, registered, matched, active, busy 0 (0 ms), retain 6>
    |   "Device Vendor Name" = "Anker"
    |   "Device Model Name" = "Prime Docking Station (14-in-1, 8K, Thunderbolt 5)"
	    |   "UID" = 9261569666228958208
    +-o IOThunderboltPort@B  <class IOThunderboltPort, id 0x6, registered, matched, active, busy 0 (0 ms), retain 6>
    |   "Description" = "DP or HDMI Adapter"
    |   "Port Number" = 11
    | +-o AppleThunderboltDPOutAdapterOS2  <class AppleThunderboltDPOutAdapterOS2, id 0x7, registered, matched, active, busy 0 (0 ms), retain 6>
    |     "DP State" = 2
    +-o IOThunderboltPort@C  <class IOThunderboltPort, id 0x8, registered, matched, active, busy 0 (0 ms), retain 6>
    |   "Description" = "DP or HDMI Adapter"
    |   "Port Number" = 12
    | +-o AppleThunderboltDPOutAdapterOS2  <class AppleThunderboltDPOutAdapterOS2, id 0x9, registered, matched, active, busy 0 (0 ms), retain 6>
    |     "DP State" = 0
    +-o IOThunderboltPort@13  <class IOThunderboltPort, id 0xa, registered, matched, active, busy 0 (0 ms), retain 6>
    |   "Description" = "DP or HDMI Adapter"
    |   "Port Number" = 19
    | +-o AppleThunderboltDPOutAdapterOS2  <class AppleThunderboltDPOutAdapterOS2, id 0xb, registered, matched, active, busy 0 (0 ms), retain 6>
    |     "DP State" = 0
`)
	got := parseVideoLinks(dump)
	want := []VideoLink{
		{Port: 11, Active: true},
		{Port: 12},
		{Port: 19},
	}
	if len(got) != len(want) {
		t.Fatalf("视频链路 = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("视频链路[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := parseVideoLinks([]byte("not ioreg")); len(got) != 0 {
		t.Fatalf("无雷电端口数据时不应猜测输出口: %+v", got)
	}

	byUID := parseVideoLinksByUID(dump, []Info{
		{UID: "0x8087B48AA21C3400"},
		{UID: "0x1111111111111111"},
	})
	if got := byUID["0x8087B48AA21C3400"]; len(got) != 3 || !got[0].Active {
		t.Fatalf("按 UID 解析视频链路 = %+v", got)
	}
	if got := byUID["0x1111111111111111"]; len(got) != 0 {
		t.Fatalf("视频链路泄漏到了另一台扩展坞: %+v", got)
	}
}

func TestParseIfconfigAndSpeed(t *testing.T) {
	active := []byte("en8: flags=...\n\tmedia: 2.5GbaseT <full-duplex>\n\tstatus: active\n")
	status, media := parseIfconfig(active)
	if status != "active" || media != "2.5GbaseT" {
		t.Fatalf("status/media = %q / %q", status, media)
	}
	if got := linkSpeed(media); got != "2.5 Gb/s" {
		t.Fatalf("速率 = %q, want 2.5 Gb/s", got)
	}
	idle := []byte("en8: flags=...\n\tmedia: autoselect (none)\n\tstatus: inactive\n")
	if status, _ := parseIfconfig(idle); status == "active" {
		t.Fatal("inactive 不应识别为 active")
	}
	for m, want := range map[string]string{
		"10GbaseT": "10 Gb/s", "5GbaseT": "5 Gb/s", "1000baseT": "1 Gb/s",
		"100baseTX": "100 Mb/s", "10baseT/UTP": "10 Mb/s",
	} {
		if got := linkSpeed(m); got != want {
			t.Fatalf("linkSpeed(%q) = %q, want %q", m, got, want)
		}
	}
}
