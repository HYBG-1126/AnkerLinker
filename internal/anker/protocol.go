package anker

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// PortCount is the number of output ports the A2687 reports.
const PortCount = 3

// The A2687 private GATT profile and the service it advertises.
const (
	ServiceUUID   = "8c850001-0302-41c5-b46e-cf057c562025"
	WriteUUID     = "8c850002-0302-41c5-b46e-cf057c562025"
	NotifyUUID    = "8c850003-0302-41c5-b46e-cf057c562025"
	AdvertisedSvc = "ff09"
)

// Commands of the private protocol.
const (
	CmdConnect         uint16 = 0x0001
	CmdCapability      uint16 = 0x0003
	CmdSetCapability   uint16 = 0x0005
	CmdPublicKey       uint16 = 0x0021
	CmdAESKey          uint16 = 0x0022
	CmdUserAuth        uint16 = 0x0027
	CmdDeviceInfo      uint16 = 0x0029
	CmdStatus          uint16 = 0x0200
	CmdLanguage        uint16 = 0x0202
	CmdScreenTimeout   uint16 = 0x0203
	CmdScreenBright    uint16 = 0x0204
	CmdFixedAllocation uint16 = 0x0205
	CmdChargingMode    uint16 = 0x0206
	CmdPortSwitch      uint16 = 0x0207
	CmdPortTimer       uint16 = 0x0209
	CmdRealtime        uint16 = 0x020a
	CmdScreenDirection uint16 = 0x020b
)

func fromHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic("anker: bad hex constant: " + err.Error())
	}
	return b
}

// AAD is the associated data of every AES-GCM frame.
func AAD() []byte { return fromHex("3322110077665544bbaa9988ffeeddcc") }

// InitialKey is the key before the ECDH handshake derives the session key.
func InitialKey() []byte { return fromHex("b8ff7422955d4eb6d554a2c470280559") }

// InitialNonce is the nonce before the ECDH handshake derives the session one.
func InitialNonce() []byte { return fromHex("6ba3e3f2f3a60f2971ce5d1f") }

// LoginID is the account id the app presents during user authentication.
func LoginID() []byte {
	return fromHex("62303932663861346533663832363864376230646339643564336538643062396431306465646264")
}

// U32LE encodes v little-endian.
func U32LE(v uint32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return b
}

// TimestampBytes is the current Unix time in seconds, little-endian.
func TimestampBytes() []byte {
	return U32LE(uint32(time.Now().Unix()))
}

// TLV is one type-length-value field of a payload.
type TLV struct {
	Type  byte
	Value []byte
}

// BuildTLV encodes the fields back to back.
func BuildTLV(tlvs []TLV) []byte {
	var out []byte
	for _, t := range tlvs {
		out = append(out, t.Type, byte(len(t.Value)))
		out = append(out, t.Value...)
	}
	return out
}

// ParseTLV reads the fields of payload, starting at offset.
func ParseTLV(payload []byte, offset int) []TLV {
	var out []TLV
	for i := offset; i+1 < len(payload); {
		typ := payload[i]
		length := int(payload[i+1])
		if i+2+length > len(payload) {
			break
		}
		out = append(out, TLV{Type: typ, Value: payload[i+2 : i+2+length]})
		i += 2 + length
	}
	return out
}

func tlvOffset(payload []byte) int {
	if len(payload) > 0 && payload[0] == 0x00 {
		return 1
	}
	return 0
}

func tlvMap(payload []byte) map[byte][]byte {
	fields := make(map[byte][]byte)
	for _, t := range ParseTLV(payload, tlvOffset(payload)) {
		fields[t.Type] = t.Value
	}
	return fields
}

// describeTLVShape exposes only field IDs, payload sizes and value tags for
// diagnostics. Payload contents can include serial numbers or user data.
func describeTLVShape(payload []byte) string {
	fields := ParseTLV(payload, tlvOffset(payload))
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		tag := "--"
		if len(field.Value) > 0 {
			tag = fmt.Sprintf("%02X", field.Value[0])
		}
		parts = append(parts, fmt.Sprintf("%02X(len=%d,tag=%s)", field.Type, len(field.Value), tag))
	}
	return strings.Join(parts, " ")
}

