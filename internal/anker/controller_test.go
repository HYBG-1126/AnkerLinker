package anker

import (
	"context"
	"iter"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"ankerlinker/internal/store"
	"ankerlinker/modules/ble"
)

type fakeCentral struct {
	events chan ble.Event

	mu             sync.Mutex
	scans          []string
	connects       []string
	stopScans      int
	serviceQueries int
	detailQueries  int
	notifyCalls    int
	writes         [][]byte
	disconnects    int
	shutdown       bool
}

func newFakeCentral() *fakeCentral {
	return &fakeCentral{events: make(chan ble.Event, 64)}
}

func (f *fakeCentral) emit(ev ble.Event) { f.events <- ev }

func (f *fakeCentral) Events(ctx context.Context) iter.Seq2[ble.Event, error] {
	return func(yield func(ble.Event, error) bool) {
		for {
			select {
			case ev := <-f.events:
				if !yield(ev, nil) {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}
}

func (f *fakeCentral) Scan(serviceUUID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scans = append(f.scans, serviceUUID)
	return nil
}

func (f *fakeCentral) StopScan() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopScans++
	return nil
}

func (f *fakeCentral) Connect(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connects = append(f.connects, id)
	return nil
}

func (f *fakeCentral) Disconnect() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disconnects++
	return nil
}

func (f *fakeCentral) DiscoverServices() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serviceQueries++
	return nil
}

func (f *fakeCentral) DiscoverDetails(serviceUUID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.detailQueries++
	return nil
}

func (f *fakeCentral) SetNotify(serviceUUID string, charUUID string, enable bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notifyCalls++
	return nil
}

func (f *fakeCentral) Write(serviceUUID string, charUUID string, data []byte, withResponse bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes = append(f.writes, append([]byte(nil), data...))
	return nil
}

func (f *fakeCentral) Shutdown() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shutdown = true
	return nil
}

func (f *fakeCentral) counts() (scans, connects, services, details, notifies, writes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.scans), len(f.connects), f.serviceQueries, f.detailQueries, f.notifyCalls, len(f.writes)
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func newTestController(t *testing.T, fake *fakeCentral, prefs func(*store.Prefs)) *Controller {
	t.Helper()
	st := store.Open(filepath.Join(t.TempDir(), "prefs.json"))
	if prefs != nil {
		if err := st.Update(prefs); err != nil {
			t.Fatalf("store: %v", err)
		}
	}
	c := New(fake, st, "")
	c.Start()
	t.Cleanup(c.Stop)
	return c
}

func TestControllerEstablishesLink(t *testing.T) {
	oldSettle := notifySettle
	notifySettle = 10 * time.Millisecond
	t.Cleanup(func() { notifySettle = oldSettle })

	fake := newFakeCentral()
	c := newTestController(t, fake, nil)

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	waitFor(t, "scan to start", func() bool {
		scans, _, _, _, _, _ := fake.counts()
		return scans == 1
	})

	fake.emit(ble.Event{Kind: ble.KindDiscovered, ID: "dev-1", Name: "Anker Prime", RSSI: -42})
	waitFor(t, "connect", func() bool {
		_, connects, _, _, _, _ := fake.counts()
		return connects == 1
	})

	fake.emit(ble.Event{Kind: ble.KindConnected, ID: "dev-1", Name: "Anker Prime"})
	waitFor(t, "service discovery", func() bool {
		_, _, services, _, _, _ := fake.counts()
		return services == 1
	})

	fake.emit(ble.Event{Kind: ble.KindServices, ID: "dev-1", Services: []string{ServiceUUID}})
	waitFor(t, "detail discovery", func() bool {
		_, _, _, details, _, _ := fake.counts()
		return details == 1
	})

	fake.emit(ble.Event{
		Kind:     ble.KindDetails,
		ID:       "dev-1",
		Services: []string{ServiceUUID},
		Characteristics: []ble.Characteristic{
			{UUID: WriteUUID, Write: true},
			{UUID: NotifyUUID, Notify: true},
		},
	})
	waitFor(t, "notifications", func() bool {
		_, _, _, _, notifies, _ := fake.counts()
		return notifies == 1
	})
	waitFor(t, "first handshake write", func() bool {
		_, _, _, _, _, writes := fake.counts()
		return writes >= 1
	})

	snap := c.Snapshot()
	if snap.State != "handshaking" {
		t.Fatalf("state = %q, want handshaking", snap.State)
	}
	if !snap.Linked || !snap.HasDevice || !snap.Paired {
		t.Fatalf("snapshot = linked %v device %v paired %v", snap.Linked, snap.HasDevice, snap.Paired)
	}
	if snap.DisplayName != "160W Prime Charger" {
		t.Fatalf("display name = %q", snap.DisplayName)
	}
	if len(snap.Nearby) != 1 || snap.Nearby[0].ID != "dev-1" {
		t.Fatalf("nearby = %+v", snap.Nearby)
	}
}

