package app

import (
	"fmt"
	"strings"

	"ankerlinker/internal/dock"
)

// dockPortDevice is something the system reports behind one physical port.
type dockPortDevice struct {
	Name           string
	Detail         string
	Meta           string
	ConnectionType string
}

// dockPortView is one physical port with a stable hardware identity. The
// human label is presentation only; state and devices are always derived
// from the hardware path in HardwareID.
type dockPortView struct {
	ID             string
	Section        string
	Label          string
	Spec           string
	HardwareID     string
	HardwareSource string
	State          portState
	Value          string
	Devices        []dockPortDevice
	Connections    []string
}

// a83b5PortViews builds the fixed fourteen-port A83B5 layout. Hardware
// data fills each row; no device or image position is used to choose a
// port.
func a83b5PortViews(dk dock.Info, host string) []dockPortView {
	uid := hardwareUID(dk.UID)
	activeVideo := activeVideoLinks(dk.VideoLinks)
	singleDisplay, hasSingleDisplay := singleExternalDisplay(activeVideo, dk.Displays)
	byPort := map[string][]dock.USBDevice{}
	for _, u := range dk.USB {
		if row, ok := usbPortRow(u); ok {
			byPort[row] = append(byPort[row], u)
		}
	}

	ports := make([]dockPortView, 0, 14)

	upConnection := "连接电脑"
	if host != "" {
		upConnection += " · " + host
	}
	upValue, upState := "", portUnknown
	if up, ok := tbUpstream(dk.Ports); ok {
		upValue, upState = receptacleRow(up)
		if upState == portInUseUnknown && host != "" {
			upState = portInUse
		}
	}
	ports = append(ports, dockPortView{
		ID:             "tb-up",
		Section:        "雷电接口",
		Label:          "Thunderbolt 5 上行口",
		Spec:           "",
		HardwareID:     tbHardwareID(uid, "upstream"),
		HardwareSource: "上行端口上报",
		State:          upState,
		Value:          upValue,
	})

	down := tbDownPorts(dk.Ports)
	downValue, downState := sharedThunderboltReport(down)
	downSource := "系统下行端口 " + downReceptaclesReport(down) + " · 无物理口映射"
	for i := 0; i < 2; i++ {
		output := i + 1
		view := dockPortView{
			ID:      fmt.Sprintf("tb-down-%d", output),
			Section: "雷电接口",
			Label:   fmt.Sprintf("Thunderbolt 5 下行  %d", output),
			Spec:    "连接外设",
			HardwareID: tbHardwareID(
				uid, fmt.Sprintf("down:%d", output)),
			HardwareSource: downSource,
			State:          downState,
			Value:          downValue,
		}
		if route, ok := a83b5VideoRouteByPortID(view.ID); ok {
			view.HardwareSource = fmt.Sprintf(
				"DP %d 视频通道 · USB 拓扑 %s", route.channel, route.usbPath)
			videoActive := false
			if _, ok := activeVideoLinkByPort(activeVideo, route.channel); ok {
				videoActive = true
				view.State = portInUseUnknown
				view.Value = "视频信号活动"
				if hasSingleDisplay {
					view.State = portInUse
					view.Value = displayName(singleDisplay)
					view.Devices = []dockPortDevice{
						displayPortDevice(singleDisplay),
					}
				}
			}
			usbDevices := byPort[view.ID]
			if len(usbDevices) > 0 {
				view.State = portInUse
				if !anyKnownUSB(usbDevices) {
					view.State = portInUseUnknown
				}
				for _, u := range usbDevices {
					view.Devices = append(view.Devices, usbPortDevice(u))
				}
			}
			switch {
			case len(view.Devices) > 1:
				view.Value = fmt.Sprintf("%d 个设备", len(view.Devices))
			case len(view.Devices) == 1:
				view.Value = view.Devices[0].Name
			case videoActive:
				view.Value = "视频信号活动"
			default:
				// A cable, a powered-off device or a charging-only load
				// cannot be distinguished from an empty receptacle.
				if downState != portInUseUnknown && downState != portUnknown {
					view.State = portNotDetected
					view.Value = ""
				}
			}
		}
		ports = append(ports, view)
	}

	for _, spec := range []struct {
		id, label, path, speed string
	}{
		{"usb-a-front", "USB-A（前面板）", "4.3", "10 Gbps"},
		{"usb-c-front-1", "USB-C（前面板 1）", "4.1", "10 Gbps · 合计 45 W"},
		{"usb-c-front-2", "USB-C（前面板 2）", "4.4", "10 Gbps · 合计 45 W"},
		{"usb-a-back-1", "USB-A（后面板 1）", "4.2.1", "10 Gbps"},
		{"usb-a-back-2", "USB-A（后面板 2）", "4.2.2", "10 Gbps"},
	} {
		view := dockPortView{
			ID:             spec.id,
			Section:        "USB",
			Label:          spec.label,
			Spec:           spec.speed,
			HardwareID:     usbHardwareID(uid, spec.path),
			HardwareSource: "USB Hub 拓扑",
			State:          portNotDetected,
		}
		devices := byPort[spec.id]
		if len(devices) > 0 {
			view.State = portInUse
			if !anyKnownUSB(devices) {
				view.State = portInUseUnknown
			}
			switch len(devices) {
			case 1:
				view.Value = usbDisplayName(devices[0])
			default:
				view.Value = fmt.Sprintf("%d 个设备", len(devices))
			}
			for _, u := range devices {
				view.Devices = append(view.Devices, usbPortDevice(u))
			}
		}
		ports = append(ports, view)
	}

	rearVideo := activeVideoLinksByPort(activeVideo, a83b5RearVideoChannel)
	sharedValue, sharedState := sharedVideoReport(rearVideo)
	sharedID := "dock:" + uid + ":video-mux"
	sharedSource := "共用视频链路"
	if len(rearVideo) > 0 {
		sharedSource = fmt.Sprintf("DP %s · DP/HDMI 共用通道", activeVideoPortsText(rearVideo))
	}
	dp := dockPortView{
		ID:             "dp",
		Section:        "视频与音频",
		Label:          "DisplayPort 2.1",
		Spec:           "与 HDMI 二选一输出",
		HardwareID:     sharedID,
		HardwareSource: sharedSource,
		State:          sharedState,
		Value:          sharedValue,
	}
	ports = append(ports,
		dp,
		dockPortView{
			ID:             "hdmi",
			Section:        "视频与音频",
			Label:          "HDMI 2.1",
			Spec:           "与 DP 二选一输出",
			HardwareID:     sharedID,
			HardwareSource: sharedSource,
			State:          sharedState,
			Value:          sharedValue,
		},
		dockPortView{
			ID:             "audio",
			Section:        "视频与音频",
			Label:          "3.5 mm 复合音频",
			Spec:           "耳机/麦克风二合一",
			HardwareID:     "dock:" + uid + ":audio-combo",
			HardwareSource: "无状态接口",
			State:          portUnknown,
		},
	)

	readers := byPort["card-reader"]
	var readerMedia []dock.USBDevice
	for _, u := range readers {
		if u.Media {
			readerMedia = append(readerMedia, u)
		}
	}
	cardID := "dock:" + uid + ":card-reader"
	cardSource := "读卡器路径未上报"
	if len(readers) > 0 {
		cardID = usbHardwareID(uid, readers[0].PortPath())
		cardSource = "USB 读卡器拓扑"
	}
	sdPresent, sdSize, sdLUNKnown := cardLUNMedia(readers, sdCardLUN)
	tfPresent, tfSize, tfLUNKnown := cardLUNMedia(readers, microSDCardLUN)
	sharedMedia := !sdLUNKnown && !tfLUNKnown && len(readerMedia) > 0
	sd := dockPortView{
		ID:             "sd",
		Section:        "存储与网络",
		Label:          "SD 卡槽",
		Spec:           "独立卡槽 · 共用读卡器",
		HardwareID:     cardLUNHardwareID(uid, readers, cardID, sdCardLUN, sdLUNKnown),
		HardwareSource: cardLUNSource(cardSource, sdCardLUN, sdLUNKnown),
	}
	tf := dockPortView{
		ID:             "tf",
		Section:        "存储与网络",
		Label:          "microSD（TF）卡槽",
		Spec:           "独立卡槽 · 共用读卡器",
		HardwareID:     cardLUNHardwareID(uid, readers, cardID, microSDCardLUN, tfLUNKnown),
		HardwareSource: cardLUNSource(cardSource, microSDCardLUN, tfLUNKnown),
	}
	switch {
	case sdLUNKnown:
		setCardSlot(&sd, "SD 存储卡", sdPresent, sdSize)
	case sharedMedia:
		setSharedCardSlot(&sd)
	default:
		setCardSlot(&sd, "SD 存储卡", false, 0)
	}
	switch {
	case tfLUNKnown:
		setCardSlot(&tf, "microSD 存储卡", tfPresent, tfSize)
	case sharedMedia:
		setSharedCardSlot(&tf)
	default:
		setCardSlot(&tf, "microSD 存储卡", false, 0)
	}
	ports = append(ports, sd, tf)

	eth := dk.Ethernet
	ethID := "dock:" + uid + ":ethernet"
	ethSource := "无硬件路径"
	if eth.HardwarePath != "" {
		ethID = usbHardwareID(uid, eth.HardwarePath)
		ethSource = "USB 网卡拓扑"
	}
	ethValue, ethState := "未检测到网卡", portUnknown
	switch {
	case eth.Name == "" && eth.Link == "":
	case eth.Link != "":
		ethValue, ethState = ethernetRow(eth.Link)
	default:
		ethValue, ethState = "状态不可读", portUnknown
	}
	ethView := dockPortView{
		ID:             "eth",
		Section:        "存储与网络",
		Label:          "2.5GbE 有线网口",
		Spec:           "RJ45",
		HardwareID:     ethID,
		HardwareSource: ethSource,
		State:          ethState,
		Value:          ethValue,
	}
	if eth.Name != "" {
		ethView.Devices = []dockPortDevice{ethernetPortDevice(eth)}
	}
	ports = append(ports, ethView)
	for i := range ports {
		if ports[i].ID == "tb-up" {
			ports[i].Connections = []string{upConnection}
			continue
		}
		ports[i].Connections = portConnectionLines(ports[i])
	}
	return ports
}

