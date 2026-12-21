package anker

import (
	"context"
	"iter"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"ankerlinker/internal/store"
	"ankerlinker/modules/ble"
)

type fakeCentral struct {
	events chan ble.Event

	mu          sync.Mutex
	scans       []string
	connects    []string
	disconnects []string
	stopScans   int
	notifies    int
	writes      [][]byte
	shutdown    bool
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

func (f *fakeCentral) Disconnect(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disconnects = append(f.disconnects, id)
	return nil
}

func (f *fakeCentral) DiscoverServices(id string) error { return nil }

func (f *fakeCentral) DiscoverDetails(id string, serviceUUID string) error { return nil }

func (f *fakeCentral) SetNotify(id string, serviceUUID string, charUUID string, enable bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notifies++
	return nil
}

func (f *fakeCentral) Write(id string, serviceUUID string, charUUID string, data []byte, withResponse bool) error {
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

func (f *fakeCentral) counts() (scans, connects, notifies, writes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.scans), len(f.connects), f.notifies, len(f.writes)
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

func deviceSnap(c *Controller) (DeviceSnapshot, bool) {
	devices := c.Snapshot().Devices
	if len(devices) == 0 {
		return DeviceSnapshot{}, false
	}
	return devices[0], true
}

func TestControllerConnectsAddedDevice(t *testing.T) {
	oldSettle := notifySettle
	notifySettle = 10 * time.Millisecond
	t.Cleanup(func() { notifySettle = oldSettle })

	fake := newFakeCentral()
	c := newTestController(t, fake, func(p *store.Prefs) {
		p.Devices = []store.Device{{ID: "dev-1", Name: "Anker Prime"}}
	})

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	waitFor(t, "direct connect", func() bool {
		_, connects, _, _ := fake.counts()
		return connects == 1
	})
	fake.mu.Lock()
	id, scans := fake.connects[0], len(fake.scans)
	fake.mu.Unlock()
	if id != "dev-1" {
		t.Fatalf("connected to %q", id)
	}
	if scans != 0 {
		t.Fatalf("scanned %d times, want direct connect", scans)
	}

	fake.emit(ble.Event{Kind: ble.KindConnected, ID: "dev-1", Name: "Anker Prime"})
	waitFor(t, "service discovery", func() bool {
		snap := c.Snapshot()
		return len(snap.Devices) == 1 && snap.Devices[0].State == string(linkDiscovering)
	})

	fake.emit(ble.Event{Kind: ble.KindServices, ID: "dev-1", Services: []string{ServiceUUID}})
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
		_, _, notifies, _ := fake.counts()
		return notifies == 1
	})
	waitFor(t, "first handshake write", func() bool {
		_, _, _, writes := fake.counts()
		return writes >= 1
	})

	ds, ok := deviceSnap(c)
	if !ok {
		t.Fatal("no device in snapshot")
	}
	if ds.State != "handshaking" {
		t.Fatalf("device state = %q, want handshaking", ds.State)
	}
	if !ds.Linked || !ds.HasDevice {
		t.Fatalf("snapshot = linked %v device %v", ds.Linked, ds.HasDevice)
	}
	if ds.DisplayName != "安克智显充Pro 160W" {
		t.Fatalf("display name = %q", ds.DisplayName)
	}
}

func TestControllerConnectToNearbyAddsDevice(t *testing.T) {
	fake := newFakeCentral()
	c := newTestController(t, fake, nil)

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	c.ScanNow()
	waitFor(t, "scan", func() bool {
		scans, _, _, _ := fake.counts()
		return scans == 1
	})
	fake.emit(ble.Event{Kind: ble.KindDiscovered, ID: "dev-1", Name: "Anker Prime", RSSI: -42})
	waitFor(t, "nearby listed", func() bool {
		return len(c.Snapshot().Nearby) == 1
	})

	c.ConnectToNearby("dev-1")
	waitFor(t, "connect", func() bool {
		_, connects, _, _ := fake.counts()
		return connects == 1
	})
	snap := c.Snapshot()
	if len(snap.Devices) != 1 || snap.Devices[0].ID != "dev-1" {
		t.Fatalf("devices = %+v", snap.Devices)
	}
	if len(snap.Nearby) != 1 || !snap.Nearby[0].Added {
		t.Fatalf("nearby = %+v", snap.Nearby)
	}
}

