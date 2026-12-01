package app

import "github.com/egoist/mygo/ui"

func (a *App) profileTab(c *ui.Context) {
	comingSoon := func() { c.Toast("该功能请在手机安克 App 中使用") }

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(16).Gap(16).Children(func() {
			ui.Row(c).FillWidth().Height(36).Children(func() {
				ui.Spacer(c)
				if a.iconButton(c, "bell", 36, 22, colInk) {
					comingSoon()
				}
			})

			ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(56, 56).Radius(28).Background(colSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, a.logo).Size(30, 30).TextColor(colDeep)
				})
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "AnkerLinker 用户").FontSize(18).FontWeight(600).TextColor(colInk)
					ui.Text(c, "桌面端 · 本地蓝牙直连").FontSize(12).TextColor(colSub)
				})
				a.icon(c, "chevronRight", 18, colSub)
			})

			a.storeBanner(c, comingSoon)

			a.cardPad(c, 8, func() {
				a.listRow(c, listRowOpts{icon: "help", label: "帮助和反馈", divider: true, onClick: comingSoon})
				a.listRow(c, listRowOpts{icon: "manual", label: "用户手册", divider: true, onClick: comingSoon})
				a.listRow(c, listRowOpts{icon: "settings", label: "设置", divider: true, onClick: func() { a.open(pageSettings) }})
				a.listRow(c, listRowOpts{icon: "about", label: "关于", divider: true, onClick: func() { a.aboutOpen = true }})
				a.listRow(c, listRowOpts{icon: "discover", label: "发现", divider: true, onClick: comingSoon})
				a.listRow(c, listRowOpts{icon: "maker", label: "安克创客空间", divider: true, onClick: comingSoon})
				a.listRow(c, listRowOpts{icon: "star", label: "评价", onClick: comingSoon})
			})

			a.listRow(c, listRowOpts{
				label: "退出 AnkerLinker", labelColor: colInkSoft,
				onClick: a.quit,
			})
		})
	})

	a.aboutSheet(c)
}

// storeBanner is the official-store card of "我的".
func (a *App) storeBanner(c *ui.Context, onClick func()) {
	banner := ui.ButtonBase(c).
		FillWidth().
		Height(120).
		Radius(20).
		Clip().
		LinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{{Color: ui.Hex("#e8f6fb")}, {Color: ui.Hex("#d9eef7"), At: 1}},
		})
	banner.Children(func() {
		ui.Column(c).Gap(3).Attach(ui.AnchorLeft, ui.AnchorLeft).Left(18).Children(func() {
			ui.Text(c, "安克官方商城").FontSize(17).FontWeight(600).TextColor(colInk)
			ui.Text(c, "粉丝阵地　独家福利").FontSize(12).TextColor(colInkSoft)
			badge := ui.Box(c).Height(26).Padding(0, 10).Radius(13).Background(colAccent).Margin(0, 6, 0, 0).Children(func() {
				ui.Text(c, "成为创造者").FontSize(12).FontWeight(600).TextColor(colSurface)
			})
			badge.AlignSelf(ui.Start)
		})
		if a.imgThumb != nil {
			ui.Image(c, a.imgThumb).Size(84, 102).Fit(ui.Contain).Attach(ui.AnchorRight, ui.AnchorRight).Right(10)
		}
	})
	if banner.Clicked() {
		onClick()
	}
}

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
			ui.Spacer(c).Height(4)
			if a.pillButton(c, "好", colBG, colInk, 38) {
				a.aboutOpen = false
			}
		})
	})
}
