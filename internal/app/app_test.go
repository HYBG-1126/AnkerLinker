package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/dock"
	"ankerlinker/internal/store"
)

type powerCall struct {
	index int
	on    bool
}

type fakeDevice struct {
	snap         anker.Snapshot
	onChange     func()
	scans        int
	connects     int
	forgets      int
	power        []powerCall
	settings     []string
	coverUploads int
}

func (f *fakeDevice) Snapshot() anker.Snapshot { return f.snap }
func (f *fakeDevice) SetOnChange(fn func())    { f.onChange = fn }
func (f *fakeDevice) Start()                   {}
func (f *fakeDevice) Stop()                    {}
func (f *fakeDevice) ScanNow()                 { f.scans++ }
func (f *fakeDevice) ConnectDevice(id string)  { f.connects++ }
func (f *fakeDevice) ConnectToNearby(id string) {
	f.connects++
}
func (f *fakeDevice) DisconnectDevice(id string)                   {}
func (f *fakeDevice) ForgetDevice(id string)                       { f.forgets++ }
func (f *fakeDevice) SetCustomName(id string, name string)         {}
func (f *fakeDevice) SetPortTimerOn(id string, index int, on bool) {}
func (f *fakeDevice) SetChargingMode(id string, mode int) bool     { return true }
func (f *fakeDevice) UploadCover(id string, data []byte) bool      { f.coverUploads++; return true }
func (f *fakeDevice) CancelCover(id string)                        {}
func (f *fakeDevice) SetPortTimer(id string, index, seconds int) bool {
	return true
}
func (f *fakeDevice) SetPortPower(id string, index int, on bool) bool {
	f.power = append(f.power, powerCall{index, on})
	return true
}
func (f *fakeDevice) SetSetting(id string, kind string, value int) bool {
	f.settings = append(f.settings, kind)
	return true
}

func optFloat(v float64) anker.OptFloat {
	return anker.OptFloat{Set: true, Value: &v}
}

type fakeDocks struct {
	snap     []dock.Info
	host     string
	onChange func()
	starts   int
	stops    int
}

func (f *fakeDocks) Snapshot() []dock.Info { return f.snap }
func (f *fakeDocks) SetOnChange(fn func()) { f.onChange = fn }
func (f *fakeDocks) Start()                { f.starts++ }
func (f *fakeDocks) Stop()                 { f.stops++ }
func (f *fakeDocks) HostModel() string     { return f.host }
func (f *fakeDocks) Ready() <-chan struct{} {
	ready := make(chan struct{})
	close(ready)
	return ready
}

func optString(v string) anker.OptString {
	return anker.OptString{Set: true, Value: &v}
}

func connectedSnap() anker.Snapshot {
	return anker.Snapshot{
		Devices: []anker.DeviceSnapshot{{
			ID: "dev-1", Name: "Anker Prime", DisplayName: "Anker Prime",
			State: "ready", StatusText: "安克会话已建立，正在读取实时数据",
			Linked: true, SessionReady: true, HasDevice: true,
			Serial: "SN123456", Firmware: "1.2.3", MAC: "AA:BB:CC:DD:EE:FF", Model: "A2687",
			Ports: [anker.PortCount]anker.PortView{
				{Index: 0, ID: "C1", OutputOn: true, Plugged: true,
					Power: optFloat(65.4), Voltage: optFloat(20), Current: optFloat(3.25),
					Cable: optString("USB-C"), Charging: optString("PD 3.1"), TimerOn: true},
				{Index: 1, ID: "C2", OutputOn: true, Plugged: true,
					Power: optFloat(72.6), Voltage: optFloat(20), Current: optFloat(3.6)},
				{Index: 2, ID: "C3", OutputOn: false},
			},
			TotalPower:   optFloat(138),
			History:      []float64{120, 130, 138},
			PortHistory:  [anker.PortCount][]float64{{60, 65}, {70, 72}, {}},
			ChargingMode: 0, HasTelemetry: true,
		}},
		Logs: []string{"已连接充电器", "写入失败：notify 超时"},
	}
}

func offlineSnap() anker.Snapshot {
	return anker.Snapshot{
		Scanning: true, State: "ok",
		Nearby: []anker.NearbyDevice{
			{ID: "id-1", Name: "Anker Prime 160W", AdvertisedName: "A2687", RSSI: -52},
		},
	}
}

func TestChargerStageModel(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	if err := a.st.Update(func(p *store.Prefs) {
		p.WukongEditions = map[string]bool{"base": false, "wukong": true}
	}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		ds   anker.DeviceSnapshot
		want string
	}{
		{name: "base model", ds: anker.DeviceSnapshot{Model: "A2687"}, want: "a2687"},
		{name: "wukong code", ds: anker.DeviceSnapshot{ProductCode: "A2687-WUKONG"}, want: "a2687-wukong"},
		{name: "black myth name", ds: anker.DeviceSnapshot{DeviceName: "Anker Prime BlackMyth Edition"}, want: "a2687-wukong"},
		{name: "manual base override", ds: anker.DeviceSnapshot{ID: "base", ProductCode: "A2687-WUKONG"}, want: "a2687"},
		{name: "manual wukong override", ds: anker.DeviceSnapshot{ID: "wukong"}, want: "a2687-wukong"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := a.chargerStageModel(tt.ds); got != tt.want {
				t.Fatalf("chargerStageModel(%+v) = %q, want %q", tt.ds, got, tt.want)
			}
		})
	}
}

func newTestApp(t *testing.T, snap anker.Snapshot) (*App, *fakeDevice) {
	t.Helper()
	st := store.Open(filepath.Join(t.TempDir(), "prefs.json"))
	f := &fakeDevice{snap: snap}
	a := New(f, &fakeDocks{}, st)
	a.loadAssets()
	a.snap = snap
	if len(snap.Devices) > 0 {
		a.selID = snap.Devices[0].ID
	}
	return a, f
}

