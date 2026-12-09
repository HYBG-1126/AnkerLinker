package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// card is the rounded white panel of the pages in qml/Card.qml.
func (a *App) card(c *ui.Context, fn func()) ui.Element {
	return ui.Column(c).
		FillWidth().
		Padding(16).
		Gap(10).
		Background(colSurface).
		Radius(20).
		Border(1, colCardBorder).
		Shadow(0, 6, 24, 0, colShadow).
		Children(fn)
}

// cardPad is card with another padding and no gap.
func (a *App) cardPad(c *ui.Context, pad float32, fn func()) ui.Element {
	return ui.Column(c).
		FillWidth().
		Padding(pad).
		Gap(0).
		Background(colSurface).
		Radius(20).
		Border(1, colCardBorder).
		Shadow(0, 6, 24, 0, colShadow).
		Children(fn)
}

func (a *App) icon(c *ui.Context, name string, size float32, color ui.Color) ui.Element {
	s := icons[name]
	if s == nil {
		return ui.Element{}
	}
	return ui.Icon(c, s).Size(size, size).TextColor(color)
}

func (a *App) sectionTitle(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(13).FontWeight(600).TextColor(colSub).Margin(4, 2, 0, 2)
}

func (a *App) heading(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(15).FontWeight(600).TextColor(colInk).Margin(0, 4, 0, 0)
}

// chip is a small pill of text, as the connection state beside a title.
func (a *App) chip(c *ui.Context, text string, bg, fg ui.Color) ui.Element {
	return ui.Box(c).
		Height(20).
		Padding(0, 7).
		Radius(10).
		Background(bg).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(fg)
		})
}

// badge is the C1/C2/C3 pill of the port summaries.
func (a *App) badge(c *ui.Context, text string, active bool, w, h float32) ui.Element {
	bg, fg := colLine, colInkSoft
	if active {
		bg, fg = colAccent, colSurface
	}
	return ui.Box(c).
		Size(w, h).
		Radius(h / 2).
		Background(bg).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Children(func() {
			ui.Text(c, text).FontSize(10).FontWeight(700).TextColor(fg)
		})
}

// iconButton is the round, borderless header button.
func (a *App) iconButton(c *ui.Context, name string, size, iconSize float32, color ui.Color) bool {
	elem := ui.ButtonBase(c).Size(size, size).Radius(size / 2)
	bg := ui.Transparent
	if elem.Pressed() {
		bg = colLine
	} else if elem.Hovered() {
		bg = ui.RGBA(15, 28, 46, 0.05)
	}
	elem.Background(bg).Children(func() {
		a.icon(c, name, iconSize, color)
	})
	return elem.Clicked()
}

type listRowOpts struct {
	icon       string
	label      string
	subtitle   string
	value      string
	labelColor ui.Color
	mono       bool
	chevron    bool
	divider    bool
	onClick    func()
}

func (a *App) listRow(c *ui.Context, o listRowOpts) bool {
	labelColor := o.labelColor
	if labelColor == (ui.Color{}) {
		labelColor = colInk
	}
	height := float32(50)
	if o.subtitle != "" {
		height = 58
	}
	elem := ui.ButtonBase(c).FillWidth().Height(height).Radius(10).Padding(0, 8)
	if elem.Pressed() {
		elem.Background(colLine)
	} else if elem.Hovered() {
		elem.Background(ui.RGBA(15, 28, 46, 0.03))
	}
	elem.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if o.icon != "" {
				a.icon(c, o.icon, 20, colInkSoft)
			}
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, o.label).FontSize(14).FontWeight(500).TextColor(labelColor).Ellipsis("…").SingleLine()
				if o.subtitle != "" {
					ui.Text(c, o.subtitle).FontSize(11).TextColor(colSub).Ellipsis("…").SingleLine()
				}
			})
			if o.value != "" {
				v := ui.Text(c, o.value).FontSize(13).TextColor(colSub).Ellipsis("…").SingleLine()
				if o.mono {
					v.Font("SF Mono")
				}
			}
			if o.chevron {
				a.icon(c, "chevronRight", 16, colSub)
			}
		})
	})
	clicked := elem.Clicked()
	if clicked && o.onClick != nil {
		o.onClick()
	}
	if o.divider {
		ui.Box(c).FillWidth().Height(1).Background(colLine)
	}
	return clicked
}

func (a *App) toggleRow(c *ui.Context, label, subtitle string, on, divider bool, onClick func()) {
	elem := ui.ButtonBase(c).FillWidth().Height(58).Radius(10).Padding(0, 8)
	if elem.Pressed() {
		elem.Background(colLine)
	} else if elem.Hovered() {
		elem.Background(ui.RGBA(15, 28, 46, 0.03))
	}
	elem.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, label).FontSize(14).FontWeight(500).TextColor(colInk).SingleLine()
				ui.Text(c, subtitle).FontSize(11).TextColor(colSub).SingleLine()
			})
			bg, knob := colLine, colSurface
			if on {
				bg, knob = colAccent, colSurface
			} else {
				knob = colInkSoft
			}
			ui.Box(c).Size(42, 24).Radius(12).Background(bg).Padding(3).Children(func() {
				anchor := ui.AnchorLeft
				if on {
					anchor = ui.AnchorRight
				}
				ui.Box(c).Size(18, 18).Radius(9).Background(knob).Attach(anchor, anchor)
			})
		})
	})
	if elem.Clicked() && onClick != nil {
		onClick()
	}
	if divider {
		ui.Box(c).FillWidth().Height(1).Background(colLine)
	}
}

