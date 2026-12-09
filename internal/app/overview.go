package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
)

// devicePowerCap is the total output ceiling the A2687 reports for itself.
const devicePowerCap = 160.0

// overviewPage is the main window's dashboard for the selected charger: the
// total output on top, the product stage beside the port rows, the power
// timeline and the session statistics.
func (a *App) overviewPage(c *ui.Context) {
	ds := a.cur()
	ui.Column(c).Fill().Children(func() {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(24).Gap(16).Children(func() {
				a.overviewHeader(c, ds)
				a.summaryCard(c, ds)
				ui.Row(c).FillWidth().Gap(16).Children(func() {
					a.stageCard(c, ds)
					a.portsCard(c, ds)
				})
				a.timelineCard(c, ds)
				a.statsBar(c, ds)
			})
		})
	})
	a.timerOptionsSheet(c)
}

func (a *App) overviewHeader(c *ui.Context, ds anker.DeviceSnapshot) {
	ui.Row(c).FillWidth().Height(40).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, ds.DisplayName).FontSize(22).FontWeight(700).TextColor(colInk).
			Ellipsis("…").SingleLine()
		label, bg, fg := "未连接", colLine, colSub
		switch {
		case ds.SessionReady:
			label, bg, fg = "已连接", colSoft, colDeep
		case ds.Reconnecting:
			label = "重连中"
		case ds.Linked:
			label = "连接中"
		}
		a.chip(c, label, bg, fg)
		ui.Spacer(c)
		if a.iconButton(c, "log", 32, 18, colInkSoft) {
			a.open(pageLogs)
		}
	})
}

func (a *App) summaryCard(c *ui.Context, ds anker.DeviceSnapshot) {
	total, plugged := 0.0, 0
	if ds.TotalPower.Set && ds.TotalPower.Value != nil {
		total = *ds.TotalPower.Value
	}
	for _, p := range ds.Ports {
		if p.Plugged {
			plugged++
		}
	}
	a.card(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, "实时总输出").FontSize(15).FontWeight(600).TextColor(colInk)
				ui.Text(c, fmt.Sprintf("已接入 %d / %d 端口 · 上限 %d W", plugged, anker.PortCount, int(devicePowerCap))).
					FontSize(12).TextColor(colSub)
			})
			value := "--"
			if ds.TotalPower.Set && ds.TotalPower.Value != nil {
				value = fmt.Sprintf("%.1f", total)
			}
			a.statText(c, value, "W", 40)
		})
		a.progressBar(c, float32(total/devicePowerCap), 8)
	})
}

func (a *App) stageCard(c *ui.Context, ds anker.DeviceSnapshot) {
	card := ui.Box(c).Grow(2).Height(380).Radius(20).Clip().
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
		if !a.showDevice() {
			a.stageOffline(c, ds)
			return
		}
		if a.hasStage() {
			ui.WebView(c, a.stageViewCurrent()).Fill()
		} else {
			a.stageArt2D(c, ds)
		}
		a.stageOverlays(c, ds)
		a.syncStage(a.chargerStageModel(ds))
	})
}

// stageArt2D is the fallback stage without a 3D web view: the product
// image with a cable drawn over every plugged port.
func (a *App) stageArt2D(c *ui.Context, ds anker.DeviceSnapshot) {
	stageH := float32(300)
	stage := ui.Box(c).Width(stageH*504/729).Height(stageH).
		Attach(ui.AnchorCenter, ui.AnchorCenter)
	stage.Children(func() {
		if a.imgDevice != nil {
			ui.Image(c, a.imgDevice).Fill().Fit(ui.Contain)
		}
		for i := range a.imgCables {
			if a.imgCables[i] != nil && ds.Ports[i].Plugged {
				ui.Image(c, a.imgCables[i]).Fill().Fit(ui.Contain)
			}
		}
	})
}