const (
	sdCardLUN      = 0
	microSDCardLUN = 1
)

// cardLUNMedia reports whether one slot's SCSI logical unit has media.
// The A83B5 card reader exposes LUN 0 for SD and LUN 1 for microSD, so
// the two slots no longer collapse into one shared "card present" flag.
func cardLUNMedia(devices []dock.USBDevice, lun int) (present bool, size int64, known bool) {
	for _, u := range devices {
		if !u.CardLUNsKnown {
			continue
		}
		known = true
		if u.CardLUNMedia[lun] {
			return true, u.CardLUNSize[lun], true
		}
	}
	return false, 0, known
}

func cardLUNHardwareID(uid string, readers []dock.USBDevice, fallback string, lun int, known bool) string {
	if !known || len(readers) == 0 {
		return fallback
	}
	return usbHardwareID(uid, fmt.Sprintf("%s:lun%d", readers[0].PortPath(), lun))
}

func cardLUNSource(source string, lun int, known bool) string {
	if !known {
		return source
	}
	return fmt.Sprintf("%s · LUN %d", source, lun)
}

func setCardSlot(v *dockPortView, label string, present bool, size int64) {
	v.State = portNotDetected
	v.Value = "未检测到存储卡"
	v.Devices = nil
	if !present {
		return
	}
	v.State = portInUse
	v.Value = label
	v.Devices = []dockPortDevice{{
		Name: label,
		Meta: cardCapacityText(size),
	}}
}