// pillButton is the filled round button of dialogs and sheets.
func (a *App) pillButton(c *ui.Context, label string, bg, fg ui.Color, height float32) bool {
	elem := ui.ButtonBase(c).FillWidth().Height(height).Radius(height / 2).Background(bg)
	if elem.Pressed() {
		elem.Opacity(0.85)
	}
	elem.Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(600).TextColor(fg)
	})
	return elem.Clicked()
}

func (a *App) dialogTitle(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(16).FontWeight(600).TextColor(colInk).TextAlign(ui.Center)
}

func (a *App) footnote(c *ui.Context, text string) {
	ui.Text(c, text).
		FillWidth().
		FontSize(12).
		TextColor(colSub).
		TextAlign(ui.Center).
		Wrap()
}

// roundToggle is the clock/power round toggle of the port settings row.
func (a *App) roundToggle(c *ui.Context, name string, filled, on, dimmed bool) bool {
	bg := ui.Transparent
	borderW := float32(1.5)
	border := colToggleLine
	iconColor := colInkSoft
	if filled {
		borderW = 0
		if on {
			bg = colAccent
			iconColor = colSurface
		} else {
			bg = colLine
		}
	} else if on {
		bg = colSoft
		border = colAccent
		iconColor = colDeep
	}
	elem := ui.ButtonBase(c).Size(38, 38).Radius(19).Background(bg)
	if borderW > 0 {
		elem.Border(borderW, border)
	}
	if dimmed {
		elem.Opacity(0.45)
	}
	elem.Children(func() {
		a.icon(c, name, 18, iconColor)
	})
	return elem.Clicked()
}

// sparkline draws the power history as the filled line of qml/Sparkline.qml.
func (a *App) sparkline(c *ui.Context, values []float64, height float32) {
	a.sparklineScale(c, values, height, 0)
}

// sparklineScale is sparkline with a fixed ceiling when maxV > 0, so the
// curve keeps its scale as the history grows.
func (a *App) sparklineScale(c *ui.Context, values []float64, height float32, maxV float64) {
	ui.Box(c).FillWidth().Height(height).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, colLine)
		if len(values) < 2 || r.W <= 0 {
			return
		}
		if maxV <= 0 {
			for _, v := range values {
				maxV = math.Max(maxV, v)
			}
			maxV = math.Max(maxV*1.15, 5)
		}
		step := r.W / float32(len(values)-1)
		pointAt := func(i int) (float32, float32) {
			x := r.X + float32(i)*step
			y := r.Y + r.H - 4 - float32(values[i]/maxV)*(r.H-10)
			return x, y
		}

		var line ui.Path
		x0, y0 := pointAt(0)
		line.MoveTo(x0, y0)
		for i := 1; i < len(values); i++ {
			x, y := pointAt(i)
			line.LineTo(x, y)
		}

		var area ui.Path
		area.MoveTo(x0, y0)
		for i := 1; i < len(values); i++ {
			x, y := pointAt(i)
			area.LineTo(x, y)
		}
		area.LineTo(r.X+r.W, r.Y+r.H)
		area.LineTo(r.X, r.Y+r.H)
		area.Close()
		p.FillPathGradient(&area, ui.LinearGradient{
			Angle: 180,
			From:  ui.RGBA(16, 195, 221, 0.28),
			To:    ui.RGBA(16, 195, 221, 0),
		})
		p.StrokePath(&line, 2, colAccent)
	})
}

// progressBar is the rounded budget bar of the overview summary.
func (a *App) progressBar(c *ui.Context, fraction, height float32) {
	ui.Box(c).FillWidth().Height(height).Draw(func(p *ui.Painter, r ui.Rect) {
		radius := r.H / 2
		p.Fill(r, colLine, radius)
		if fraction <= 0 {
			return
		}
		if fraction > 1 {
			fraction = 1
		}
		fill := r
		fill.W = float32(math.Max(float64(r.W*fraction), float64(r.H)))
		p.Fill(fill, colAccent, radius)
	})
}

// statText is a big number with its small unit, as "138.0 W".
func (a *App) statText(c *ui.Context, value, unit string, size float32) {
	ui.Row(c).AlignItems(ui.Baseline).Gap(3).Children(func() {
		ui.Text(c, value).FontSize(size).FontWeight(700).TextColor(colInk)
		ui.Text(c, unit).FontSize(size * 0.43).TextColor(colSub)
	})
}
