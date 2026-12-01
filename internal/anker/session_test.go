package anker

import (
	"sync"
	"testing"
	"time"
)

// fakeClock runs scheduled work when advanced, fastest first.
type fakeClock struct {
	now    time.Duration
	timers []fakeTimer
}

type fakeTimer struct {
	at time.Duration
	f  func()
}

func (c *fakeClock) after(d time.Duration, f func()) {
	c.timers = append(c.timers, fakeTimer{at: c.now + d, f: f})
}

func (c *fakeClock) advance(d time.Duration) {
	target := c.now + d
	for {
		idx := -1
		for i, timer := range c.timers {
			if timer.at > target {
				continue
			}
			if idx < 0 || timer.at < c.timers[idx].at {
				idx = i
			}
		}
		if idx < 0 {
			break
		}
		timer := c.timers[idx]
		c.timers = append(c.timers[:idx], c.timers[idx+1:]...)
		c.now = timer.at
		timer.f()
	}
	c.now = target
}

// fakeDevice plays the charger's side of the private protocol.
type fakeDevice struct {
	t       *testing.T
	session *Session

	mu       sync.Mutex
	key      []byte
	nonce    []byte
	pair     *ECDHKeyPair
	got      []uint16
	identity DeviceIdentity
}

func newFakeDevice(t *testing.T, session *Session) *fakeDevice {
	pair, err := NewECDHKeyPair()
	if err != nil {
		t.Fatalf("key pair: %v", err)
	}
	return &fakeDevice{
		t:       t,
		session: session,
		key:     InitialKey(),
		nonce:   InitialNonce(),
		pair:    pair,
	}
}

func (d *fakeDevice) send(frame []byte) {
	d.mu.Lock()
	key, nonce := d.key, d.nonce
	d.mu.Unlock()

	parsed, ok := ParseFrame(frame)
	if !ok {
		d.t.Errorf("device received a malformed frame %x", frame)
		return
	}
	plain, err := AESGCMDecrypt(parsed.Body, key, nonce, AAD())
	if err != nil {
		d.t.Errorf("device cannot decrypt %#04x: %v", parsed.Command, err)
		return
	}

	d.mu.Lock()
	d.got = append(d.got, parsed.Command)
	d.mu.Unlock()

	switch parsed.Command {
	case CmdConnect, CmdCapability, CmdSetCapability:
		d.reply(parsed.Command, nil, false)
	case CmdDeviceInfo:
		payload := BuildTLV([]TLV{
			{0xa2, []byte("Anker Prime Charger")},
			{0xa3, []byte("v0.0.5.2")},
			{0xa4, []byte("AK2687PRIME0001")},
			{0xa5, []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}},
		})
		d.reply(parsed.Command, payload, false)
	case CmdPublicKey:
		var client []byte
		for _, tlv := range ParseTLV(plain, tlvOffset(plain)) {
			if tlv.Type == 0xa1 && len(tlv.Value) == 64 {
				client = tlv.Value
			}
		}
		if len(client) != 64 {
			d.t.Errorf("device got a public key of %d bytes", len(client))
			return
		}
		shared, err := d.pair.SharedSecret(client)
		if err != nil {
			d.t.Errorf("device ECDH: %v", err)
			return
		}
		d.reply(parsed.Command, BuildTLV([]TLV{{0xa1, d.pair.PublicCoordinates()}}), false)
		d.mu.Lock()
		d.key = shared[:16]
		d.nonce = shared[16:28]
		d.mu.Unlock()
	}
}

func (d *fakeDevice) reply(command uint16, plain []byte, _ bool) {
	d.mu.Lock()
	key, nonce := d.key, d.nonce
	d.mu.Unlock()

	sealed, err := AESGCMEncrypt(plain, key, nonce, AAD())
	if err != nil {
		d.t.Errorf("device encrypt %#04x: %v", command, err)
		return
	}
	payload := []byte{0x03, 0x00, 0x01, byte(command>>8) | 0x40, byte(command)}
	payload = append(payload, sealed...)
	d.session.HandleNotification(BuildFrame(payload))
}

func TestSessionCompletesHandshake(t *testing.T) {
	clock := &fakeClock{}
	session := &Session{Schedule: clock.after}
	device := newFakeDevice(t, session)
	session.Send = device.send

	var identity DeviceIdentity
	session.OnID = func(id DeviceIdentity) { identity = id }

	phases := map[Phase]int{}
	session.OnPhase = func(phase Phase, _ string) { phases[phase]++ }

	session.Start()
	clock.advance(time.Second)

	if !session.IsReady() {
		t.Fatalf("session phase = %v, want ready", session.Phase())
	}
	if phases[PhaseHandshaking] == 0 || phases[PhaseReady] == 0 {
		t.Fatalf("phases = %v", phases)
	}
	if identity.ProductName != "Anker Prime Charger" || identity.MAC != "AA:BB:CC:DD:EE:FF" {
		t.Fatalf("identity = %+v", identity)
	}

	want := []uint16{CmdConnect, CmdCapability, CmdDeviceInfo, CmdSetCapability, CmdPublicKey, CmdAESKey, CmdUserAuth, CmdStatus, CmdRealtime}
	device.mu.Lock()
	got := append([]uint16(nil), device.got...)
	device.mu.Unlock()
	seen := map[uint16]bool{}
	for _, command := range got {
		seen[command] = true
	}
	for _, command := range want {
		if !seen[command] {
			t.Fatalf("device never received %#04x (got %v)", command, got)
		}
	}
}

func TestSessionTimesOutWaitingForDevice(t *testing.T) {
	clock := &fakeClock{}
	session := &Session{
		Schedule: clock.after,
		Send:     func([]byte) {},
	}
	var failed string
	session.OnPhase = func(phase Phase, message string) {
		if phase == PhaseError {
			failed = message
		}
	}
	session.Start()
	clock.advance(responseTimeout + time.Second)
	if failed == "" {
		t.Fatalf("phase = %v, want an error", session.Phase())
	}
}