func dockSnap() []dock.Info {
	return []dock.Info{{
		UID: "tb-1", Name: "Prime Docking Station (14-in-1, 8K, Thunderbolt 5)",
		Vendor: "Anker", Mode: "USB4", DeviceID: "0x83B5", VendorID: "0x291A",
		Firmware: "62.1", Route: "1", Watts: 140,
		Ports: []dock.Port{
			{Upstream: true, Status: "已连接", Speed: "40 Gb/s", Micro: "1.9.0"},
			{Index: 2, Status: "空闲", Speed: "Up to 40 Gb/s", Micro: "1.9.0"},
			{Index: 3, Status: "空闲", Speed: "Up to 40 Gb/s", Micro: "1.9.0"},
			{Index: 4, Status: "空闲", Speed: "Up to 40 Gb/s", Micro: "1.9.0"},
		},
		USB: []dock.USBDevice{
			{Name: "G502 HERO Gaming Mouse", Vendor: "Logitech", Serial: "0B74325B3532",
				Speed: "USB 2.0", LinkSpeed: "12 Mb/s", VID: 0x046d, PID: 0xc08b,
				HubPath: "usb2:1.4.3"},
			{Name: "Portable SSD", Vendor: "Samsung", Speed: "USB 3.x", LinkSpeed: "10 Gb/s",
				VID: 0x04e8, PID: 0x61f5, HubPath: "usb3:2.4.2.1"},
			{Name: "USB-C Webcam", Vendor: "Logitech", Speed: "USB 3.x", LinkSpeed: "5 Gb/s",
				VID: 0x046d, PID: 0x0892, HubPath: "usb2:1.4.1"},
			{Name: "USB Storage", Vendor: "Generic", Speed: "USB 3.x", LinkSpeed: "5 Gb/s",
				VID: 0x05e3, PID: 0x0764, Media: true, HubPath: "usb3:2.4.2.3"},
		},
		Displays: []dock.Display{{Name: "M140F2", Resolution: "1920 × 1200 · 60 Hz"}},
		Ethernet: dock.Ethernet{
			Name: "USB 10/100/1G/2.5G LAN", Vendor: "Realtek",
			VID: 0x0bda, PID: 0x8153, HardwarePath: "4.5", Link: "未连接",
		},
		VideoLinks: []dock.VideoLink{
			{Port: 11},
			{Port: 12},
			{Port: 19, Active: true},
		},
	}}
}

func TestEveryPageFrames(t *testing.T) {
	for _, tc := range []struct {
		name string
		snap anker.Snapshot
	}{
		{"connected", connectedSnap()},
		{"offline", offlineSnap()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := newTestApp(t, tc.snap)
			tt := ui.NewTester(a.view, 380, 660)
			a.page = pageDevices
			for _, tab := range []int{0, 1} {
				a.tab = tab
				tt.Frame()
			}
			a.tab = 0
			for _, p := range []pageID{pageDevice, pageRealtime, pageSettings, pageProtocols, pageScreensaver, pageLogs, pageDock} {
				a.page = p
				tt.Frame()
			}
			if tt.FramePending() {
				t.Fatal("view never settled")
			}
		})
	}
}

func TestEveryModalFrames(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	tt := ui.NewTester(a.view, 380, 660)
	cases := []struct {
		page pageID
		tab  int
		flag *bool
	}{
		{pageDevices, 0, &a.addOpen},
		{pageDevices, 1, &a.aboutOpen},
		{pageDevice, 0, &a.modeOpen},
		{pageDevice, 0, &a.timerOpen},
		{pageSettings, 0, &a.brightOpen},
		{pageSettings, 0, &a.screenOffOpen},
		{pageSettings, 0, &a.rotationOpen},
		{pageSettings, 0, &a.renameOpen},
		{pageSettings, 0, &a.forgetOpen},
	}
	for _, tc := range cases {
		a.page = tc.page
		a.tab = tc.tab
		*tc.flag = true
		tt.Frame()
		*tc.flag = false
		tt.Frame()
	}
	if tt.FramePending() {
		t.Fatal("view never settled")
	}
}

func TestTabBarClicks(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	tt := ui.NewTester(a.view, 380, 660)
	tt.Frame()
	tt.ClickAt(285, 631) // 我的
	tt.Frame()
	if a.tab != 1 {
		t.Fatalf("点击我的后 tab = %d, want 1", a.tab)
	}
	tt.ClickAt(95, 631) // 设备
	tt.Frame()
	if a.tab != 0 {
		t.Fatalf("点击设备后 tab = %d, want 0", a.tab)
	}
}

func TestAddButtonOpensSheet(t *testing.T) {
	a, f := newTestApp(t, offlineSnap())
	tt := ui.NewTester(a.view, 380, 660)
	tt.Frame()
	tt.ClickAt(348, 34) // 标题行的 +
	tt.Frame()
	if !a.addOpen {
		t.Fatal("点击 + 后添加设备弹窗未打开")
	}
	if f.scans == 0 {
		t.Fatal("点击 + 后未触发扫描")
	}
}

func TestDeviceCardOpensDetail(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	tt := ui.NewTester(a.view, 380, 660)
	a.page = pageDevices
	tt.Frame()
	tt.ClickAt(190, 128) // 设备卡片
	tt.Frame()
	if a.page != pageDevice {
		t.Fatalf("点击设备卡片后 page = %d, want %d", a.page, pageDevice)
	}
	if a.selID != "dev-1" {
		t.Fatalf("选中设备 = %q, want dev-1", a.selID)
	}
}

