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

func (a *App) sidebar(c *ui.Context) {
	ui.Column(c).Width(264).FillHeight().Background(colSurface).Border(1, colLine).Children(func() {
		ui.Row(c).FillWidth().Padding(16, 18).Gap(10).AlignItems(ui.Center).Children(func() {
			if a.logo != nil {
				ui.Icon(c, a.logo).Size(26, 26).TextColor(colDeep)
			}
			ui.Text(c, "AnkerLinker").FontSize(17).FontWeight(700).TextColor(colInk)
			ui.Spacer(c)
			ui.Text(c, "v"+a.version).FontSize(11).TextColor(colSub)
		})
		ui.Divider(c)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(10).Gap(2).Children(func() {
				a.sidebarLabel(c, "充电器")
				if len(a.snap.Devices) == 0 {
					ui.Text(c, "未添加充电器").FontSize(12).TextColor(colSub).Margin(8, 2, 8, 8)
				}
				for _, ds := range a.snap.Devices {
					a.sidebarDeviceRow(c, ds)
				}
				if len(a.dockSnap) > 0 {
					a.sidebarLabel(c, "扩展坞")
					for _, dk := range a.dockSnap {
						a.sidebarDockRow(c, dk)
					}
				}
			})
		})
		ui.Divider(c)
		ui.Column(c).FillWidth().Padding(10).Children(func() {
			a.listRow(c, listRowOpts{icon: "plus", label: "添加设备", onClick: func() { a.openAdd(c) }})
			a.listRow(c, listRowOpts{icon: "refresh", label: "检查更新", subtitle: "v" + a.version, onClick: a.checkForUpdates})
			a.listRow(c, listRowOpts{icon: "about", label: "关于 AnkerLinker", onClick: func() { a.aboutOpen = true }})
		})
	})
}

func (a *App) sidebarLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(colSub).Margin(8, 8, 4, 8)
}

func (a *App) sidebarDeviceRow(c *ui.Context, ds anker.DeviceSnapshot) {
	active := a.selID == ds.ID
	row := ui.ButtonBase(c).FillWidth().Height(56).Radius(12).Padding(8, 10)
	if active {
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
	active := a.selID == dk.UID
	row := ui.ButtonBase(c).FillWidth().Height(56).Radius(12).Padding(8, 10)
	if active {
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

// content routes the selection to its page in the content pane.
func (a *App) content(c *ui.Context) {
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
		ui.Text(c, "充电信息、实时数据与设置都在这里").FontSize(13).TextColor(colSub)
		add := ui.ButtonBase(c).Width(180).Height(42).Radius(21).Background(colAccent).Margin(0, 10, 0, 0)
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
