package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
)

var modeOptions = []struct {
	label string
	value int
}{
	{"AI 模式", 0},
	{"标准模式", 1},
}

var timerOptions = []struct {
	label   string
	seconds int
}{
	{"关闭", 0},
	{"15 分钟", 900},
	{"30 分钟", 1800},
	{"1 小时", 3600},
	{"2 小时", 7200},
}

func (a *App) showDevice() bool {
	ds := a.cur()
	return ds.Linked || ds.Reconnecting
}

func (a *App) currentPort() anker.PortView {
	return a.cur().Ports[a.port]
}

func (a *App) devicePage(c *ui.Context) {
	ds := a.cur()
	title := "设备详情"
	if ds.ID != "" {
		title = ds.DisplayName
	}
	ui.Column(c).Fill().Children(func() {
		a.header(c, title, func() {
			if a.iconButton(c, "log", 32, 20, colInkSoft) {
				a.open(pageLogs)
			}
			if a.iconButton(c, "settings", 32, 20, colInkSoft) {
				a.open(pageSettings)
			}
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(12).Children(func() {
				a.hero(c)
				if !a.showDevice() && len(a.snap.Nearby) > 0 {
					a.nearbyCard(c)
				}
				a.portSummary(c)
				a.realtimeRow(c)
				a.totalCard(c)
				a.heading(c, "端口控制")
				a.portControl(c)
				a.cardPad(c, 6, func() {
					a.listRow(c, listRowOpts{
						icon: "info", label: "充电模式", value: modeLabel(ds.ChargingMode),
						onClick: func() {
							if a.requireSession(c) {
								a.modeOpen = true
							}
						},
					})
				})
				if f := a.deviceFootnote(); f != "" {
					a.footnote(c, f)
				}
			})
		})
	})
	a.modeOptionsSheet(c)
	a.timerOptionsSheet(c)
}

// hero is the product stage, or the not-connected state when it stands in.
func (a *App) hero(c *ui.Context) {
	ds := a.cur()
	hero := ui.Box(c).
		FillWidth().
		Height(300).
		Radius(28).
		Clip().
		LinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: colSurface},
				{Color: ui.Hex("#eef5f9"), At: 0.55},
				{Color: ui.Hex("#e5edf3"), At: 1},
			},
		})
	hero.Children(func() {
		if a.showDevice() {
			if a.hasStage() {
				ui.WebView(c, a.stageViewCurrent()).Fill()
			} else {
				a.heroArt2D(c, ds)
			}
			a.heroOverlays(c, ds)
			a.syncStage(a.chargerStageModel(ds))
			return
		}

		ui.Column(c).Fill().Padding(24, 0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Box(c).Size(56, 56).Radius(28).Background(colSoft).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				a.icon(c, "bluetooth", 28, colDeep)
			})
			label := "未连接设备"
			if ds.Reconnecting {
				label = "正在重连充电器"
			}
			ui.Text(c, label).FontSize(15).FontWeight(600).TextColor(colInk).Margin(0, 6, 0, 0)
			ui.Text(c, ds.StatusText).FillWidth().FontSize(12).TextColor(colSub).TextAlign(ui.Center).Wrap()
		})
	})
}