func TestDockCardOpensDockPage(t *testing.T) {
	a, _ := newTestApp(t, offlineSnap())
	f := &fakeDocks{snap: dockSnap()}
	a.docks = f
	a.refresh()
	tt := ui.NewTester(a.view, 380, 660)
	a.page = pageDevices
	tt.Frame()
	// 没有充电器时，外接设备标题行下第一张就是扩展坞卡片。
	tt.ClickAt(190, 120)
	tt.Frame()
	if a.page != pageDock {
		t.Fatalf("点击扩展坞卡片后 page = %d, want %d", a.page, pageDock)
	}
	if a.selID != "tb-1" {
		t.Fatalf("选中设备 = %q, want tb-1", a.selID)
	}

	// 详情页三帧都渲染：连接、端口、供电。
	a.page = pageDock
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("扩展坞详情页未停稳")
	}

	// 扩展坞被拔掉后详情页给出断开状态而不是空白。
	a.docks = &fakeDocks{}
	a.refresh()
	a.page = pageDock
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("断开状态的扩展坞页未停稳")
	}
}

func TestSendIndexSettingRequiresSession(t *testing.T) {
	a, f := newTestApp(t, offlineSnap())
	a.selID = "dev-1"
	view := func(c *ui.Context) {
		a.sendIndexSetting(c, "brightness", 70, func(d *store.Display) { d.Brightness = 70 })
	}
	tt := ui.NewTester(view, 100, 100)
	tt.Frame()
	if got := a.st.Prefs().DeviceDisplay("dev-1").Brightness; got != -1 || len(f.settings) != 0 {
		t.Fatal("未连接时不应下发设置")
	}

	a.snap = connectedSnap()
	tt.Frame()
	if got := a.st.Prefs().DeviceDisplay("dev-1").Brightness; got != 70 {
		t.Fatalf("已连接后保存亮度 = %d, want 70", got)
	}
	if len(f.settings) == 0 || f.settings[0] != "brightness" {
		t.Fatalf("下发设置 = %v, want brightness", f.settings)
	}
}

func TestOverviewDashboard(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
	a.refresh()
	a.selID = "dev-1"
	a.page = pageDevice
	// 默认与最小窗口尺寸下总览都要停稳。
	for _, size := range [][2]int{{1080, 700}, {900, 620}} {
		tt := ui.NewTester(a.desktopView, size[0], size[1])
		tt.Frame()
		if tt.FramePending() {
			t.Fatalf("总览页在 %dx%d 未停稳", size[0], size[1])
		}
	}

	// 点击产品舞台右上角的“设备设置”进入设置页。
	tt := ui.NewTester(a.desktopView, 1080, 700)
	tt.Frame()
	clickSidebarText(t, tt, "设备设置")
	tt.Frame()
	if a.page != pageSettings {
		t.Fatalf("点击设备设置后 page = %d, want %d", a.page, pageSettings)
	}
}

func TestOverviewWukongSwitch(t *testing.T) {
	t.Setenv("ANKER_WUKONG_3D_DEBUG", "")
	a, _ := newTestApp(t, connectedSnap())
	a.page = pageDevice
	tt := ui.NewTester(a.desktopView, 900, 620)
	tt.Frame()
	for _, want := range []string{"a2687-wukong", "a2687"} {
		clickSidebarText(t, tt, "联名")
		if got := a.chargerStageModel(a.cur()); got != want {
			t.Fatalf("点击联名开关后模型为 %q，预期 %q", got, want)
		}
	}
}

func TestDesktopViewFrames(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
	a.refresh()
	tt := ui.NewTester(a.desktopView, 1080, 700)
	for _, p := range []pageID{pageDevices, pageDevice, pageRealtime, pageSettings, pageProtocols, pageScreensaver, pageLogs, pageDock} {
		a.page = p
		tt.Frame()
	}
	if tt.FramePending() {
		t.Fatal("主窗口视图未停稳")
	}

	a2, _ := newTestApp(t, anker.Snapshot{})
	tt2 := ui.NewTester(a2.desktopView, 900, 620)
	tt2.Frame()
	if tt2.FramePending() {
		t.Fatal("空状态主窗口未停稳")
	}
}

func TestThunderboltReceptacles(t *testing.T) {
	ports := []dock.Port{
		{Upstream: true, Index: 1, Status: "已连接", Speed: "40 Gb/s"},
		{Index: 4, Status: "空闲", Speed: "Up to 40 Gb/s"},
		{Index: 2, Status: "已连接", Speed: "40 Gb/s"},
	}
	up, has := tbUpstream(ports)
	if !has || !up.Upstream || up.Status != "已连接" {
		t.Fatalf("上行口 = %v %v, want 已连接", up, has)
	}
	down := tbDownPorts(ports)
	if len(down) != 2 || down[0].Index != 2 || down[1].Index != 4 {
		t.Fatalf("下行口排序 = %+v, want 2→4", down)
	}
	if v, st := receptacleRow(down[0]); st != portInUseUnknown || v != "40 Gb/s" {
		t.Fatalf("下行口 1 = %q %v, want 已使用未识别 · 40 Gb/s", v, st)
	}
	if v, st := receptacleRow(down[1]); st != portIdle || v != "" {
		t.Fatalf("下行口 2 = %q %v, want 空闲", v, st)
	}
	if v, st := receptacleRow(dock.Port{Status: "未知状态"}); st != portUnknown || v != "未知状态" {
		t.Fatalf("未知状态 = %q %v, want 原样显示", v, st)
	}
	if v, st := ethernetRow("已连接 · 2.5 Gb/s"); st != portInUse || v != "2.5 Gb/s" {
		t.Fatalf("网口已连接 = %q %v, want 正在使用 · 2.5 Gb/s", v, st)
	}
	if v, st := ethernetRow("未连接"); st != portNotDetected || v != "网线未连接" {
		t.Fatalf("网口未连接 = %q %v, want 网线未连接 · 未检测到设备", v, st)
	}
	if v, st := ethernetRow("未检测到"); st != portUnknown || v != "未检测到" {
		t.Fatalf("网口未检测到 = %q %v, want 原样显示", v, st)
	}
}

