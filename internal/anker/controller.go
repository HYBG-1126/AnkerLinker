// Package anker drives the A2687 charger over Bluetooth: discovery, link
// management, the secure session and the telemetry the UI shows.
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
	scanWindow               = 8 * time.Second
	connectTimeout           = 12 * time.Second
	rememberedConnectTimeout = 15 * time.Second
	handshakeWatchdog        = 25 * time.Second
	staleGrace               = 20 * time.Second
	writePace                = 12 * time.Millisecond
	historyLimit             = 48
	maxLogs                  = 300
	maxLogFileBytes          = 2 << 20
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
	Disconnect() error
	DiscoverServices() error
	DiscoverDetails(serviceUUID string) error
	SetNotify(serviceUUID string, charUUID string, enable bool) error
	Write(serviceUUID string, charUUID string, data []byte, withResponse bool) error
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

// Snapshot is the state the UI reads, safe to take from any goroutine.
type Snapshot struct {
	State        string
	StatusText   string
	Linked       bool
	SessionReady bool
	Reconnecting bool
	HasDevice    bool
	Paired       bool
	Scanning     bool
	Connecting   bool
	DeviceName   string
	DisplayName  string
	Serial       string
	Firmware     string
	MAC          string
	Model        string
	CustomName   string
	Ports        [PortCount]PortView
	TotalPower   OptFloat
	History      []float64
	PortHistory  [PortCount][]float64
	ChargingMode int
	HasTelemetry bool
	Nearby       []NearbyDevice
	Logs         []string
}

// PortTimers is the per-port countdown preference, keyed "C1".."C3".
func (s Snapshot) PortTimers() map[string]bool {
	out := make(map[string]bool, PortCount)
	for _, p := range s.Ports {
		out[p.ID] = p.TimerOn
	}
	return out
}

type nearbyState struct {
	id       string
	name     string
	rssi     int
	identity bool
}

// Controller owns the BLE link and the session on one event-loop goroutine.
type Controller struct {
	central Central
	store   *store.Store
	session *Session
	decoder FrameStreamDecoder

	logFile *os.File

	mu       sync.Mutex
	snap     Snapshot
	onChange func()

	inbox  chan func()
	done   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	closed bool

	// The following live on the event loop only.
	centralState     ble.State
	wantScan         bool
	userDisconnected bool
	forgotten        bool
	reconnecting     bool
	missCount        int
	connID           string
	targetName       string
	targetRemembered bool
	linkUp           bool
	writeReady       bool
	writeNoResponse  bool
	sessionStarted   bool
	awaitingAck      bool
	pending          [][]byte

	state      string
	statusText string
	hasDevice  bool
	advertised string
	customName string
	identity   DeviceIdentity

	ports        [PortCount]PortTelemetry
	totalPower   *float64
	chargingMode int
	hasTelemetry bool
	history      []float64
	portHistory  [PortCount][]float64
	nearby       []nearbyState
	logs         []string

	connectToken   uint64
	handshakeToken uint64
	staleToken     uint64
	scanToken      uint64
	retryToken     uint64
	writeToken     uint64
	notifyToken    uint64
}

// New builds a controller around a BLE transport, with persisted state in
// st and a log file at logPath (empty disables the file).
func New(central Central, st *store.Store, logPath string) *Controller {
	c := &Controller{
		central:      central,
		store:        st,
		state:        "idle",
		statusText:   "正在启动蓝牙…",
		chargingMode: -1,
	}
	c.session = &Session{
		Send:     c.queueWrite,
		Schedule: c.after,
		Log:      func(message string) { c.logf("%s", message) },
		OnPhase:  c.onPhase,
		OnID:     c.onIdentity,
		OnData:   c.applyTelemetry,
	}
	prefs := st.Prefs()
	c.forgotten = prefs.Forgotten
	if logPath != "" {
		c.openLog(logPath)
	}
	return c
}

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
	s := c.snap
	return s
}

// Start runs the event loop and starts the Bluetooth transport.
func (c *Controller) Start() {
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.inbox = make(chan func(), 256)
	c.done = make(chan struct{})
	go c.run()
	go c.consumeEvents()
	c.call(func() {
		c.logf("AnkerLinker 启动")
		if c.forgotten {
			c.userDisconnected = true
			c.setState("idle", "尚未添加设备")
		}
		c.scan()
		c.publish()
	})
}

