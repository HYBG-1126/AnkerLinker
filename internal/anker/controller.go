// Package anker drives the A2687 chargers over Bluetooth: discovery, one
// link and one secure session per added charger, and the telemetry the UI
// shows.
package anker

import (
	"context"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ankerlinker/internal/store"
	"ankerlinker/modules/ble"
)

const (
	scanWindow        = 8 * time.Second
	connectTimeout    = 12 * time.Second
	handshakeWatchdog = 25 * time.Second
	staleGrace        = 20 * time.Second
	writePace         = 12 * time.Millisecond
	historyLimit      = 48
	maxLogs           = 300
	maxLogFileBytes   = 2 << 20
)

// notifySettle is the wait before the handshake when the platform has no
// notification-state callback; tests shorten it.
var notifySettle = 1500 * time.Millisecond

var backoffSeconds = []int{5, 15, 30, 60, 120}

// Central is the BLE transport the controller drives, satisfied by the
// native module's ble.Central and by test fakes.
type Central interface {
	Events(ctx context.Context) iter.Seq2[ble.Event, error]
	Scan(serviceUUID string) error
	StopScan() error
	Connect(id string) error
	Disconnect(id string) error
	DiscoverServices(id string) error
	DiscoverDetails(id string, serviceUUID string) error
	SetNotify(id string, serviceUUID string, charUUID string, enable bool) error
	Write(id string, serviceUUID string, charUUID string, data []byte, withResponse bool) error
	Shutdown() error
}

// PortView is one charging port as the UI shows it.
type PortView struct {
	Index    int
	ID       string
	OutputOn bool
	Plugged  bool
	Power    OptFloat
	Voltage  OptFloat
	Current  OptFloat
	Cable    OptString
	Charging OptString
	TimerOn  bool
}

// NearbyDevice is one charger seen while scanning.
type NearbyDevice struct {
	ID             string
	Name           string
	AdvertisedName string
	Added          bool
	RSSI           int
}

// DeviceSnapshot is one added charger's state, safe to read from any
// goroutine.
type DeviceSnapshot struct {
	Cover             CoverStatus
	ID                string
	Name              string
	DisplayName       string
	CustomName        string
	State             string
	StatusText        string
	Linked            bool
	SessionReady      bool
	Reconnecting      bool
	HasDevice         bool
	DeviceName        string
	Serial            string
	Firmware          string
	MAC               string
	ProductCode       string
	Model             string
	ScreenTimeout     int
	ScreenBrightness  int
	ScreenDirection   int
	GyroscopeOn       bool
	HasScreenSettings bool
	Ports             [PortCount]PortView
	TotalPower        OptFloat
	History           []float64
	PortHistory       [PortCount][]float64
	ChargingMode      int
	HasTelemetry      bool
}

// Snapshot is the state the UI reads, safe to take from any goroutine.
type Snapshot struct {
	Devices    []DeviceSnapshot
	Nearby     []NearbyDevice
	Scanning   bool
	State      string
	StatusText string
	Logs       []string
}

// Device returns the snapshot of one added charger.
func (s Snapshot) Device(id string) (DeviceSnapshot, bool) {
	for _, d := range s.Devices {
		if d.ID == id {
			return d, true
		}
	}
	return DeviceSnapshot{}, false
}

type nearbyState struct {
	id   string
	name string
	rssi int
}

type linkState string

const (
	linkIdle         linkState = "idle"
	linkWaiting      linkState = "waiting"
	linkConnecting   linkState = "connecting"
	linkDiscovering  linkState = "discovering"
	linkHandshaking  linkState = "handshaking"
	linkReady        linkState = "ready"
	linkReconnecting linkState = "reconnecting"
)

// Controller owns every BLE link and its session on one event-loop
// goroutine; events are routed to the link they name.
type Controller struct {
	central Central
	store   *store.Store

	logPath string
	logFile *os.File

	mu       sync.Mutex
	snap     Snapshot
	onChange func()

	active *controllerRun

	// The following live on the event loop only.
	centralState ble.State
	state        string
	statusText   string
	wantScan     bool
	scanning     bool
	scanToken    uint64
	devices      map[string]*linkDevice
	order        []string
	nearby       []nearbyState
	logs         []string
}