func TestDockDashboard(t *testing.T) {
	a, _ := newTestApp(t, offlineSnap())
	a.docks = &fakeDocks{snap: dockSnap(), host: "Test Mac"}
	a.refresh()
	a.selID = "tb-1"
	a.page = pageDock
	// 默认与最小窗口尺寸下仪表盘都要停稳。
	for _, size := range [][2]int{{1080, 700}, {900, 620}} {
		tt := ui.NewTester(a.desktopView, size[0], size[1])
		tt.Frame()
		if tt.FramePending() {
			t.Fatalf("扩展坞仪表盘在 %dx%d 未停稳", size[0], size[1])
		}
	}

	// 十四个接口逐行展开，标出正在使用的口和接入设备的型号。
	tt := ui.NewTester(a.desktopView, 1080, 700)
	tt.Frame()
	for _, want := range []string{
		"接口使用情况", "雷电接口",
		"Thunderbolt 5 上行口", "连接电脑 · Test Mac",
		"Thunderbolt 5 下行  1", "Thunderbolt 5 下行  2",
		"正在使用", "40 Gb/s", "网线未连接",
		"USB-A（前面板）", "USB-C（前面板 1）", "USB-C（前面板 2）",
		"USB-A（后面板 1）", "USB-A（后面板 2）", "合计 45 W",
		"G502 HERO Gaming Mouse", "Portable SSD", "USB-C Webcam", "存储卡（SD/TF 共用）",
		"DisplayPort 2.1", "HDMI 2.1", "3.5 mm 复合音频", "M140F2",
		"连接显示器 · M140F2 · 1920 × 1200 · 60 Hz",
		"连接设备 · G502 HERO Gaming Mouse · Logitech · USB 2.0 · 12 Mb/s",
		"SD 卡槽", "microSD（TF）卡槽", "2.5GbE 有线网口",
	} {
		if !hasText(tt, want) {
			t.Fatalf("扩展坞仪表盘缺少 %q", want)
		}
	}
	for _, hidden := range []string{
		"硬件 ID", "046D:C08B", "SN 0B74325B3532", "DP 19 视频链路",
		"USB Hub 拓扑", "usb:tb-1",
	} {
		if hasText(tt, hidden) {
			t.Fatalf("接口使用情况不应显示硬件标识 %q", hidden)
		}
	}

	// USB 设备按固定 Hub 拓扑自动归位。
	frontA, _ := tt.Find("USB-A（前面板）")
	mouse, ok := tt.Find("连接设备 · G502 HERO Gaming Mouse · Logitech · USB 2.0 · 12 Mb/s")
	frontC, _ := tt.Find("USB-C（前面板 1）")
	if !ok || mouse.Y <= frontA.Y || mouse.Y >= frontC.Y {
		t.Fatalf("鼠标应列在前面板 USB-A 行下: 前 %v 鼠标 %v 后 %v", frontA, mouse, frontC)
	}

	// 单一活动视频通道与单一外接显示器可一一对应，显示器必须落在
	// DP 19 对应的下行口 1 行下，而不是继续留在独立视频区。
	down1, down1OK := tt.Find("Thunderbolt 5 下行  1")
	down2, down2OK := tt.Find("Thunderbolt 5 下行  2")
	display, displayOK := tt.Find("连接显示器 · M140F2 · 1920 × 1200 · 60 Hz")
	if !down1OK || !down2OK || !displayOK || display.Y <= down1.Y || display.Y >= down2.Y {
		t.Fatalf("M140F2 应列在下行口 1 行内: 下行1 %v 显示器 %v 下行2 %v", down1, display, down2)
	}

	// 接口卡片在桌面固定高度内可滚到底部的存储与网络分组。
	head, _ := tt.Find("接口使用情况")
	sd, sdOk := tt.Find("SD 卡槽")
	if !sdOk {
		t.Fatal("接口列表未构建出 SD 卡槽")
	}
	tt.Scroll(head.X+head.W/2, head.Y+150, 0, 600)
	tt.Frame()
	sd2, ok := tt.Find("SD 卡槽")
	if !ok || sd2.W == 0 || sd2.Y >= sd.Y {
		t.Fatalf("接口卡片滚动后 SD 卡槽未进入可视区: %v -> %v", sd, sd2)
	}

	// 扩展坞被拔掉后仪表盘给出断开状态而不是空白。
	a.docks = &fakeDocks{}
	a.refresh()
	a.page = pageDock
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("断开状态的扩展坞仪表盘未停稳")
	}
	if !hasText(tt, "扩展坞已断开") {
		t.Fatal("断开状态未显示提示文案")
	}
}