// Stop shuts the transport down.
func (c *Controller) Stop() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
	}
	select {
	case c.inbox <- func() {
		c.teardown()
		_ = c.central.Shutdown()
	}:
	case <-c.done:
	}
	close(c.done)
	if c.logFile != nil {
		_ = c.logFile.Close()
	}
}

func (c *Controller) run() {
	for {
		select {
		case f := <-c.inbox:
			f()
		case <-c.done:
			return
		}
	}
}

// call runs f on the event loop; it returns without running when the
// controller is stopped.
func (c *Controller) call(f func()) {
	select {
	case <-c.done:
	case c.inbox <- f:
	}
}

func (c *Controller) ask(f func() bool) bool {
	ch := make(chan bool, 1)
	select {
	case <-c.done:
		return false
	case c.inbox <- func() { ch <- f() }:
	}
	return <-ch
}

// after schedules f on the event loop; the token bumps cancel earlier ones.
func (c *Controller) after(d time.Duration, f func()) {
	time.AfterFunc(d, func() { c.call(f) })
}

func (c *Controller) later(token *uint64, d time.Duration, f func()) {
	*token = *token + 1
	gen := *token
	time.AfterFunc(d, func() {
		c.call(func() {
			if *token == gen {
				f()
			}
		})
	})
}

func cancelToken(token *uint64) { *token = *token + 1 }

func (c *Controller) consumeEvents() {
	for ev, err := range c.central.Events(c.ctx) {
		if err != nil {
			err := err
			c.call(func() { c.logf("蓝牙事件流结束：%v", err) })
			return
		}
		ev := ev
		c.call(func() { c.handleEvent(ev) })
	}
}

func (c *Controller) handleEvent(ev ble.Event) {
	switch ev.Kind {
	case ble.KindState:
		c.onState(ev.State)
	case ble.KindDiscovered:
		c.onDiscovered(ev)
	case ble.KindConnected:
		c.onConnected(ev)
	case ble.KindDisconnected:
		c.onDisconnected(ev)
	case ble.KindServices:
		c.onServices(ev)
	case ble.KindDetails:
		c.onDetails(ev)
	case ble.KindNotification:
		c.onNotification(ev)
	case ble.KindWritten:
		if c.awaitingAck {
			c.awaitingAck = false
			c.flushWrites()
		}
	case ble.KindFailure:
		c.onFailure(ev)
	}
}

// MARK: state

func (c *Controller) onState(state ble.State) {
	c.centralState = state
	switch state {
	case ble.StatePoweredOn:
		if c.wantScan && !c.userDisconnected && c.connID == "" && !c.linkUp {
			c.wantScan = false
			c.scan()
		}
	case ble.StatePoweredOff:
		c.setState("bluetoothOff", "蓝牙已关闭，请打开蓝牙")
	case ble.StateUnauthorized:
		c.setState("denied", "未获得蓝牙权限，请在“系统设置 > 隐私与安全性 > 蓝牙”中允许 AnkerLinker")
	case ble.StateUnsupported:
		c.setState("denied", "此设备不支持蓝牙低功耗")
	}
	c.publish()
}

func (c *Controller) setState(state, text string) {
	c.state = state
	c.statusText = text
	c.publish()
}

// MARK: discovery

func (c *Controller) scan() {
	if c.userDisconnected || c.linkUp || c.connID != "" {
		return
	}
	cancelToken(&c.retryToken)
	if c.centralState != ble.StatePoweredOn {
		c.wantScan = true
		switch c.centralState {
		case ble.StatePoweredOff:
			c.setState("bluetoothOff", "蓝牙已关闭，请打开蓝牙")
		case ble.StateUnauthorized:
			c.setState("denied", "未获得蓝牙权限，请在“系统设置 > 隐私与安全性 > 蓝牙”中允许 AnkerLinker")
		}
		c.later(&c.retryToken, 5*time.Second, c.scan)
		return
	}
	prefs := c.store.Prefs()
	c.customName = prefs.CustomNames[prefs.RememberedID]
	if prefs.RememberedID != "" {
		c.targetRemembered = true
		c.connectTo(prefs.RememberedID, prefs.RememberedName, "已记住的设备")
		return
	}
	c.startDiscovery()
}