// BuildFrame wraps payload in the FF 09 length checksum envelope.
func BuildFrame(payload []byte) []byte {
	total := 4 + len(payload) + 1
	frame := make([]byte, 0, total)
	frame = append(frame, 0xff, 0x09, byte(total&0xff), byte((total>>8)&0xff))
	frame = append(frame, payload...)
	var sum byte
	for _, b := range frame {
		sum ^= b
	}
	return append(frame, sum)
}

// Frame is one decoded protocol frame.
type Frame struct {
	Header    []byte
	Body      []byte
	Command   uint16
	Encrypted bool
}

// ParseFrame decodes one frame.
func ParseFrame(data []byte) (*Frame, bool) {
	if len(data) < 10 || data[0] != 0xff || data[1] != 0x09 {
		return nil, false
	}
	declared := int(data[2]) | int(data[3])<<8
	total := declared
	if total > len(data) {
		total = len(data)
	}
	if total < 10 {
		return nil, false
	}
	payload := data[4 : total-1]
	if len(payload) < 5 {
		return nil, false
	}
	flag := uint16(payload[3])<<8 | uint16(payload[4])
	return &Frame{
		Header:    payload[:5],
		Body:      payload[5:],
		Command:   flag & 0x37ff,
		Encrypted: flag&0x4000 != 0,
	}, true
}

// FrameStreamDecoder reassembles frames from notification chunks.
type FrameStreamDecoder struct {
	buf []byte
}

// Reset drops buffered bytes.
func (d *FrameStreamDecoder) Reset() { d.buf = nil }

// Append feeds a chunk and returns every frame it completed.
func (d *FrameStreamDecoder) Append(chunk []byte) [][]byte {
	d.buf = append(d.buf, chunk...)
	var frames [][]byte
	for {
		start := bytes.Index(d.buf, []byte{0xff, 0x09})
		if start < 0 {
			if len(d.buf) > 0 && d.buf[len(d.buf)-1] == 0xff {
				d.buf = d.buf[len(d.buf)-1:]
			} else {
				d.buf = nil
			}
			break
		}
		if start > 0 {
			d.buf = d.buf[start:]
		}
		if len(d.buf) < 4 {
			break
		}
		declared := int(d.buf[2]) | int(d.buf[3])<<8
		if declared < 10 || declared > 4096 {
			d.buf = d.buf[2:]
			continue
		}
		if len(d.buf) < declared {
			break
		}
		frames = append(frames, append([]byte(nil), d.buf[:declared]...))
		d.buf = d.buf[declared:]
	}
	return frames
}

// PortTelemetry is the latest state of one output port; nil fields are
// values the device has not reported.
type PortTelemetry struct {
	OutputOn  bool
	Power     *float64
	Voltage   *float64
	Current   *float64
	CableCode *string
	Cable     *string
	Charging  *string
}

// OptFloat distinguishes "not in this update" from "reported as absent".
type OptFloat struct {
	Set   bool
	Value *float64
}

// OptString distinguishes "not in this update" from "reported as absent".
type OptString struct {
	Set   bool
	Value *string
}

// PortPatch is the part of a port an update changes.
type PortPatch struct {
	OutputOn  *bool
	Power     OptFloat
	Voltage   OptFloat
	Current   OptFloat
	CableCode *string
	Cable     OptString
	Charging  OptString
}

// RealtimeUpdate is one decoded telemetry or status frame.
type RealtimeUpdate struct {
	Ports            [PortCount]*PortPatch
	TotalPower       *float64
	ChargingMode     *int
	FixedAllocation  *int
	ScreenTimeout    *int
	ScreenBrightness *int
	ScreenDirection  *int
	GyroscopeOn      *bool
	// ProductCode is reported by the charger's 0x0200/0x0405 identity
	// snapshot (TLV 0xA4). It is intentionally kept separate from the
	// 0x0029 serial field; the official protocol uses the same TLV type for
	// different commands.
	ProductCode *string
}

// HasPortPatch reports whether any port changes.
func (u RealtimeUpdate) HasPortPatch() bool {
	for _, p := range u.Ports {
		if p != nil {
			return true
		}
	}
	return false
}

// Empty reports whether the update carries nothing worth showing.
func (u RealtimeUpdate) Empty() bool {
	return !u.HasPortPatch() && u.TotalPower == nil && u.ChargingMode == nil && u.FixedAllocation == nil &&
		u.ScreenTimeout == nil && u.ScreenBrightness == nil && u.ScreenDirection == nil && u.GyroscopeOn == nil &&
		u.ProductCode == nil
}

