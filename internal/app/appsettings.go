package app

import (
	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/store"
)

// openAppSettings opens app preferences from either window.
func (a *App) openAppSettings() {
	if a.page != pageAppSettings {
		a.open(pageAppSettings)
	}
}

// appSettingsPage builds preferences shared by the main window and quick panel.
func (a *App) appSettingsPage(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		a.header(c, "设置", nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(16).Gap(12).Children(func() {
			a.sectionTitle(c, "通用设置")
			a.cardPad(c, 12, func() {
				a.preferenceSwitch(c, "启动时不打开主窗口", &a.hideLaunchWindow)
			})
			a.sectionTitle(c, "菜单栏设置")
			a.cardPad(c, 12, func() {
				a.preferenceSwitch(c, "隐藏菜单栏提示中的功率", &a.hideTrayPower)
			})
		})
	})
}

// preferenceSwitch saves an app preference and refreshes the tray tooltip.
func (a *App) preferenceSwitch(c *ui.Context, label string, value *bool) {
	c.Key(label)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		caption := ui.Text(c, label).Grow(1).TextColor(colInk)
		ui.Switch(c, value).LabelledBy(caption).OnChange(func() {
			launch, power := a.hideLaunchWindow, a.hideTrayPower
			if err := a.st.Update(func(p *store.Prefs) {
				p.HideLaunchWindow = launch
				p.HideTrayPower = power
			}); err != nil {
				c.Toast("无法保存设置")
			}
			if a.tray != nil {
				a.tray.SetToolTip(a.trayTip())
			}
		})
	})
}