func (c *Controller) startDiscovery() {
	if c.userDisconnected || c.linkUp || c.connID != "" {
		return
	}
	c.nearby = nil
	if !c.reconnecting {
		c.setState("scanning", "正在扫描附近的安克充电器…")
	}
	c.logf("开始扫描 %d 秒（按 FF09 服务与名称匹配）", int(scanWindow/time.Second))
	if err := c.central.Scan(AdvertisedSvc); err != nil {
		c.logf("扫描出错：%v", err)
		c.scheduleRetry("扫描出错", nil)
		return
	}
	c.publish()
	c.later(&c.scanToken, scanWindow, func() {
		_ = c.central.StopScan()
		if c.linkUp || c.connID != "" || c.userDisconnected {
			return
		}
		if c.forgotten {
			c.setState("idle", "搜索结束")
			return
		}
		c.logf("扫描窗口结束，未发现充电器")
		c.scheduleRetry("未发现充电器", nil)
	})
}

func (c *Controller) onDiscovered(ev ble.Event) {
	name := ev.Name
	known := false
	for i := range c.nearby {
		if c.nearby[i].id == ev.ID {
			c.nearby[i].rssi = ev.RSSI
			if name != "" {
				c.nearby[i].name = name
			}
			known = true
		}
	}
	if !known && name != "" {
		c.nearby = append(c.nearby, nearbyState{id: ev.ID, name: name, rssi: ev.RSSI})
	}
	c.publish()
	if c.connID != "" || c.forgotten || c.linkUp {
		return
	}
	c.logf("匹配到 %s（RSSI %d）", name, ev.RSSI)
	_ = c.central.StopScan()
	cancelToken(&c.scanToken)
	c.remember(ev.ID, name)
	c.targetRemembered = false
	c.connectTo(ev.ID, name, "扫描")
}

func (c *Controller) remember(id, name string) {
	_ = c.store.Update(func(p *store.Prefs) {
		p.RememberedID = id
		p.RememberedName = name
	})
}

func (c *Controller) connectTo(id, name, source string) {
	c.teardown()
	c.connID = id
	c.targetName = name
	c.logf("正在连接 %s（%s，%s）", orUnnamed(name), source, id)
	if !c.reconnecting {
		c.setState("connecting", "正在连接充电器…")
	}
	timeout := connectTimeout
	if c.targetRemembered {
		timeout = rememberedConnectTimeout
	}
	c.later(&c.connectToken, timeout, func() {
		c.logf("连接超时")
		remembered := c.targetRemembered
		c.teardown()
		if remembered {
			c.startDiscovery()
		} else {
			c.scheduleRetry("连接超时", nil)
		}
	})
	if err := c.central.Connect(id); err != nil {
		c.logf("连接失败：%v", err)
		remembered := c.targetRemembered
		unknown := strings.Contains(err.Error(), "未找到")
		c.teardown()
		if remembered && unknown {
			c.startDiscovery()
		} else {
			c.scheduleRetry("连接失败", nil)
		}
	}
}

// MARK: link

func (c *Controller) onConnected(ev ble.Event) {
	cancelToken(&c.connectToken)
	c.linkUp = true
	c.hasDevice = true
	c.missCount = 0
	c.connID = ev.ID
	if ev.Name != "" {
		c.advertised = ev.Name
	} else {
		c.advertised = c.targetName
	}
	c.logf("蓝牙链路已建立，正在发现服务")
	if !c.reconnecting {
		c.setState("discovering", "正在读取充电器服务…")
	}
	c.later(&c.handshakeToken, handshakeWatchdog, func() {
		if !c.session.IsReady() {
			c.onLinkLost("会话建立超时")
		}
	})
	if err := c.central.DiscoverServices(); err != nil {
		c.onLinkLost("发现服务失败：" + err.Error())
	}
	c.publish()
}

func (c *Controller) onServices(ev ble.Event) {
	has := false
	for _, s := range ev.Services {
		if strings.EqualFold(s, ServiceUUID) {
			has = true
		}
	}
	if !has {
		c.logf("未找到安克私有服务，设备可能不是 A2687")
		c.onLinkLost("未找到安克服务")
		return
	}
	c.logf("已发现安克私有服务，正在读取特征值")
	if err := c.central.DiscoverDetails(ServiceUUID); err != nil {
		c.onLinkLost("读取特征值失败：" + err.Error())
	}
}