// stageOverlays paints the live port chips, the settings button and the
// model label over whichever stage artwork is showing.
func (a *App) stageOverlays(c *ui.Context, ds anker.DeviceSnapshot) {
	ui.Column(c).Gap(6).Attach(ui.AnchorLeft, ui.AnchorLeft).Left(16).Bottom(38).Children(func() {
		for _, p := range ds.Ports {
			label := "未接入"
			bg, fg := colWhiteGlass, colInkSoft
			if p.Plugged {
				label = "已接入"
				if p.Power.Set && p.Power.Value != nil && *p.Power.Value > 0 {
					label = fmt.Sprintf("%.1f W", *p.Power.Value)
					bg, fg = colSoft, colDeep
				}
			}
			ui.Row(c).Height(26).Padding(0, 9).Gap(6).Radius(13).AlignItems(ui.Center).
				Background(bg).Border(1, colLine).Children(func() {
				a.badge(c, p.ID, p.Plugged, 24, 15)
				ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg)
			})
		}
	})

	ui.Column(c).Gap(6).AlignItems(ui.End).
		Attach(ui.AnchorTopRight, ui.AnchorTopRight).Right(14).Top(14).Children(func() {
		setting := ui.ButtonBase(c).Height(30).Padding(0, 12).Radius(15).
			Background(colWhiteGlass).Border(1, colLine)
		if setting.Pressed() {
			setting.Opacity(0.7)
		}
		setting.Children(func() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				a.icon(c, "settings", 14, colInkSoft)
				ui.Text(c, "设备设置").FontSize(12).TextColor(colInk)
			})
		})
		if setting.Clicked() {
			a.open(pageSettings)
		}

		ui.Row(c).Height(30).Padding(0, 8).Gap(6).AlignItems(ui.Center).
			Radius(15).Background(colWhiteGlass).Border(1, colLine).Children(func() {
			enabled := a.chargerStageModel(ds) == "a2687-wukong"
			label := ui.Text(c, "联名").FontSize(12).TextColor(colInk)
			ui.Switch(c, &enabled).LabelledBy(label).OnClick(func() {
				a.toggleWukongAppearance(c, ds)
			})
		})
	})

	ui.Text(c, textOr(ds.Model)+" · 固件 "+textOr(ds.Firmware)).FontSize(11).TextColor(colSub).
		Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).Right(16).Bottom(14)
}

func (a *App) stageOffline(c *ui.Context, ds anker.DeviceSnapshot) {
	ui.Column(c).Fill().Padding(24).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Size(56, 56).Radius(28).Background(colSoft).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			a.icon(c, "bluetooth", 28, colDeep)
		})
		label := "未连接设备"
		if ds.Reconnecting {
			label = "正在重连充电器"
		}
		ui.Text(c, label).FontSize(15).FontWeight(600).TextColor(colInk).Margin(0, 6, 0, 0)
		ui.Text(c, ds.StatusText).FillWidth().FontSize(12).TextColor(colSub).
			TextAlign(ui.Center).Wrap()
		if ds.Reconnecting {
			return
		}
		connect := ui.ButtonBase(c).Width(160).Height(38).Radius(19).Background(colAccent).Margin(0, 8, 0, 0)
		if connect.Pressed() {
			connect.Opacity(0.85)
		}
		connect.Children(func() {
			ui.Text(c, "连接充电器").FontSize(13).FontWeight(600).TextColor(colSurface)
		})
		if connect.Clicked() {
			a.dev.ConnectDevice(ds.ID)
			c.Toast("正在连接充电器…")
		}
	})
}

func (a *App) portsCard(c *ui.Context, ds anker.DeviceSnapshot) {
	ui.Column(c).Grow(3).Height(380).Padding(14).Gap(4).
		Background(colSurface).Radius(20).Border(1, colCardBorder).
		Shadow(0, 6, 24, 0, colShadow).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(2, 2).Children(func() {
			ui.Text(c, "端口").FontSize(15).FontWeight(600).TextColor(colInk).Grow(1)
			ui.Text(c, "实时刷新 · 6 秒").FontSize(11).TextColor(colSub)
		})
		for i, p := range ds.Ports {
			i, p := i, p
			if i > 0 {
				ui.Box(c).FillWidth().Height(1).Background(colLine)
			}
			a.portRow(c, ds, i, p)
		}
	})
}