func TestDockPortSpot(t *testing.T) {
	a, _ := newTestApp(t, offlineSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
	a.refresh()
	a.selID = "tb-1"
	a.page = pageDock
	tt := ui.NewTester(a.desktopView, 1080, 700)
	tt.Frame()
	row, ok := tt.Find("Thunderbolt 5 上行口")
	if !ok || row.W == 0 {
		t.Fatal("上行口行不可见")
	}
	tt.ClickAt(row.X+row.W/2, row.Y+row.H/2)
	tt.Frame()
	if a.selPort != "tb-up" {
		t.Fatalf("点击上行口后 selPort = %q, want tb-up", a.selPort)
	}
	if tt.FramePending() {
		t.Fatal("选中接口后视图未停稳")
	}
	tt.ClickAt(row.X+row.W/2, row.Y+row.H/2)
	tt.Frame()
	if a.selPort != "" {
		t.Fatalf("再次点击后 selPort = %q, want 空", a.selPort)
	}
}

func TestA83B5HardwarePortModel(t *testing.T) {
	dk := dockSnap()[0]
	views := a83b5PortViews(dk, "Test Mac")
	if len(views) != 14 {
		t.Fatalf("端口数 = %d, want 14", len(views))
	}

	byID := map[string]dockPortView{}
	for _, p := range views {
		if _, exists := byID[p.ID]; exists {
			t.Fatalf("端口行 ID 重复: %q", p.ID)
		}
		if p.HardwareID == "" || p.HardwareSource == "" {
			t.Fatalf("%s 缺少硬件标识或来源: %+v", p.Label, p)
		}
		byID[p.ID] = p
	}

	for id, want := range map[string]string{
		"tb-up":         "tb:tb-1:upstream",
		"tb-down-1":     "tb:tb-1:down:1",
		"tb-down-2":     "tb:tb-1:down:2",
		"usb-a-front":   "usb:tb-1:4.3",
		"usb-c-front-1": "usb:tb-1:4.1",
		"usb-c-front-2": "usb:tb-1:4.4",
		"usb-a-back-1":  "usb:tb-1:4.2.1",
		"usb-a-back-2":  "usb:tb-1:4.2.2",
		"dp":            "dock:tb-1:video-mux",
		"hdmi":          "dock:tb-1:video-mux",
		"audio":         "dock:tb-1:audio-combo",
		"sd":            "usb:tb-1:4.2.3",
		"tf":            "usb:tb-1:4.2.3",
		"eth":           "usb:tb-1:4.5",
	} {
		if got := byID[id].HardwareID; got != want {
			t.Fatalf("%s 硬件 ID = %q, want %q", id, got, want)
		}
	}
	if p := byID["tb-up"]; p.Spec != "" || len(p.Connections) != 1 ||
		p.Connections[0] != "连接电脑 · Test Mac" {
		t.Fatalf("上行口连接描述 = %q / %+v, want 单行连接电脑", p.Spec, p.Connections)
	}

	if p := byID["tb-down-1"]; p.State != portInUse || p.Value != "M140F2" ||
		p.HardwareSource != "DP 19 视频通道 · USB 拓扑 2" || len(p.Devices) != 1 {
		t.Fatalf("下行口 1 = %+v, want DP 19 上的 M140F2", p)
	}
	if p := byID["tb-down-2"]; p.State != portNotDetected || p.Value != "" ||
		p.HardwareSource != "DP 11 视频通道 · USB 拓扑 3" || len(p.Devices) != 0 {
		t.Fatalf("下行口 2 = %+v, want 未检测到设备的 DP 11", p)
	}
	if p := byID["usb-a-front"]; p.State != portInUse || p.Value != "G502 HERO Gaming Mouse" {
		t.Fatalf("前面板 USB-A = %+v, want 鼠标正在使用", p)
	}
	if p := byID["usb-a-back-2"]; p.State != portNotDetected {
		t.Fatalf("后面板 USB-A 2 = %+v, want 未检测到设备", p)
	}
	if byID["dp"].HardwareID != byID["hdmi"].HardwareID || byID["sd"].HardwareID != byID["tf"].HardwareID {
		t.Fatal("共用硬件通道必须使用相同硬件 ID")
	}
	if byID["dp"].State != portNotDetected || byID["hdmi"].State != portNotDetected || byID["sd"].State != portInUseUnknown {
		t.Fatalf("共享口状态错误: dp=%v sd=%v", byID["dp"].State, byID["sd"].State)
	}
	if p := byID["audio"]; p.State != portUnknown {
		t.Fatalf("音频口 = %+v, want 状态不可读", p)
	}
	if p := byID["eth"]; p.State != portNotDetected || p.Value != "网线未连接" ||
		len(p.Devices) != 1 || p.Devices[0].Name != "板载 2.5GbE 网卡" {
		t.Fatalf("有线网口 = %+v, want 板载网卡 · 网线未连接", p)
	}
}

func TestA83B5CardSlotsFollowSeparateLUNs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		media    [2]bool
		sizes    [2]int64
		activeID string
		idleID   string
		label    string
		capacity string
	}{
		{
			name: "microSD in LUN 1", media: [2]bool{false, true},
			sizes:    [2]int64{0, 249309429760},
			activeID: "tf", idleID: "sd",
			label: "microSD 存储卡", capacity: "249 GB",
		},
		{
			name: "SD in LUN 0", media: [2]bool{true, false},
			sizes:    [2]int64{127000000000, 0},
			activeID: "sd", idleID: "tf",
			label: "SD 存储卡", capacity: "127 GB",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dk := dockSnap()[0]
			dk.USB = []dock.USBDevice{{
				Name: "USB Storage", HubPath: "usb3:2.4.2.3", Media: true,
				CardLUNsKnown: true, CardLUNMedia: tc.media, CardLUNSize: tc.sizes,
			}}
			byID := map[string]dockPortView{}
			for _, p := range a83b5PortViews(dk, "Test Mac") {
				byID[p.ID] = p
			}
			active, idle := byID[tc.activeID], byID[tc.idleID]
			if active.State != portInUse || active.Value != tc.label ||
				len(active.Devices) != 1 || active.Devices[0].Meta != tc.capacity {
				t.Fatalf("%s = %+v", tc.activeID, active)
			}
			wantLine := "连接存储卡 · " + tc.label + " · " + tc.capacity
			if len(active.Connections) != 1 || active.Connections[0] != wantLine {
				t.Fatalf("连接描述 = %+v, want %q", active.Connections, wantLine)
			}
			if idle.State != portNotDetected || len(idle.Devices) != 0 ||
				idle.Value != "未检测到存储卡" {
				t.Fatalf("%s = %+v, want 空槽", tc.idleID, idle)
			}
			if active.HardwareID == idle.HardwareID ||
				!strings.HasSuffix(active.HardwareID, ":lun"+cardLUNSuffix(tc.activeID)) ||
				!strings.HasSuffix(idle.HardwareID, ":lun"+cardLUNSuffix(tc.idleID)) {
				t.Fatalf("卡槽硬件 ID = %q / %q", active.HardwareID, idle.HardwareID)
			}
		})
	}
}

func cardLUNSuffix(id string) string {
	if id == "sd" {
		return "0"
	}
	return "1"
}

