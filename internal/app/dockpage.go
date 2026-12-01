package app

import (
	"fmt"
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
				a.footnote(c, "数据来自 macOS 雷电、USB 与显示信息，每 5 秒刷新")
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
					a.dockStageCard(c, dk, 380)
					a.dockUsageCard(c, dk, 380)
				})
				ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(3).Children(func() { a.dockInfoCard(c, dk) })
					ui.Box(c).Grow(2).Children(func() { a.dockPowerCard(c, dk) })
				})
				a.footnote(c, "数据来自 macOS 雷电、USB 与显示信息，每 5 秒刷新；USB 外设按系统拓扑归属到扩展坞，供参考")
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

// dockStageCard shows the official render with the mode and upstream
// link beside it.
func (a *App) dockStageCard(c *ui.Context, dk dock.Info, height float32) {
	card := ui.Box(c).FillWidth().Height(height).Radius(20).Clip().
		Border(1, colCardBorder).
		LinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: colSurface},
				{Color: ui.Hex("#eef5f9"), At: 0.55},
				{Color: ui.Hex("#e5edf3"), At: 1},
			},
		})
	card.Children(func() {
		art := height - 80
		ui.Box(c).Size(art, art).Attach(ui.AnchorCenter, ui.AnchorCenter).Children(func() {
			if a.imgDock != nil {
				ui.Image(c, a.imgDock).Fill().Fit(ui.Contain)
			}
		})
		ui.Row(c).Height(26).Gap(6).Attach(ui.AnchorLeft, ui.AnchorLeft).Left(16).Bottom(16).Children(func() {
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
			Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).Right(16).Bottom(16)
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
			a.dockUsageRows(c, dk)
		}
		if height > 0 {
			rows.Children(func() {
				ui.Scroll(c).Grow(1).Children(inner)
			})
			return
		}
		rows.Children(inner)
	})
}

func (a *App) dockUsageRows(c *ui.Context, dk dock.Info) {
	a.dockSectionLabel(c, fmt.Sprintf("雷电接口 · %d 口", len(dk.Ports)))
	for _, p := range dk.Ports {
		label := "雷电下行口"
		if p.Upstream {
			label = "上行口（连接电脑）"
		}
		ok := p.Status == "已连接"
		value := p.Status
		if p.Speed != "" {
			value += " · " + p.Speed
		}
		a.dockUsageRow(c, label, "", value, ok)
	}

	a.dockSectionDivider(c, fmt.Sprintf("USB 外设 · %d", len(dk.USB)))
	if len(dk.USB) == 0 {
		a.dockUsageRow(c, "未接入 USB 外设", "", "", false)
	}
	for _, u := range dk.USB {
		a.dockUsageRow(c, u.Name, "", u.Speed, true)
	}

	a.dockSectionDivider(c, "显示与网络")
	if len(dk.Displays) == 0 {
		a.dockUsageRow(c, "未接入外接显示器", "", "", false)
	}
	for _, d := range dk.Displays {
		value := d.Resolution
		if value == "" {
			value = "已连接"
		}
		a.dockUsageRow(c, d.Name, "", value, true)
	}
	link := dk.Ethernet.Link
	if dk.Ethernet.Name == "" && link == "" {
		link = "未检测到"
	}
	a.dockUsageRow(c, "有线网口", dk.Ethernet.Name, link, strings.Contains(link, "已连接"))
}

func (a *App) dockSectionLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(colSub).Margin(6, 2, 2, 2)
}

func (a *App) dockSectionDivider(c *ui.Context, label string) {
	ui.Box(c).FillWidth().Height(1).Background(colLine).Margin(6, 0, 2, 0)
	a.dockSectionLabel(c, label)
}

// dockUsageRow is one compact line of the usage card: a status dot, the
// port or device name and its state.
func (a *App) dockUsageRow(c *ui.Context, label, sub, value string, ok bool) {
	dot := colLine
	if ok {
		dot = colAccent
	}
	ui.Row(c).FillWidth().Padding(5, 2).Gap(10).AlignItems(ui.Center).Children(func() {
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