func (a *App) portRow(c *ui.Context, ds anker.DeviceSnapshot, i int, p anker.PortView) {
	ui.Row(c).FillWidth().Grow(1).Padding(8, 4).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				a.badge(c, p.ID, p.Plugged, 32, 18)
				label := "未接入"
				switch {
				case !p.OutputOn && !p.Plugged:
					label = "输出关闭"
				case p.Plugged && p.Cable.Set && p.Cable.Value != nil && *p.Cable.Value != "":
					label = *p.Cable.Value
				case p.Plugged:
					label = "已接入"
				}
				ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(colInk).
					Ellipsis("…").SingleLine().Grow(1)
			})
			va := "--V / --A"
			if p.Plugged || (p.Voltage.Set && p.Voltage.Value != nil) {
				va = voltsText(p.Voltage) + " / " + ampsText(p.Current)
			}
			if s := optText(p.Charging); p.Plugged && s != "—" {
				va += " · " + s
			}
			ui.Text(c, va).FontSize(11).TextColor(colSub).Ellipsis("…").SingleLine()
		})
		value := "--"
		if p.Plugged {
			value = wattsText(p.Power)
		}
		a.statText(c, value, "W", 20)
		if a.roundToggle(c, "clock", false, p.TimerOn, false) {
			if a.requireSession(c) {
				a.port = i
				a.timerOpen = true
			}
		}
		if a.roundToggle(c, "power", true, p.OutputOn, !ds.SessionReady) {
			if a.requireSession(c) {
				next := !p.OutputOn
				if a.dev.SetPortPower(ds.ID, i, next) {
					if next {
						c.Toast(p.ID + " 输出已开启")
					} else {
						c.Toast(p.ID + " 输出已关闭")
					}
				} else {
					c.Toast("端口指令发送失败")
				}
			}
		}
	})
}

func (a *App) timelineCard(c *ui.Context, ds anker.DeviceSnapshot) {
	a.card(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "功率时间线").FontSize(15).FontWeight(600).TextColor(colInk).Grow(1)
			ui.Text(c, "近 5 分钟 · 6 秒采样").FontSize(11).TextColor(colSub)
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				a.sparklineScale(c, ds.History, 140, devicePowerCap)
			})
			ui.Column(c).Width(52).Height(140).AlignItems(ui.End).Children(func() {
				ui.Text(c, "160 W").FontSize(10).TextColor(colSub)
				ui.Spacer(c)
				ui.Text(c, "80 W").FontSize(10).TextColor(colSub)
				ui.Spacer(c)
				ui.Text(c, "0").FontSize(10).TextColor(colSub)
			})
		})
	})
}

func (a *App) statsBar(c *ui.Context, ds anker.DeviceSnapshot) {
	peak, avg, cur := "--", "--", "--"
	if len(ds.History) > 0 {
		high, sum := ds.History[0], 0.0
		for _, v := range ds.History {
			high = math.Max(high, v)
			sum += v
		}
		peak = fmt.Sprintf("%.1f", high)
		avg = fmt.Sprintf("%.1f", sum/float64(len(ds.History)))
		cur = fmt.Sprintf("%.1f", ds.History[len(ds.History)-1])
	}
	plugged := 0
	for _, p := range ds.Ports {
		if p.Plugged {
			plugged++
		}
	}
	ui.Row(c).FillWidth().Padding(18).Background(colSurface).Radius(20).
		Border(1, colCardBorder).Shadow(0, 6, 24, 0, colShadow).Children(func() {
		a.statCell(c, "峰值功率", peak, "W")
		a.statDivider(c)
		a.statCell(c, "平均功率", avg, "W")
		a.statDivider(c)
		a.statCell(c, "当前功率", cur, "W")
		a.statDivider(c)
		a.statCell(c, "已接入端口", fmt.Sprintf("%d / %d", plugged, anker.PortCount), "")
	})
}

func (a *App) statCell(c *ui.Context, label, value, unit string) {
	ui.Column(c).Grow(1).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(colSub)
		if unit == "" {
			ui.Text(c, value).FontSize(22).FontWeight(700).TextColor(colInk)
			return
		}
		a.statText(c, value, unit, 22)
	})
}

func (a *App) statDivider(c *ui.Context) {
	ui.Box(c).Width(1).Height(38).Background(colLine).Margin(0, 18, 0, 18)
}
