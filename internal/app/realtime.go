package app

import "github.com/egoist/mygo/ui"

func (a *App) realtimePage(c *ui.Context) {
	ds := a.cur()
	ui.Column(c).Fill().Children(func() {
		a.header(c, "实时数据", nil)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(12).Children(func() {
				a.card(c, func() {
					ui.Text(c, "总输出").FontSize(12).TextColor(colSub)
					a.statText(c, wattsText(ds.TotalPower), "W", 30)
					a.sparkline(c, ds.History, 72)
				})

				a.heading(c, "各端口")

				for i, p := range ds.Ports {
					i, p := i, p
					a.card(c, func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							a.badge(c, p.ID, p.Plugged, 34, 20)
							status, color := "未接入", colSub
							if p.Plugged {
								status, color = "已接入", colDeep
							}
							ui.Text(c, status).FontSize(12).TextColor(color)
							ui.Spacer(c)
							value := "--"
							if p.Plugged {
								value = wattsText(p.Power)
							}
							a.statText(c, value, "W", 22)
						})
						va := "--V / --A"
						if p.Plugged || (p.Voltage.Set && p.Voltage.Value != nil) {
							va = voltsText(p.Voltage) + " / " + ampsText(p.Current)
						}
						ui.Text(c, va).FontSize(12).TextColor(colSub)
						var history []float64
						if i < len(ds.PortHistory) {
							history = ds.PortHistory[i]
						}
						a.sparkline(c, history, 48)
					})
				}

				if !ds.SessionReady {
					a.footnote(c, "设备未连接，显示为占位数据")
				}
			})
		})
	})
}