// heroArt2D is the fallback hero without a 3D web view: the product image
// with a cable drawn over every plugged port.
func (a *App) heroArt2D(c *ui.Context, ds anker.DeviceSnapshot) {
	stageH := float32(372)
	stage := ui.Box(c).Width(stageH*504/729).Height(stageH).
		Attach(ui.AnchorTop, ui.AnchorTop).Top(14)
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

// heroOverlays paints the output chip and the bluetooth button over
// whichever hero artwork is showing.
func (a *App) heroOverlays(c *ui.Context, ds anker.DeviceSnapshot) {
	output := "无输出"
	if ids := pluggedIDs(ds); len(ids) > 0 {
		output = "输出中 " + strings.Join(ids, " ")
	}
	chip := ui.Row(c).Height(30).Padding(0, 12).Gap(4).AlignItems(ui.Center).
		Radius(15).Background(colWhiteGlass).Border(1, colLine).
		Attach(ui.AnchorBottomLeft, ui.AnchorBottomLeft).Left(14).Bottom(14)
	chip.Children(func() {
		a.icon(c, "output", 14, colDeep)
		ui.Text(c, output).FontSize(12).TextColor(colInkSoft)
	})

	fab := ui.ButtonBase(c).Size(44, 44).Radius(14).Background(colSoft).
		Attach(ui.AnchorBottomRight, ui.AnchorBottomRight).Right(14).Bottom(14)
	if fab.Pressed() {
		fab.Opacity(0.6)
	}
	fab.Children(func() {
		a.icon(c, "bluetooth", 22, colDeep)
	})
	if fab.Clicked() {
		switch {
		case ds.Reconnecting && !ds.SessionReady:
			c.Toast("正在自动重连充电器…")
		case ds.Linked:
			if ds.SessionReady {
				c.Toast("蓝牙已连接")
			} else {
				c.Toast(textOr(ds.StatusText))
			}
		default:
			a.dev.ConnectDevice(ds.ID)
			c.Toast("正在连接充电器…")
		}
	}
}

func optText(o anker.OptString) string {
	if !o.Set || o.Value == nil || strings.TrimSpace(*o.Value) == "" {
		return "—"
	}
	return *o.Value
}

func pluggedIDs(ds anker.DeviceSnapshot) []string {
	var ids []string
	for _, p := range ds.Ports {
		if p.Plugged {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// nearbyCard lists the chargers seen while this device is not connected.
func (a *App) nearbyCard(c *ui.Context) {
	nearby := a.snap.Nearby
	a.cardPad(c, 8, func() {
		ui.Text(c, "附近的安克设备").FontSize(13).FontWeight(600).TextColor(colInkSoft).Margin(0, 0, 0, 4)
		for i, n := range nearby {
			n := n
			a.listRow(c, listRowOpts{
				icon: "bluetooth", label: n.Name, subtitle: n.AdvertisedName,
				value: itoaDBm(n.RSSI), labelColor: colDeep,
				divider: i < len(nearby)-1,
				onClick: func() {
					c.Toast("正在连接 " + n.Name + " …")
					a.dev.ConnectToNearby(n.ID)
				},
			})
		}
	})
}

func (a *App) portSummary(c *ui.Context) {
	ds := a.cur()
	a.cardPad(c, 8, func() {
		ui.Row(c).FillWidth().Children(func() {
			for i, p := range ds.Ports {
				i, p := i, p
				item := ui.ButtonBase(c).Grow(1).Height(86).Radius(14)
				if a.port == i {
					item.Background(colSoft)
				} else if item.Hovered() {
					item.Background(ui.RGBA(15, 28, 46, 0.03))
				}
				item.Children(func() {
					ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(4).Children(func() {
						a.badge(c, p.ID, p.Plugged, 30, 18)
						value := "--"
						if p.Plugged {
							value = wattsText(p.Power)
						}
						a.statText(c, value, "W", 20)
						va := "--V / --A"
						if p.Plugged || (p.Voltage.Set && p.Voltage.Value != nil) {
							va = voltsText(p.Voltage) + " / " + ampsText(p.Current)
						}
						ui.Text(c, va).FontSize(11).TextColor(colSub)
					})
				})
				if item.Clicked() {
					a.port = i
				}
			}
		})
	})
}

func (a *App) realtimeRow(c *ui.Context) {
	ds := a.cur()
	row := ui.ButtonBase(c).FillWidth().Height(28).Radius(8)
	if row.Hovered() {
		row.Opacity(0.7)
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "实时数据").FontSize(15).FontWeight(600).TextColor(colInk)
			label, bg, fg := "连接中", colLine, colSub
			switch {
			case ds.SessionReady:
				label, bg, fg = "实时", colSoft, colDeep
			case ds.Reconnecting:
				label = "重连中"
			case !ds.Linked:
				label = "未连接"
			case ds.State == "handshaking":
				label = "握手中"
			}
			a.chip(c, label, bg, fg)
			ui.Spacer(c)
			ui.Text(c, "›").FontSize(18).TextColor(colSub)
		})
	})
	if row.Clicked() {
		a.open(pageRealtime)
	}
}

func (a *App) totalCard(c *ui.Context) {
	ds := a.cur()
	a.card(c, func() {
		ui.Text(c, "总输出").FontSize(12).TextColor(colSub)
		a.statText(c, wattsText(ds.TotalPower), "W", 30)
		a.sparkline(c, ds.History, 64)
	})
}