// Apply carries the patch into port.
func (p *PortPatch) Apply(port *PortTelemetry) {
	if p.OutputOn != nil {
		port.OutputOn = *p.OutputOn
	}
	if p.Power.Set {
		port.Power = p.Power.Value
	}
	if p.Voltage.Set {
		port.Voltage = p.Voltage.Value
	}
	if p.Current.Set {
		port.Current = p.Current.Value
	}
	if p.CableCode != nil {
		port.CableCode = p.CableCode
	}
	if p.Cable.Set {
		port.Cable = p.Cable.Value
	}
	if p.Charging.Set {
		port.Charging = p.Charging.Value
	}
}

type typedValue struct {
	kind   byte
	number *uint32
	bytes  []byte
}

func readTypedValue(raw []byte) typedValue {
	tv := typedValue{kind: 0xff}
	if len(raw) == 0 {
		return tv
	}
	tv.kind = raw[0]
	tv.bytes = raw[1:]
	b := tv.bytes
	byteAt := func(i int) uint32 { return uint32(b[i]) }
	switch {
	case tv.kind == 0x01 && len(b) >= 1:
		v := byteAt(0)
		tv.number = &v
	case tv.kind == 0x02 && len(b) >= 2:
		v := byteAt(0) | byteAt(1)<<8
		tv.number = &v
	case tv.kind == 0x03 && len(b) >= 4:
		v := byteAt(0) | byteAt(1)<<8 | byteAt(2)<<16 | byteAt(3)<<24
		tv.number = &v
	}
	return tv
}

func readScalar(fields map[byte][]byte, typ byte) (float64, bool) {
	raw, ok := fields[typ]
	if !ok {
		return 0, false
	}
	tv := readTypedValue(raw)
	if tv.number == nil {
		return 0, false
	}
	return float64(*tv.number), true
}

// readTextField decodes the legacy A2687 text representation. Text fields are
// normally tagged with 0x00, but a few firmware versions omit that wrapper.
func readTextField(raw []byte) string {
	if len(raw) > 0 && raw[0] == 0x00 {
		raw = raw[1:]
	}
	text := strings.Trim(string(raw), "\x00 \t\r\n")
	for _, r := range text {
		if r < 0x20 || r > 0x7e {
			return ""
		}
	}
	return text
}

func cableCapability(code string) *string {
	var name string
	switch code {
	case "00":
		name = "3A-60W MAX"
	case "01":
		name = "5A-100W MAX"
	case "02":
		name = "EPR-240W MAX"
	default:
		return nil
	}
	return &name
}

func chargingInfo(code string) *string {
	var name string
	switch code {
	case "01":
		name = "Apple PD 快充"
	case "02":
		name = "Samsung 快充"
	case "03":
		name = "Samsung 超级快充"
	default:
		return nil
	}
	return &name
}

func applyCable(patch *PortPatch, fields map[byte][]byte, typ byte) {
	raw, ok := fields[typ]
	if !ok {
		return
	}
	tv := readTypedValue(raw)
	data := raw
	if tv.kind == 0x04 {
		data = tv.bytes
	}
	if len(data) < 2 {
		return
	}
	capability := fmt.Sprintf("%02x", data[len(data)-2])
	info := fmt.Sprintf("%02x", data[len(data)-1])
	code := strings.ToUpper(capability + info)
	patch.CableCode = &code
	if capability == "03" {
		patch.Cable = OptString{Set: true}
		patch.Charging = OptString{Set: true}
		return
	}
	patch.Cable = OptString{Set: true, Value: cableCapability(capability)}
	patch.Charging = OptString{Set: true, Value: chargingInfo(info)}
}

