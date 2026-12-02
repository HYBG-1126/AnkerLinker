package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/dock"
)

// dockPage is the panel's detail page of one Thunderbolt dock: read-only
// system information, unlike the controllable chargers.
func (a *App) dockPage(c *ui.Context) {
	dk := a.curDock()
	title := "扩展坞"
	if dk.UID != "" {
		title = dockShortName(dk.Name)
	}
	ui.Column(c).Fill().Children(func() {
		a.header(c, title, nil)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(12).Children(func() {
				if dk.UID == "" {
					a.dockGone(c)
					return
				}
				a.dockStageCard(c, dk, 240)
				a.dockUsageCard(c, dk, 0)
				a.dockInfoCard(c, dk)
				if dk.Watts > 0 {
					a.dockPowerCard(c, dk)
				}
				a.footnote(c, "数据来自 macOS 雷电、USB 与显示信息，每 5 秒刷新；无法确认的归属不猜测")
			})
		})
	})
}

// dockDashboard is the main window's full-width dock page: the product
// stage beside the port usage, with the link details and power below.
func (a *App) dockDashboard(c *ui.Context) {
	dk := a.curDock()
	ui.Column(c).Fill().Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(24).Gap(16).Children(func() {
				if dk.UID == "" {
					a.dockGone(c)
					return
				}
				a.dockHeader(c, dk)
				ui.Row(c).FillWidth().Gap(16).Children(func() {
					a.dockStageCard(c, dk, 420)
					a.dockUsageCard(c, dk, 420)
				})
				ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(3).Children(func() { a.dockInfoCard(c, dk) })
					ui.Box(c).Grow(2).Children(func() { a.dockPowerCard(c, dk) })
				})
				a.footnote(c, "数据来自 macOS 雷电、USB 与显示信息，每 5 秒刷新；USB 设备按实时 Hub 拓扑归位，无法确认的物理映射不猜测")
			})
		})
	})
}

func (a *App) dockHeader(c *ui.Context, dk dock.Info) {
	ui.Row(c).FillWidth().Height(40).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, dockShortName(dk.Name)).FontSize(22).FontWeight(700).TextColor(colInk).
			Ellipsis("…").SingleLine()
		a.chip(c, "已连接", colSoft, colDeep)
	})
}

// dockGone stands in when the selected dock is unplugged.
func (a *App) dockGone(c *ui.Context) {
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Size(76, 76).Radius(38).Background(colSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			a.icon(c, "monitor", 34, colDeep)
		})
		ui.Text(c, "扩展坞已断开").FontSize(16).FontWeight(600).TextColor(colInk).Margin(0, 6, 0, 0)
		ui.Text(c, "重新接入后这里会恢复显示").FontSize(13).TextColor(colSub)
	})
}

// dockStageCard shows the dock as an interactive 3D model with the mode
// and upstream link over it; without a stage web view it falls back to
// the official port diagram with the picked port's marker.
func (a *App) dockStageCard(c *ui.Context, dk dock.Info, height float32) {
	card := ui.Box(c).FillWidth().Height(height).Radius(20).Clip().
		Border(1, colCardBorder).
		LinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: ui.Hex("#0c1230")},
				{Color: ui.Hex("#0f1526"), At: 0.55},
				{Color: ui.Hex("#0d0e10")},
			},
		})
	card.Children(func() {
		if a.hasStage() {
			ui.WebView(c, a.stageViewCurrent()).Fill()
		} else if a.imgDock != nil {
			ui.Box(c).FillWidth().MaxWidth(height*dockDiagramAspect).AspectRatio(dockDiagramAspect).
				Attach(ui.AnchorCenter, ui.AnchorCenter).Children(func() {
				ui.Image(c, a.imgDock).Fill().Fit(ui.Contain)
				if spot, has := portSpots[a.selPort]; has {
					a.dockSpot(c, spot)
				}
			})
		}
		ui.Row(c).Height(26).Gap(6).Attach(ui.AnchorBottomLeft, ui.AnchorBottomLeft).Left(16).Bottom(16).Children(func() {
			if dk.Mode != "" {
				a.chip(c, dk.Mode, colWhiteGlass, colInk)
			}
			if speed := dk.UpstreamSpeed(); speed != "" {
				ui.Box(c).Height(26).Padding(0, 9).Radius(13).AlignItems(ui.Center).
					Background(colWhiteGlass).Border(1, colLine).Children(func() {
					ui.Text(c, "上行 "+speed).FontSize(11).FontWeight(500).TextColor(colInk)
				})
			}
		})
		label := "Anker"
		if dk.Firmware != "" {
			label += " · 固件 " + dk.Firmware
		}
		ui.Text(c, label).FontSize(11).TextColor(colSub).
			Attach(ui.AnchorTopRight, ui.AnchorTopRight).Right(16).Top(14)
		a.syncStage("a83b5")
	})
}