func (c *Controller) onDetails(ev ble.Event) {
	var write, notify bool
	for _, ch := range ev.Characteristics {
		switch {
		case strings.EqualFold(ch.UUID, WriteUUID):
			write = true
			c.writeNoResponse = ch.WriteWithoutResponse && !ch.Write
		case strings.EqualFold(ch.UUID, NotifyUUID):
			notify = true
		}
	}
	if !write || !notify {
		c.onLinkLost("安克服务缺少读写特征值")
		return
	}
	c.writeReady = true
	c.logf("安克服务特征值就绪，正在开启通知")
	if err := c.central.SetNotify(ServiceUUID, NotifyUUID, true); err != nil {
		c.logf("开启通知失败：%v", err)
	}
	c.later(&c.notifyToken, notifySettle, func() {
		if !c.sessionStarted {
			c.startSession()
		}
	})
}

func (c *Controller) startSession() {
	c.sessionStarted = true
	c.decoder.Reset()
	c.logf("通知已开启，开始协议握手")
	c.session.Start()
}

func (c *Controller) onNotification(ev ble.Event) {
	if !strings.EqualFold(ev.CharUUID, NotifyUUID) {
		return
	}
	for _, frame := range c.decoder.Append(ev.Data) {
		c.session.HandleNotification(frame)
	}
}

func (c *Controller) onDisconnected(ev ble.Event) {
	if !c.linkUp && !c.sessionStarted && c.session.Phase() == PhaseIdle {
		return
	}
	reason := "充电器已断开"
	if ev.Error != "" {
		reason = "充电器已断开：" + ev.Error
	}
	c.onLinkLost(reason)
}

func (c *Controller) onFailure(ev ble.Event) {
	if c.awaitingAck && strings.EqualFold(ev.CharUUID, WriteUUID) {
		c.awaitingAck = false
		c.logf("写入失败：%s", ev.Error)
		c.flushWrites()
		return
	}
	if c.linkUp && c.sessionStarted {
		c.onLinkLost("蓝牙错误：" + ev.Error)
		return
	}
	if c.linkUp {
		c.onLinkLost("蓝牙错误：" + ev.Error)
		return
	}
	c.logf("连接失败：%s", ev.Error)
	c.teardown()
	if c.targetRemembered {
		c.startDiscovery()
	} else {
		c.scheduleRetry("连接失败", nil)
	}
}

func (c *Controller) onPhase(phase Phase, message string) {
	switch phase {
	case PhaseReady:
		cancelToken(&c.handshakeToken)
		cancelToken(&c.staleToken)
		c.reconnecting = false
		c.missCount = 0
		c.setState("ready", message)
	case PhaseHandshaking:
		c.setState("handshaking", message)
	case PhaseError:
		c.onLinkLost(message)
	case PhaseIdle:
		c.publish()
	}
}

func (c *Controller) onLinkLost(reason string) {
	if !c.linkUp && !c.sessionStarted && c.session.Phase() == PhaseIdle {
		return
	}
	hadDevice := c.hasDevice
	c.logf("连接中断：%s", reason)
	c.teardown()
	if c.userDisconnected {
		return
	}
	if hadDevice {
		c.reconnecting = true
		c.targetRemembered = true
		c.setState("reconnecting", "与充电器的连接中断，正在自动重连…")
		c.later(&c.staleToken, staleGrace, func() {
			if c.session.IsReady() {
				return
			}
			c.clearDeviceData()
			c.setState("waiting", "正在寻找充电器…")
		})
		reconnectDelay := time.Second
		c.scheduleRetry(reason, &reconnectDelay)
	} else {
		c.scheduleRetry(reason, nil)
	}
}

