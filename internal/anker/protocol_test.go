package anker

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	payload := []byte{0x03, 0x00, 0x0f, 0x42, 0x0a, 0x11, 0x22, 0x33}
	frame := BuildFrame(payload)

	parsed, ok := ParseFrame(frame)
	if !ok {
		t.Fatal("ParseFrame rejected a frame BuildFrame built")
	}
	if parsed.Command != CmdRealtime {
		t.Fatalf("command = %#04x, want %#04x", parsed.Command, CmdRealtime)
	}
	if !parsed.Encrypted {
		t.Fatal("encrypted flag lost")
	}
	if !bytes.Equal(parsed.Body, []byte{0x11, 0x22, 0x33}) {
		t.Fatalf("body = %x", parsed.Body)
	}
}

func TestFrameStreamDecoderReassemblesChunks(t *testing.T) {
	first := BuildFrame([]byte{0x03, 0x00, 0x0f, 0x42, 0x0a, 0x01, 0x02})
	second := BuildFrame([]byte{0x03, 0x00, 0x0f, 0x42, 0x0b, 0x03})
	stream := append(append([]byte(nil), first...), second...)

	var decoder FrameStreamDecoder
	var got [][]byte
	for _, b := range stream {
		got = append(got, decoder.Append([]byte{b})...)
	}
	if len(got) != 2 {
		t.Fatalf("decoded %d frames, want 2", len(got))
	}
	if !bytes.Equal(got[0], first) || !bytes.Equal(got[1], second) {
		t.Fatal("decoded frames differ from the stream")
	}
}

func TestFrameStreamDecoderSkipsGarbage(t *testing.T) {
	frame := BuildFrame([]byte{0x03, 0x00, 0x0f, 0x42, 0x0a, 0x01})
	var decoder FrameStreamDecoder
	got := decoder.Append(append([]byte{0x00, 0x11, 0x22}, frame...))
	if len(got) != 1 || !bytes.Equal(got[0], frame) {
		t.Fatalf("decoder returned %x", got)
	}
}

func structPort(on bool, millivolts, milliamps, centiwatts uint16) []byte {
	data := make([]byte, 7)
	if on {
		data[0] = 1
	}
	binary.LittleEndian.PutUint16(data[1:], millivolts)
	binary.LittleEndian.PutUint16(data[3:], milliamps)
	binary.LittleEndian.PutUint16(data[5:], centiwatts)
	return append([]byte{0x04}, data...)
}

func TestParseRealtimeStructPorts(t *testing.T) {
	payload := BuildTLV([]TLV{
		{0xa5, structPort(true, 20000, 3000, 12000)},
		{0xa6, structPort(false, 0, 0, 0)},
		{0xa7, structPort(true, 9000, 2000, 1800)},
		{0xac, []byte{0x04, 0x00, 0x00, 0x01, 0x01}},
		{0xad, []byte{0x04, 0x00, 0x00, 0x03, 0x00}},
	})
	update := ParseRealtime(payload, CmdRealtime)
	if update.Ports[0] == nil || update.Ports[1] == nil || update.Ports[2] == nil {
		t.Fatal("all three ports should be patched")
	}
	p0 := update.Ports[0]
	if p0.Power.Value == nil || *p0.Power.Value != 120 {
		t.Fatalf("C1 power = %v, want 120", p0.Power.Value)
	}
	if p0.Voltage.Value == nil || *p0.Voltage.Value != 20 {
		t.Fatalf("C1 voltage = %v, want 20", p0.Voltage.Value)
	}
	if p0.Current.Value == nil || *p0.Current.Value != 3 {
		t.Fatalf("C1 current = %v, want 3", p0.Current.Value)
	}
	if p0.Cable.Value == nil || *p0.Cable.Value != "5A-100W MAX" {
		t.Fatalf("C1 cable = %v", p0.Cable.Value)
	}
	if update.TotalPower == nil || *update.TotalPower != 138 {
		t.Fatalf("total power = %v, want 138", update.TotalPower)
	}
	if update.Ports[1].OutputOn == nil || *update.Ports[1].OutputOn {
		t.Fatal("C2 should be reported off")
	}
}