// dockSpot marks the picked port on the diagram: a dot on the port and a
// label chip beside it, placed left of the dot for the ports on the
// picture's right edge so the chip stays inside the diagram.
func (a *App) dockSpot(c *ui.Context, spot portSpot) {
	flip := spot.fx > 0.72
	self := ui.AnchorLeft
	if flip {
		self = ui.AnchorRight
	}
	ui.Row(c).AlignItems(ui.Center).Gap(4).Attach(ui.AnchorTopLeft, self).
		LeftPercent(spot.fx * 100).TopPercent(spot.fy * 100).Children(func() {
		if flip {
			a.chip(c, spot.label, colAccent, colSurface)
			ui.Box(c).Size(16, 16).Radius(8).Background(colAccent).Border(2, colSurface).Left(8)
			return
		}
		ui.Box(c).Size(16, 16).Radius(8).Background(colAccent).Border(2, colSurface).Left(-8)
		a.chip(c, spot.label, colAccent, colSurface)
	})
}

// dockUsageCard lists what is using the dock: the Thunderbolt
// receptacles, the USB accessories, the external display and the wired
// network. Height 0 lets the card size itself (panel); otherwise it
// scrolls inside the fixed height (desktop).
func (a *App) dockUsageCard(c *ui.Context, dk dock.Info, height float32) {
	card := ui.Column(c).FillWidth().Padding(14).Gap(4).
		Background(colSurface).Radius(20).Border(1, colCardBorder).
		Shadow(0, 6, 24, 0, colShadow)
	if height > 0 {
		card = card.Height(height)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(2, 2).Children(func() {
			ui.Text(c, "接口使用情况").FontSize(15).FontWeight(600).TextColor(colInk).Grow(1)
			ui.Text(c, "每 5 秒刷新").FontSize(11).TextColor(colSub)
		})
		rows := ui.Column(c).FillWidth().Gap(0)
		if height > 0 {
			rows = rows.Grow(1)
		}
		inner := func() {
			ui.Column(c).FillWidth().Gap(0).Children(func() {
				a.dockUsageRows(c, dk)
			})
		}
		if height > 0 {
			rows.Children(func() {
				ui.Scroll(c).Fill().Children(inner)
			})
			return
		}
		rows.Children(inner)
	})
}

// a83b5DeviceID is the device ID of the Anker Prime TB5 Docking Station;
// only for it does the card list all fourteen physical ports by name.
const a83b5DeviceID = "0x83B5"

// dockDiagramAspect is the port diagram's width over height; the port
// spots below are fractions of that image, read off the official art.
const dockDiagramAspect = 1445.0 / 1320.0

// portSpot is where one row's port sits on the diagram: as fractions of
// the image, with the short name the marker chip shows.
type portSpot struct {
	fx, fy float32
	label  string
}

