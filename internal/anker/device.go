package anker

import (
	"fmt"
	"strings"
	"time"

	"ankerlinker/internal/store"
	"ankerlinker/modules/ble"
)

// linkDevice is one charger's link and secure session. Every field lives on
// the controller's event loop.
type linkDevice struct {
	c *Controller

	id         string
	name       string
	customName string
	identity   DeviceIdentity
	cover      CoverStatus

	session *Session
	decoder FrameStreamDecoder

	autoConnect   bool
	everConnected bool

	state      linkState
	statusText string

	reconnecting bool
	missCount    int

	linkUp          bool
	writeReady      bool
	writeNoResponse bool
	sessionStarted  bool
	awaitingAck     bool
	pending         [][]byte

	ports             [PortCount]PortTelemetry
	totalPower        *float64
	chargingMode      int
	screenTimeout     int
	screenBrightness  int
	screenDirection   int
	gyroscopeOn       bool
	hasScreenSettings bool
	hasTelemetry      bool
	history           []float64
	portHistory       [PortCount][]float64

	connectToken   uint64
	handshakeToken uint64
	staleToken     uint64
	retryToken     uint64
	writeToken     uint64
	notifyToken    uint64
}

func (d *linkDevice) later(token *uint64, delay time.Duration, f func()) {
	d.c.later(token, delay, f)
}

func newLinkDevice(c *Controller, dev store.Device) *linkDevice {
	d := &linkDevice{
		c:            c,
		id:           dev.ID,
		name:         dev.Name,
		customName:   dev.CustomName,
		autoConnect:  true,
		state:        linkIdle,
		statusText:   "未连接",
		chargingMode: -1,
	}
	d.session = &Session{
		Send:     d.queueWrite,
		Schedule: c.after,
		Log:      func(message string) { d.logf("%s", message) },
		OnPhase:  d.onPhase,
		OnID:     d.onIdentity,
		OnData:   d.applyTelemetry,
		OnCover: func(status CoverStatus) {
			d.cover = status
			if !status.Busy {
				d.pending = nil
			}
			c.publish()
		},
	}
	return d
}

func (d *linkDevice) logf(format string, args ...any) {
	d.c.logf("[%s] %s", d.label(), fmt.Sprintf(format, args...))
}

func (d *linkDevice) label() string {
	switch {
	case d.customName != "":
		return d.customName
	case d.identity.ProductName != "":
		return d.identity.ProductName
	case d.name != "":
		return d.name
	}
	return "充电器"
}

// MARK: connecting

// connectNow clears the backoff and connects because the user asked.
func (d *linkDevice) connectNow(source string) {
	d.autoConnect = true
	d.missCount = 0
	cancelToken(&d.retryToken)
	d.beginConnect(source)
}

func (d *linkDevice) beginConnect(source string) {
	if !d.autoConnect || d.linkUp || d.state == linkConnecting {
		return
	}
	if d.c.centralState != ble.StatePoweredOn {
		d.state = linkWaiting
		d.statusText = bleStatusText(d.c.centralState)
		d.c.publish()
		d.later(&d.retryToken, 5*time.Second, func() { d.beginConnect(source) })
		return
	}
	d.state = linkConnecting
	d.statusText = "正在连接充电器…"
	d.logf("正在连接（%s）", source)
	d.later(&d.connectToken, connectTimeout, func() {
		d.logf("连接超时")
		d.teardown()
		d.retry("连接超时", nil)
	})
	if err := d.c.central.Connect(d.id); err != nil {
		d.logf("连接失败：%v", err)
		d.teardown()
		d.retry("连接失败", nil)
	}
	d.c.publish()
}

func (d *linkDevice) onConnected(ev ble.Event) {
	cancelToken(&d.connectToken)
	d.linkUp = true
	d.everConnected = true
	d.reconnecting = false
	if ev.Name != "" {
		d.name = ev.Name
	}
	d.state = linkDiscovering
	d.statusText = "正在读取充电器服务…"
	d.logf("蓝牙链路已建立，正在发现服务")
	d.later(&d.handshakeToken, handshakeWatchdog, func() {
		if !d.session.IsReady() {
			d.onLinkLost("会话建立超时")
		}
	})
	if err := d.c.central.DiscoverServices(d.id); err != nil {
		d.onLinkLost("发现服务失败：" + err.Error())
	}
	d.c.publish()
}