func (c *Controller) scheduleRetry(reason string, override *time.Duration) {
	if c.userDisconnected {
		return
	}
	var delay time.Duration
	if override != nil {
		delay = *override
	} else {
		idx := c.missCount
		if idx >= len(backoffSeconds) {
			idx = len(backoffSeconds) - 1
		}
		delay = time.Duration(backoffSeconds[idx]) * time.Second
		c.missCount++
	}
	c.logf("%s，%d 秒后重试", reason, int(delay/time.Second))
	if !c.reconnecting {
		c.setState("waiting", fmt.Sprintf("未找到充电器，%d 秒后自动重试", int(delay/time.Second)))
	}
	c.later(&c.retryToken, delay, c.scan)
}

func (c *Controller) teardown() {
	cancelToken(&c.connectToken)
	cancelToken(&c.handshakeToken)
	cancelToken(&c.writeToken)
	cancelToken(&c.notifyToken)
	c.pending = nil
	c.awaitingAck = false
	c.sessionStarted = false
	c.decoder.Reset()
	c.session.Stop()
	c.writeReady = false
	c.linkUp = false
	if c.connID != "" {
		_ = c.central.Disconnect()
	}
	c.connID = ""
	c.publish()
}

func (c *Controller) clearDeviceData() {
	c.hasDevice = false
	c.reconnecting = false
	c.advertised = ""
	c.identity = DeviceIdentity{}
	for i := range c.ports {
		c.ports[i] = PortTelemetry{}
	}
	c.totalPower = nil
	c.chargingMode = -1
	c.hasTelemetry = false
	c.history = nil
	for i := range c.portHistory {
		c.portHistory[i] = nil
	}
	c.publish()
}

// MARK: writes

func (c *Controller) queueWrite(frame []byte) {
	c.pending = append(c.pending, frame)
	c.flushWrites()
}

func (c *Controller) flushWrites() {
	if !c.writeReady || len(c.pending) == 0 || c.awaitingAck {
		return
	}
	frame := c.pending[0]
	c.pending = c.pending[1:]
	withResponse := !c.writeNoResponse
	if err := c.central.Write(ServiceUUID, WriteUUID, frame, withResponse); err != nil {
		c.logf("写入失败：%v", err)
		c.pending = nil
		c.awaitingAck = false
		return
	}
	if withResponse {
		c.awaitingAck = true
		return
	}
	if len(c.pending) > 0 {
		c.later(&c.writeToken, writePace, c.flushWrites)
	}
}

// MARK: telemetry

func (c *Controller) onIdentity(id DeviceIdentity) {
	if id.ProductName != "" {
		c.identity.ProductName = id.ProductName
	}
	if id.Serial != "" {
		c.identity.Serial = id.Serial
	}
	if id.Firmware != "" {
		c.identity.Firmware = id.Firmware
	}
	if id.MAC != "" {
		c.identity.MAC = id.MAC
	}
	c.loadCustomName()
	c.publish()
}

func (c *Controller) applyTelemetry(update RealtimeUpdate) {
	hasPortPatch := update.HasPortPatch()
	for i := 0; i < PortCount; i++ {
		if update.Ports[i] != nil {
			update.Ports[i].Apply(&c.ports[i])
		}
	}
	if update.TotalPower != nil {
		v := *update.TotalPower
		c.totalPower = &v
	} else if hasPortPatch {
		var sum float64
		found := false
		for _, port := range c.ports {
			if port.Power != nil {
				sum += *port.Power
				found = true
			}
		}
		if found {
			v := sum
			c.totalPower = &v
		} else {
			c.totalPower = nil
		}
	}
	if update.ChargingMode != nil {
		c.chargingMode = *update.ChargingMode
	}
	if update.TotalPower != nil {
		c.history = append(c.history, *update.TotalPower)
		if len(c.history) > historyLimit {
			c.history = c.history[len(c.history)-historyLimit:]
		}
		for i := 0; i < PortCount; i++ {
			value := 0.0
			if c.ports[i].Power != nil {
				value = *c.ports[i].Power
			}
			c.portHistory[i] = append(c.portHistory[i], value)
			if len(c.portHistory[i]) > historyLimit {
				c.portHistory[i] = c.portHistory[i][len(c.portHistory[i])-historyLimit:]
			}
		}
	}
	if hasPortPatch || update.TotalPower != nil {
		c.hasTelemetry = true
	}
	c.publish()
}

func (c *Controller) customNameKey() string {
	if c.identity.MAC != "" {
		return c.identity.MAC
	}
	return c.store.Prefs().RememberedID
}

