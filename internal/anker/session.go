package anker

import (
	"fmt"
	"time"
)

// Phase is where the private-protocol session is.
type Phase int

const (
	PhaseIdle Phase = iota
	PhaseHandshaking
	PhaseReady
	PhaseError
)

func hex4(v uint16) string { return fmt.Sprintf("0x%04x", v) }

const (
	responseTimeout = 6 * time.Second
	heartbeatPeriod = 6 * time.Second
)

type step int

const (
	stepConnect step = iota
	stepCapability
	stepDeviceInfo
	stepSetCapability
	stepPublicKey
	stepDone
)

// Session runs the A2687 handshake, heartbeat and control commands. Every
// method runs on the controller's event-loop goroutine: the callbacks may
// post work to it, but must not call back into the session.
type Session struct {
	// Send hands a complete frame to the link's write queue.
	Send func(frame []byte)
	// Schedule runs f after d, on the event loop, unless the session was
	// stopped first.
	Schedule func(d time.Duration, f func())
	Log      func(message string)
	OnPhase  func(phase Phase, message string)
	OnID     func(identity DeviceIdentity)
	OnData   func(update RealtimeUpdate)
	OnCover  func(status CoverStatus)
	cover    *coverTransfer

	phase       Phase
	step        step
	expected    uint16
	acceptAny   bool
	generation  uint64
	pending     bool
	heartbeat   bool
	key         []byte
	nonce       []byte
	handshakeTS []byte
	keyPair     *ECDHKeyPair

	frameCount     int
	telemetryCount int
	heartbeatTick  int
	seen           map[string]bool
}

// Phase reports the current phase.
func (s *Session) Phase() Phase { return s.phase }

// IsReady reports whether the secure session is up.
func (s *Session) IsReady() bool { return s.phase == PhaseReady }

func (s *Session) emitPhase(phase Phase, message string) {
	s.phase = phase
	if s.OnPhase != nil {
		s.OnPhase(phase, message)
	}
}

func (s *Session) logf(format string, args ...any) {
	if s.Log != nil {
		s.Log(fmt.Sprintf(format, args...))
	}
}

func (s *Session) after(d time.Duration, f func()) {
	gen := s.generation
	s.Schedule(d, func() {
		if gen == s.generation {
			f()
		}
	})
}

// Start opens the secure session.
func (s *Session) Start() {
	s.Stop()
	s.generation++
	s.phase = PhaseHandshaking
	s.key = InitialKey()
	s.nonce = InitialNonce()
	pair, err := NewECDHKeyPair()
	if err != nil || len(pair.PublicCoordinates()) != 64 {
		s.fail("无法生成 P-256 客户端密钥")
		return
	}
	s.keyPair = pair
	s.handshakeTS = TimestampBytes()
	s.seen = make(map[string]bool)
	s.frameCount = 0
	s.telemetryCount = 0
	s.heartbeatTick = 0
	s.emitPhase(PhaseHandshaking, "正在建立安克安全会话…")
	s.logf("A2687：开始 AES-GCM / ECDH 会话握手")
	s.runStep(stepConnect)
}

// Stop tears the session down.
func (s *Session) Stop() {
	s.endCover("连接已断开，屏保上传未完成", false)
	s.generation++
	s.pending = false
	s.heartbeat = false
	s.key = nil
	s.nonce = nil
	s.keyPair = nil
	s.expected = 0
	s.frameCount = 0
	s.telemetryCount = 0
	s.seen = nil
	if s.phase != PhaseIdle {
		s.emitPhase(PhaseIdle, "尚未连接安克设备")
	}
}

func (s *Session) expect(command uint16, any bool) {
	s.expected = command
	s.acceptAny = any
	s.pending = true
	gen := s.generation
	s.Schedule(responseTimeout, func() {
		if gen == s.generation && s.pending {
			s.fail(fmt.Sprintf("等待设备响应 %s 超时", hex4(s.expected)))
		}
	})
}

func (s *Session) runStep(next step) {
	s.step = next
	ts := s.handshakeTS
	switch next {
	case stepConnect:
		s.expect(CmdConnect, true)
		s.sendCommand(0x01, CmdConnect, []TLV{{0xa1, ts}})
	case stepCapability:
		s.expect(CmdCapability, true)
		s.sendCommand(0x01, CmdCapability, []TLV{
			{0xa1, ts}, {0xa3, []byte{0x20}}, {0xa4, []byte{0x00, 0xf0}},
		})
	case stepDeviceInfo:
		s.expect(CmdDeviceInfo, false)
		s.sendCommand(0x01, CmdDeviceInfo, []TLV{{0xa1, ts}})
	case stepSetCapability:
		s.expect(CmdSetCapability, true)
		s.sendCommand(0x01, CmdSetCapability, []TLV{
			{0xa1, TimestampBytes()},
			{0xa3, []byte{0x20}},
			{0xa4, []byte{0x29, 0x01}},
			{0xa5, []byte{0x44}},
			{0xa6, []byte{0x02}},
		})
	case stepPublicKey:
		s.expect(CmdPublicKey, false)
		s.sendCommand(0x01, CmdPublicKey, []TLV{{0xa1, s.keyPair.PublicCoordinates()}})
	case stepDone:
	}
}