func TestA83B5VideoFollowsReportedChannel(t *testing.T) {
	for _, tc := range []struct {
		port     int
		activeID string
		idleID   string
	}{
		{port: 19, activeID: "tb-down-1", idleID: "tb-down-2"},
		{port: 11, activeID: "tb-down-2", idleID: "tb-down-1"},
	} {
		dk := dockSnap()[0]
		dk.VideoLinks = []dock.VideoLink{
			{Port: 11},
			{Port: 12},
			{Port: tc.port, Active: true},
		}
		views := a83b5PortViews(dk, "Test Mac")
		byID := map[string]dockPortView{}
		for _, view := range views {
			byID[view.ID] = view
		}
		active := byID[tc.activeID]
		if active.State != portInUse || active.Value != "M140F2" || len(active.Devices) != 1 {
			t.Fatalf("DP %d 活动时 %s = %+v, want M140F2", tc.port, tc.activeID, active)
		}
		if active.Devices[0].ConnectionType != "连接显示器" ||
			len(active.Connections) != 1 ||
			active.Connections[0] != "连接显示器 · M140F2 · 1920 × 1200 · 60 Hz" {
			t.Fatalf("显示器连接描述 = %+v", active.Connections)
		}
		if idle := byID[tc.idleID]; idle.State != portNotDetected || idle.Value != "" || len(idle.Devices) != 0 {
			t.Fatalf("DP %d 活动时误占 %s: %+v", tc.port, tc.idleID, idle)
		}
		if byID["dp"].State != portNotDetected || byID["hdmi"].State != portNotDetected {
			t.Fatalf("雷电下行视频被错误算到后置 DP/HDMI: dp=%v hdmi=%v", byID["dp"].State, byID["hdmi"].State)
		}
		if byID["dp"].HardwareID != "dock:tb-1:video-mux" {
			t.Fatalf("共享口硬件 ID = %q", byID["dp"].HardwareID)
		}
	}
}

func TestA83B5ThunderboltUSBDevicesFollowPort(t *testing.T) {
	dk := dockSnap()[0]
	dk.USB = append(dk.USB, dock.USBDevice{
		Name: "PKB110", Vendor: "OPPO", Serial: "ZTGMJZS4DEMFD6ON",
		Speed: "USB 2.0", LinkSpeed: "480 Mb/s",
		VID: 0x22d9, PID: 0x2764, HubPath: "usb2:1.3",
	})

	byID := map[string]dockPortView{}
	for _, p := range a83b5PortViews(dk, "Test Mac") {
		byID[p.ID] = p
	}
	if p := byID["tb-down-1"]; p.State != portInUse || p.Value != "M140F2" || len(p.Devices) != 1 {
		t.Fatalf("下行口 1 = %+v, want M140F2", p)
	}
	if p := byID["tb-down-2"]; p.State != portInUse || p.Value != "PKB110" || len(p.Devices) != 1 {
		t.Fatalf("下行口 2 = %+v, want USB 拓扑 3 上的 PKB110", p)
	}
	if p := byID["tb-down-2"]; p.HardwareSource != "DP 11 视频通道 · USB 拓扑 3" {
		t.Fatalf("下行口 2 硬件来源 = %q", p.HardwareSource)
	}
	if got := unassignedUSBDevices(dk); len(got) != 0 {
		t.Fatalf("雷电下行 USB 设备不应留在未归属区: %+v", got)
	}

	dk.USB[len(dk.USB)-1].HubPath = "usb2:1.2"
	byID = map[string]dockPortView{}
	for _, p := range a83b5PortViews(dk, "Test Mac") {
		byID[p.ID] = p
	}
	if p := byID["tb-down-1"]; p.State != portInUse || p.Value != "2 个设备" || len(p.Devices) != 2 {
		t.Fatalf("USB 移到下行口 1 后 = %+v", p)
	}
	if p := byID["tb-down-2"]; p.State != portNotDetected || len(p.Devices) != 0 {
		t.Fatalf("USB 移走后下行口 2 = %+v", p)
	}
}

func TestA83B5RearVideoAndAmbiguousDisplayStayUnassigned(t *testing.T) {
	dk := dockSnap()[0]
	dk.VideoLinks = []dock.VideoLink{{Port: 12, Active: true}}
	byID := map[string]dockPortView{}
	for _, p := range a83b5PortViews(dk, "Test Mac") {
		byID[p.ID] = p
	}
	for _, id := range []string{"tb-down-1", "tb-down-2"} {
		if p := byID[id]; p.State != portNotDetected || p.Value != "" {
			t.Fatalf("后置视频活动时 %s 被误占: %+v", id, p)
		}
	}
	for _, id := range []string{"dp", "hdmi"} {
		if p := byID[id]; p.State != portInUseUnknown || p.Value != "视频信号活动 · 物理接口未上报" {
			t.Fatalf("%s = %+v, want DP/HDMI 共用通道活动", id, p)
		}
	}

	dk = dockSnap()[0]
	dk.Displays = append(dk.Displays, dock.Display{Name: "Direct Display"})
	byID = map[string]dockPortView{}
	for _, p := range a83b5PortViews(dk, "Test Mac") {
		byID[p.ID] = p
	}
	if p := byID["tb-down-1"]; p.State != portInUseUnknown || p.Value != "视频信号活动" || len(p.Devices) != 0 {
		t.Fatalf("双显示器时不应猜显示器归属: %+v", p)
	}
}

func TestThunderboltDownstreamIsAggregateOnly(t *testing.T) {
	dk := dockSnap()[0]
	dk.VideoLinks = nil
	dk.Ports = []dock.Port{
		{Upstream: true, Status: "已连接", Speed: "40 Gb/s"},
		{Index: 2, Status: "空闲"},
		{Index: 3, Status: "已连接", Speed: "20 Gb/s"},
		{Index: 4, Status: "空闲"},
	}
	byID := map[string]dockPortView{}
	for _, p := range a83b5PortViews(dk, "Test Mac") {
		byID[p.ID] = p
	}
	for _, id := range []string{"tb-down-1", "tb-down-2"} {
		p := byID[id]
		if p.State != portInUseUnknown || p.Value != "20 Gb/s · 雷电下行链路活动 · 物理口未上报" {
			t.Fatalf("%s = %+v, want 同一个未映射的聚合状态", id, p)
		}
	}
}