// controllerRun keeps events, requests, and timers bound to a single Start.
type controllerRun struct {
	ctx        context.Context
	cancel     context.CancelFunc
	inbox      chan func()
	eventsDone chan struct{}
	done       chan struct{}
}

// New builds a controller around a BLE transport, with persisted state in
// st and a log file at logPath (empty disables the file).
func New(central Central, st *store.Store, logPath string) *Controller {
	return &Controller{
		logPath:      logPath,
		central:      central,
		store:        st,
		state:        "starting",
		devices:      make(map[string]*linkDevice),
		centralState: ble.StateUnknown,
	}
}

// openLog opens the append-only log for the current run.
func (c *Controller) openLog(path string) {
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogFileBytes {
		_ = os.Remove(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	c.logFile = f
}

// SetOnChange registers a callback run after every state change.
func (c *Controller) SetOnChange(f func()) {
	c.mu.Lock()
	c.onChange = f
	c.mu.Unlock()
}

// Snapshot returns the current state for the UI.
func (c *Controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snap
}

// Start runs the event loop, restores the added chargers and connects them.
func (c *Controller) Start() {
	c.mu.Lock()
	if c.active != nil {
		c.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &controllerRun{
		ctx:        ctx,
		cancel:     cancel,
		inbox:      make(chan func(), 256),
		eventsDone: make(chan struct{}),
		done:       make(chan struct{}),
	}
	c.active = run
	c.mu.Unlock()
	go c.consumeEvents(run)
	go c.run(run)
}

// Stop cancels pending work and waits for the transport to shut down.
func (c *Controller) Stop() {
	if run := c.currentRun(); run != nil {
		run.cancel()
		<-run.done
	}
}

// currentRun returns the run that owns work submitted by the caller.
func (c *Controller) currentRun() *controllerRun {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active
}

// run processes requests serially and owns the cleanup for this run.
func (c *Controller) run(run *controllerRun) {
	defer c.finishRun(run)
	if run.ctx.Err() != nil {
		return
	}
	if c.logPath != "" {
		c.openLog(c.logPath)
	}
	c.logf("AnkerLinker 启动")
	prefs := c.store.Prefs()
	for _, dev := range prefs.Devices {
		c.ensureDevice(dev)
	}
	c.publish()
	for _, id := range c.order {
		if d := c.devices[id]; d != nil {
			d.beginConnect("已添加的设备")
		}
	}

	for {
		select {
		case <-run.ctx.Done():
			return
		case f := <-run.inbox:
			if run.ctx.Err() != nil {
				return
			}
			f()
		}
	}
}

// finishRun releases the transport before a new run can start.
func (c *Controller) finishRun(run *controllerRun) {
	for _, d := range c.devices {
		d.teardown()
	}
	_ = c.central.Shutdown()
	<-run.eventsDone
	if c.logFile != nil {
		_ = c.logFile.Close()
		c.logFile = nil
	}
	c.centralState = ble.StateUnknown
	c.state, c.statusText = "starting", ""
	c.wantScan, c.scanning = false, false
	clear(c.devices)
	c.order, c.nearby = nil, nil
	c.mu.Lock()
	c.active = nil
	close(run.done)
	c.mu.Unlock()
}

// enqueue submits work until the run is canceled.
func (run *controllerRun) enqueue(f func()) bool {
	if run == nil || run.ctx.Err() != nil {
		return false
	}
	select {
	case <-run.ctx.Done():
		return false
	case run.inbox <- f:
		return true
	}
}

// call submits f to the active run, if there is one.
func (c *Controller) call(f func()) {
	c.currentRun().enqueue(f)
}

// ask returns the result of f or false if the run is canceled first.
func (c *Controller) ask(f func() bool) bool {
	run := c.currentRun()
	result := make(chan bool, 1)
	if !run.enqueue(func() { result <- f() }) {
		return false
	}
	select {
	case ok := <-result:
		return ok
	case <-run.ctx.Done():
		return false
	}
}

// after schedules f on the same run as the caller.
func (c *Controller) after(d time.Duration, f func()) {
	if run := c.currentRun(); run != nil {
		time.AfterFunc(d, func() { run.enqueue(f) })
	}
}

// later replaces the previous callback associated with token.
func (c *Controller) later(token *uint64, d time.Duration, f func()) {
	*token = *token + 1
	gen := *token
	c.after(d, func() {
		if *token == gen {
			f()
		}
	})
}

// cancelToken invalidates the pending callback that holds the previous value.
func cancelToken(token *uint64) { *token = *token + 1 }

// consumeEvents forwards transport events only to the run that requested them.
func (c *Controller) consumeEvents(run *controllerRun) {
	defer close(run.eventsDone)
	for ev, err := range c.central.Events(run.ctx) {
		if err != nil {
			run.enqueue(func() { c.logf("蓝牙事件流结束：%v", err) })
			return
		}
		if !run.enqueue(func() { c.handleEvent(ev) }) {
			return
		}
	}
}

func (c *Controller) handleEvent(ev ble.Event) {
	switch ev.Kind {
	case ble.KindState:
		c.onState(ev.State)
	case ble.KindDiscovered:
		c.onDiscovered(ev)
	default:
		d := c.devices[ev.ID]
		if d == nil {
			return
		}
		switch ev.Kind {
		case ble.KindConnected:
			d.onConnected(ev)
		case ble.KindDisconnected:
			d.onDisconnected(ev)
		case ble.KindServices:
			d.onServices(ev)
		case ble.KindDetails:
			d.onDetails(ev)
		case ble.KindNotification:
			d.onNotification(ev)
		case ble.KindWritten:
			if d.awaitingAck {
				d.awaitingAck = false
				d.flushWrites()
			}
		case ble.KindFailure:
			d.onFailure(ev)
		}
	}
}

func (c *Controller) onState(state ble.State) {
	c.centralState = state
	switch state {
	case ble.StatePoweredOn:
		c.state = "ok"
		c.statusText = ""
		if c.wantScan {
			c.startScan()
		}
		for _, id := range c.order {
			if d := c.devices[id]; d != nil && d.autoConnect && !d.linkUp && d.state != linkConnecting {
				d.beginConnect("蓝牙已就绪")
			}
		}
	case ble.StatePoweredOff:
		c.state = "bluetoothOff"
		c.statusText = "蓝牙已关闭，请打开蓝牙"
	case ble.StateUnauthorized:
		c.state = "denied"
		c.statusText = "未获得蓝牙权限，请在“系统设置 > 隐私与安全性 > 蓝牙”中允许 AnkerLinker"
	case ble.StateUnsupported:
		c.state = "unsupported"
		c.statusText = "此设备不支持蓝牙低功耗"
	}
	c.publish()
}

// ensureDevice returns the link for an added charger, creating it and
// remembering its stored name.
func (c *Controller) ensureDevice(dev store.Device) *linkDevice {
	if d, ok := c.devices[dev.ID]; ok {
		if dev.Name != "" {
			d.name = dev.Name
		}
		if dev.CustomName != "" {
			d.customName = dev.CustomName
		}
		return d
	}
	d := newLinkDevice(c, dev)
	c.devices[dev.ID] = d
	c.order = append(c.order, dev.ID)
	return d
}

func (c *Controller) dropDevice(id string) {
	delete(c.devices, id)
	out := c.order[:0]
	for _, other := range c.order {
		if other != id {
			out = append(out, other)
		}
	}
	c.order = out
}

// MARK: scanning

// ScanNow scans for nearby chargers (the add sheet asks for it).
func (c *Controller) ScanNow() {
	c.call(func() { c.startScan() })
}

func (c *Controller) startScan() {
	if c.centralState != ble.StatePoweredOn {
		c.wantScan = true
		return
	}
	if c.scanning {
		return
	}
	c.wantScan = false
	c.scanning = true
	c.nearby = nil
	c.logf("开始扫描附近的安克设备（%d 秒）", int(scanWindow/time.Second))
	if err := c.central.Scan(AdvertisedSvc); err != nil {
		c.logf("扫描出错：%v", err)
		c.scanning = false
		c.publish()
		return
	}
	c.publish()
	c.later(&c.scanToken, scanWindow, func() {
		_ = c.central.StopScan()
		c.scanning = false
		c.publish()
	})
}

func (c *Controller) onDiscovered(ev ble.Event) {
	known := false
	for i := range c.nearby {
		if c.nearby[i].id == ev.ID {
			c.nearby[i].rssi = ev.RSSI
			if ev.Name != "" {
				c.nearby[i].name = ev.Name
			}
			known = true
		}
	}
	if !known && ev.Name != "" {
		c.nearby = append(c.nearby, nearbyState{id: ev.ID, name: ev.Name, rssi: ev.RSSI})
		c.logf("发现 %s（RSSI %d）", ev.Name, ev.RSSI)
	}
	c.publish()
	if d := c.devices[ev.ID]; d != nil && d.autoConnect && !d.linkUp &&
		d.state == linkWaiting && !d.reconnecting {
		d.connectNow("扫描发现")
	}
}

// MARK: actions

// ConnectDevice connects one added charger after a user disconnect.
func (c *Controller) ConnectDevice(id string) {
	c.call(func() {
		d := c.devices[id]
		if d == nil {
			return
		}
		d.reconnecting = false
		d.connectNow("手动连接")
	})
}

// ConnectToNearby adds the charger with this identifier and connects it.
func (c *Controller) ConnectToNearby(id string) {
	c.call(func() {
		var found *nearbyState
		for i := range c.nearby {
			if c.nearby[i].id == id {
				found = &c.nearby[i]
			}
		}
		if found == nil {
			return
		}
		name := found.name
		_ = c.store.Update(func(p *store.Prefs) {
			for i := range p.Devices {
				if p.Devices[i].ID == id {
					if p.Devices[i].Name == "" {
						p.Devices[i].Name = name
					}
					return
				}
			}
			p.Devices = append(p.Devices, store.Device{ID: id, Name: name})
		})
		d := c.ensureDevice(store.Device{ID: id, Name: name})
		c.logf("已添加 %s", orUnnamed(name))
		d.reconnecting = false
		d.connectNow("手动添加")
	})
}

// DisconnectDevice drops one link and forgets its live data.
func (c *Controller) DisconnectDevice(id string) {
	c.call(func() {
		d := c.devices[id]
		if d == nil {
			return
		}
		d.autoConnect = false
		d.reconnecting = false
		cancelToken(&d.retryToken)
		cancelToken(&d.staleToken)
		d.teardown()
		d.clearData()
		d.state = linkIdle
		d.statusText = "已断开连接"
		d.logf("用户断开连接")
		c.publish()
	})
}

// ForgetDevice disconnects and removes one charger from the list.
func (c *Controller) ForgetDevice(id string) {
	c.call(func() {
		d := c.devices[id]
		if d == nil {
			return
		}
		d.autoConnect = false
		d.teardown()
		d.clearData()
		c.dropDevice(id)
		_ = c.store.Update(func(p *store.Prefs) {
			out := p.Devices[:0]
			for _, dev := range p.Devices {
				if dev.ID != id {
					out = append(out, dev)
				}
			}
			p.Devices = out
			for key := range p.PortTimers {
				if strings.HasPrefix(key, id+"/") {
					delete(p.PortTimers, key)
				}
			}
			delete(p.Displays, id)
		})
		c.logf("已删除设备 %s", d.label())
		c.publish()
	})
}

// SetCustomName stores a local name for one charger; empty restores the
// default.
func (c *Controller) SetCustomName(id string, name string) {
	c.call(func() {
		d := c.devices[id]
		if d == nil {
			return
		}
		trimmed := strings.TrimSpace(name)
		_ = c.store.Update(func(p *store.Prefs) {
			for i := range p.Devices {
				if p.Devices[i].ID == id {
					p.Devices[i].CustomName = trimmed
				}
			}
		})
		d.customName = trimmed
		if trimmed == "" {
			c.logf("%s 已恢复默认名称", orUnnamed(d.name))
		} else {
			c.logf("已重命名设备为 %s", trimmed)
		}
		c.publish()
	})
}

// SetPortPower switches one port of one charger.
func (c *Controller) SetPortPower(id string, index int, on bool) bool {
	return c.ask(func() bool {
		d := c.devices[id]
		return d != nil && index >= 0 && index < PortCount && d.session.SetPortPower(index, on)
	})
}

// SetPortTimer arms one port's countdown on one charger.
func (c *Controller) SetPortTimer(id string, index, seconds int) bool {
	return c.ask(func() bool {
		d := c.devices[id]
		return d != nil && index >= 0 && index < PortCount && seconds >= 0 &&
			d.session.SetPortTimer(index, uint32(seconds))
	})
}

// SetChargingMode switches one charger's charging profile.
func (c *Controller) SetChargingMode(id string, mode int) bool {
	return c.ask(func() bool {
		d := c.devices[id]
		return d != nil && (mode == 0 || mode == 1 || mode == 4) && d.session.SetChargingMode(mode)
	})
}

// SetSetting sends a display setting to one charger: language, screenTimeout,
// brightness or screenDirection.
func (c *Controller) SetSetting(id string, kind string, value int) bool {
	return c.ask(func() bool {
		d := c.devices[id]
		if d == nil {
			return false
		}
		var command uint16
		switch kind {
		case "language":
			command = CmdLanguage
		case "screenTimeout":
			command = CmdScreenTimeout
		case "brightness":
			command = CmdScreenBright
		case "screenDirection":
			command = CmdScreenDirection
		default:
			return false
		}
		if value < 0 || value > 255 {
			return false
		}
		return d.session.SendSetting(command, byte(value))
	})
}

// SetPortTimerOn remembers whether one port's countdown is on.
func (c *Controller) SetPortTimerOn(id string, index int, on bool) {
	key := portKey(id, index)
	_ = c.store.Update(func(p *store.Prefs) {
		if p.PortTimers == nil {
			p.PortTimers = make(map[string]bool)
		}
		p.PortTimers[key] = on
	})
	c.call(func() { c.publish() })
}

func (c *Controller) UploadCover(id string, data []byte) bool {
	return c.ask(func() bool {
		device := c.devices[id]
		return device != nil && len(device.pending) == 0 && !device.awaitingAck && device.session.StartCover(data)
	})
}

func (c *Controller) CancelCover(id string) {
	c.call(func() {
		if device := c.devices[id]; device != nil {
			device.session.CancelCover()
		}
	})
}

func portKey(id string, index int) string {
	return fmt.Sprintf("%s/C%d", id, index+1)
}

// MARK: presentation

func (c *Controller) publish() {
	prefs := c.store.Prefs()
	snap := Snapshot{
		Scanning:   c.scanning,
		State:      c.state,
		StatusText: c.statusText,
	}
	for _, id := range c.order {
		if d := c.devices[id]; d != nil {
			snap.Devices = append(snap.Devices, d.view(prefs))
		}
	}
	for _, n := range c.nearby {
		name := n.name
		if dev, ok := prefs.Device(n.id); ok && dev.CustomName != "" {
			name = dev.CustomName
		}
		advertised := ""
		if name != n.name {
			advertised = n.name
		}
		if name == "" {
			name = "Anker 充电器"
		}
		snap.Nearby = append(snap.Nearby, NearbyDevice{
			ID:             n.id,
			Name:           name,
			AdvertisedName: advertised,
			Added:          c.devices[n.id] != nil,
			RSSI:           n.rssi,
		})
	}
	snap.Logs = append([]string(nil), c.logs...)

	c.mu.Lock()
	c.snap = snap
	onChange := c.onChange
	c.mu.Unlock()

	if onChange != nil {
		onChange()
	}
}

func (c *Controller) logf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	line := time.Now().Format("15:04:05.000 ") + message
	c.logs = append(c.logs, line)
	if len(c.logs) > maxLogs {
		c.logs = c.logs[len(c.logs)-maxLogs:]
	}
	if c.logFile != nil {
		if _, err := c.logFile.WriteString(line + "\n"); err == nil {
			_ = c.logFile.Sync()
		}
	}
	c.publish()
}

func orUnnamed(name string) string {
	if name == "" {
		return "未命名设备"
	}
	return name
}