func (s *Session) handleHandshakeResponse(command uint16, plain []byte) {
	if !s.acceptAny && command != s.expected {
		return
	}
	s.pending = false
	switch s.step {
	case stepConnect:
		s.after(100*time.Millisecond, func() { s.runStep(stepCapability) })
	case stepCapability:
		s.after(100*time.Millisecond, func() { s.runStep(stepDeviceInfo) })
	case stepDeviceInfo:
		id := ExtractIdentity(plain)
		if id.ProductName != "" {
			s.logf("A2687：设备型号 %s", id.ProductName)
		}
		if id.Serial != "" {
			s.logf("A2687：设备序列号 %s", id.Serial)
		}
		if s.OnID != nil {
			s.OnID(id)
		}
		s.after(100*time.Millisecond, func() { s.runStep(stepSetCapability) })
	case stepSetCapability:
		s.after(120*time.Millisecond, func() { s.runStep(stepPublicKey) })
	case stepPublicKey:
		var device []byte
		for _, tlv := range ParseTLV(plain, tlvOffset(plain)) {
			if tlv.Type == 0xa1 && len(tlv.Value) == 64 {
				device = tlv.Value
			}
		}
		if len(device) == 0 {
			s.fail("设备公钥格式无效")
			return
		}
		shared, err := s.keyPair.SharedSecret(device)
		if err != nil {
			s.fail("ECDH 共享密钥派生失败")
			return
		}
		s.key = shared[:16]
		s.nonce = shared[16:28]
		s.step = stepDone
		s.logf("A2687：已通过 ECDH 派生会话密钥")
		s.after(120*time.Millisecond, s.finishHandshake)
	case stepDone:
	}
}

func (s *Session) finishHandshake() {
	s.sendCommand(0x01, CmdAESKey, []TLV{
		{0xa1, TimestampBytes()},
		{0xa3, fromHex("808fffff")},
		{0xa5, []byte("CST-8")},
	})
	s.after(120*time.Millisecond, func() {
		s.sendCommand(0x01, CmdUserAuth, []TLV{{0xa1, TimestampBytes()}, {0xa2, LoginID()}})
		s.after(150*time.Millisecond, func() {
			s.emitPhase(PhaseReady, "安克会话已建立，正在读取实时数据")
			s.logf("A2687：安全会话建立完成，开始接收真实遥测")
			s.requestStatus()
			s.requestTelemetry()
			s.heartbeatTick = 0
			s.heartbeat = true
			s.scheduleHeartbeat()
			s.after(800*time.Millisecond, func() {
				if s.cover != nil {
					return
				}
				s.sendCommand(0x0f, 0x020c, []TLV{
					{0xa1, []byte{0x21}}, {0xa2, []byte{0x01, 0x00}}, {0xfe, TimestampBytes()},
				})
			})
		})
	})
}

func (s *Session) scheduleHeartbeat() {
	gen := s.generation
	s.Schedule(heartbeatPeriod, func() {
		if gen != s.generation || !s.heartbeat || !s.IsReady() {
			return
		}
		s.heartbeatTick++
		if s.cover != nil {
			s.scheduleHeartbeat()
			return
		}
		if s.heartbeatTick%5 == 1 {
			s.logf("A2687：心跳 #%d，累计收到 %d 帧，解析出遥测 %d 次",
				s.heartbeatTick, s.frameCount, s.telemetryCount)
		}
		s.requestTelemetry()
		if s.heartbeatTick%2 == 0 {
			s.requestStatus()
		}
		s.scheduleHeartbeat()
	})
}

func (s *Session) fail(reason string) {
	s.endCover("连接失败："+reason, false)
	s.generation++
	s.pending = false
	s.heartbeat = false
	s.phase = PhaseError
	s.logf("A2687：会话握手失败：%s", reason)
	if s.OnPhase != nil {
		s.OnPhase(PhaseError, "安克会话握手失败："+reason)
	}
}

func (s *Session) sendCommand(group byte, command uint16, tlvs []TLV) {
	if len(s.key) == 0 {
		return
	}
	cipherText, err := AESGCMEncrypt(BuildTLV(tlvs), s.key, s.nonce, AAD())
	if err != nil || len(cipherText) == 0 {
		s.logf("A2687：加密 %s 失败", hex4(command))
		return
	}
	payload := make([]byte, 0, 5+len(cipherText))
	payload = append(payload, 0x03, 0x00, group, byte(command>>8)|0x40, byte(command))
	payload = append(payload, cipherText...)
	if s.Send != nil {
		s.Send(BuildFrame(payload))
	}
}

func (s *Session) decrypt(body []byte) ([]byte, bool) {
	if plain, err := AESGCMDecrypt(body, s.key, s.nonce, AAD()); err == nil {
		return plain, true
	}
	// Some firmware prefixes multi-part reports with an extra byte.
	if len(body) > 17 {
		if plain, err := AESGCMDecrypt(body[1:], s.key, s.nonce, AAD()); err == nil {
			return plain, true
		}
	}
	return nil, false
}