func setSharedCardSlot(v *dockPortView) {
	v.State = portInUseUnknown
	v.Value = "存储卡（SD/TF 共用）"
	v.Devices = []dockPortDevice{{
		Name:   "存储卡（SD/TF 共用）",
		Detail: "读卡器未上报卡槽",
	}}
}

func cardCapacityText(size int64) string {
	switch {
	case size >= 1_000_000_000_000:
		return fmt.Sprintf("%.1f TB", float64(size)/1_000_000_000_000)
	case size >= 1_000_000_000:
		return fmt.Sprintf("%.0f GB", float64(size)/1_000_000_000)
	case size >= 1_000_000:
		return fmt.Sprintf("%.0f MB", float64(size)/1_000_000)
	case size > 0:
		return fmt.Sprintf("%d KB", size/1_000)
	}
	return ""
}

func portConnectionLines(p dockPortView) []string {
	switch p.ID {
	case "tb-up":
		if p.Spec != "" {
			return []string{p.Spec}
		}
		return []string{"连接电脑"}
	case "eth":
		if p.State == portInUse {
			if len(p.Devices) > 0 {
				return []string{connectionLine(p, p.Devices[0])}
			}
			if p.Value != "" {
				return []string{connectionDescription("连接网络", p.Value)}
			}
			return []string{"连接网络"}
		}
		if p.Value != "" {
			return []string{p.Value}
		}
		return []string{"网线未连接"}
	case "audio":
		return []string{"设备状态不可读"}
	}
	if len(p.Devices) > 0 {
		lines := make([]string, 0, len(p.Devices))
		for _, d := range p.Devices {
			lines = append(lines, connectionLine(p, d))
		}
		return lines
	}
	if p.State == portInUseUnknown && p.Value != "" {
		return []string{"连接设备 · " + p.Value}
	}
	switch p.ID {
	case "sd", "tf":
		return []string{"未检测到存储卡"}
	case "dp", "hdmi":
		return []string{"未检测到视频设备"}
	}
	if strings.HasPrefix(p.ID, "usb-") {
		return []string{"未检测到 USB 设备"}
	}
	return []string{"未检测到设备"}
}