func (c *Controller) loadCustomName() {
	key := c.customNameKey()
	if key == "" {
		return
	}
	c.customName = c.store.Prefs().CustomNames[key]
}

// MARK: actions

// ConnectNow starts scanning or connecting again after a user disconnect.
func (c *Controller) ConnectNow() {
	c.call(func() {
		if c.linkUp || c.connID != "" {
			return
		}
		c.userDisconnected = false
		c.missCount = 0
		cancelToken(&c.retryToken)
		c.scan()
	})
}

// ConnectToNearby adds and connects the charger with this identifier.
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
		c.userDisconnected = false
		cancelToken(&c.retryToken)
		cancelToken(&c.scanToken)
		_ = c.central.StopScan()
		if c.forgotten {
			c.forgotten = false
			_ = c.store.Update(func(p *store.Prefs) { p.Forgotten = false })
		}
		c.remember(found.id, found.name)
		c.targetRemembered = false
		c.connectTo(found.id, found.name, "手动选择")
	})
}

// ScanNow scans for nearby chargers again.
func (c *Controller) ScanNow() {
	c.call(func() {
		if c.linkUp || c.connID != "" {
			return
		}
		c.userDisconnected = false
		cancelToken(&c.retryToken)
		c.startDiscovery()
	})
}

// DisconnectDevice drops the link and forgets the live data.
func (c *Controller) DisconnectDevice() {
	c.call(func() {
		c.userDisconnected = true
		cancelToken(&c.retryToken)
		cancelToken(&c.staleToken)
		cancelToken(&c.scanToken)
		_ = c.central.StopScan()
		c.teardown()
		c.clearDeviceData()
		c.setState("idle", "已断开连接")
		c.logf("用户断开连接")
	})
}

// ForgetDevice disconnects and removes the charger from the list.
func (c *Controller) ForgetDevice() {
	c.call(func() {
		c.userDisconnected = true
		cancelToken(&c.retryToken)
		cancelToken(&c.staleToken)
		cancelToken(&c.scanToken)
		_ = c.central.StopScan()
		c.teardown()
		c.clearDeviceData()
		c.forgotten = true
		_ = c.store.Update(func(p *store.Prefs) {
			p.RememberedID = ""
			p.RememberedName = ""
			p.Forgotten = true
		})
		c.nearby = nil
		c.setState("idle", "设备已删除")
		c.logf("已删除设备")
		c.publish()
	})
}

// SetCustomName stores a local name for the charger; empty restores the
// default.
func (c *Controller) SetCustomName(name string) {
	c.call(func() {
		trimmed := strings.TrimSpace(name)
		key := c.customNameKey()
		if key == "" {
			c.logf("尚未连接过设备，无法保存自定义名称")
			return
		}
		_ = c.store.Update(func(p *store.Prefs) {
			if trimmed == "" {
				delete(p.CustomNames, key)
				return
			}
			if p.CustomNames == nil {
				p.CustomNames = make(map[string]string)
			}
			p.CustomNames[key] = trimmed
		})
		c.customName = trimmed
		if trimmed == "" {
			c.logf("已恢复默认设备名称")
		} else {
			c.logf("已重命名设备为 %s", trimmed)
		}
		c.publish()
	})
}

// SetPortPower switches one port.
func (c *Controller) SetPortPower(index int, on bool) bool {
	return c.ask(func() bool {
		return index >= 0 && index < PortCount && c.session.SetPortPower(index, on)
	})
}

// SetPortTimer arms one port's countdown.
func (c *Controller) SetPortTimer(index int, seconds int) bool {
	return c.ask(func() bool {
		return index >= 0 && index < PortCount && seconds >= 0 &&
			c.session.SetPortTimer(index, uint32(seconds))
	})
}

// SetChargingMode switches the charging profile.
func (c *Controller) SetChargingMode(mode int) bool {
	return c.ask(func() bool {
		return (mode == 0 || mode == 1 || mode == 4) && c.session.SetChargingMode(mode)
	})
}

// SetSetting sends a display setting: language, screenTimeout, brightness
// or screenDirection.
func (c *Controller) SetSetting(kind string, value int) bool {
	return c.ask(func() bool {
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
		return c.session.SendSetting(command, byte(value))
	})
}