// portSpots maps a port row's id to its place on the diagram.
var portSpots = map[string]portSpot{"tb-up": {0.539, 0.631, "上行口"},
	"tb-down-1":     {0.624, 0.635, "下行  1"},
	"tb-down-2":     {0.706, 0.637, "下行  2"},
	"usb-a-front":   {0.443, 0.350, "USB-A 前"},
	"usb-c-front-1": {0.303, 0.342, "USB-C 前 1"},
	"usb-c-front-2": {0.368, 0.346, "USB-C 前 2"},
	"usb-a-back-1":  {0.540, 0.570, "USB-A 后 1"},
	"usb-a-back-2":  {0.623, 0.572, "USB-A 后 2"},
	"dp":            {0.790, 0.635, "DP 2.1"},
	"hdmi":          {0.790, 0.570, "HDMI 2.1"},
	"audio":         {0.243, 0.335, "音频"},
	"sd":            {0.095, 0.290, "SD"},
	"tf":            {0.110, 0.325, "TF"},
	"eth":           {0.708, 0.574, "2.5G 网口"},
}

// tbUpstream returns the upstream receptacle the dock firmware reported.
func tbUpstream(ports []dock.Port) (dock.Port, bool) {
	for _, p := range ports {
		if p.Upstream {
			return p, true
		}
	}
	return dock.Port{}, false
}

// tbDownPorts sorts the downstream receptacles the firmware reports. The
// result is used as an aggregate because the A83B5 reports three internal
// receptacles for two physical connectors without exposing their mapping.
func tbDownPorts(ports []dock.Port) []dock.Port {
	var down []dock.Port
	for _, p := range ports {
		if !p.Upstream {
			down = append(down, p)
		}
	}
	sort.Slice(down, func(i, j int) bool { return down[i].Index < down[j].Index })
	return down
}

// portState is how much the system lets us know about one physical port.
type portState int

const (
	portUnknown      portState = iota // the system does not report this port
	portIdle                          // the hardware confirms nothing is attached
	portNotDetected                   // no enumerable device, but passive use cannot be ruled out
	portInUse                         // a device is attached and its identity is known
	portInUseUnknown                  // the port is in use, but the device cannot be identified
)

// receptacleRow maps one receptacle's firmware report to a row value and
// state.
func receptacleRow(p dock.Port) (string, portState) {
	switch p.Status {
	case "已连接":
		return p.Speed, portInUseUnknown
	case "空闲":
		return "", portIdle
	}
	return p.Status, portUnknown
}

func (a *App) dockUsageRows(c *ui.Context, dk dock.Info) {
	if dk.DeviceID == a83b5DeviceID {
		a.a83b5PortRows(c, dk)
		return
	}
	a.genericPortRows(c, dk)
}

// a83b5PortRows lists all fourteen physical ports of the A83B5 by their
// professional names. Each poll aligns USB devices through the hardware
// hub path. Video tunnels are reported separately because macOS does not
// expose which physical connector a DP-alt-mode sink uses.
func (a *App) a83b5PortRows(c *ui.Context, dk dock.Info) {
	ports := a83b5PortViews(dk, a.docks.HostModel())
	section := ""
	for _, p := range ports {
		if p.Section != section {
			if section == "" {
				a.dockSectionLabel(c, p.Section)
			} else {
				a.dockSectionDivider(c, p.Section)
			}
			section = p.Section
		}
		a.dockHardwarePortRow(c, p)
	}

	activeVideo := activeVideoLinks(dk.VideoLinks)
	_, hasAssignedDisplay := singleExternalDisplay(activeVideo, dk.Displays)
	if len(activeVideo) > 0 || len(dk.Displays) > 0 {
		if !hasAssignedDisplay && len(dk.Displays) > 0 {
			a.dockSectionDivider(c, "显示设备")
			a.dockNoteRow(c, "以下显示器无法与扩展坞物理接口一一对应，不做猜测。")
			for _, d := range dk.Displays {
				a.dockDeviceRow(c, displayConnectionLine(d), "", "")
			}
		}
	}

	unassigned := unassignedUSBDevices(dk)
	if len(unassigned) > 0 {
		a.dockSectionDivider(c, "未归属设备")
		a.dockNoteRow(c, "以下 USB 设备没有匹配到 A83B5 固定端口拓扑，不做猜测。")
		for _, u := range unassigned {
			a.dockDeviceRow(c, usbConnectionLine(u), "", "")
		}
	}
}

