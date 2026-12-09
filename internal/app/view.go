package app

import "github.com/egoist/mygo/ui"

// view builds the window's frame from the app's state.
func (a *App) view(c *ui.Context) {
	a.buildWin = a.win
	c.SetTheme(theme())
	c.OnWindowShortcut(0, ui.KeyEscape, func() { a.hide() })

	ui.Box(c).Fill().Background(colBG).Border(1, ui.RGBA(15, 28, 46, 0.12)).Children(func() {
		switch a.page {
		case pageDevices:
			a.devicesPage(c)
		case pageDevice:
			a.devicePage(c)
		case pageRealtime:
			a.realtimePage(c)
		case pageAppSettings:
			a.appSettingsPage(c)
		case pageSettings:
			a.settingsPage(c)
		case pageProtocols:
			a.protocolsPage(c)
		case pageScreensaver:
			a.screensaverPage(c)
		case pageLogs:
			a.logsPage(c)
		case pageDock:
			a.dockPage(c)
		}
	})
}

func (a *App) devicesPage(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		ui.Box(c).Grow(1).Children(func() {
			if a.tab == 0 {
				a.devicesTab(c)
			} else {
				a.profileTab(c)
			}
		})
		a.tabBar(c)
	})
	a.addSheet(c)
}

func (a *App) tabBar(c *ui.Context) {
	ui.Row(c).FillWidth().Height(58).Background(colSurface).Border(1, colLine).Children(func() {
		a.tabButton(c, 0, "grid", "设备")
		a.tabButton(c, 1, "user", "我的")
	})
}

func (a *App) tabButton(c *ui.Context, index int, icon, label string) {
	active := a.tab == index
	fg := colSub
	if active {
		fg = colDeep
	}
	elem := ui.ButtonBase(c).Grow(1).FillHeight()
	elem.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Justify(ui.Center).Gap(3).Children(func() {
			a.icon(c, icon, 22, fg)
			ui.Text(c, label).FontSize(10).TextColor(fg).FontWeight(func() int {
				if active {
					return 600
				}
				return 400
			}())
		})
	})
	if elem.Clicked() {
		a.tab = index
	}
}

// header is the page header with a back button and right-hand actions.
func (a *App) header(c *ui.Context, title string, actions func()) {
	ui.Box(c).FillWidth().Height(56).Children(func() {
		back := ui.ButtonBase(c).Size(32, 32).Radius(16).Attach(ui.AnchorLeft, ui.AnchorLeft).Left(12)
		if back.Pressed() {
			back.Background(colLine)
		} else if back.Hovered() {
			back.Background(ui.RGBA(15, 28, 46, 0.05))
		}
		back.Children(func() {
			a.icon(c, "back", 20, colInk)
		})
		if back.Clicked() {
			a.goBack()
		}
		ui.Text(c, title).FontSize(16).FontWeight(600).TextColor(colInk).Attach(ui.AnchorCenter, ui.AnchorCenter)
		if actions != nil {
			ui.Row(c).Gap(4).Attach(ui.AnchorRight, ui.AnchorRight).Right(12).Children(actions)
		}
	})
}

func (a *App) goBack() {
	if n := len(a.stack); n > 0 {
		a.page = a.stack[n-1]
		a.stack = a.stack[:n-1]
		return
	}
	a.page = pageDevices
}

// open moves to another page, remembering the one it came from.
func (a *App) open(p pageID) {
	a.stack = append(a.stack, a.page)
	a.page = p
	if p == pageScreensaver {
		a.loadCoverLibrary()
	}
}