func connectionLine(p dockPortView, d dockPortDevice) string {
	prefix := d.ConnectionType
	detail := d.Detail
	if prefix == "" {
		prefix = "连接设备"
		switch {
		case p.ID == "sd" || p.ID == "tf":
			prefix = "连接存储卡"
		case p.ID == "dp" || p.ID == "hdmi":
			prefix = "连接视频设备"
		case p.ID == "eth":
			prefix = "连接网络"
		}
	}
	return connectionDescription(prefix, d.Name, detail, d.Meta)
}

func connectionDescription(parts ...string) string {
	nonEmpty := parts[:0]
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			nonEmpty = append(nonEmpty, part)
		}
	}
	return strings.Join(nonEmpty, " · ")
}

func usbConnectionLine(u dock.USBDevice) string {
	return connectionDescription("连接设备", usbDisplayName(u), usbDeviceDetail(u), usbSpeedText(u))
}

func displayConnectionLine(d dock.Display) string {
	return connectionDescription("连接显示器", displayName(d), d.Resolution)
}

func activeVideoLinks(links []dock.VideoLink) []dock.VideoLink {
	active := make([]dock.VideoLink, 0, len(links))
	for _, link := range links {
		if link.Active {
			active = append(active, link)
		}
	}
	return active
}

// a83b5VideoRoute maps one physical output to the DP source adapter the
// dock controller reports. The mapping is hardware, not a connector-name
// heuristic: moving the same display between the two Thunderbolt 5
// downstream connectors changed the active adapter from DP 11 (downstream
// 2) to DP 19 (downstream 1). DP 12 feeds the rear DP/HDMI mux.
type a83b5VideoRoute struct {
	portID  string
	channel int
	usbPath string
}

const (
	a83b5Downstream1VideoChannel = 19
	a83b5Downstream2VideoChannel = 11
	a83b5RearVideoChannel        = 12
)

var a83b5VideoRoutes = [...]a83b5VideoRoute{
	{portID: "tb-down-1", channel: a83b5Downstream1VideoChannel, usbPath: "2"},
	{portID: "tb-down-2", channel: a83b5Downstream2VideoChannel, usbPath: "3"},
}

func a83b5VideoRouteByPortID(id string) (a83b5VideoRoute, bool) {
	for _, route := range a83b5VideoRoutes {
		if route.portID == id {
			return route, true
		}
	}
	return a83b5VideoRoute{}, false
}

func activeVideoLinkByPort(links []dock.VideoLink, port int) (dock.VideoLink, bool) {
	for _, link := range links {
		if link.Active && link.Port == port {
			return link, true
		}
	}
	return dock.VideoLink{}, false
}

func activeVideoLinksByPort(links []dock.VideoLink, port int) []dock.VideoLink {
	var out []dock.VideoLink
	for _, link := range links {
		if link.Active && link.Port == port {
			out = append(out, link)
		}
	}
	return out
}

// singleExternalDisplay only lets a display inherit a physical connector
// when there is exactly one active video tunnel and one external screen.
// With several displays the OS does not say which tunnel drives which
// screen, so the caller keeps the port as "video active, device unknown".
func singleExternalDisplay(active []dock.VideoLink, displays []dock.Display) (dock.Display, bool) {
	if len(active) != 1 || len(displays) != 1 {
		return dock.Display{}, false
	}
	if _, ok := a83b5VideoRouteByChannel(active[0].Port); !ok {
		return dock.Display{}, false
	}
	return displays[0], true
}

