package app

import (
	"fmt"
	"runtime"
	"strconv"

	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/dock"
)

func (a *App) devicesTab(c *ui.Context) {
	s := a.snap
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(16).Gap(12).Children(func() {
			ui.Row(c).FillWidth().Height(36).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "我的设备").FontSize(24).FontWeight(600).TextColor(colInk)
				ui.Spacer(c)
				if a.iconButton(c, "plus", 36, 26, colInk) {
					a.openAdd(c)
				}
			})
			if len(s.Devices) == 0 && len(a.dockSnap) == 0 {
				a.emptyState(c)
			} else {
				for _, ds := range s.Devices {
					a.deviceCard(c, ds)
				}
			}
			if len(a.dockSnap) > 0 {
				a.sectionTitle(c, "外接设备")
				for _, dk := range a.dockSnap {
					a.dockCard(c, dk)
				}
			}
			if s.StatusText != "" {
				a.footnote(c, s.StatusText)
			}
		})
	})
}

func (a *App) deviceCard(c *ui.Context, ds anker.DeviceSnapshot) {
	card := ui.ButtonBase(c).FillWidth().Height(128).Radius(24).Background(colSurface).Border(1, colLine)
	if card.Hovered() {
		card.Shadow(0, 8, 20, 0, colShadow)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Padding(18).Gap(16).AlignItems(ui.Center).Children(func() {
			if a.imgThumb != nil {
				ui.Image(c, a.imgThumb).Size(64, 78).Fit(ui.Contain)
			}
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				nameColor := colSub
				if online(ds) {
					nameColor = colInk
				}
				ui.Text(c, ds.DisplayName).FillWidth().FontSize(17).FontWeight(600).
					TextColor(nameColor).Ellipsis("…").SingleLine()
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					tint := colSub
					if online(ds) {
						tint = colDeep
					}
					a.icon(c, "bluetooth", 15, tint)
					statusColor := colSub
					if online(ds) {
						statusColor = colInkSoft
					}
					ui.Text(c, connectionText(ds)).FontSize(13).TextColor(statusColor)
					if ds.SessionReady && ds.TotalPower.Set && ds.TotalPower.Value != nil {
						ui.Spacer(c)
						ui.Text(c, fmt.Sprintf("%.1f W", *ds.TotalPower.Value)).
							FontSize(13).FontWeight(600).TextColor(colDeep)
					}
				})
				ui.Row(c).Gap(6).Children(func() {
					for _, p := range ds.Ports {
						a.portChip(c, p)
					}
				})
			})
			a.icon(c, "chevronRight", 18, colSub)
		})
	})
	if card.Clicked() {
		a.selID = ds.ID
		a.open(pageDevice)
	}
}

func (a *App) portChip(c *ui.Context, p anker.PortView) {
	bg, fg := colLine, colSub
	if p.Plugged {
		bg, fg = colSoft, colDeep
	} else if p.OutputOn {
		bg, fg = colSoft, colInkSoft
	}
	ui.Box(c).Height(20).Padding(0, 8).Radius(10).Background(bg).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, p.ID).FontSize(11).FontWeight(600).TextColor(fg)
	})
}

