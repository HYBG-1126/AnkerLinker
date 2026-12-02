// Package dock reads the Thunderbolt/USB4 devices and the power adapter
// macOS reports, so AnkerLinker can show attached Anker docks beside its
// Bluetooth chargers.
package dock

import (
	"context"
	"encoding/json"
	"os/exec"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const profilerPath = "/usr/sbin/system_profiler"

// Port is one Thunderbolt/USB4 receptacle of a dock.
type Port struct {
	Upstream bool
	Index    int
	Status   string
	Speed    string
	Micro    string
}

// VideoLink is one video adapter behind a dock. Port is the dock
// firmware's logical DP tunnel port. macOS reports whether that tunnel
// is active, but does not report which physical connector carries it.
type VideoLink struct {
	Port   int
	Active bool
}

// Info is one dock the system currently sees.
type Info struct {
	UID      string
	Name     string
	Vendor   string
	Mode     string
	DeviceID string
	VendorID string
	Firmware string
	Route    string
	Ports    []Port
	Watts    int
	Charging bool
	// USB lists the accessories attached through the dock's hubs and
	// Ethernet the dock's wired network state. Displays is the system-wide
	// list of external screens; macOS does not associate a screen with a
	// particular dock, video tunnel, or physical connector.
	USB      []USBDevice
	Displays []Display
	Ethernet Ethernet
	// VideoLinks lists the dock's DisplayPort or HDMI adapter tunnels.
	// A display using a receptacle's USB-C DP alt mode does not enumerate
	// as a Thunderbolt device. The OS reports the active tunnel, not the
	// physical connector behind it.
	VideoLinks []VideoLink
}

// UpstreamSpeed is the link speed towards this Mac, or "" when unknown.
func (i Info) UpstreamSpeed() string {
	for _, p := range i.Ports {
		if p.Upstream && p.Status == "已连接" {
			return p.Speed
		}
	}
	return ""
}

// Controller polls system_profiler in the background and republishes the
// dock list whenever it changes.
type Controller struct {
	interval time.Duration

	mu       sync.Mutex
	docks    []Info
	host     string
	onChange func()
	cancel   context.CancelFunc
	started  bool
	done     chan struct{}
	ready    chan struct{}
	readyOne sync.Once
}

// New builds a dock controller polling every five seconds.
func New() *Controller {
	return &Controller{
		interval: 5 * time.Second,
		done:     make(chan struct{}),
		ready:    make(chan struct{}),
	}
}

// Start begins the polling loop.
func (c *Controller) Start() {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.mu.Unlock()
	go c.loop(ctx)
}

// Stop ends the polling loop and waits for it to exit.
func (c *Controller) Stop() {
	c.mu.Lock()
	cancel, started := c.cancel, c.started
	c.cancel, c.started = nil, false
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if started {
		<-c.done
	}
}

// Snapshot returns the docks the last poll saw.
func (c *Controller) Snapshot() []Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Info, len(c.docks))
	copy(out, c.docks)
	return out
}

// Ready closes after the first poll has filled the snapshot. App startup
// waits for it before repainting, so a dock that enumerates while the UI
// event loop is still starting cannot be missed.
func (c *Controller) Ready() <-chan struct{} {
	return c.ready
}

// HostModel is the Mac this app runs on — the device behind a dock's
// upstream port, e.g. "MacBook Pro · Apple M4 Max"; "" until the first
// poll read it.
func (c *Controller) HostModel() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.host
}

// SetOnChange sets the callback fired after the dock list changed.
func (c *Controller) SetOnChange(fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onChange = fn
}

func (c *Controller) loop(ctx context.Context) {
	defer close(c.done)
	c.mu.Lock()
	c.host = readHostModel()
	c.mu.Unlock()
	t := time.NewTicker(c.interval)
	defer t.Stop()
	c.poll()
	c.readyOne.Do(func() { close(c.ready) })
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.poll()
		}
	}
}

func (c *Controller) poll() {
	docks := Read()
	c.mu.Lock()
	unchanged := reflect.DeepEqual(c.docks, docks)
	if !unchanged {
		c.docks = docks
	}
	fn := c.onChange
	c.mu.Unlock()
	if !unchanged && fn != nil {
		fn()
	}
}