func TestControllerConnectsRememberedDeviceWithoutScanning(t *testing.T) {
	fake := newFakeCentral()
	newTestController(t, fake, func(p *store.Prefs) {
		p.RememberedID = "remembered-1"
		p.RememberedName = "Anker Prime"
	})

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	waitFor(t, "remembered connect", func() bool {
		_, connects, _, _, _, _ := fake.counts()
		return connects == 1
	})

	fake.mu.Lock()
	scans := len(fake.scans)
	id := fake.connects[0]
	fake.mu.Unlock()
	if scans != 0 {
		t.Fatalf("scanned %d times, want direct connect", scans)
	}
	if id != "remembered-1" {
		t.Fatalf("connected to %q", id)
	}
}

func TestControllerReconnectsAfterLinkLoss(t *testing.T) {
	oldSettle := notifySettle
	notifySettle = 10 * time.Millisecond
	t.Cleanup(func() { notifySettle = oldSettle })

	fake := newFakeCentral()
	c := newTestController(t, fake, nil)

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	waitFor(t, "scan", func() bool {
		scans, _, _, _, _, _ := fake.counts()
		return scans == 1
	})
	fake.emit(ble.Event{Kind: ble.KindDiscovered, ID: "dev-1", Name: "Anker Prime", RSSI: -40})
	waitFor(t, "connect", func() bool {
		_, connects, _, _, _, _ := fake.counts()
		return connects == 1
	})
	fake.emit(ble.Event{Kind: ble.KindConnected, ID: "dev-1", Name: "Anker Prime"})
	waitFor(t, "link up", func() bool { return c.Snapshot().HasDevice })

	fake.emit(ble.Event{Kind: ble.KindDisconnected, ID: "dev-1"})
	waitFor(t, "reconnecting state", func() bool {
		return c.Snapshot().State == "reconnecting"
	})
	waitFor(t, "retry connect", func() bool {
		_, connects, _, _, _, _ := fake.counts()
		return connects == 2
	})
}

func TestControllerForgetClearsDevice(t *testing.T) {
	fake := newFakeCentral()
	st := store.Open(filepath.Join(t.TempDir(), "prefs.json"))
	if err := st.Update(func(p *store.Prefs) {
		p.RememberedID = "dev-1"
		p.RememberedName = "Anker Prime"
	}); err != nil {
		t.Fatalf("store: %v", err)
	}
	c := New(fake, st, "")
	c.Start()
	t.Cleanup(c.Stop)

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	waitFor(t, "connect", func() bool {
		_, connects, _, _, _, _ := fake.counts()
		return connects == 1
	})
	fake.emit(ble.Event{Kind: ble.KindConnected, ID: "dev-1", Name: "Anker Prime"})
	waitFor(t, "link up", func() bool { return c.Snapshot().HasDevice })

	c.ForgetDevice()
	waitFor(t, "forgotten", func() bool {
		snap := c.Snapshot()
		return snap.State == "idle" && !snap.HasDevice && !snap.Paired
	})
	if prefs := st.Prefs(); prefs.RememberedID != "" || !prefs.Forgotten {
		t.Fatalf("prefs = %+v", prefs)
	}
}