// ParseRealtime decodes a telemetry, status or mode frame.
func ParseRealtime(payload []byte, command uint16) RealtimeUpdate {
	fields := tlvMap(payload)
	var update RealtimeUpdate
	if command == CmdStatus || command == 0x0405 {
		if code := readTextField(fields[0xa4]); code != "" {
			update.ProductCode = &code
		}
	}

	if command == CmdFixedAllocation {
		if fixed, ok := readScalar(fields, 0xa2); ok && (fixed == 0 || fixed == 1) {
			v := int(fixed)
			update.FixedAllocation = &v
		}
	}
	if command == CmdChargingMode || command == 0x0303 {
		if mode, ok := readScalar(fields, 0xa2); ok && (mode == 0 || mode == 1 || mode == 4) {
			v := int(mode)
			update.ChargingMode = &v
		}
	}
	if command == CmdStatus || command == CmdRealtime || command == 0x0300 {
		if timeout, ok := readScalar(fields, 0xa8); ok && timeout <= 4 {
			v := int(timeout)
			update.ScreenTimeout = &v
		}
		if brightness, ok := readScalar(fields, 0xa9); ok && brightness <= 100 {
			v := int(brightness)
			update.ScreenBrightness = &v
		}
		if mode, ok := readScalar(fields, 0xaa); ok && (mode == 0 || mode == 1 || mode == 4) {
			v := int(mode)
			update.ChargingMode = &v
		}
		if direction, ok := readScalar(fields, 0xaf); ok && direction <= 3 {
			v := int(direction)
			update.ScreenDirection = &v
		}
		if gyro, ok := readScalar(fields, 0xb2); ok && gyro <= 1 {
			v := gyro == 1
			update.GyroscopeOn = &v
		}
	}

	switch command {
	case CmdStatus, 0x0a00, 0x0040, 0x0405:
		return update
	}

	structTypes := [PortCount]byte{0xa5, 0xa6, 0xa7}
	cableTypes := [PortCount]byte{0xac, 0xad, 0xae}
	hasStruct := false

	for i := 0; i < PortCount; i++ {
		raw, ok := fields[structTypes[i]]
		if !ok {
			continue
		}
		tv := readTypedValue(raw)
		if tv.kind != 0x04 || len(tv.bytes) < 7 {
			continue
		}
		hasStruct = true
		data := tv.bytes
		u16 := func(at int) uint16 { return uint16(data[at]) | uint16(data[at+1])<<8 }
		patch := &PortPatch{}
		on := data[0] != 0
		patch.OutputOn = &on
		voltage := float64(u16(1)) / 1000
		current := float64(u16(3)) / 1000
		power := float64(u16(5)) / 100
		patch.Voltage = OptFloat{Set: true, Value: &voltage}
		patch.Current = OptFloat{Set: true, Value: &current}
		patch.Power = OptFloat{Set: true, Value: &power}
		applyCable(patch, fields, cableTypes[i])
		update.Ports[i] = patch
	}

	if hasStruct {
		total := 0.0
		for i := 0; i < PortCount; i++ {
			if update.Ports[i] == nil || update.Ports[i].CableCode == nil {
				patch := &PortPatch{}
				if update.Ports[i] != nil {
					*patch = *update.Ports[i]
				}
				applyCable(patch, fields, cableTypes[i])
				update.Ports[i] = patch
			}
			if p := update.Ports[i].Power; p.Set && p.Value != nil {
				total += *p.Value
			}
		}
		update.TotalPower = &total
		return update
	}

	voltageTypes := [PortCount]byte{0xa2, 0xa3, 0xa4}
	currentTypes := [PortCount]byte{0xa5, 0xa6, 0xa7}
	powerTypes := [PortCount]byte{0xb0, 0xb1, 0xb2}

	for i := 0; i < PortCount; i++ {
		voltageRaw, hasVoltage := readScalar(fields, voltageTypes[i])
		currentRaw, hasCurrent := readScalar(fields, currentTypes[i])
		powerRaw, hasPower := readScalar(fields, powerTypes[i])
		if !hasCurrent && !hasPower {
			continue
		}
		patch := &PortPatch{}
		var voltage, current *float64
		if hasVoltage {
			v := voltageRaw / 10
			voltage = &v
		}
		if hasCurrent {
			c := currentRaw / 10
			current = &c
		}
		power := powerRaw
		if !hasPower && voltage != nil && current != nil {
			power = *voltage * *current
			hasPower = true
		}
		var powerPtr *float64
		if hasPower {
			p := power
			powerPtr = &p
		}
		on := powerPtr != nil && *powerPtr > 0.2
		patch.OutputOn = &on
		patch.Voltage = OptFloat{Set: true, Value: voltage}
		patch.Current = OptFloat{Set: true, Value: current}
		patch.Power = OptFloat{Set: true, Value: powerPtr}
		applyCable(patch, fields, cableTypes[i])
		update.Ports[i] = patch
	}

	if total, ok := readScalar(fields, 0xa8); ok {
		update.TotalPower = &total
	}
	return update
}