func TestControllerReconnectsAfterLinkLoss(t *testing.T) {
	fake := newFakeCentral()
	c := newTestController(t, fake, func(p *store.Prefs) {
		p.Devices = []store.Device{{ID: "dev-1", Name: "Anker Prime"}}
	})

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	waitFor(t, "connect", func() bool {
		_, connects, _, _ := fake.counts()
		return connects == 1
	})
	fake.emit(ble.Event{Kind: ble.KindConnected, ID: "dev-1", Name: "Anker Prime"})
	waitFor(t, "link up", func() bool {
		ds, ok := deviceSnap(c)
		return ok && ds.HasDevice
	})

	fake.emit(ble.Event{Kind: ble.KindDisconnected, ID: "dev-1"})
	waitFor(t, "reconnecting state", func() bool {
		ds, ok := deviceSnap(c)
		return ok && ds.Reconnecting
	})
	waitFor(t, "retry connect", func() bool {
		_, connects, _, _ := fake.counts()
		return connects == 2
	})
}

func TestControllerForgetDevice(t *testing.T) {
	fake := newFakeCentral()
	st := store.Open(filepath.Join(t.TempDir(), "prefs.json"))
	if err := st.Update(func(p *store.Prefs) {
		p.Devices = []store.Device{{ID: "dev-1", Name: "Anker Prime"}}
	}); err != nil {
		t.Fatalf("store: %v", err)
	}
	c := New(fake, st, "")
	c.Start()
	t.Cleanup(c.Stop)

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	waitFor(t, "connect", func() bool {
		_, connects, _, _ := fake.counts()
		return connects == 1
	})
	fake.emit(ble.Event{Kind: ble.KindConnected, ID: "dev-1", Name: "Anker Prime"})
	waitFor(t, "link up", func() bool {
		ds, ok := deviceSnap(c)
		return ok && ds.HasDevice
	})

	c.ForgetDevice("dev-1")
	waitFor(t, "forgotten", func() bool {
		return len(c.Snapshot().Devices) == 0
	})
	if prefs := st.Prefs(); len(prefs.Devices) != 0 {
		t.Fatalf("prefs devices = %+v", prefs.Devices)
	}
}

func TestControllerStopBeforeStartIsSafe(t *testing.T) {
	fake := newFakeCentral()
	st := store.Open(filepath.Join(t.TempDir(), "prefs.json"))
	c := New(fake, st, "")

	c.Stop()

	fake.mu.Lock()
	shutdown := fake.shutdown
	fake.mu.Unlock()
	if shutdown {
		t.Fatal("transport shut down before controller start")
	}
}

func TestControllerCanRestartAfterStop(t *testing.T) {
	fake := newFakeCentral()
	st := store.Open(filepath.Join(t.TempDir(), "prefs.json"))
	c := New(fake, st, "")

	c.Start()
	c.Stop()
	c.Start()
	t.Cleanup(c.Stop)

	fake.emit(ble.Event{Kind: ble.KindState, State: ble.StatePoweredOn})
	c.ScanNow()
	waitFor(t, "scan after restart", func() bool {
		scans, _, _, _ := fake.counts()
		return scans == 1
	})
}

// TestStopReleasesQueuedRequest covers shutdown while an earlier action still owns the loop.
func TestStopReleasesQueuedRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New(newFakeCentral(), store.Open(filepath.Join(t.TempDir(), "prefs.json")), "")
		c.Start()
		release := make(chan struct{})
		c.call(func() { <-release })
		result := make(chan bool, 1)
		go func() { result <- c.ask(func() bool { return true }) }()
		synctest.Wait()

		stopped := make(chan struct{})
		go func() {
			c.Stop()
			close(stopped)
		}()
		synctest.Wait()
		select {
		case ok := <-result:
			if ok {
				t.Error("queued request succeeded after shutdown")
			}
		default:
			t.Error("queued request still waiting after cancellation")
		}

		close(release)
		<-stopped
	})
}

// TestRestartIgnoresOldTimer keeps work from an ended run off the new event loop.
func TestRestartIgnoresOldTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New(newFakeCentral(), store.Open(filepath.Join(t.TempDir(), "prefs.json")), "")
		c.Start()
		old := make(chan struct{})
		c.after(time.Second, func() { close(old) })
		c.Stop()
		c.Start()
		defer c.Stop()

		time.Sleep(2 * time.Second)
		synctest.Wait()
		select {
		case <-old:
			t.Fatal("timer from the stopped controller run fired after restart")
		default:
		}
	})
}
