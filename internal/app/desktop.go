package app

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/dock"
)

// createMainWindow builds the desktop window: a sidebar of the attached
// devices beside the selected device's pages.
func (a *App) createMainWindow() {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "AnkerLinker",
		Width:           1080,
		Height:          700,
		MinWidth:        900,
		MinHeight:       620,
		StateKey:        "main",
		Hidden:          true,
		BackgroundColor: "#f2f6fa",
		Content:         ui.View(a.desktopView),
	})
	a.mainWin = win
	a.sidebarSelectionRevealed = false
	win.OnClosed(func() {
		if a.mainWin == win {
			a.mainWin = nil
			a.wvMain = nil
		}
	})
	a.createStage(win, &a.wvMain)
}

// desktopView builds the main window's frame.
func (a *App) desktopView(c *ui.Context) {
	a.buildWin = a.mainWin
	c.SetTheme(theme())
	ui.Row(c).Fill().Background(colBG).Children(func() {
		a.sidebar(c)
		ui.Box(c).Grow(1).FillHeight().Children(func() { a.content(c) })
	})
	a.addSheet(c)
	a.aboutSheet(c)
}

// sidebar keeps device discovery at the top and app actions at the bottom.
func (a *App) sidebar(c *ui.Context) {
	ui.Column(c).Width(228).FillHeight().Background(colSurface).Border(1, colLine).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.logo != nil {
				ui.Icon(c, a.logo).Size(22, 22).TextColor(colDeep)
			}
			ui.Text(c, "AnkerLinker").FontSize(16).FontWeight(700).TextColor(colInk)
		})
		ui.Column(c).FillWidth().Padding(0, 10).Children(func() {
			ui.PrimaryButton(c, "添加设备").FillWidth().Height(36).
				OnClick(func() { a.openAdd(c) })
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 10).Children(func() {
			ui.Accordion(c, func() {
				c.Key("chargers")
				ui.AccordionItem(c, fmt.Sprintf("充电器 %d", len(a.snap.Devices)), &a.chargersOpen, func() {
					a.sidebarGroup(c, &a.chargersScroll, len(a.snap.Devices), "未添加充电器", func() {
						for _, ds := range a.snap.Devices {
							c.Key(ds.ID)
							a.sidebarDeviceRow(c, ds)
						}
					})
				})
				c.Key("docks")
				ui.AccordionItem(c, fmt.Sprintf("扩展坞 %d", len(a.dockSnap)), &a.docksOpen, func() {
					a.sidebarGroup(c, &a.docksScroll, len(a.dockSnap), "未连接扩展坞", func() {
						for _, dk := range a.dockSnap {
							c.Key(dk.UID)
							a.sidebarDockRow(c, dk)
						}
					})
				})
			})
		})
		ui.Divider(c)
		ui.Column(c).FillWidth().Padding(8, 10).Gap(2).Children(func() {
			a.listRow(c, listRowOpts{icon: "settings", label: "设置", onClick: a.openAppSettings})
			a.listRow(c, listRowOpts{icon: "about", label: "关于", onClick: func() { a.aboutOpen = true }})
		})
	})
}

const sidebarDeviceHeight = 48

// sidebarGroup limits each category's viewport to three full device rows.
func (a *App) sidebarGroup(c *ui.Context, scroll *ui.ScrollState, count int, empty string, rows func()) {
	if count == 0 {
		ui.Text(c, empty).FontSize(12).TextColor(colSub).Padding(8, 10)
		return
	}
	ui.Scroll(c).TrackScroll(scroll).FillWidth().Height(float32(min(count, 3) * sidebarDeviceHeight)).Children(rows)
}

