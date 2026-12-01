package app

import (
	"path/filepath"
	"testing"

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
	snap     anker.Snapshot
	onChange func()
	scans    int
	connects int
	forgets  int
	power    []powerCall
	settings []string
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
	onChange func()
	starts   int
	stops    int
}

func (f *fakeDocks) Snapshot() []dock.Info { return f.snap }
func (f *fakeDocks) SetOnChange(fn func()) { f.onChange = fn }
func (f *fakeDocks) Start()                { f.starts++ }
func (f *fakeDocks) Stop()                 { f.stops++ }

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
			{Name: "G502 HERO Gaming Mouse", Speed: "USB 2.0"},
			{Name: "USB Storage", Speed: "USB 3.x"},
		},
		Displays: []dock.Display{{Name: "M140F2", Resolution: "1920 × 1200 · 60 Hz"}},
		Ethernet: dock.Ethernet{Name: "USB 10/100/1G/2.5G LAN", Link: "未连接"},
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
			for _, p := range []pageID{pageDevice, pageRealtime, pageSettings, pageLogs, pageDock} {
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

	// 点击产品舞台右上角的“设定”进入设置页。
	tt := ui.NewTester(a.desktopView, 1080, 700)
	tt.Frame()
	tt.ClickAt(528, 225)
	tt.Frame()
	if a.page != pageSettings {
		t.Fatalf("点击设定后 page = %d, want %d", a.page, pageSettings)
	}
}

func TestDesktopViewFrames(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
	a.refresh()
	tt := ui.NewTester(a.desktopView, 1080, 700)
	for _, p := range []pageID{pageDevices, pageDevice, pageRealtime, pageSettings, pageLogs, pageDock} {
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

func TestDockDashboard(t *testing.T) {
	a, _ := newTestApp(t, offlineSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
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

	// 接口使用情况列出真实可读的端口、外设、显示器与网口状态。
	tt := ui.NewTester(a.desktopView, 1080, 700)
	tt.Frame()
	for _, want := range []string{
		"接口使用情况", "上行口（连接电脑）", "G502 HERO Gaming Mouse",
		"USB Storage", "M140F2", "有线网口", "未连接", "系统供电",
	} {
		if !accessHasText(tt, want) {
			t.Fatalf("扩展坞仪表盘缺少 %q", want)
		}
	}

	// 扩展坞被拔掉后仪表盘给出断开状态而不是空白。
	a.docks = &fakeDocks{}
	a.refresh()
	a.page = pageDock
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("断开状态的扩展坞仪表盘未停稳")
	}
	if !accessHasText(tt, "扩展坞已断开") {
		t.Fatal("断开状态未显示提示文案")
	}
}

// accessHasText reports whether any accessible element carries the text.
func accessHasText(tt *ui.Tester, want string) bool {
	for _, info := range tt.AccessAll() {
		if info.Name == want {
			return true
		}
	}
	return false
}

func TestDesktopSidebarSelects(t *testing.T) {
	a, _ := newTestApp(t, connectedSnap())
	a.docks = &fakeDocks{snap: dockSnap()}
	a.refresh()
	a.selID = "dev-1"
	a.page = pageDevice
	tt := ui.NewTester(a.desktopView, 1080, 700)
	tt.Frame()

	tt.ClickAt(132, 209) // 侧栏的扩展坞行
	tt.Frame()
	if a.selID != "tb-1" || a.page != pageDock {
		t.Fatalf("点击扩展坞后 selID/page = %q/%d, want tb-1/%d", a.selID, a.page, pageDock)
	}

	tt.ClickAt(132, 124) // 侧栏的充电器行
	tt.Frame()
	if a.selID != "dev-1" || a.page != pageDevice {
		t.Fatalf("点击充电器后 selID/page = %q/%d, want dev-1/%d", a.selID, a.page, pageDevice)
	}
}