func TestParseRealtimeProductCode(t *testing.T) {
	payload := BuildTLV([]TLV{
		{0xa2, []byte{0x00, 'A', 'S', 'H', 'D', 'P', 'P', 'E', '1', 'G', '1', '9', '6', '0', '0', '1', '3', '9'}},
		{0xa4, []byte{0x00, 'A', '2', '6', '8', '7', '-', 'G', 'O', 'L', 'D'}},
	})
	update := ParseRealtime(payload, CmdStatus)
	if update.ProductCode == nil || *update.ProductCode != "A2687-GOLD" {
		t.Fatalf("product code = %v, want A2687-GOLD", update.ProductCode)
	}
	if update.Empty() {
		t.Fatal("product-code-only status should still be a meaningful update")
	}
}

func TestParseRealtimeScreenSettings(t *testing.T) {
	payload := BuildTLV([]TLV{
		{0xa8, []byte{0x01, 0x02}},
		{0xa9, []byte{0x01, 0x32}},
		{0xaa, []byte{0x01, 0x01}},
		{0xaf, []byte{0x01, 0x03}},
		{0xb2, []byte{0x01, 0x01}},
	})
	update := ParseRealtime(payload, CmdStatus)
	if update.ScreenTimeout == nil || *update.ScreenTimeout != 2 {
		t.Fatalf("screen timeout = %v, want 2", update.ScreenTimeout)
	}
	if update.ScreenBrightness == nil || *update.ScreenBrightness != 50 {
		t.Fatalf("screen brightness = %v, want 50", update.ScreenBrightness)
	}
	if update.ChargingMode == nil || *update.ChargingMode != 1 {
		t.Fatalf("charging mode = %v, want 1", update.ChargingMode)
	}
	if update.ScreenDirection == nil || *update.ScreenDirection != 3 {
		t.Fatalf("screen direction = %v, want 3", update.ScreenDirection)
	}
	if update.GyroscopeOn == nil || !*update.GyroscopeOn {
		t.Fatalf("gyroscope = %v, want true", update.GyroscopeOn)
	}
}

func TestExtractIdentity(t *testing.T) {
	payload := BuildTLV([]TLV{
		{0xa2, []byte("Anker Prime Charger")},
		{0xa3, []byte("v0.0.5.2")},
		{0xa4, []byte("AK2687PRIME0001")},
		{0xa5, []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}},
	})
	id := ExtractIdentity(payload)
	if id.ProductName != "Anker Prime Charger" {
		t.Fatalf("product = %q", id.ProductName)
	}
	if id.Firmware != "v0.0.5.2" {
		t.Fatalf("firmware = %q", id.Firmware)
	}
	if id.Serial != "AK2687PRIME0001" {
		t.Fatalf("serial = %q", id.Serial)
	}
	if id.MAC != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("mac = %q", id.MAC)
	}
}

func TestExtractIdentityAcceptsChargingProductName(t *testing.T) {
	id := ExtractIdentity(BuildTLV([]TLV{{0xa2, []byte("Charging")}}))
	if id.ProductName != "Charging" {
		t.Fatalf("product = %q, want Charging", id.ProductName)
	}
}

func TestAESGCMRoundTrip(t *testing.T) {
	key := InitialKey()
	nonce := InitialNonce()
	plain := []byte("ankerlinker")
	sealed, err := AESGCMEncrypt(plain, key, nonce, AAD())
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	opened, err := AESGCMDecrypt(sealed, key, nonce, AAD())
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !bytes.Equal(opened, plain) {
		t.Fatalf("round trip = %q", opened)
	}
	if _, err := AESGCMDecrypt(sealed[:len(sealed)-1], key, nonce, AAD()); err == nil {
		t.Fatal("truncated ciphertext should not decrypt")
	}
}
