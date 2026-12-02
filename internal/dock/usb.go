package dock

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// USBDevice is a USB peripheral attached through a dock's hub tree.
type USBDevice struct {
	Name      string
	Vendor    string
	Serial    string
	Speed     string // "USB 3.x" or "USB 2.0"
	LinkSpeed string // negotiated USB link rate, e.g. "5 Gb/s"
	VID       int
	PID       int
	Media     bool // storage media is present behind this device
	// CardLUNsKnown is set when the mass-storage device exposes SCSI
	// logical units. The A83B5 reader reports LUN 0 for SD and LUN 1 for
	// microSD, so each slot can be attributed from hardware instead of
	// guessing from the media label.
	CardLUNsKnown bool
	CardLUNMedia  [2]bool
	CardLUNSize   [2]int64
	// HubPath locates the device on the dock's internal hub wiring, e.g.
	// "usb2:1.4.2.1" — the bus its tree hangs off plus one number per hub
	// level down to the port it plugs into. A port's numbers are fixed by
	// the board, so the path attributes every device seen on that connector;
	// "" when the device does not sit behind an attributable hub.
	HubPath string
}

// PortPath is the bus-independent hub topology for a device, e.g.
// "usb2:1.4.2.1" becomes "4.2.1". The USB2 and USB3 trees mirror each
// other behind different root numbers, so both are reduced to the path
// below the dock's own hub.
func (u USBDevice) PortPath() string {
	return PortPath(u.HubPath)
}

// PortPath reduces a full ioreg hub path to the dock's bus-independent
// hardware path.
func PortPath(hubPath string) string {
	path := hubPath
	if _, tail, ok := strings.Cut(hubPath, ":"); ok {
		path = tail
	}
	parts := strings.Split(path, ".")
	if len(parts) > 1 && (parts[0] == "1" || parts[0] == "2") {
		parts = parts[1:]
	}
	return strings.Join(parts, ".")
}

// Display is an external screen the system drives.
type Display struct {
	Name       string
	Resolution string // "1920 × 1200 · 60 Hz"
}

// Ethernet is the state of a dock-attached wired network adapter.
type Ethernet struct {
	Name         string // USB product name of the adapter
	Vendor       string
	Serial       string
	HardwarePath string // bus-independent USB topology path
	VID          int
	PID          int
	Link         string // "已连接 · 2.5 Gb/s", "未连接" or "" when absent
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
	vendor  string
	serial  string
	vid     int
	pid     int
	linkBPS int
	lun     int
	hasLUN  bool
	size    int64 // IOMedia size in bytes
	kids    []*usbNode
	parent  *usbNode
}

var (
	entryLine     = regexp.MustCompile(`^(.*)\+-o (.+)@([0-9a-f]+)\s+<class ([^,]+)`)
	entryLineNoID = regexp.MustCompile(`^(.*)\+-o (.+?)\s+<class ([^,]+)`)
	vendorIDLine  = regexp.MustCompile(`"idVendor" = (\d+)`)
	productIDLine = regexp.MustCompile(`"idProduct" = (\d+)`)
	productLine   = regexp.MustCompile(`"USB Product Name" = "(.*)"`)
	vendorLine    = regexp.MustCompile(`"USB Vendor Name" = "(.*)"`)
	serialLine    = regexp.MustCompile(`"USB Serial Number" = "(.*)"`)
	linkLine      = regexp.MustCompile(`"UsbLinkSpeed" = (\d+)`)
	lunLine       = regexp.MustCompile(`"(?:SCSI Logical Unit Number|IOUnitLUN)" = (\d+)`)
	sizeLine      = regexp.MustCompile(`"Size" = (\d+)`)
)