// DeviceIdentity is what the device reports about itself.
type DeviceIdentity struct {
	ProductName string
	Serial      string
	Firmware    string
	MAC         string
	ProductCode string
}

var (
	firmwareA = regexp.MustCompile(`(?i)^v?\d+(?:\.\d+){1,5}$`)
	firmwareB = regexp.MustCompile(`(?i)^v\d`)
	serialRe  = regexp.MustCompile(`(?i)^[A-Z0-9_-]{10,30}$`)
	macRe     = regexp.MustCompile(`(?i)^([0-9A-F]{2}[:-]){5}[0-9A-F]{2}$`)
	productRe = regexp.MustCompile(`(?i)anker|prime|a2687|charging`)
	spacesRe  = regexp.MustCompile(`\s+`)
)

// ExtractIdentity reads the identity fields out of a device-info payload.
func ExtractIdentity(payload []byte) DeviceIdentity {
	offset := tlvOffset(payload)
	if len(payload) > 5 && payload[0] == 0x03 && payload[1] == 0x00 {
		offset = 6
	}

	looksLikeFirmware := func(t string) bool { return firmwareA.MatchString(t) || firmwareB.MatchString(t) }
	looksLikeSerial := func(t string) bool { return serialRe.MatchString(t) && !looksLikeFirmware(t) }
	looksLikeProduct := func(t string) bool {
		return len(t) >= 3 && len(t) <= 40 && productRe.MatchString(t)
	}

	var id DeviceIdentity
	for _, tlv := range ParseTLV(payload, offset) {
		text := strings.TrimSpace(spacesRe.ReplaceAllString(string(tlv.Value), " "))
		if tlv.Type == 0xa2 && looksLikeProduct(text) {
			id.ProductName = text
		}
		if tlv.Type == 0xa3 && looksLikeFirmware(text) {
			id.Firmware = text
		}
		if tlv.Type == 0xa4 && looksLikeSerial(text) {
			id.Serial = text
		}
		if tlv.Type == 0xa5 && len(tlv.Value) >= 6 {
			mac := strings.ToUpper(fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
				tlv.Value[0], tlv.Value[1], tlv.Value[2], tlv.Value[3], tlv.Value[4], tlv.Value[5]))
			if mac != "00:00:00:00:00:00" {
				id.MAC = mac
			}
		}
		if id.ProductName == "" && looksLikeProduct(text) {
			id.ProductName = text
		}
		if id.Firmware == "" && looksLikeFirmware(text) {
			id.Firmware = text
		}
		if id.Serial == "" && looksLikeSerial(text) {
			id.Serial = text
		}
		if id.MAC == "" && macRe.MatchString(text) {
			id.MAC = strings.ToUpper(strings.ReplaceAll(text, "-", ":"))
		}
	}
	return id
}

func typedUInt8(v byte) []byte { return []byte{0x01, v} }

// PortPowerTLV builds the port switch payload.
func PortPowerTLV(portIndex int, on bool) []TLV {
	value := byte(0)
	if on {
		value = 1
	}
	return []TLV{
		{0xa1, []byte{0x21}},
		{0xa2, typedUInt8(byte(portIndex))},
		{0xa3, typedUInt8(value)},
		{0xfe, TimestampBytes()},
	}
}

// PortTimerTLV builds the countdown payload, seconds until cut-off.
func PortTimerTLV(portIndex int, seconds uint32) []TLV {
	return []TLV{
		{0xa1, []byte{0x21}},
		{0xa2, typedUInt8(byte(portIndex))},
		{0xa3, append([]byte{0x04}, U32LE(seconds)...)},
		{0xfe, TimestampBytes()},
	}
}

// SingleValueTLV builds a payload carrying one small value.
func SingleValueTLV(value byte) []TLV {
	return []TLV{{0xa1, []byte{0x21}}, {0xa2, typedUInt8(value)}, {0xfe, TimestampBytes()}}
}

// RealtimeTLV builds the telemetry poll payload.
func RealtimeTLV() []TLV {
	return []TLV{
		{0xa1, []byte{0x21}},
		{0xa2, fromHex("045553")},
		{0xa3, append([]byte{0x04}, LoginID()...)},
		{0xa5, []byte{0x01, 0x01}},
		{0xfe, TimestampBytes()},
	}
}

// StatusTLV builds the status poll payload.
func StatusTLV() []TLV {
	return []TLV{{0xa1, []byte{0x21}}, {0xfe, TimestampBytes()}}
}