func (d *linkDevice) onServices(ev ble.Event) {
	has := false
	for _, s := range ev.Services {
		if strings.EqualFold(s, ServiceUUID) {
			has = true
		}
	}
	if !has {
		d.logf("未找到安克私有服务，设备可能不是 A2687")
		d.onLinkLost("未找到安克服务")
		return
	}
	d.logf("已发现安克私有服务，正在读取特征值")
	if err := d.c.central.DiscoverDetails(d.id, ServiceUUID); err != nil {
		d.onLinkLost("读取特征值失败：" + err.Error())
	}
}

func (d *linkDevice) onDetails(ev ble.Event) {
	var write, notify bool
	for _, ch := range ev.Characteristics {
		switch {
		case strings.EqualFold(ch.UUID, WriteUUID):
			write = true
			d.writeNoResponse = ch.WriteWithoutResponse && !ch.Write
		case strings.EqualFold(ch.UUID, NotifyUUID):
			notify = true
		}
	}
	if !write || !notify {
		d.onLinkLost("安克服务缺少读写特征值")
		return
	}
	d.writeReady = true
	d.logf("安克服务特征值就绪，正在开启通知")
	if err := d.c.central.SetNotify(d.id, ServiceUUID, NotifyUUID, true); err != nil {
		d.logf("开启通知失败：%v", err)
	}
	d.later(&d.notifyToken, notifySettle, func() {
		if !d.sessionStarted {
			d.startSession()
		}
	})
}

func (d *linkDevice) startSession() {
	d.sessionStarted = true
	d.decoder.Reset()
	d.state = linkHandshaking
	d.statusText = "正在建立安克安全会话…"
	d.logf("通知已开启，开始协议握手")
	d.session.Start()
}

func (d *linkDevice) onNotification(ev ble.Event) {
	if !strings.EqualFold(ev.CharUUID, NotifyUUID) {
		return
	}
	for _, frame := range d.decoder.Append(ev.Data) {
		d.session.HandleNotification(frame)
	}
}

func (d *linkDevice) onDisconnected(ev ble.Event) {
	if !d.linkUp && !d.sessionStarted && d.session.Phase() == PhaseIdle {
		return
	}
	reason := "充电器已断开"
	if ev.Error != "" {
		reason = "充电器已断开：" + ev.Error
	}
	d.onLinkLost(reason)
}

func (d *linkDevice) onFailure(ev ble.Event) {
	if d.awaitingAck && strings.EqualFold(ev.CharUUID, WriteUUID) {
		d.awaitingAck = false
		d.logf("写入失败：%s", ev.Error)
		d.flushWrites()
		return
	}
	if d.linkUp {
		d.onLinkLost("蓝牙错误：" + ev.Error)
		return
	}
	d.logf("连接失败：%s", ev.Error)
	d.teardown()
	d.retry("连接失败", nil)
}

func (d *linkDevice) onPhase(phase Phase, message string) {
	switch phase {
	case PhaseReady:
		cancelToken(&d.handshakeToken)
		cancelToken(&d.staleToken)
		d.reconnecting = false
		d.missCount = 0
		d.state = linkReady
		d.statusText = message
	case PhaseHandshaking:
		d.state = linkHandshaking
		d.statusText = message
	case PhaseError:
		d.onLinkLost(message)
	case PhaseIdle:
		d.c.publish()
	}
}

func (d *linkDevice) onLinkLost(reason string) {
	if !d.linkUp && !d.sessionStarted && d.session.Phase() == PhaseIdle {
		return
	}
	hadLink := d.everConnected
	d.logf("连接中断：%s", reason)
	d.teardown()
	if !d.autoConnect {
		return
	}
	if hadLink {
		d.reconnecting = true
		d.state = linkReconnecting
		d.statusText = "与充电器的连接中断，正在自动重连…"
		d.c.publish()
		d.later(&d.staleToken, staleGrace, func() {
			if d.session.IsReady() {
				return
			}
			d.clearData()
			d.state = linkWaiting
			d.statusText = "正在寻找充电器…"
			d.c.publish()
		})
		reconnectDelay := time.Second
		d.retry(reason, &reconnectDelay)
		return
	}
	d.retry(reason, nil)
}

