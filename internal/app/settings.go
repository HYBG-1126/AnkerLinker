package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/store"
)

var screenOffLabels = []string{"30秒", "1分钟", "5分钟", "30分钟", "12小时"}
var rotationLabels = []string{"向上", "向左", "向下", "向右"}

func labelAt(labels []string, i int) string {
	if i < 0 || i >= len(labels) {
		return "—"
	}
	return labels[i]
}

func (a *App) settingsPage(c *ui.Context) {
	ds := a.cur()
	disp := a.st.Prefs().DeviceDisplay(ds.ID)
	brightness := "—"
	if ds.HasScreenSettings {
		brightness = itoa(ds.ScreenBrightness) + "%"
	} else if disp.Brightness >= 0 {
		brightness = itoa(disp.Brightness) + "%"
	}
	screenOff := labelAt(screenOffLabels, disp.ScreenOff)
	rotation := labelAt(rotationLabels, disp.Rotation)
	if ds.HasScreenSettings {
		screenOff = labelAt(screenOffLabels, ds.ScreenTimeout)
		rotation = labelAt(rotationLabels, ds.ScreenDirection)
	}
	ui.Column(c).Fill().Children(func() {
		a.header(c, "设置", nil)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(14).Children(func() {
				a.sectionTitle(c, "功能设置")
				a.cardPad(c, 8, func() {
					a.listRow(c, listRowOpts{
						icon: "info", label: "充电模式", value: modeLabel(ds.ChargingMode), divider: true,
						onClick: func() {
							if a.requireSession(c) {
								a.modeOpen = true
							}
						},
					})
					a.listRow(c, listRowOpts{
						label: "屏幕亮度", value: brightness, divider: true,
						onClick: func() {
							a.bright = 50
							if disp.Brightness >= 0 {
								a.bright = float64(disp.Brightness)
							}
							a.brightOpen = true
						},
					})
					a.listRow(c, listRowOpts{
						label: "熄屏时间", value: screenOff, divider: true,
						onClick: func() { a.screenOffOpen = true },
					})
					a.listRow(c, listRowOpts{
						label: "屏幕旋转", value: rotation, divider: true,
						onClick: func() { a.rotationOpen = true },
					})
					a.listRow(c, listRowOpts{
						label: "屏保设置", chevron: true, divider: true,
						onClick: func() { a.open(pageScreensaver) },
					})
					a.listRow(c, listRowOpts{
						label: "协议管理", chevron: true,
						onClick: func() { a.open(pageProtocols) },
					})
				})

				a.sectionTitle(c, "通用设置")
				a.cardPad(c, 8, func() {
					a.listRow(c, listRowOpts{
						label: "设备名称", value: textOr(ds.DisplayName), divider: true,
						onClick: func() {
							a.renameName = ds.DisplayName
							if ds.CustomName != "" {
								a.renameName = ds.CustomName
							}
							a.renameOpen = true
						},
					})
					a.listRow(c, listRowOpts{
						label: "SN", value: textOr(ds.Serial), mono: true, divider: true,
						onClick: func() {
							if ds.Serial == "" {
								c.Toast("暂无 SN")
								return
							}
							c.WriteClipboard(ds.Serial)
							c.Toast("SN 已复制")
						},
					})
					a.listRow(c, listRowOpts{
						label: "帮助和反馈", chevron: true, divider: true,
						onClick: func() {
							c.Toast("日志页可帮助定位连接和协议问题")
							a.open(pageLogs)
						},
					})
					firmware := textOr(ds.Firmware)
					if firmware == "—" {
						firmware = "版本未知"
					}
					a.listRow(c, listRowOpts{
						label: "固件升级", value: firmware, chevron: true, divider: true,
						onClick: func() { c.Toast("暂不支持通过 AnkerLinker 升级固件") },
					})
					a.listRow(c, listRowOpts{
						label: "恢复默认设置", chevron: true,
						onClick: func() { a.restoreOpen = true },
					})
				})

				a.cardPad(c, 8, func() {
					a.listRow(c, listRowOpts{
						label: "删除设备", labelColor: colDanger,
						onClick: func() { a.forgetOpen = true },
					})
				})
			})
		})
	})

	a.modeOptionsSheet(c)
	a.brightnessSheet(c)
	a.screenOffSheet(c)
	a.rotationSheet(c)
	a.renameSheet(c)
	a.restoreSheet(c)
	a.forgetSheet(c)
}

func (a *App) sendIndexSetting(c *ui.Context, kind string, index int, apply func(*store.Display)) {
	ds := a.cur()
	if !ds.SessionReady {
		c.Toast("设备未连接，设置未下发")
		return
	}
	if !a.dev.SetSetting(ds.ID, kind, index) {
		c.Toast("设置下发失败")
		return
	}
	_ = a.st.Update(func(p *store.Prefs) {
		if p.Displays == nil {
			p.Displays = make(map[string]store.Display)
		}
		d := p.DeviceDisplay(ds.ID)
		apply(&d)
		p.Displays[ds.ID] = d
	})
	c.Toast("设置已下发")
}