// SetPortTimerOn remembers whether a port's countdown is on.
func (c *Controller) SetPortTimerOn(index int, on bool) {
	key := fmt.Sprintf("C%d", index+1)
	_ = c.store.Update(func(p *store.Prefs) {
		if p.PortTimers == nil {
			p.PortTimers = make(map[string]bool)
		}
		p.PortTimers[key] = on
	})
	c.call(func() { c.publish() })
}

// MARK: presentation

func (c *Controller) deviceName() string {
	if c.identity.ProductName != "" {
		return c.identity.ProductName
	}
	return c.advertised
}

func (c *Controller) designModel() string {
	if !c.hasDevice {
		return ""
	}
	if name := c.identity.ProductName; name != "" {
		upper := strings.ToUpper(name)
		if idx := strings.Index(upper, "A2687"); idx >= 0 {
			return "A2687"
		}
	}
	return "A2687"
}

func (c *Controller) displayName() string {
	if !c.hasDevice {
		return ""
	}
	if c.customName != "" {
		return c.customName
	}
	if c.designModel() == "A2687" {
		return "160W Prime Charger"
	}
	return c.deviceName()
}

func (c *Controller) portViews() [PortCount]PortView {
	prefs := c.store.Prefs()
	var views [PortCount]PortView
	for i := 0; i < PortCount; i++ {
		port := c.ports[i]
		plugged := false
		if port.CableCode != nil {
			plugged = !strings.HasPrefix(*port.CableCode, "03")
		} else if port.Power != nil {
			plugged = *port.Power > 0.2
		}
		views[i] = PortView{
			Index:    i,
			ID:       fmt.Sprintf("C%d", i+1),
			OutputOn: port.OutputOn,
			Plugged:  c.hasTelemetry && plugged,
			Power:    floatOpt(port.Power),
			Voltage:  floatOpt(port.Voltage),
			Current:  floatOpt(port.Current),
			Cable:    stringOpt(port.Cable),
			Charging: stringOpt(port.Charging),
			TimerOn:  prefs.PortTimers[fmt.Sprintf("C%d", i+1)],
		}
	}
	return views
}

func floatOpt(v *float64) OptFloat {
	if v == nil {
		return OptFloat{}
	}
	return OptFloat{Set: true, Value: v}
}

func stringOpt(v *string) OptString {
	if v == nil {
		return OptString{}
	}
	return OptString{Set: true, Value: v}
}

func (c *Controller) publish() {
	ports := c.portViews()
	prefs := c.store.Prefs()

	snap := Snapshot{
		State:        c.state,
		StatusText:   c.statusText,
		Linked:       c.linkUp || c.session.Phase() != PhaseIdle,
		SessionReady: c.session.IsReady(),
		Reconnecting: c.reconnecting,
		HasDevice:    c.hasDevice,
		Paired:       !c.forgotten,
		Scanning:     c.state == "scanning",
		Connecting:   c.connID != "" && !c.linkUp,
		DeviceName:   c.deviceName(),
		DisplayName:  c.displayName(),
		Serial:       c.identity.Serial,
		Firmware:     c.identity.Firmware,
		MAC:          c.identity.MAC,
		Model:        c.designModel(),
		CustomName:   c.customName,
		Ports:        ports,
		ChargingMode: c.chargingMode,
		HasTelemetry: c.hasTelemetry,
	}

	if c.totalPower != nil {
		v := *c.totalPower
		snap.TotalPower = OptFloat{Set: true, Value: &v}
	}
	snap.History = append([]float64(nil), c.history...)
	for i := 0; i < PortCount; i++ {
		snap.PortHistory[i] = append([]float64(nil), c.portHistory[i]...)
	}

	remembered := prefs.RememberedID
	for _, n := range c.nearby {
		name := prefs.CustomNames[n.id]
		if name == "" && n.id == remembered {
			name = c.customName
		}
		if name == "" {
			name = "160W Prime Charger"
		}
		advertised := ""
		if name != n.name {
			advertised = n.name
		}
		snap.Nearby = append(snap.Nearby, NearbyDevice{
			ID:             n.id,
			Name:           name,
			AdvertisedName: advertised,
			Added:          !c.forgotten && n.id == remembered,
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