// dockCard is one Thunderbolt dock of the 外接设备 section.
func (a *App) dockCard(c *ui.Context, dk dock.Info) {
	card := ui.ButtonBase(c).FillWidth().Height(108).Radius(24).Background(colSurface).Border(1, colLine)
	if card.Hovered() {
		card.Shadow(0, 8, 20, 0, colShadow)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Padding(16, 18).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(52, 52).Radius(16).Background(colSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				a.icon(c, "monitor", 26, colDeep)
			})
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, dockShortName(dk.Name)).FillWidth().FontSize(17).FontWeight(600).
					TextColor(colInk).Ellipsis("…").SingleLine()
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					a.icon(c, "monitor", 14, colDeep)
					sub := "已连接"
					if speed := dk.UpstreamSpeed(); speed != "" {
						sub += " · " + speed
					}
					ui.Text(c, sub).FontSize(13).TextColor(colInkSoft)
					if dk.Watts > 0 {
						ui.Spacer(c)
						ui.Text(c, fmt.Sprintf("%d W", dk.Watts)).
							FontSize(13).FontWeight(600).TextColor(colDeep)
					}
				})
				ui.Row(c).Gap(6).Children(func() {
					if dk.Mode != "" {
						a.chip(c, dk.Mode, colLine, colSub)
					}
					if dk.Firmware != "" {
						a.chip(c, "固件 "+dk.Firmware, colLine, colSub)
					}
					if n := downstreamCount(dk); n > 0 {
						a.chip(c, fmt.Sprintf("雷电口 ×%d", n), colLine, colSub)
					}
				})
			})
			a.icon(c, "chevronRight", 18, colSub)
		})
	})
	if card.Clicked() {
		a.selID = dk.UID
		a.open(pageDock)
	}
}

func downstreamCount(dk dock.Info) int {
	n := 0
	for _, p := range dk.Ports {
		if !p.Upstream {
			n++
		}
	}
	return n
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
	ui.Modal(c, &a.addOpen, func() {
		ui.Column(c).Width(300).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "添加设备").FontSize(16).FontWeight(600).TextColor(colInk).Grow(1)
				if a.iconButton(c, "close", 28, 16, colSub) {
					a.addOpen = false
				}
			})
			nearby := make([]nearbyRow, 0, len(s.Nearby))
			for _, n := range s.Nearby {
				if n.Added {
					continue
				}
				nearby = append(nearby, nearbyRow{n.ID, n.Name, n.AdvertisedName, n.RSSI})
			}
			a.addScanStatus(c, s, len(nearby))
			blocked := s.State == "bluetoothOff" || s.State == "denied" || s.State == "unsupported"
			if blocked {
				nearby = nil
			}
			if count := len(s.Devices) + len(nearby); count > 0 {
				ui.Scroll(c).FillWidth().Height(float32(min(count, 5) * 58)).Children(func() {
					for _, ds := range s.Devices {
						c.Key(ds.ID)
						a.listRow(c, listRowOpts{
							icon: "bluetooth", label: ds.DisplayName,
							subtitle:   "已添加 · " + connectionText(ds),
							labelColor: colDeep, chevron: false,
							onClick: func() {
								a.selID = ds.ID
								a.addOpen = false
								a.open(pageDevice)
							},
						})
					}
					for _, n := range nearby {
						c.Key(n.id)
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
				})
			}
			if blocked {
				return
			}
			ui.Button(c, "重新搜索").FillWidth().Disabled(s.Scanning).
				OnClick(a.dev.ScanNow)
		})
	})
}

// addScanStatus shows why discovery is waiting and exposes the relevant system setting.
func (a *App) addScanStatus(c *ui.Context, s anker.Snapshot, nearby int) {
	var message, settingsURL string
	switch {
	case s.State == "bluetoothOff":
		message = "蓝牙未开启，请打开蓝牙后搜索。"
		settingsURL = "x-apple.systempreferences:com.apple.BluetoothSettings"
	case s.State == "denied":
		message = "需要蓝牙权限。请在系统设置的「隐私与安全性 → 蓝牙」中允许 AnkerLinker。"
		settingsURL = "x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?Privacy_Bluetooth"
	case s.State == "unsupported":
		message = s.StatusText
	case s.Scanning:
		message = "正在扫描附近的充电器…"
	case s.State == "starting":
		message = "正在启动蓝牙…"
	case nearby == 0:
		message = "未发现附近的充电器。请确认充电器已接通电源，并将它靠近电脑后重新搜索。"
	}
	if message != "" {
		ui.Text(c, message).FillWidth().FontSize(13).TextColor(colSub).TextAlign(ui.Center).Wrap()
	}
	if settingsURL != "" && runtime.GOOS == "darwin" {
		services := c.Services()
		ui.Button(c, "打开系统设置").FillWidth().OnClick(func() { services.OpenURL(settingsURL) })
	}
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
