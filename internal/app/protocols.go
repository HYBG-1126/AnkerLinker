package app

import "github.com/egoist/mygo/ui"

var a2687Protocols = []string{"UFCS", "SCP", "PD 12V", "5-11V PPS", "5-16V PPS", "4.5-21V PPS"}

func (a *App) protocolsPage(c *ui.Context) {
	selected := a.port
	if selected < 0 || selected > 2 {
		selected = 0
	}

	ui.Column(c).Fill().Children(func() {
		a.header(c, "协议管理", nil)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(14).Children(func() {
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					for index, label := range []string{"C1", "C2", "C3"} {
						portIndex := index
						button := ui.ButtonBase(c).Grow(1).Height(42).Radius(12).Background(colSurface)
						if selected == portIndex {
							button.Background(colAccent)
						}
						button.Children(func() {
							color := colSub
							if selected == portIndex {
								color = colSurface
							}
							ui.Text(c, label).FontSize(15).FontWeight(600).TextColor(color)
						})
						if button.Clicked() {
							a.port = portIndex
						}
					}
				})

				a.cardPad(c, 8, func() {
					for index, item := range a2687Protocols {
						ui.Row(c).FillWidth().Height(48).Padding(8).Children(func() {
							ui.Text(c, item).Grow(1).TextColor(colInk)
							ui.Text(c, "未读取").TextColor(colSub)
						})
						if index < len(a2687Protocols)-1 {
							ui.Box(c).FillWidth().Height(1).Background(colLine)
						}
					}
				})

				ui.Text(c, "功能介绍：可为每个端口独立配置充电协议；关闭不常用协议可优化充电速度和兼容性。").
					FillWidth().FontSize(13).TextColor(colSub).LineHeight(20).Wrap()
				ui.Text(c, "当前无法读取或保存协议配置。请在官方 App 的协议管理中调整；保存后，对应端口可能短暂断充。").
					FillWidth().FontSize(13).TextColor(colSub).LineHeight(20).Wrap()
				ui.Column(c).FillWidth().Gap(10).Disabled(true).Children(func() {
					a.pillButton(c, "保存所有设置", colLine, colSub, 40)
					a.pillButton(c, "保存并应用至所有端口", colLine, colSub, 40)
				})
			})
		})
	})
}
