package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

func (a *App) devicesTab(c *ui.Context) {
	s := a.snap
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(16).Gap(16).Children(func() {
			ui.Row(c).FillWidth().Height(36).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "我的设备").FontSize(24).FontWeight(600).TextColor(colInk)
				ui.Spacer(c)
				if a.iconButton(c, "plus", 36, 26, colInk) {
					a.openAdd(c)
				}
			})
			if s.Paired {
				a.deviceCard(c)
			} else {
				a.emptyState(c)
			}
			if s.Paired && !online(s) && s.StatusText != "" {
				a.footnote(c, s.StatusText)
			}
		})
	})
}

func (a *App) deviceCard(c *ui.Context) {
	s := a.snap
	card := ui.ButtonBase(c).FillWidth().Height(128).Radius(24).Background(colSurface).Border(1, colLine)
	if card.Hovered() {
		card.Shadow(0, 8, 20, 0, colShadow)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Padding(18).Gap(16).AlignItems(ui.Center).Children(func() {
			if a.imgThumb != nil {
				ui.Image(c, a.imgThumb).Size(80, 98).Fit(ui.Contain)
			}
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				name := s.DisplayName
				if !s.HasDevice {
					name = "Anker 充电器"
				}
				nameColor := colSub
				if online(s) {
					nameColor = colInk
				}
				ui.Text(c, name).FillWidth().FontSize(17).FontWeight(600).TextColor(nameColor).Ellipsis("…").SingleLine()
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					tint := colSub
					if online(s) {
						tint = colDeep
					}
					a.icon(c, "bluetooth", 15, tint)
					statusColor := colSub
					if online(s) {
						statusColor = colInkSoft
					}
					ui.Text(c, connectionText(s)).FontSize(13).TextColor(statusColor)
				})
			})
			if s.HasDevice {
				a.icon(c, "chevronRight", 18, colSub)
			}
		})
	})
	if card.Clicked() {
		if s.HasDevice {
			a.open(pageDevice)
		} else {
			c.Toast("正在搜索充电器，稍后可进入详情")
		}
	}
}

func (a *App) emptyState(c *ui.Context) {
	ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(10).Margin(0, 72, 0, 0).Children(func() {
		ui.Box(c).Size(76, 76).Radius(38).Background(colSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			a.icon(c, "bluetooth", 34, colDeep)
		})
		ui.Text(c, "暂无设备").FontSize(16).FontWeight(600).TextColor(colInk).Margin(0, 6, 0, 0)
		ui.Text(c, "接通充电器电源后，点击下方按钮添加").FontSize(13).TextColor(colSub)
		add := ui.ButtonBase(c).Width(160).Height(42).Radius(21).Background(colAccent).Margin(0, 12, 0, 0)
		if add.Pressed() {
			add.Opacity(0.85)
		}
		add.Children(func() {
			ui.Text(c, "添加设备").FontSize(14).FontWeight(600).TextColor(colSurface)
		})
		if add.Clicked() {
			a.openAdd(c)
		}
	})
}

func (a *App) openAdd(c *ui.Context) {
	a.dev.ScanNow()
	a.addOpen = true
}

func (a *App) addSheet(c *ui.Context) {
	s := a.snap
	showAdded := s.Paired && s.HasDevice
	ui.Modal(c, &a.addOpen, func() {
		ui.Column(c).Width(300).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "添加设备").FontSize(16).FontWeight(600).TextColor(colInk).Grow(1)
				if a.iconButton(c, "close", 28, 16, colSub) {
					a.addOpen = false
				}
			})
			if showAdded {
				a.listRow(c, listRowOpts{
					icon: "bluetooth", label: s.DisplayName,
					subtitle:   "已添加 · " + connectionText(s),
					labelColor: colDeep, chevron: false,
					onClick: func() {
						a.addOpen = false
						a.open(pageDevice)
					},
				})
			}
			nearby := make([]nearbyRow, 0, len(s.Nearby))
			for _, n := range s.Nearby {
				if showAdded && n.Added {
					continue
				}
				nearby = append(nearby, nearbyRow{n.ID, n.Name, n.AdvertisedName, n.RSSI})
			}
			if !showAdded && len(nearby) == 0 {
				text := "未发现附近的设备\n请确认充电器已接通电源后重新搜索"
				if s.Scanning {
					text = "正在搜索附近的充电器…\n请确认充电器已接通电源"
				}
				ui.Text(c, text).FillWidth().FontSize(13).TextColor(colSub).TextAlign(ui.Center).Wrap()
			}
			for _, n := range nearby {
				n := n
				a.listRow(c, listRowOpts{
					icon: "bluetooth", label: n.name, subtitle: n.advertisedName,
					value: itoaDBm(n.rssi), labelColor: colDeep, chevron: false,
					onClick: func() {
						a.dev.ConnectToNearby(n.id)
						a.addOpen = false
						c.Toast("正在连接 " + n.name + " …")
					},
				})
			}
			rescan := ui.ButtonBase(c).FillWidth().Height(38).Radius(19).Background(colBG)
			if rescan.Pressed() {
				rescan.Opacity(0.8)
			}
			rescan.Children(func() {
				ui.Text(c, "重新搜索").FontSize(13).FontWeight(600).TextColor(colInk)
			})
			if rescan.Clicked() {
				a.dev.ScanNow()
			}
		})
	})
}

type nearbyRow struct {
	id, name, advertisedName string
	rssi                     int
}

func itoa(v int) string {
	return strconv.Itoa(v)
}

func itoaDBm(v int) string {
	if v == 0 {
		return ""
	}
	return strconv.Itoa(v) + " dBm"
}