// genericPortRows keeps the compact summary for the Anker docks we have
// no per-port layout for.
func (a *App) genericPortRows(c *ui.Context, dk dock.Info) {
	a.dockSectionLabel(c, fmt.Sprintf("雷电接口 · %d 口", len(dk.Ports)))
	for _, p := range dk.Ports {
		label := "雷电下行口"
		if p.Upstream {
			label = "上行口（连接电脑）"
		}
		value, st := receptacleRow(p)
		a.dockPortRow(c, "", label, "", value, st)
	}

	a.dockSectionDivider(c, fmt.Sprintf("USB 外设 · %d", len(dk.USB)))
	if len(dk.USB) == 0 {
		a.dockEmptyRow(c, "未接入 USB 外设")
	}
	for _, u := range dk.USB {
		a.dockDeviceRow(c, u.Name, "", u.Speed)
	}

	a.dockSectionDivider(c, "显示与网络")
	if len(dk.Displays) == 0 {
		a.dockEmptyRow(c, "未接入外接显示器")
	}
	for _, d := range dk.Displays {
		value := d.Resolution
		if value == "" {
			value = "已连接"
		}
		a.dockDeviceRow(c, d.Name, "外接显示器", value)
	}
	link := dk.Ethernet.Link
	if dk.Ethernet.Name == "" && link == "" {
		link = "未检测到"
	}
	value, st := ethernetRow(link)
	a.dockPortRow(c, "", "有线网口", dk.Ethernet.Name, value, st)
}

// ethernetRow maps the wired link report to a row value and state.
func ethernetRow(link string) (string, portState) {
	switch {
	case strings.Contains(link, "已连接"):
		return strings.TrimPrefix(link, "已连接 · "), portInUse
	case strings.Contains(link, "未连接"):
		return "网线未连接", portNotDetected
	}
	return link, portUnknown
}

func (a *App) dockSectionLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(colSub).Margin(6, 2, 2, 2)
}

func (a *App) dockSectionDivider(c *ui.Context, label string) {
	ui.Box(c).FillWidth().Height(1).Background(colLine).Margin(6, 0, 2, 0)
	a.dockSectionLabel(c, label)
}

// dockPortRow is one physical port's line: name and spec on the left, any
// detail like the link speed in the middle and the state badge on the
// right; an unreported port shows a plain dash. A row with an id is
// clickable: picking it spots that port on the diagram beside the card,
// and picking it again clears the spot.
func (a *App) dockPortRow(c *ui.Context, id, label, sub, value string, st portState) {
	a.dockPortRowContent(c, id, label, sub, nil, value, st, true)
}

func (a *App) dockHardwarePortRow(c *ui.Context, p dockPortView) {
	a.dockPortRowContent(c, p.ID, p.Label, p.Spec, p.Connections, "", p.State, false)
}

func (a *App) dockPortRowContent(c *ui.Context, id, label, sub string, connections []string, value string, st portState, showValue bool) {
	body := func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(colInk).
					Ellipsis("…").SingleLine()
				if sub != "" {
					ui.Text(c, sub).FontSize(11).TextColor(colSub).Ellipsis("…").SingleLine()
				}
				for _, connection := range connections {
					ui.Text(c, connection).FontSize(11).TextColor(colDeep)
				}
			})
			if showValue && value != "" {
				ui.Text(c, value).FontSize(12).TextColor(colSub).Ellipsis("…").SingleLine()
			}
			if label := portStateLabel(st); label != "" {
				colors := [2]ui.Color{colSoft, colSub}
				if st == portInUse || st == portInUseUnknown {
					colors = [2]ui.Color{colAccent, colSurface}
				}
				a.chip(c, label, colors[0], colors[1])
			}
		})
	}
	if id == "" {
		ui.Row(c).FillWidth().Padding(5, 2).Children(body)
		return
	}
	row := ui.ButtonBase(c).FillWidth().Radius(8).Padding(5, 2)
	if a.selPort == id {
		row.Background(colSoft)
	} else if row.Hovered() {
		row.Background(ui.RGBA(15, 28, 46, 0.03))
	}
	row.Children(func() { body() })
	if row.Clicked() {
		a.setSelPort(id)
		a.notify()
	}
}