func (d *linkDevice) retry(reason string, override *time.Duration) {
	if !d.autoConnect {
		return
	}
	var delay time.Duration
	if override != nil {
		delay = *override
	} else {
		idx := d.missCount
		if idx >= len(backoffSeconds) {
			idx = len(backoffSeconds) - 1
		}
		delay = time.Duration(backoffSeconds[idx]) * time.Second
		d.missCount++
	}
	d.logf("%s，%d 秒后重试", reason, int(delay/time.Second))
	if !d.reconnecting {
		d.state = linkWaiting
		d.statusText = fmt.Sprintf("未找到充电器，%d 秒后自动重试", int(delay/time.Second))
	}
	d.c.publish()
	d.later(&d.retryToken, delay, func() { d.beginConnect("自动重试") })
	d.c.startScan()
}

func (d *linkDevice) teardown() {
	cancelToken(&d.connectToken)
	cancelToken(&d.handshakeToken)
	cancelToken(&d.writeToken)
	cancelToken(&d.notifyToken)
	d.pending = nil
	d.awaitingAck = false
	d.sessionStarted = false
	d.decoder.Reset()
	wasActive := d.linkUp || d.state == linkConnecting
	d.session.Stop()
	d.writeReady = false
	d.linkUp = false
	if wasActive {
		_ = d.c.central.Disconnect(d.id)
	}
	d.state = linkIdle
	d.c.publish()
}

func (d *linkDevice) clearData() {
	d.everConnected = false
	d.reconnecting = false
	d.identity = DeviceIdentity{}
	for i := range d.ports {
		d.ports[i] = PortTelemetry{}
	}
	d.totalPower = nil
	d.chargingMode = -1
	d.hasTelemetry = false
	d.history = nil
	for i := range d.portHistory {
		d.portHistory[i] = nil
	}
}

// MARK: writes

func (d *linkDevice) queueWrite(frame []byte) {
	d.pending = append(d.pending, frame)
	d.flushWrites()
}

func (d *linkDevice) flushWrites() {
	if !d.writeReady || len(d.pending) == 0 || d.awaitingAck {
		return
	}
	frame := d.pending[0]
	d.pending = d.pending[1:]
	withResponse := !d.writeNoResponse
	if err := d.c.central.Write(d.id, ServiceUUID, WriteUUID, frame, withResponse); err != nil {
		d.session.endCover("蓝牙写入失败："+err.Error(), false)
		d.logf("写入失败：%v", err)
		d.pending = nil
		d.awaitingAck = false
		return
	}
	if withResponse {
		d.awaitingAck = true
		return
	}
	if len(d.pending) > 0 {
		d.later(&d.writeToken, writePace, d.flushWrites)
	}
}

// MARK: telemetry

func (d *linkDevice) onIdentity(id DeviceIdentity) {
	if id.ProductName != "" {
		d.identity.ProductName = id.ProductName
	}
	if id.Serial != "" {
		d.identity.Serial = id.Serial
	}
	if id.Firmware != "" {
		d.identity.Firmware = id.Firmware
	}
	if id.MAC != "" {
		d.identity.MAC = id.MAC
	}
	if id.ProductCode != "" {
		d.identity.ProductCode = id.ProductCode
	}
	d.loadCustomName()
	d.c.publish()
}

func (d *linkDevice) applyTelemetry(update RealtimeUpdate) {
	if update.ProductCode != nil {
		d.identity.ProductCode = *update.ProductCode
	}
	hasPortPatch := update.HasPortPatch()
	for i := 0; i < PortCount; i++ {
		if update.Ports[i] != nil {
			update.Ports[i].Apply(&d.ports[i])
		}
	}
	if update.TotalPower != nil {
		v := *update.TotalPower
		d.totalPower = &v
	} else if hasPortPatch {
		var sum float64
		found := false
		for _, port := range d.ports {
			if port.Power != nil {
				sum += *port.Power
				found = true
			}
		}
		if found {
			v := sum
			d.totalPower = &v
		} else {
			d.totalPower = nil
		}
	}
	if update.ChargingMode != nil {
		d.chargingMode = *update.ChargingMode
	}
	if update.ScreenTimeout != nil {
		d.screenTimeout = *update.ScreenTimeout
		d.hasScreenSettings = true
	}
	if update.ScreenBrightness != nil {
		d.screenBrightness = *update.ScreenBrightness
		d.hasScreenSettings = true
	}
	if update.ScreenDirection != nil {
		d.screenDirection = *update.ScreenDirection
		d.hasScreenSettings = true
	}
	if update.GyroscopeOn != nil {
		d.gyroscopeOn = *update.GyroscopeOn
		d.hasScreenSettings = true
	}
	if update.TotalPower != nil {
		d.history = append(d.history, *update.TotalPower)
		if len(d.history) > historyLimit {
			d.history = d.history[len(d.history)-historyLimit:]
		}
		for i := 0; i < PortCount; i++ {
			value := 0.0
			if d.ports[i].Power != nil {
				value = *d.ports[i].Power
			}
			d.portHistory[i] = append(d.portHistory[i], value)
			if len(d.portHistory[i]) > historyLimit {
				d.portHistory[i] = d.portHistory[i][len(d.portHistory[i])-historyLimit:]
			}
		}
	}
	if hasPortPatch || update.TotalPower != nil {
		d.hasTelemetry = true
	}
	d.c.publish()
}