// HandleNotification feeds one reassembled frame from the device.
func (s *Session) HandleNotification(frame []byte) {
	if s.phase == PhaseIdle || len(s.key) == 0 {
		return
	}
	fr, ok := ParseFrame(frame)
	if !ok {
		return
	}
	key := fmt.Sprintf("%d:%t", fr.Command, fr.Encrypted)
	firstSeen := !s.seen[key]
	if firstSeen {
		s.seen[key] = true
		mode := "明文"
		if fr.Encrypted {
			mode = "加密"
		}
		s.logf("A2687：收到 %s（%d 字节，%s）", hex4(fr.Command), len(fr.Body), mode)
	}

	var plain []byte
	// Firmware v0.0.5.2 sends AES-GCM ciphertext without the encrypted flag;
	// try decrypting first, then fall back to plaintext parsing.
	if decrypted, ok := s.decrypt(fr.Body); ok {
		plain = decrypted
	} else if fr.Encrypted {
		if firstSeen {
			s.logf("A2687：%s 解密失败", hex4(fr.Command))
		}
		return
	} else {
		plain = fr.Body
	}
	s.frameCount++
	if fr.Command == CmdAESKey || fr.Command == CmdUserAuth {
		s.logf("A2687：%s 回包 %x", hex4(fr.Command), plain)
	}

	if s.phase == PhaseHandshaking {
		if s.expected != 0 && s.pending {
			s.handleHandshakeResponse(fr.Command, plain)
		}
		return
	}
	if s.phase != PhaseReady {
		return
	}
	s.handleCover(fr.Command, plain)
	if firstSeen && (fr.Command == CmdStatus || fr.Command == 0x0300) {
		s.logf("A2687：%s 字段结构 %s", hex4(fr.Command), describeTLVShape(plain))
	}
	if fr.Command == CmdStatus {
		if value, ok := readScalar(tlvMap(plain), 0xa4); ok {
			s.logf("A2687：0x0200 A4 状态值 %.0f（0x%02X）", value, byte(value))
		}
	}

	switch fr.Command {
	case 0x0300, CmdRealtime, CmdStatus, CmdFixedAllocation, CmdChargingMode,
		0x0303, 0x0a00, 0x0040, 0x0405, 0x0410:
	default:
		return
	}
	update := ParseRealtime(plain, fr.Command)
	if update.Empty() {
		return
	}
	if update.ProductCode != nil {
		s.logf("A2687：硬件产品代码 %s", *update.ProductCode)
	}
	if s.telemetryCount == 0 {
		s.logf("A2687：首次解析出遥测（%s）", hex4(fr.Command))
	}
	s.telemetryCount++
	if s.OnData != nil {
		s.OnData(update)
	}
}

func (s *Session) requestTelemetry() {
	if s.IsReady() && s.cover == nil {
		s.sendCommand(0x0f, CmdRealtime, RealtimeTLV())
	}
}

func (s *Session) requestStatus() {
	if s.IsReady() && s.cover == nil {
		s.sendCommand(0x0f, CmdStatus, StatusTLV())
	}
}

// SetPortPower switches one port, then refreshes status and telemetry.
func (s *Session) SetPortPower(portIndex int, on bool) bool {
	if !s.IsReady() || s.cover != nil {
		return false
	}
	s.sendCommand(0x0f, CmdPortSwitch, PortPowerTLV(portIndex, on))
	state := "关闭"
	if on {
		state = "开启"
	}
	s.logf("A2687：C%d 输出%s指令已发送", portIndex+1, state)
	s.after(200*time.Millisecond, func() {
		s.requestStatus()
		s.requestTelemetry()
	})
	return true
}

// SetPortTimer arms one port's countdown.
func (s *Session) SetPortTimer(portIndex int, seconds uint32) bool {
	if !s.IsReady() || s.cover != nil {
		return false
	}
	s.sendCommand(0x0f, CmdPortTimer, PortTimerTLV(portIndex, seconds))
	s.logf("A2687：C%d 定时已设为 %d 分钟", portIndex+1, seconds/60)
	return true
}

// SetChargingMode switches the charging profile.
func (s *Session) SetChargingMode(mode int) bool {
	if !s.IsReady() || s.cover != nil {
		return false
	}
	s.sendCommand(0x0f, CmdChargingMode, SingleValueTLV(byte(mode)))
	value := mode
	if s.OnData != nil {
		s.OnData(RealtimeUpdate{ChargingMode: &value})
	}
	s.logf("A2687：充电模式已切换为 %d", mode)
	s.after(200*time.Millisecond, s.requestStatus)
	return true
}

// SendSetting sends a single-value display setting.
func (s *Session) SendSetting(command uint16, value byte) bool {
	if !s.IsReady() || s.cover != nil {
		return false
	}
	s.sendCommand(0x0f, command, SingleValueTLV(value))
	s.logf("A2687：设置 %s = %d 已发送", hex4(command), value)
	return true
}
