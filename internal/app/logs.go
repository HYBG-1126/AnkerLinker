package app

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) logsPage(c *ui.Context) {
	logs := a.snap.Logs
	ui.Column(c).Fill().Children(func() {
		a.header(c, "连接日志", func() {
			copyButton := ui.ButtonBase(c).Height(28).Radius(8).Padding(0, 6)
			if copyButton.Hovered() {
				copyButton.Opacity(0.7)
			}
			copyButton.Children(func() {
				ui.Text(c, "复制").FontSize(13).FontWeight(600).TextColor(colDeep)
			})
			if copyButton.Clicked() {
				c.WriteClipboard(strings.Join(logs, "\n"))
				c.Toast("日志已复制")
			}
		})
		ui.Box(c).Grow(1).Margin(12, 0, 12, 12).Radius(16).Clip().Background(colDarkPanel).Children(func() {
			if len(logs) == 0 {
				ui.Text(c, "暂无日志").FontSize(13).TextColor(colSub).Attach(ui.AnchorCenter, ui.AnchorCenter)
				return
			}
			scroll := ui.Scroll(c).Fill().Padding(10).TrackScroll(&a.logsScroll)
			if len(logs) != a.logLen {
				a.logLen = len(logs)
				a.logsScroll.Y = math.MaxFloat32
			}
			scroll.Children(func() {
				ui.Column(c).FillWidth().Gap(3).Children(func() {
					for _, line := range logs {
						color := colLogText
						if logIsError(line) {
							color = colLogError
						}
						ui.Text(c, line).FillWidth().Font("SF Mono").FontSize(11).TextColor(color).Wrap()
					}
				})
			})
		})
	})
}

func logIsError(line string) bool {
	return strings.Contains(line, "失败") || strings.Contains(line, "错误") || strings.Contains(line, "超时")
}