func TestUSBDeviceFollowsLivePath(t *testing.T) {
	dk := dockSnap()[0]
	dk.USB = []dock.USBDevice{{
		Name: "G502 HERO Gaming Mouse", Vendor: "Logitech",
		VID: 0x046d, PID: 0xc08b, HubPath: "usb2:1.4.3",
	}}
	first := portByID(a83b5PortViews(dk, "Test Mac"), "usb-a-front")
	second := portByID(a83b5PortViews(dk, "Test Mac"), "usb-a-back-1")
	if first.Value != "G502 HERO Gaming Mouse" || second.Value != "" {
		t.Fatalf("首次插入 = %q / %q", first.Value, second.Value)
	}

	dk.USB[0].HubPath = "usb2:1.4.2.1"
	movedFront := portByID(a83b5PortViews(dk, "Test Mac"), "usb-a-front")
	movedBack := portByID(a83b5PortViews(dk, "Test Mac"), "usb-a-back-1")
	if movedFront.Value != "" || movedBack.Value != "G502 HERO Gaming Mouse" {
		t.Fatalf("移动后未按实时路径重新归位: 前 %q 后 %q", movedFront.Value, movedBack.Value)
	}
}

func TestUnknownUSBStillGetsHardwarePort(t *testing.T) {
	dk := dockSnap()[0]
	dk.USB = []dock.USBDevice{{
		VID: 0x1234, PID: 0x5678, Speed: "USB 2.0", HubPath: "usb2:1.4.2.2",
	}}
	p := portByID(a83b5PortViews(dk, "Test Mac"), "usb-a-back-2")
	if p.ID != "usb-a-back-2" {
		t.Fatalf("未知设备落在了 %q, want usb-a-back-2", p.ID)
	}
	if p.State != portInUseUnknown || p.Value != "USB 设备（未识别）" {
		t.Fatalf("未知设备端口 = %+v", p)
	}
	if len(p.Devices) != 1 || p.Devices[0].Name != "USB 设备（未识别）" {
		t.Fatalf("未知设备明细 = %+v", p.Devices)
	}

	dk.USB = []dock.USBDevice{{Name: "Mystery", HubPath: "usb2:1.9.9"}}
	if got := unassignedUSBDevices(dk); len(got) != 1 || got[0].HubPath != "usb2:1.9.9" {
		t.Fatalf("未知路径设备不应猜端口: %+v", got)
	}
}

func TestCardReaderWithoutMediaIsIdle(t *testing.T) {
	dk := dockSnap()[0]
	dk.USB = []dock.USBDevice{{
		Name: "USB Storage", Speed: "USB 3.x", LinkSpeed: "5 Gb/s",
		VID: 0x05e3, PID: 0x0764, Media: false, HubPath: "usb3:2.4.2.3",
	}}
	for _, p := range a83b5PortViews(dk, "Test Mac") {
		if p.ID != "sd" && p.ID != "tf" {
			continue
		}
		if p.State != portNotDetected || len(p.Devices) != 0 {
			t.Fatalf("%s = %+v, want 未检测到存储卡", p.ID, p)
		}
	}
}

func TestUSBAutoPortAttribution(t *testing.T) {
	for path, want := range map[string]string{
		"usb2:1.4.3":     "usb-a-front",
		"usb3:2.4.3":     "usb-a-front",
		"usb2:1.4.1":     "usb-c-front-1",
		"usb3:2.4.4":     "usb-c-front-2",
		"usb2:1.4.2.1":   "usb-a-back-1",
		"usb3:2.4.2.2":   "usb-a-back-2",
		"usb3:2.4.2.3":   "card-reader",
		"usb2:1.4.1.2.1": "usb-c-front-1",
		"usb2:1.2":       "tb-down-1",
		"usb2:1.3":       "tb-down-2",
		"usb3:2.2":       "tb-down-1",
		"usb3:2.3":       "tb-down-2",
	} {
		got, ok := autoUSBRow((dock.USBDevice{HubPath: path}).PortPath())
		if !ok || got != want {
			t.Fatalf("自动归属 %q = %q %v, want %q", path, got, ok, want)
		}
	}
	if row, ok := autoUSBRow("unrelated"); ok || row != "" {
		t.Fatalf("未知路径不应猜端口: %q %v", row, ok)
	}
}

func portByID(ports []dockPortView, id string) dockPortView {
	for _, p := range ports {
		if p.ID == id {
			return p
		}
	}
	return dockPortView{}
}

// hasText reports whether the last frame shows the text, clipped rows
// included; clickable rows merge their texts into one label.
func hasText(tt *ui.Tester, want string) bool {
	return tt.HasText(want)
}

func TestDesktopSidebarSelects(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
	a.refresh()
	a.selID = "dev-1"
	a.page = pageDevice
	tt := ui.NewTester(a.desktopView, 1080, 700)
	tt.Frame()

	clickSidebarText(t, tt, dockShortName(a.dockSnap[0].Name))
	tt.Frame()
	if a.selID != "tb-1" || a.page != pageDock {
		t.Fatalf("点击扩展坞后 selID/page = %q/%d, want tb-1/%d", a.selID, a.page, pageDock)
	}

	clickSidebarText(t, tt, a.snap.Devices[0].DisplayName)
	tt.Frame()
	if a.selID != "dev-1" || a.page != pageDevice {
		t.Fatalf("点击充电器后 selID/page = %q/%d, want dev-1/%d", a.selID, a.page, pageDevice)
	}
}