func (d *linkDevice) loadCustomName() {
	if dev, ok := d.c.store.Prefs().Device(d.id); ok {
		d.customName = dev.CustomName
	}
}

// MARK: presentation

func (d *linkDevice) deviceName() string {
	if d.identity.ProductName != "" {
		return d.identity.ProductName
	}
	return d.name
}

func (d *linkDevice) designModel() string {
	if !d.everConnected && d.identity.ProductName == "" {
		return ""
	}
	if name := d.identity.ProductName; name != "" {
		upper := strings.ToUpper(name)
		if idx := strings.Index(upper, "A2687"); idx >= 0 {
			return "A2687"
		}
		return "A2687"
	}
	return "A2687"
}

func (d *linkDevice) displayName() string {
	if d.customName != "" {
		return d.customName
	}
	if name := productName(d.designModel(), "zh"); name != "" {
		return name
	}
	if d.identity.ProductName != "" {
		return d.identity.ProductName
	}
	if d.name != "" {
		return d.name
	}
	return "Anker 充电器"
}

func (d *linkDevice) portViews(prefs store.Prefs) [PortCount]PortView {
	var views [PortCount]PortView
	for i := 0; i < PortCount; i++ {
		port := d.ports[i]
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
			Plugged:  d.hasTelemetry && plugged,
			Power:    floatOpt(port.Power),
			Voltage:  floatOpt(port.Voltage),
			Current:  floatOpt(port.Current),
			Cable:    stringOpt(port.Cable),
			Charging: stringOpt(port.Charging),
			TimerOn:  prefs.PortTimers[portKey(d.id, i)],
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

func (d *linkDevice) view(prefs store.Prefs) DeviceSnapshot {
	snap := DeviceSnapshot{
		Cover:             d.cover,
		ID:                d.id,
		Name:              d.name,
		DisplayName:       d.displayName(),
		CustomName:        d.customName,
		State:             string(d.state),
		StatusText:        d.statusText,
		Linked:            d.linkUp || d.session.Phase() != PhaseIdle,
		SessionReady:      d.session.IsReady(),
		Reconnecting:      d.reconnecting,
		HasDevice:         d.everConnected || d.identity.ProductName != "",
		DeviceName:        d.deviceName(),
		Serial:            d.identity.Serial,
		Firmware:          d.identity.Firmware,
		MAC:               d.identity.MAC,
		ProductCode:       d.identity.ProductCode,
		Model:             d.designModel(),
		ScreenTimeout:     d.screenTimeout,
		ScreenBrightness:  d.screenBrightness,
		ScreenDirection:   d.screenDirection,
		GyroscopeOn:       d.gyroscopeOn,
		HasScreenSettings: d.hasScreenSettings,
		Ports:             d.portViews(prefs),
		ChargingMode:      d.chargingMode,
		HasTelemetry:      d.hasTelemetry,
	}
	if d.totalPower != nil {
		v := *d.totalPower
		snap.TotalPower = OptFloat{Set: true, Value: &v}
	}
	snap.History = append([]float64(nil), d.history...)
	for i := 0; i < PortCount; i++ {
		snap.PortHistory[i] = append([]float64(nil), d.portHistory[i]...)
	}
	return snap
}

func bleStatusText(state ble.State) string {
	switch state {
	case ble.StatePoweredOff:
		return "蓝牙已关闭，请打开蓝牙"
	case ble.StateUnauthorized:
		return "未获得蓝牙权限，请在“系统设置 > 隐私与安全性 > 蓝牙”中允许 AnkerLinker"
	case ble.StateUnsupported:
		return "此设备不支持蓝牙低功耗"
	case ble.StateResetting:
		return "蓝牙正在重置…"
	}
	return "正在启动蓝牙…"
}
