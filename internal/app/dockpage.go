package app

import (
	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/dock"
)

// dockPage is the detail page of one Thunderbolt dock: read-only system
// information, unlike the controllable chargers.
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
				a.dockConnectCard(c, dk)
				a.dockPortsCard(c, dk)
				if dk.Watts > 0 {
					a.dockPowerCard(c, dk)
				}
				a.footnote(c, "数据来自 macOS 雷电与电源信息，每 5 秒刷新")
			})
		})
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

func (a *App) dockConnectCard(c *ui.Context, dk dock.Info) {
	a.cardPad(c, 16, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			a.icon(c, "monitor", 24, colDeep)
			ui.Text(c, "已连接").FontSize(15).FontWeight(600).TextColor(colInk).Margin(4, 0, 0, 0)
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

func (a *App) dockPortsCard(c *ui.Context, dk dock.Info) {
	a.cardPad(c, 8, func() {
		ui.Text(c, "接口状态").FontSize(13).FontWeight(600).TextColor(colInkSoft).Margin(0, 0, 0, 4)
		for i, p := range dk.Ports {
			label := "雷电下行口"
			if p.Upstream {
				label = "上行口（连接电脑）"
			} else if p.Index > 0 {
				label = itoa(p.Index) + " 号雷电口"
			}
			a.listRow(c, listRowOpts{
				icon: "output", label: label,
				subtitle: p.Micro,
				value:    p.Status + " · " + p.Speed,
				divider:  i < len(dk.Ports)-1,
			})
		}
		if len(dk.Ports) == 0 {
			ui.Text(c, "未读取到雷电端口").FontSize(13).TextColor(colSub)
		}
	})
}

func (a *App) dockPowerCard(c *ui.Context, dk dock.Info) {
	a.card(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "系统供电").FontSize(12).TextColor(colSub).Grow(1)
			label := "未充电"
			if dk.Charging {
				label = "充电中"
			}
			a.chip(c, label, colSoft, colDeep)
		})
		a.statText(c, itoa(dk.Watts), "W", 30)
		ui.Text(c, "扩展坞经雷电线缆为本机供电").FontSize(11).TextColor(colSub)
	})
}