func a83b5VideoRouteByChannel(channel int) (a83b5VideoRoute, bool) {
	for _, route := range a83b5VideoRoutes {
		if route.channel == channel {
			return route, true
		}
	}
	return a83b5VideoRoute{}, false
}

// sharedThunderboltReport aggregates the downstream receptacles the dock
// firmware reports. The A83B5 reports three internal receptacles for two
// physical connectors, and macOS does not expose which internal receptacle
// belongs to which connector. Both physical rows therefore carry the same
// aggregate state instead of inventing a one-to-one mapping.
func sharedThunderboltReport(down []dock.Port) (string, portState) {
	connected := false
	allIdle := len(down) > 0
	speed := ""
	for _, p := range down {
		switch p.Status {
		case "已连接":
			connected = true
			allIdle = false
			if speed == "" {
				speed = p.Speed
			}
		case "空闲":
		default:
			allIdle = false
		}
	}
	switch {
	case connected:
		value := "雷电下行链路活动 · 物理口未上报"
		if speed != "" {
			value = speed + " · " + value
		}
		return value, portInUseUnknown
	case allIdle:
		return "", portNotDetected
	case len(down) == 0:
		return "雷电下行端口状态未上报", portUnknown
	default:
		return "雷电下行端口状态不完整", portUnknown
	}
}

func downReceptaclesReport(ports []dock.Port) string {
	if len(ports) == 0 {
		return "未上报"
	}
	reports := make([]string, 0, len(ports))
	for _, p := range ports {
		report := fmt.Sprintf("%d", p.Index)
		if p.Status != "" {
			report += ":" + p.Status
		}
		reports = append(reports, report)
	}
	return strings.Join(reports, " / ")
}

func unassignedUSBDevices(dk dock.Info) []dock.USBDevice {
	var out []dock.USBDevice
	for _, u := range dk.USB {
		if _, ok := usbPortRow(u); !ok {
			out = append(out, u)
		}
	}
	return out
}

func activeVideoPortsText(links []dock.VideoLink) string {
	ports := make([]string, 0, len(links))
	for _, link := range links {
		ports = append(ports, fmt.Sprintf("%d", link.Port))
	}
	return strings.Join(ports, " / ")
}

func sharedVideoReport(active []dock.VideoLink) (string, portState) {
	if len(active) == 0 {
		return "", portNotDetected
	}
	if len(active) > 1 {
		return "视频信号活动 · 物理接口未上报", portInUseUnknown
	}
	return "视频信号活动 · 物理接口未上报", portInUseUnknown
}

func displayName(d dock.Display) string {
	if d.Name != "" {
		return d.Name
	}
	return "外接显示器（未识别）"
}

func displayPortDevice(d dock.Display) dockPortDevice {
	return dockPortDevice{
		Name:           displayName(d),
		Meta:           d.Resolution,
		ConnectionType: "连接显示器",
	}
}

func usbPortDevice(u dock.USBDevice) dockPortDevice {
	return dockPortDevice{
		Name:   usbDisplayName(u),
		Detail: usbDeviceDetail(u),
		Meta:   usbSpeedText(u),
	}
}

func ethernetPortDevice(e dock.Ethernet) dockPortDevice {
	var parts []string
	if e.Vendor != "" {
		parts = append(parts, e.Vendor)
	}
	link := strings.TrimPrefix(e.Link, "已连接 · ")
	return dockPortDevice{
		Name:   "板载 2.5GbE 网卡",
		Detail: strings.Join(parts, " · "),
		Meta:   link,
	}
}

func anyKnownUSB(devices []dock.USBDevice) bool {
	for _, u := range devices {
		if usbNameKnown(u) {
			return true
		}
	}
	return false
}

func usbNameKnown(u dock.USBDevice) bool {
	name := strings.TrimSpace(u.Name)
	if name == "" {
		return false
	}
	switch strings.ToLower(name) {
	case "usb device", "unknown", "unknown usb device":
		return false
	}
	return true
}

func usbDisplayName(u dock.USBDevice) string {
	if usbNameKnown(u) {
		return u.Name
	}
	return "USB 设备（未识别）"
}

func hardwareUID(uid string) string {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return "unknown"
	}
	return uid
}

func tbHardwareID(uid, path string) string {
	return "tb:" + uid + ":" + path
}

func usbHardwareID(uid, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		path = "unreported"
	}
	return "usb:" + uid + ":" + path
}