func (a *App) portControl(c *ui.Context) {
	ds := a.cur()
	port := a.currentPort()
	a.card(c, func() {
		ui.Segmented(c, &a.port, "C1", "C2", "C3").FillEqually()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "端口设置").FontSize(14).TextColor(colInk).Grow(1)
			if a.roundToggle(c, "clock", false, port.TimerOn, false) {
				if a.requireSession(c) {
					a.timerOpen = true
				}
			}
			if a.roundToggle(c, "power", true, port.OutputOn, !ds.SessionReady) {
				if a.requireSession(c) {
					next := !port.OutputOn
					if a.dev.SetPortPower(ds.ID, a.port, next) {
						if next {
							c.Toast(port.ID + " 输出已开启")
						} else {
							c.Toast(port.ID + " 输出已关闭")
						}
					} else {
						c.Toast("端口指令发送失败")
					}
				}
			}
		})
		ui.Divider(c)
		cable := "未检测到线缆"
		if port.Plugged {
			cable = "已连接"
			if port.Cable.Set && port.Cable.Value != nil && *port.Cable.Value != "" {
				cable = *port.Cable.Value
			}
		}
		a.infoRow(c, "线缆信息", cable)
		a.infoRow(c, "充电信息", optText(port.Charging))
		a.infoRow(c, "设备信息", textOr(ds.Model))
	})
}

func (a *App) infoRow(c *ui.Context, label, value string) {
	ui.Row(c).FillWidth().Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(colSub)
		ui.Text(c, value).FontSize(13).TextColor(colInk).TextAlign(ui.End).
			Ellipsis("…").SingleLine().Grow(1)
	})
}

func (a *App) requireSession(c *ui.Context) bool {
	if a.cur().SessionReady {
		return true
	}
	c.Toast("请先连接充电器并等待安克会话建立")
	return false
}

func (a *App) deviceFootnote() string {
	ds := a.cur()
	switch {
	case ds.Reconnecting && !ds.SessionReady:
		return "充电器暂时断开，正在自动重连…"
	case !ds.SessionReady:
		return ds.StatusText
	case !ds.HasTelemetry:
		return "会话已建立，等待设备上报遥测数据…"
	}
	return ""
}

// optionSheet is the bottom-style chooser shared by the device and settings
// pages: a modal of one row per option, the current one highlighted.
func (a *App) optionSheet(c *ui.Context, open *bool, title string, options []string, current string, onPick func(int)) {
	ui.Modal(c, open, func() {
		ui.Column(c).Width(300).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(16).FontWeight(600).TextColor(colInk).
				TextAlign(ui.Center).Margin(0, 4, 0, 8)
			for i, label := range options {
				i, label := i, label
				active := label == current
				row := ui.ButtonBase(c).FillWidth().Height(46).Radius(12).Padding(0, 12)
				if active {
					row.Background(colSoft)
				} else if row.Hovered() {
					row.Background(ui.RGBA(15, 28, 46, 0.03))
				}
				row.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						color := colInk
						weight := 400
						if active {
							color, weight = colDeep, 600
						}
						ui.Text(c, label).FontSize(14).FontWeight(weight).TextColor(color).Grow(1)
						if active {
							ui.Box(c).Size(8, 8).Radius(4).Background(colDeep)
						}
					})
				})
				if row.Clicked() {
					*open = false
					onPick(i)
				}
			}
		})
	})
}

func (a *App) modeOptionsSheet(c *ui.Context) {
	ds := a.cur()
	labels := make([]string, len(modeOptions))
	for i, o := range modeOptions {
		labels[i] = o.label
	}
	a.optionSheet(c, &a.modeOpen, "充电模式", labels, modeLabel(ds.ChargingMode), func(i int) {
		if a.dev.SetChargingMode(ds.ID, modeOptions[i].value) {
			c.Toast("已切换为 " + labels[i])
		} else {
			c.Toast("充电模式指令发送失败")
		}
	})
}

func (a *App) timerOptionsSheet(c *ui.Context) {
	ds := a.cur()
	port := a.currentPort()
	labels := make([]string, len(timerOptions))
	for i, o := range timerOptions {
		labels[i] = o.label
	}
	current := ""
	if !port.TimerOn {
		current = "关闭"
	}
	a.optionSheet(c, &a.timerOpen, port.ID+" 定时关闭", labels, current, func(i int) {
		opt := timerOptions[i]
		if !a.dev.SetPortTimer(ds.ID, a.port, opt.seconds) {
			c.Toast("定时指令发送失败")
			return
		}
		a.dev.SetPortTimerOn(ds.ID, a.port, opt.seconds > 0)
		if opt.seconds > 0 {
			c.Toast(port.ID + " 定时" + opt.label)
		} else {
			c.Toast(port.ID + " 定时已关闭")
		}
	})
}