// Read runs the profilers once and returns the docks they report.
func Read() []Info {
	docks := readThunderbolt()
	if len(docks) == 0 {
		return nil
	}
	watts, charging := readPower()
	usb, eth := readUSB(len(docks) > 0)
	displays := readDisplays()
	video := readVideo(docks)
	for i := range docks {
		docks[i].Watts = watts
		docks[i].Charging = charging
		docks[i].USB = usb
		docks[i].Displays = displays
		docks[i].Ethernet = eth
		docks[i].VideoLinks = video[docks[i].UID]
	}
	return docks
}

func profiler(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, profilerPath, args...).Output()
}

func readThunderbolt() []Info {
	data, err := profiler("SPThunderboltDataType", "-json", "-detailLevel", "mini")
	if err != nil {
		return nil
	}
	return parseThunderbolt(data)
}

func readPower() (int, bool) {
	data, err := profiler("SPPowerDataType", "-json")
	if err != nil {
		return 0, false
	}
	return parsePower(data)
}

// readHostModel reads the Mac's own name and chip once per run: it is the
// device plugged into every dock's upstream port.
func readHostModel() string {
	data, err := profiler("SPHardwareDataType", "-json")
	if err != nil {
		return ""
	}
	return parseHardware(data)
}

func parseHardware(data []byte) string {
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return ""
	}
	items, _ := root["SPHardwareDataType"].([]any)
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		name, chip := str(m["machine_name"]), str(m["chip_type"])
		switch {
		case name != "" && chip != "":
			return name + " · " + chip
		case name != "":
			return name
		case chip != "":
			return chip
		}
	}
	return ""
}

func parseThunderbolt(data []byte) []Info {
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return nil
	}
	buses, _ := root["SPThunderboltDataType"].([]any)
	var docks []Info
	for _, b := range buses {
		bus, ok := b.(map[string]any)
		if !ok {
			continue
		}
		items, _ := bus["_items"].([]any)
		for _, it := range items {
			dev, ok := it.(map[string]any)
			if !ok {
				continue
			}
			vendor := str(dev["vendor_name_key"])
			if vendor != "Anker" {
				continue
			}
			d := Info{
				UID:      str(dev["switch_uid_key"]),
				Name:     str(dev["device_name_key"]),
				Vendor:   vendor,
				Mode:     modeLabel(str(dev["mode_key"])),
				DeviceID: str(dev["device_id_key"]),
				VendorID: str(dev["vendor_id_key"]),
				Firmware: str(dev["switch_version_key"]),
				Route:    str(dev["route_string_key"]),
			}
			for key, raw := range dev {
				if !strings.HasPrefix(key, "receptacle_") {
					continue
				}
				port, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				d.Ports = append(d.Ports, Port{
					Upstream: strings.Contains(key, "upstream"),
					Index:    receptacleIndex(key),
					Status:   receptacleStatus(str(port["receptacle_status_key"])),
					Speed:    str(port["current_speed_key"]),
					Micro:    str(port["micro_version_key"]),
				})
			}
			sort.Slice(d.Ports, func(i, j int) bool {
				if d.Ports[i].Upstream != d.Ports[j].Upstream {
					return d.Ports[i].Upstream
				}
				return d.Ports[i].Index < d.Ports[j].Index
			})
			docks = append(docks, d)
		}
	}
	return docks
}

func parsePower(data []byte) (int, bool) {
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return 0, false
	}
	items, _ := root["SPPowerDataType"].([]any)
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok || str(m["_name"]) != "sppower_ac_charger_information" {
			continue
		}
		if strings.EqualFold(str(m["sppower_battery_charger_connected"]), "true") {
			watts, _ := strconv.Atoi(strings.TrimSpace(str(m["sppower_ac_charger_watts"])))
			charging := strings.EqualFold(str(m["sppower_battery_is_charging"]), "true")
			return watts, charging
		}
		return 0, false
	}
	return 0, false
}

var modeNames = map[string]string{
	"usb_four":          "USB4",
	"thunderbolt_five":  "雷电 5",
	"thunderbolt_four":  "雷电 4",
	"thunderbolt_three": "雷电 3",
}

func modeLabel(mode string) string {
	if name, ok := modeNames[mode]; ok {
		return name
	}
	return strings.ReplaceAll(mode, "_", " ")
}

func receptacleStatus(status string) string {
	switch status {
	case "receptacle_connected":
		return "已连接"
	case "receptacle_no_devices_connected":
		return "空闲"
	}
	return status
}

func receptacleIndex(key string) int {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, key)
	n, _ := strconv.Atoi(digits)
	return n
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