func portStateLabel(st portState) string {
	switch st {
	case portInUse:
		return "正在使用"
	case portInUseUnknown:
		return "已使用 · 未识别"
	case portIdle:
		return "空闲"
	case portNotDetected:
		return "未检测到设备"
	default:
		return "状态不可读"
	}
}

func usbDeviceDetail(u dock.USBDevice) string {
	return u.Vendor
}

func usbSpeedText(u dock.USBDevice) string {
	switch {
	case u.Speed != "" && u.LinkSpeed != "":
		return u.Speed + " · " + u.LinkSpeed
	case u.LinkSpeed != "":
		return u.LinkSpeed
	}
	return u.Speed
}

// dockDeviceRow is an indented row for something detected behind the
// ports, not a port itself.
func (a *App) dockDeviceRow(c *ui.Context, label, sub, value string) {
	ui.Row(c).FillWidth().Padding(5, 2).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(16, 8)
		dot := colAccent
		ui.Box(c).Size(8, 8).Radius(4).Background(dot)
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(colInk).
				Ellipsis("…").SingleLine()
			if sub != "" {
				ui.Text(c, sub).FontSize(11).TextColor(colSub).Ellipsis("…").SingleLine()
			}
		})
		if value != "" {
			ui.Text(c, value).FontSize(12).TextColor(colSub).Ellipsis("…").SingleLine()
		}
	})
}

// dockEmptyRow is a muted placeholder for a group with nothing to show.
func (a *App) dockEmptyRow(c *ui.Context, text string) {
	ui.Row(c).FillWidth().Padding(5, 2).Children(func() {
		ui.Text(c, text).FontSize(12).TextColor(colSub).SingleLine()
	})
}

// dockNoteRow is a muted explanatory line under a group, for a system
// limit the states above cannot express.
func (a *App) dockNoteRow(c *ui.Context, text string) {
	ui.Row(c).FillWidth().Padding(5, 2).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(colSub)
	})
}

func (a *App) dockInfoCard(c *ui.Context, dk dock.Info) {
	a.cardPad(c, 16, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			a.icon(c, "monitor", 24, colDeep)
			ui.Text(c, "连接信息").FontSize(15).FontWeight(600).TextColor(colInk).Margin(4, 0, 0, 8)
			ui.Spacer(c)
			if dk.Mode != "" {
				a.chip(c, dk.Mode, colSoft, colDeep)
			}
		})
		ui.Divider(c)
		a.infoRow(c, "硬件 UID", textOr(dk.UID))
		a.infoRow(c, "拓扑路由", textOr(dk.Route))
		a.infoRow(c, "链路速度", textOr(dk.UpstreamSpeed()))
		a.infoRow(c, "固件版本", textOr(dk.Firmware))
		a.infoRow(c, "设备 ID", textOr(dk.DeviceID))
		a.infoRow(c, "厂商 ID", textOr(dk.VendorID))
		a.infoRow(c, "厂商", textOr(dk.Vendor))
	})
}

func (a *App) dockPowerCard(c *ui.Context, dk dock.Info) {
	a.card(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, "系统供电").FontSize(12).TextColor(colSub)
				a.statText(c, itoa(dk.Watts), "W", 30)
			})
			label := "未充电"
			if dk.Charging {
				label = "充电中"
			}
			a.chip(c, label, colSoft, colDeep)
		})
		ui.Text(c, "经雷电线缆为本机供电").FontSize(11).TextColor(colSub)
	})
}