func (a *App) sidebarDeviceRow(c *ui.Context, ds anker.DeviceSnapshot) {
	active := a.selID == ds.ID && a.page != pageAppSettings
	row := ui.ButtonBase(c).FillWidth().Height(sidebarDeviceHeight).Shrink(0).Radius(8).Padding(5, 8).Tooltip(ds.DisplayName)
	if active {
		a.revealSidebarSelection(row)
		row.Background(colSoft)
	} else if row.Hovered() {
		row.Background(ui.RGBA(15, 28, 46, 0.03))
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			tint := colSub
			if online(ds) {
				tint = colDeep
			}
			a.icon(c, "bluetooth", 18, tint)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, ds.DisplayName).FontSize(14).FontWeight(500).TextColor(colInk).
					Ellipsis("…").SingleLine()
				sub := connectionText(ds)
				if ds.SessionReady && ds.TotalPower.Set && ds.TotalPower.Value != nil {
					sub = fmt.Sprintf("%s · %.1f W", sub, *ds.TotalPower.Value)
				}
				ui.Text(c, sub).FontSize(11).TextColor(colSub)
			})
			a.icon(c, "chevronRight", 14, colSub)
		})
	})
	if row.Clicked() {
		a.selID = ds.ID
		a.page = pageDevice
		a.stack = nil
	}
}

func (a *App) sidebarDockRow(c *ui.Context, dk dock.Info) {
	active := a.selID == dk.UID && a.page != pageAppSettings
	row := ui.ButtonBase(c).FillWidth().Height(sidebarDeviceHeight).Shrink(0).Radius(8).Padding(5, 8).Tooltip(dk.Name)
	if active {
		a.revealSidebarSelection(row)
		row.Background(colSoft)
	} else if row.Hovered() {
		row.Background(ui.RGBA(15, 28, 46, 0.03))
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			a.icon(c, "monitor", 18, colDeep)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, dockShortName(dk.Name)).FontSize(14).FontWeight(500).TextColor(colInk).
					Ellipsis("…").SingleLine()
				sub := "已连接"
				if speed := dk.UpstreamSpeed(); speed != "" {
					sub += " · " + speed
				}
				ui.Text(c, sub).FontSize(11).TextColor(colSub)
			})
			a.icon(c, "chevronRight", 14, colSub)
		})
	})
	if row.Clicked() {
		a.selID = dk.UID
		a.page = pageDock
		a.stack = nil
	}
}

// revealSidebarSelection brings the initial selection into view once per main window.
func (a *App) revealSidebarSelection(row ui.Element) {
	if !a.sidebarSelectionRevealed {
		row.ScrollIntoView()
		a.sidebarSelectionRevealed = true
	}
}

// content routes the selection to its page in the content pane.
func (a *App) content(c *ui.Context) {
	if a.page == pageAppSettings {
		a.centered(c, a.appSettingsPage)
		return
	}
	charger, dk := a.cur(), a.curDock()
	if a.page == pageDock {
		a.dockDashboard(c)
		return
	}
	if charger.ID == "" && dk.UID == "" {
		a.contentEmpty(c)
		return
	}
	switch a.page {
	case pageRealtime:
		if charger.ID != "" {
			a.centered(c, a.realtimePage)
			return
		}
	case pageSettings:
		if charger.ID != "" {
			a.centered(c, a.settingsPage)
			return
		}
	case pageLogs:
		a.centered(c, a.logsPage)
		return
	case pageProtocols:
		a.centered(c, a.protocolsPage)
		return
	case pageScreensaver:
		a.centered(c, a.screensaverPage)
		return
	}
	if dk.UID != "" {
		a.dockDashboard(c)
		return
	}
	a.overviewPage(c)
}

// centered caps the page column so the phone-width pages keep their
// proportions in a wide window.
func (a *App) centered(c *ui.Context, page func(*ui.Context)) {
	ui.Row(c).Fill().Justify(ui.Center).Children(func() {
		ui.Column(c).Width(600).FillHeight().Children(func() { page(c) })
	})
}

func (a *App) contentEmpty(c *ui.Context) {
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Size(88, 88).Radius(44).Background(colSoft).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			if a.logo != nil {
				ui.Icon(c, a.logo).Size(40, 40).TextColor(colDeep)
			} else {
				a.icon(c, "bluetooth", 36, colDeep)
			}
		})
		ui.Text(c, "选择左侧设备查看详情").FontSize(17).FontWeight(600).TextColor(colInk).Margin(0, 6, 0, 0)
	})
}
