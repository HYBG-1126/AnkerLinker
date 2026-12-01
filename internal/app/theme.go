package app

import "github.com/egoist/mygo/ui"

// The palette of the original QML app (qml/App.qml).
var (
	colBG      = ui.Hex("#f2f6fa")
	colSurface = ui.Hex("#ffffff")
	colInk     = ui.Hex("#0f1c2e")
	colInkSoft = ui.Hex("#405168")
	colSub     = ui.Hex("#8b98a8")
	colLine    = ui.Hex("#edf1f6")
	colAccent  = ui.Hex("#10c3dd")
	colDeep    = ui.Hex("#0aa7bd")
	colSoft    = ui.Hex("#e6f9fc")
	colSuccess = ui.Hex("#10b981")
	colDanger  = ui.Hex("#e5484d")

	colCardBorder = ui.RGBA(226, 235, 243, 0.75)
	colShadow     = ui.RGBA(15, 42, 66, 0.06)
	colHeroShadow = ui.RGBA(15, 42, 66, 0.22)
	colDarkPanel  = ui.Hex("#0f1c2e")
	colLogText    = ui.Hex("#c9d6e3")
	colLogError   = ui.Hex("#ff8a8d")
	colWhiteGlass = ui.RGBA(255, 255, 255, 0.85)
	colToggleLine = ui.Hex("#d5dde6")
)

func theme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = colBG
	t.Surface = colSurface
	t.SurfaceHover = colSoft
	t.SurfacePressed = colLine
	t.Border = colLine
	t.Text = colInk
	t.TextMuted = colSub
	t.Accent = colDeep
	t.AccentHover = colAccent
	t.AccentPressed = colDeep
	t.AccentText = colSurface
	t.Danger = colDanger
	t.Success = colSuccess
	t.Warning = ui.Hex("#d97706")
	t.Selection = ui.RGBA(16, 195, 221, 0.25)
	t.Focus = ui.RGBA(16, 195, 221, 0.55)
	t.Scrollbar = ui.RGBA(15, 28, 46, 0.28)
	t.Radius = 10
	return t
}
