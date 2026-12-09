package app

import "github.com/egoist/mygo/ui"

func (a *App) profileTab(c *ui.Context) {
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(16).Gap(16).Children(func() {
			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(56, 56).Radius(28).Background(colSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, a.logo).Size(30, 30).TextColor(colDeep)
				})
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "AnkerLinker 用户").FontSize(18).FontWeight(600).TextColor(colInk)
					ui.Text(c, "桌面端 · 本地蓝牙直连").FontSize(12).TextColor(colSub)
				})
			})

			a.cardPad(c, 8, func() {
				a.listRow(c, listRowOpts{icon: "settings", label: "设置", divider: true, onClick: a.openAppSettings})
				a.listRow(c, listRowOpts{icon: "refresh", label: "检查更新", value: "v" + a.version, divider: true, onClick: a.checkForUpdates})
				a.listRow(c, listRowOpts{icon: "about", label: "关于", onClick: func() { a.aboutOpen = true }})
			})

			a.listRow(c, listRowOpts{
				label: "退出 AnkerLinker", labelColor: colInkSoft,
				onClick: a.quit,
			})
		})
	})

	a.aboutSheet(c)
}

const projectURL = "https://github.com/HYBG-1126/AnkerLinker"

// aboutSheet shows the app version, updater, and project link.
func (a *App) aboutSheet(c *ui.Context) {
	ui.Modal(c, &a.aboutOpen, func() {
		ui.Column(c).Width(280).Gap(10).Children(func() {
			ui.Box(c).Size(56, 56).Radius(28).Background(colSoft).AlignItems(ui.Center).Justify(ui.Center).
				AlignSelf(ui.Center).Children(func() {
				ui.Icon(c, a.logo).Size(30, 30).TextColor(colDeep)
			})
			ui.Text(c, "AnkerLinker 安克万连").FontSize(16).FontWeight(600).TextColor(colInk).TextAlign(ui.Center)
			ui.Text(c, "版本 v"+a.version).Font("SF Mono").FontSize(12).TextColor(colSub).TextAlign(ui.Center)
			ui.Text(c, "非官方个人项目，与安克官方 App 账号体系不互通\n仅通过蓝牙直连控制附近设备").
				FillWidth().FontSize(12).TextColor(colSub).TextAlign(ui.Center).Wrap()
			ui.Button(c, "检查更新").FillWidth().OnClick(a.checkForUpdates)
			ui.Link(c, "github.com/HYBG-1126/AnkerLinker", projectURL).AlignSelf(ui.Center)
			if a.pillButton(c, "好", colBG, colInk, 38) {
				a.aboutOpen = false
			}
		})
	})
}
