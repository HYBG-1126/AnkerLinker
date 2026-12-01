package dock

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// USBDevice is a USB peripheral attached through a dock's hub tree.
type USBDevice struct {
	Name  string
	Speed string // "USB 3.x" or "USB 2.0"
	// HubPath locates the device on the dock's internal hub wiring, e.g.
	// "usb2:1.4.2.1" — the bus its tree hangs off plus one number per hub
	// level down to the port it plugs into. A port's numbers are fixed by
	// the board, so a path calibrated once against a known connector
	// attributes every device seen on it; "" when the device does not sit
	// behind an attributable hub.
	HubPath string
}

// Display is an external screen the system drives.
type Display struct {
	Name       string
	Resolution string // "1920 × 1200 · 60 Hz"
}

// Ethernet is the state of a dock-attached wired network adapter.
type Ethernet struct {
	Name string // USB product name of the adapter
	Link string // "已连接 · 2.5 Gb/s", "未连接" or "" when absent
}

// ankerUSBVendor is Anker's USB vendor id; every dock enumerates at least
// one composite device with it.
const ankerUSBVendor = 0x291a

// intelHubVendor and viaHubVendor are the hub vendors inside this dock:
// the Thunderbolt controller's own USB3 hub and the VIA hub chains.
const (
	intelHubVendor = 0x8087
	viaHubVendor   = 0x2109
)

var ioregPath = "/usr/sbin/ioreg"

func ioreg(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, ioregPath, args...).Output()
}

// usbNode is one entry of the ioreg USB tree. The dump also nests
// interfaces and hub ports under devices, so every entry carries its
// class and only device classes are reported.
type usbNode struct {
	name    string // entry name including "@location"
	class   string
	product string // "USB Product Name", empty when absent
	vid     int
	kids    []*usbNode
	parent  *usbNode
}

var (
	entryLine   = regexp.MustCompile(`^(.*)\+-o (.+)@([0-9a-f]+)\s+<class ([^,]+)`)
	vendorLine  = regexp.MustCompile(`"idVendor" = (\d+)`)
	productLine = regexp.MustCompile(`"USB Product Name" = "(.*)"`)
)

// parseUSBTree reads the IOUSBHostDevice dump into a node forest. The
// entry prefix grows two characters per level ("  ", "  | ", "  | | ").
func parseUSBTree(data []byte) []*usbNode {
	var roots []*usbNode
	var stack []*usbNode
	for _, line := range strings.Split(string(data), "\n") {
		if m := entryLine.FindStringSubmatch(line); m != nil {
			depth := len(m[1]) / 2
			n := &usbNode{name: m[2] + "@" + m[3], class: m[4]}
			for len(stack) > depth {
				stack = stack[:len(stack)-1]
			}
			if len(stack) > 0 {
				n.parent = stack[len(stack)-1]
				n.parent.kids = append(n.parent.kids, n)
			} else {
				roots = append(roots, n)
			}
			stack = append(stack, n)
			continue
		}
		if len(stack) == 0 {
			continue
		}
		cur := stack[len(stack)-1]
		if m := vendorLine.FindStringSubmatch(line); m != nil {
			cur.vid, _ = strconv.Atoi(m[1])
		} else if m := productLine.FindStringSubmatch(line); m != nil {
			cur.product = m[1]
		}
	}
	return roots
}

// isDeviceClass reports whether the entry is a USB device rather than an
// interface, a hub port, the billboard pseudo device or a storage LUN.
func isDeviceClass(class string) bool {
	return !strings.Contains(class, "IOUSBHostInterface") &&
		!strings.Contains(class, "HubPort") &&
		!strings.Contains(class, "Billboard") &&
		!strings.Contains(class, "SCSI")
}

// isHubName reports whether an entry is a hub or hub port rather than a
// usable accessory.
func isHubName(name string) bool {
	return strings.Contains(strings.ToLower(name), "hub")
}