func TestCheckUpdatesRows(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
	a.refresh()
	calls := 0
	a.checkUpdates = func() { calls++ }

	ttt := ui.NewTester(a.desktopView, 1080, 700)
	ttt.Frame()
	clickSidebarText(t, ttt, "关于")
	ttt.Frame()
	if !ttt.HasText("版本 v" + a.version) {
		t.Fatal("关于未显示当前版本")
	}
	clickSidebarText(t, ttt, "github.com/HYBG-1126/AnkerLinker")
	if urls := ttt.OpenedURLs(); len(urls) != 1 || urls[0] != projectURL {
		t.Fatalf("打开了错误的项目地址 %v", urls)
	}
	clickSidebarText(t, ttt, "检查更新")
	ttt.Frame()
	if calls != 1 {
		t.Fatalf("点击关于中的检查更新后 calls = %d, want 1", calls)
	}
	clickSidebarText(t, ttt, "好")

	// 面板“我的”页也有入口。
	a.tab = 1
	a.page = pageDevices
	tt2 := ui.NewTester(a.view, 380, 660)
	tt2.Frame()
	box, ok := tt2.Find("检查更新")
	if !ok || box.W == 0 {
		t.Fatal("我的页没有检查更新行")
	}
	tt2.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	tt2.Frame()
	if calls != 2 {
		t.Fatalf("点击我的页检查更新后 calls = %d, want 2", calls)
	}
}

// clickSidebarText clicks the control containing the named text.
func clickSidebarText(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	box, ok := tt.Find(label)
	if !ok || box.W == 0 || box.H == 0 {
		t.Fatalf("未找到 %q", label)
	}
	tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
}

func TestDesktopSidebarActions(t *testing.T) {
	a, dev := newTestApp(t, anker.Snapshot{})
	ttt := ui.NewTester(a.desktopView, 900, 620)
	ttt.Frame()
	clickSidebarText(t, ttt, "添加设备")
	if !a.addOpen || dev.scans != 1 {
		t.Fatal("侧栏添加设备未打开蓝牙扫描")
	}
	a.addOpen = false
	ttt.Frame()
	clickSidebarText(t, ttt, "充电器 0")
	ttt.Advance(time.Second)
	if a.chargersOpen || ttt.HasText("未添加充电器") {
		t.Fatal("充电器分组未折叠")
	}
	clickSidebarText(t, ttt, "扩展坞 0")
	ttt.Advance(time.Second)
	if a.docksOpen || ttt.HasText("未连接扩展坞") {
		t.Fatal("扩展坞分组未折叠")
	}
	clickSidebarText(t, ttt, "设置")
	if !ttt.HasText("通用设置") || !ttt.HasText("菜单栏设置") {
		t.Fatal("未显示应用设置")
	}
	clickSidebarText(t, ttt, "启动时不打开主窗口")
	clickSidebarText(t, ttt, "隐藏菜单栏提示中的功率")
	prefs := a.st.Prefs()
	if !prefs.HideLaunchWindow || !prefs.HideTrayPower {
		t.Fatalf("应用偏好未保存 %v", prefs)
	}
}

func TestDesktopSidebarScrollsToFourthDevice(t *testing.T) {
	snap := connectedSnap()
	for _, name := range []string{"Charger Two", "Charger Three", "Charger Four"} {
		ds := snap.Devices[0]
		ds.ID, ds.DisplayName = name, name
		snap.Devices = append(snap.Devices, ds)
	}
	a, _ := newTestApp(t, snap)
	tt := ui.NewTester(a.desktopView, 900, 620)
	tt.Frame()
	first, ok := tt.Find(snap.Devices[0].DisplayName)
	if !ok {
		t.Fatal("未显示首个充电器")
	}
	fourth, ok := tt.Find("Charger Four")
	if ok {
		tt.ClickAt(fourth.X+fourth.W/2, fourth.Y+fourth.H/2)
		if a.selID == "Charger Four" {
			t.Fatal("滚动前可以点击第 4 个设备")
		}
	}
	tt.Scroll(first.X+first.W/2, first.Y+first.H/2, 0, sidebarDeviceHeight)
	clickSidebarText(t, tt, "充电器 4")
	tt.Advance(time.Second)
	clickSidebarText(t, tt, "充电器 4")
	tt.Advance(time.Second)
	clickSidebarText(t, tt, "Charger Four")
	if a.selID != "Charger Four" {
		t.Fatalf("滚动后所选设备 %q，预期 Charger Four", a.selID)
	}
}

func TestDesktopSidebarRevealsInitialSelection(t *testing.T) {
	snap := connectedSnap()
	for _, name := range []string{"Charger Two", "Charger Three", "Charger Four"} {
		ds := snap.Devices[0]
		ds.ID, ds.DisplayName = name, name
		snap.Devices = append(snap.Devices, ds)
	}
	a, _ := newTestApp(t, snap)
	a.selID = "Charger Four"
	tt := ui.NewTester(a.desktopView, 900, 620)
	tt.Frame()
	if a.chargersScroll.Y != sidebarDeviceHeight {
		t.Fatalf("首选设备未滚到可见范围，滚动位置为 %v", a.chargersScroll.Y)
	}
}

func TestAddSheetScanStates(t *testing.T) {
	a, dev := newTestApp(t, connectedSnap())
	a.addOpen = true
	tt := ui.NewTester(a.desktopView, 900, 620)
	for _, state := range []struct {
		name     string
		scanning bool
		text     string
	}{
		{"starting", false, "正在启动蓝牙"},
		{"ok", true, "正在扫描附近的充电器"},
		{"ok", false, "未发现附近的充电器"},
		{"bluetoothOff", false, "蓝牙未开启"},
		{"denied", false, "需要蓝牙权限"},
	} {
		a.snap.State = state.name
		a.snap.Scanning = state.scanning
		tt.Frame()
		if !tt.HasText(state.text) {
			t.Errorf("%s 状态未显示 %q", state.name, state.text)
		}
	}
	a.snap.State = "ok"
	tt.Frame()
	clickSidebarText(t, tt, "重新搜索")
	if dev.scans != 1 {
		t.Fatalf("重新搜索次数 = %d，预期 1", dev.scans)
	}
}