func (a *App) screenOffSheet(c *ui.Context) {
	ds := a.cur()
	disp := a.st.Prefs().DeviceDisplay(ds.ID)
	a.optionSheet(c, &a.screenOffOpen, "熄屏时间", screenOffLabels, labelAt(screenOffLabels, disp.ScreenOff), func(i int) {
		a.sendIndexSetting(c, "screenTimeout", i, func(d *store.Display) { d.ScreenOff = i })
	})
}

func (a *App) rotationSheet(c *ui.Context) {
	ds := a.cur()
	disp := a.st.Prefs().DeviceDisplay(ds.ID)
	a.optionSheet(c, &a.rotationOpen, "屏幕旋转", rotationLabels, labelAt(rotationLabels, disp.Rotation), func(i int) {
		a.sendIndexSetting(c, "screenDirection", i, func(d *store.Display) { d.Rotation = i })
	})
}

func (a *App) brightnessSheet(c *ui.Context) {
	ui.Modal(c, &a.brightOpen, func() {
		ui.Column(c).Width(300).Gap(16).Children(func() {
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, "屏幕亮度").FontSize(15).FontWeight(600).TextColor(colInk).Grow(1)
				ui.Text(c, itoa(int(math.Round(a.bright)))+"%").FontSize(14).TextColor(colSub)
			})
			ui.Slider(c, &a.bright, 10, 100).Step(5)
			if a.pillButton(c, "保存", colAccent, colSurface, 40) {
				next := int(math.Round(a.bright))
				a.brightOpen = false
				a.sendIndexSetting(c, "brightness", next, func(d *store.Display) { d.Brightness = next })
			}
		})
	})
}

func (a *App) renameSheet(c *ui.Context) {
	ds := a.cur()
	ui.Modal(c, &a.renameOpen, func() {
		ui.Column(c).Width(300).Gap(14).Children(func() {
			a.dialogTitle(c, "重命名设备")
			ui.TextInput(c, &a.renameName).FillWidth().Placeholder("输入设备名称").MaxLength(30)
			ui.Text(c, "名称仅保存在本机，不会同步到安克账号与设备").
				FillWidth().FontSize(12).TextColor(colSub).Wrap()
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.dialogButton(c, "取消", false, colDanger, func() { a.renameOpen = false })
				a.dialogButton(c, "保存", true, colDanger, func() {
					a.dev.SetCustomName(ds.ID, a.renameName)
					a.renameOpen = false
					if strings.TrimSpace(a.renameName) == "" {
						c.Toast("已恢复默认名称")
					} else {
						c.Toast("已保存设备名称")
					}
				})
			})
		})
	})
}

func (a *App) forgetSheet(c *ui.Context) {
	ds := a.cur()
	ui.Modal(c, &a.forgetOpen, func() {
		ui.Column(c).Width(300).Gap(14).Children(func() {
			a.dialogTitle(c, "删除设备？")
			ui.Text(c, "将断开连接并从设备列表中移除，之后可在首页点击 + 重新添加。").
				FillWidth().FontSize(13).TextColor(colSub).TextAlign(ui.Center).Wrap()
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.dialogButton(c, "取消", false, colDanger, func() { a.forgetOpen = false })
				a.dialogButton(c, "删除", true, colDanger, func() {
					a.forgetOpen = false
					a.dev.ForgetDevice(ds.ID)
					a.selID = ""
					a.stack = nil
					a.page = pageDevices
					a.tab = 0
					c.Toast("已删除设备，可点击右上角 + 重新添加")
				})
			})
		})
	})
}

func (a *App) restoreSheet(c *ui.Context) {
	ds := a.cur()
	ui.Modal(c, &a.restoreOpen, func() {
		ui.Column(c).Width(300).Gap(14).Children(func() {
			a.dialogTitle(c, "恢复本机默认设置？")
			ui.Text(c, "将恢复屏幕亮度、熄屏时间和屏幕旋转的本机保存值；不会更改充电器当前的硬件设置。").
				FillWidth().FontSize(13).TextColor(colSub).TextAlign(ui.Center).Wrap()
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.dialogButton(c, "取消", false, colDanger, func() { a.restoreOpen = false })
				a.dialogButton(c, "恢复", true, colDanger, func() {
					if err := a.st.Update(func(p *store.Prefs) {
						if p.Displays != nil {
							delete(p.Displays, ds.ID)
						}
					}); err != nil {
						c.Toast("恢复默认设置失败")
						return
					}
					a.restoreOpen = false
					a.refresh()
					c.Toast("已恢复本机默认设置")
				})
			})
		})
	})
}

// dialogButton is one button of the two-button dialogs.
func (a *App) dialogButton(c *ui.Context, label string, primary bool, primaryColor ui.Color, onClick func()) {
	bg, fg := colBG, colInk
	if primary {
		bg, fg = primaryColor, colSurface
	}
	elem := ui.ButtonBase(c).Grow(1).Height(40).Radius(20).Background(bg)
	if elem.Pressed() {
		elem.Opacity(0.85)
	}
	elem.Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(fg)
	})
	if elem.Clicked() {
		onClick()
	}
}