// inDockTree reports whether a top-level subtree belongs to a dock: it
// carries an Anker device, the Thunderbolt controller's Intel hub, or —
// when a dock is attached — a VIA hub chain. The tunneled USB2/USB3
// controller trees hang straight off the root, so membership, not
// ancestry, is what ties accessories to the dock.
func inDockTree(root *usbNode, dockAttached bool) bool {
	found := false
	var walk func(n *usbNode)
	walk = func(n *usbNode) {
		if n.vid == ankerUSBVendor || n.vid == intelHubVendor ||
			(dockAttached && n.vid == viaHubVendor) {
			found = true
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(root)
	return found
}

// ancestors lists a node's chain up to its subtree root.
func (n *usbNode) ancestors() []*usbNode {
	var out []*usbNode
	for p := n.parent; p != nil; p = p.parent {
		out = append(out, p)
	}
	return out
}

func (n *usbNode) usb3() bool {
	for _, a := range append(n.ancestors(), n) {
		if strings.Contains(a.name, "USB3") {
			return true
		}
	}
	return false
}

func (n *usbNode) displayName() string {
	if n.product != "" {
		return n.product
	}
	if i := strings.IndexByte(n.name, '@'); i > 0 {
		return n.name[:i]
	}
	return n.name
}

// hubPath names where a device sits: the bus its tree hangs off plus the
// dotted port path, e.g. "usb2:1.4.2.1"; "" when it has no location.
func hubPath(n *usbNode) string {
	i := strings.IndexByte(n.name, '@')
	if i < 0 {
		return ""
	}
	bus := "usb2"
	if n.usb3() {
		bus = "usb3"
	}
	return bus + ":" + locPath(n.name[i+1:])
}

// locPath turns an ioreg location id into its dotted port path, e.g.
// 0x00142100 into "1.4.2.1": one hex nibble per hub level above the
// speed byte, root first, unused deep levels dropped.
func locPath(loc string) string {
	v, err := strconv.ParseUint(loc, 16, 64)
	if err != nil || v == 0 {
		return ""
	}
	v >>= 8
	var digits []int
	for v > 0 {
		digits = append(digits, int(v&0xf))
		v >>= 4
	}
	// digits run deepest port first; drop the levels past the device.
	for len(digits) > 0 && digits[0] == 0 {
		digits = digits[1:]
	}
	if len(digits) == 0 {
		return ""
	}
	parts := make([]string, len(digits))
	for i, d := range digits {
		parts[len(digits)-1-i] = strconv.Itoa(d)
	}
	return strings.Join(parts, ".")
}

// parseUSB walks the dump and returns the accessories and network
// adapters attached through dock hub trees. A leaf is a device without
// device-class children; interface children of a composite device do not
// stop it from being a leaf.
func parseUSB(data []byte, dockAttached bool) (devices []USBDevice, nics []usbNode) {
	for _, root := range parseUSBTree(data) {
		if !inDockTree(root, dockAttached) {
			continue
		}
		var walk func(n *usbNode)
		walk = func(n *usbNode) {
			if isDeviceClass(n.class) {
				name := n.displayName()
				leaf := true
				for _, k := range n.kids {
					if isDeviceClass(k.class) {
						leaf = false
						break
					}
				}
				switch {
				case !leaf, isHubName(name), isHubName(n.name):
				case n.vid == ankerUSBVendor:
				case strings.Contains(name, "LAN") || strings.Contains(name, "Ethernet"):
					nics = append(nics, *n)
				default:
					speed := "USB 2.0"
					if n.usb3() {
						speed = "USB 3.x"
					}
					devices = append(devices, USBDevice{Name: name, Speed: speed, HubPath: hubPath(n)})
				}
			}
			for _, k := range n.kids {
				walk(k)
			}
		}
		walk(root)
	}
	return devices, nics
}

// readUSB runs ioreg once and resolves the dock's USB accessories and
// wired network state.
func readUSB(dockAttached bool) ([]USBDevice, Ethernet) {
	data, err := ioreg("-r", "-c", "IOUSBHostDevice", "-w0")
	if err != nil {
		return nil, Ethernet{}
	}
	devices, nics := parseUSB(data, dockAttached)
	eth := Ethernet{}
	if len(nics) > 0 {
		name, link := nicLink(nics[0])
		if name != "" {
			eth.Name = name
		} else {
			eth.Name = nics[0].displayName()
		}
		eth.Link = link
	}
	return devices, eth
}

var resLine = regexp.MustCompile(`^\s*media: (\S+)`)

// nicLink maps the adapter to its BSD interface and reports the carrier
// state and negotiated speed, "" when the system cannot tell.
func nicLink(nic usbNode) (string, string) {
	ports, err := listHardwarePorts()
	if err != nil {
		return "", nic.displayName()
	}
	ifc, port := matchHardwarePort(ports, nic.displayName())
	if ifc == "" {
		return "", port
	}
	out, err := exec.Command("/sbin/ifconfig", ifc).Output()
	if err != nil {
		return port, "未连接"
	}
	status, media := parseIfconfig(out)
	if status != "active" {
		return port, "未连接"
	}
	return port, "已连接 · " + linkSpeed(media)
}

func linkSpeed(media string) string {
	switch {
	case strings.HasPrefix(media, "10G"):
		return "10 Gb/s"
	case strings.HasPrefix(media, "5G"):
		return "5 Gb/s"
	case strings.HasPrefix(media, "2.5G"):
		return "2.5 Gb/s"
	case strings.HasPrefix(media, "1000"):
		return "1 Gb/s"
	case strings.HasPrefix(media, "100"):
		return "100 Mb/s"
	case strings.HasPrefix(media, "10"):
		return "10 Mb/s"
	}
	return "未知速率"
}

var hardwarePort = regexp.MustCompile(`Hardware Port: (.+)\nDevice: (\S+)`)

// listHardwareports runs networksetup once per poll.
func listHardwarePorts() ([]byte, error) {
	return exec.Command("/usr/sbin/networksetup", "-listallhardwareports").Output()
}

// matchHardwarePort pairs the adapter's USB product name with its
// hardware port, ignoring punctuation (ioreg sanitizes "/" and "." to
// "_"). The port's own name is returned for display, "" when no port
// matches.
func matchHardwarePort(ports []byte, productName string) (string, string) {
	target := normalizeName(productName)
	for _, m := range hardwarePort.FindAllStringSubmatch(string(ports), -1) {
		if normalizeName(m[1]) == target {
			return m[2], m[1]
		}
	}
	return "", ""
}

// parseIfconfig pulls the status and media type out of one interface's
// ifconfig output.
func parseIfconfig(out []byte) (status, media string) {
	for _, line := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(line)
		if s, ok := strings.CutPrefix(t, "status: "); ok {
			status = s
		} else if m := resLine.FindStringSubmatch(t); m != nil {
			media = m[1]
		}
	}
	return status, media
}

// normalizeName keeps lowercase letters and digits only, so ioreg's
// underscore-sanitized product names compare against hardware port names.
func normalizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

var resParts = regexp.MustCompile(`(\d+)\s*x\s*(\d+)(?: @ ([\d.]+)Hz)?`)

// readVideo reports whether a DisplayPort stream is tunneled through a
// Thunderbolt device right now: while the host drives a display behind a
// dock, the dock's DP-out adapters flip to DP state 2 with hot plug
// detect. macOS does not say which output receptacle carries the stream,
// so this stays a per-dock aggregate.
func readVideo() bool {
	data, err := ioreg("-r", "-c", "AppleThunderboltDPOutAdapterOS2", "-w0")
	if err != nil {
		return false
	}
	return parseVideo(data)
}

// parseVideo scans an AppleThunderboltDPOutAdapterOS2 dump for an adapter
// whose DP state reads enabled (2); idle adapters report 0.
func parseVideo(data []byte) bool {
	return strings.Contains(string(data), `"DP State" = 2`)
}

// readDisplays lists the external screens the system drives.
func readDisplays() []Display {
	data, err := profiler("SPDisplaysDataType", "-json")
	if err != nil {
		return nil
	}
	return parseDisplays(data)
}

func parseDisplays(data []byte) []Display {
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return nil
	}
	buses, _ := root["SPDisplaysDataType"].([]any)
	var out []Display
	for _, b := range buses {
		gpu, ok := b.(map[string]any)
		if !ok {
			continue
		}
		ndrvs, _ := gpu["spdisplays_ndrvs"].([]any)
		for _, it := range ndrvs {
			nd, ok := it.(map[string]any)
			if !ok || str(nd["spdisplays_connection_type"]) == "spdisplays_internal" {
				continue
			}
			d := Display{Name: str(nd["_name"])}
			if m := resParts.FindStringSubmatch(str(nd["_spdisplays_resolution"])); m != nil {
				d.Resolution = m[1] + " × " + m[2]
				if m[3] != "" {
					if hz, err := strconv.ParseFloat(m[3], 64); err == nil {
						d.Resolution += fmt.Sprintf(" · %g Hz", hz)
					}
				}
			}
			out = append(out, d)
		}
	}
	return out
}