// parseUSBTree reads the IOUSBHostDevice dump into a node forest. The
// entry prefix grows two characters per level ("  ", "  | ", "  | | ").
func parseUSBTree(data []byte) []*usbNode {
	var roots []*usbNode
	var stack []*usbNode
	for _, line := range strings.Split(string(data), "\n") {
		m := entryLine.FindStringSubmatch(line)
		if m == nil {
			m = entryLineNoID.FindStringSubmatch(line)
		}
		if m != nil {
			depth := len(m[1]) / 2
			name, class := m[2], ""
			switch len(m) {
			case 5:
				name += "@" + m[3]
				class = m[4]
			case 4:
				class = m[3]
			}
			n := &usbNode{name: name, class: class}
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
		if m := vendorIDLine.FindStringSubmatch(line); m != nil {
			cur.vid, _ = strconv.Atoi(m[1])
		} else if m := productIDLine.FindStringSubmatch(line); m != nil {
			cur.pid, _ = strconv.Atoi(m[1])
		} else if m := productLine.FindStringSubmatch(line); m != nil {
			cur.product = m[1]
		} else if m := vendorLine.FindStringSubmatch(line); m != nil {
			cur.vendor = m[1]
		} else if m := serialLine.FindStringSubmatch(line); m != nil {
			cur.serial = m[1]
		} else if m := linkLine.FindStringSubmatch(line); m != nil {
			cur.linkBPS, _ = strconv.Atoi(m[1])
		} else if m := lunLine.FindStringSubmatch(line); m != nil {
			cur.lun, _ = strconv.Atoi(m[1])
			cur.hasLUN = true
		} else if m := sizeLine.FindStringSubmatch(line); m != nil &&
			strings.Contains(cur.class, "IOMedia") {
			cur.size, _ = strconv.ParseInt(m[1], 10, 64)
		}
	}
	return roots
}

// isDeviceClass reports whether the entry is a USB device rather than an
// interface, a hub port, the billboard pseudo device or a storage LUN.
func isDeviceClass(class string) bool {
	return class == "IOUSBHostDevice" &&
		!strings.Contains(class, "IOUSBHostInterface") &&
		!strings.Contains(class, "HubPort") &&
		!strings.Contains(class, "Billboard") &&
		!strings.Contains(class, "SCSI") &&
		!strings.Contains(class, "IOUSBMassStorage") &&
		!strings.Contains(class, "IOBlockStorage") &&
		!strings.Contains(class, "IOMedia")
}

func hasMedia(n *usbNode) bool {
	for _, k := range n.kids {
		if strings.Contains(k.class, "IOMedia") || hasMedia(k) {
			return true
		}
	}
	return false
}

// cardLUNDetails finds the SCSI logical units under a mass-storage
// device and whether each LUN currently holds media. The ioreg node name
// carries the LUN even when properties are hidden, which keeps the slot
// attribution working with older dumps.
func cardLUNDetails(n *usbNode) (known bool, media [2]bool, sizes [2]int64) {
	var walk func(*usbNode)
	walk = func(cur *usbNode) {
		if strings.Contains(cur.class, "IOSCSILogicalUnitNub") {
			lun, ok := cur.logicalUnit()
			if ok && lun >= 0 && lun < len(media) {
				known = true
				present, size := mediaDetails(cur)
				media[lun] = present
				sizes[lun] = size
			}
		}
		for _, k := range cur.kids {
			walk(k)
		}
	}
	walk(n)
	return known, media, sizes
}

func (n *usbNode) logicalUnit() (int, bool) {
	if n.hasLUN {
		return n.lun, true
	}
	i := strings.LastIndexByte(n.name, '@')
	if i < 0 {
		return 0, false
	}
	lun, err := strconv.Atoi(n.name[i+1:])
	return lun, err == nil
}

func mediaDetails(n *usbNode) (present bool, size int64) {
	var walk func(*usbNode)
	walk = func(cur *usbNode) {
		if cur.class == "IOMedia" {
			present = true
			if cur.size > size {
				size = cur.size
			}
		}
		for _, k := range cur.kids {
			walk(k)
		}
	}
	for _, k := range n.kids {
		walk(k)
	}
	return present, size
}

// isHubName reports whether an entry is a hub or hub port rather than a
// usable accessory.
func isHubName(name string) bool {
	return strings.Contains(strings.ToLower(name), "hub")
}

// isDockComposite identifies the dock's own USB control device. Other
// peripherals from the same vendor must stay visible as accessories.
func isDockComposite(n *usbNode) bool {
	if n.vid != ankerUSBVendor {
		return false
	}
	name := strings.ToLower(n.displayName())
	return strings.Contains(name, "docking station") || strings.Contains(name, "dock")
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
				case isDockComposite(n):
				case strings.Contains(name, "LAN") || strings.Contains(name, "Ethernet"):
					nics = append(nics, *n)
				default:
					speed := "USB 2.0"
					if n.usb3() {
						speed = "USB 3.x"
					}
					cardLUNsKnown, cardLUNMedia, cardLUNSizes := cardLUNDetails(n)
					devices = append(devices, USBDevice{
						Name:          name,
						Vendor:        n.vendor,
						Serial:        n.serial,
						Speed:         speed,
						LinkSpeed:     usbLinkSpeed(n.linkBPS),
						VID:           n.vid,
						PID:           n.pid,
						Media:         hasMedia(n),
						CardLUNsKnown: cardLUNsKnown,
						CardLUNMedia:  cardLUNMedia,
						CardLUNSize:   cardLUNSizes,
						HubPath:       hubPath(n),
					})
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

func usbLinkSpeed(bps int) string {
	switch {
	case bps >= 20_000_000_000:
		return "20 Gb/s"
	case bps >= 10_000_000_000:
		return "10 Gb/s"
	case bps >= 5_000_000_000:
		return "5 Gb/s"
	case bps >= 480_000_000:
		return "480 Mb/s"
	case bps >= 12_000_000:
		return "12 Mb/s"
	case bps > 0:
		return "1.5 Mb/s"
	}
	return ""
}

// readUSB runs ioreg once and resolves the dock's USB accessories and
// wired network state.
func readUSB(dockAttached bool) ([]USBDevice, Ethernet) {
	data, err := ioreg("-r", "-c", "IOUSBHostDevice", "-l", "-w0")
	if err != nil {
		return nil, Ethernet{}
	}
	devices, nics := parseUSB(data, dockAttached)
	eth := Ethernet{}
	if len(nics) > 0 {
		name, link := nicLink(nics[0])
		eth.Vendor = nics[0].vendor
		eth.Serial = nics[0].serial
		eth.HardwarePath = PortPath(hubPath(&nics[0]))
		eth.VID = nics[0].vid
		eth.PID = nics[0].pid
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

// readVideo reads each dock's DisplayPort or HDMI adapter tunnels. The
// tunnel number and activity are hardware facts; their physical
// connector destinations are not exposed by macOS.
func readVideo(docks []Info) map[string][]VideoLink {
	data, err := ioreg("-r", "-c", "IOThunderboltPort", "-l", "-w0")
	if err != nil {
		return nil
	}
	return parseVideoLinksByUID(data, docks)
}

var (
	ioregEntryLine = regexp.MustCompile(`^.*\+-o .+ <class ([^,]+)`)
	tbPortNumber   = regexp.MustCompile(`"Port Number" = (\d+)`)
	tbPortDesc     = regexp.MustCompile(`"Description" = "(.*)"`)
	tbDPState      = regexp.MustCompile(`"DP State" = (\d+)`)
	tbVendorName   = regexp.MustCompile(`"Device Vendor Name" = "(.*)"`)
	tbModelName    = regexp.MustCompile(`"Device Model Name" = "(.*)"`)
)

// thunderboltRoots splits ioreg's forest into its top-level controllers.
func thunderboltRoots(data []byte) []string {
	var roots []string
	var b strings.Builder
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "+-o ") && b.Len() > 0 {
			roots = append(roots, b.String())
			b.Reset()
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if b.Len() > 0 {
		roots = append(roots, b.String())
	}
	return roots
}

// isAnkerDockRoot rejects the Mac's own Thunderbolt controllers, which
// also expose DP or HDMI adapter ports. Reading every controller would
// confuse the built-in HDMI output with the dock's downstream ports.
func isAnkerDockRoot(root string) bool {
	foundVendor := false
	for _, m := range tbVendorName.FindAllStringSubmatch(root, -1) {
		if m[1] == "Anker" {
			foundVendor = true
			break
		}
	}
	if !foundVendor {
		return false
	}
	for _, m := range tbModelName.FindAllStringSubmatch(root, -1) {
		if strings.Contains(strings.ToLower(m[1]), "dock") {
			return true
		}
	}
	return false
}

// parseVideoLinks walks the Anker dock's Thunderbolt port tree and keeps
// only its DP-or-HDMI adapter ports.
func parseVideoLinks(data []byte) []VideoLink {
	for _, root := range thunderboltRoots(data) {
		if isAnkerDockRoot(root) {
			return parseDockVideoLinks([]byte(root))
		}
	}
	return nil
}

// parseVideoLinksByUID pairs every Anker dock root with the Switch UID
// reported by system_profiler. ioreg exposes the same UID as a decimal
// integer, which keeps video tunnels from leaking between multiple docks.
func parseVideoLinksByUID(data []byte, docks []Info) map[string][]VideoLink {
	out := make(map[string][]VideoLink, len(docks))
	for _, root := range thunderboltRoots(data) {
		if !isAnkerDockRoot(root) {
			continue
		}
		for _, dk := range docks {
			decimal, ok := thunderboltUIDDecimal(dk.UID)
			if !ok || !strings.Contains(root, `"UID" = `+decimal) {
				continue
			}
			out[dk.UID] = parseDockVideoLinks([]byte(root))
			break
		}
	}
	return out
}

func thunderboltUIDDecimal(uid string) (string, bool) {
	uid = strings.TrimSpace(uid)
	uid = strings.TrimPrefix(strings.TrimPrefix(uid, "0x"), "0X")
	n, err := strconv.ParseUint(uid, 16, 64)
	if err != nil {
		return "", false
	}
	return strconv.FormatUint(n, 10), true
}

func parseDockVideoLinks(data []byte) []VideoLink {
	type adapter struct {
		port   int
		desc   string
		out    bool
		active bool
	}
	var cur *adapter
	var found []adapter
	flush := func() {
		if cur != nil && cur.port > 0 && cur.out && cur.desc == "DP or HDMI Adapter" {
			found = append(found, *cur)
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if m := ioregEntryLine.FindStringSubmatch(line); m != nil {
			if m[1] == "IOThunderboltPort" {
				flush()
				cur = &adapter{}
			} else if cur != nil && m[1] == "AppleThunderboltDPOutAdapterOS2" {
				cur.out = true
			}
			continue
		}
		if cur == nil {
			continue
		}
		if m := tbPortNumber.FindStringSubmatch(line); m != nil {
			cur.port, _ = strconv.Atoi(m[1])
		} else if m := tbPortDesc.FindStringSubmatch(line); m != nil {
			cur.desc = m[1]
		} else if m := tbDPState.FindStringSubmatch(line); m != nil {
			state, _ := strconv.Atoi(m[1])
			cur.active = state == 2
		}
	}
	flush()
	sort.Slice(found, func(i, j int) bool { return found[i].port < found[j].port })
	links := make([]VideoLink, 0, len(found))
	for _, a := range found {
		links = append(links, VideoLink{Port: a.port, Active: a.active})
	}
	return links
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
