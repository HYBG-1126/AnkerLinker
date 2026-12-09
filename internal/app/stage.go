package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/store"
)

// spotID maps a port row id to the viewer hotspot id: the dock's HDMI and
// DP rows are one physical receptacle the firmware switches between.
func spotID(port string) string {
	if port == "dp" || port == "hdmi" {
		return "video"
	}
	return port
}

// stageView returns the building window's 3D stage web view, plus the
// strings that remember which model and spot its page already shows. The
// build entry points (view, desktopView) record the window in buildWin.
func (a *App) stageView() (*mygo.WebView, *string, *string) {
	if a.buildWin == nil {
		return nil, nil, nil
	}
	if a.buildWin == a.win && a.wvPanel != nil {
		return a.wvPanel, &a.wvPanelModel, &a.wvPanelSpot
	}
	if a.buildWin == a.mainWin && a.wvMain != nil {
		return a.wvMain, &a.wvMainModel, &a.wvMainSpot
	}
	return nil, nil, nil
}

// hasStage reports whether the building window shows a 3D stage; stages
// fall back to the 2D artwork when it does not.
func (a *App) hasStage() bool {
	wv, _, _ := a.stageView()
	return wv != nil
}

// stageViewCurrent is the building window's stage web view for placing in
// the view; nil means the window has none.
func (a *App) stageViewCurrent() *mygo.WebView {
	wv, _, _ := a.stageView()
	return wv
}

// syncStage brings the building window's stage page onto model and the
// selected port. Call it at the tail of a stage's build, after children.
func (a *App) syncStage(model string) {
	wv, modelCur, spotCur := a.stageView()
	if wv == nil {
		return
	}
	a.stageMu.Lock()
	pushModel := *modelCur != model
	oldSpot := *spotCur
	if pushModel {
		*modelCur = model
		*spotCur = "\x00" // force the spot push once the model has loaded
		oldSpot = "\x00"
	}
	pushSpot := oldSpot != a.selPort
	if pushSpot {
		*spotCur = a.selPort
	}
	a.stageMu.Unlock()
	if pushModel {
		// A model-viewer element reused by the native UI can keep painting the
		// previous canvas when its src changes. Reloading with the boot model
		// gives each page a clean document; /sync then restores the selected
		// port after the new model loads.
		_ = wv.Page().LoadURL(viewerURL + "?model=" + model)
		return
	}
	if pushSpot {
		wv.Page().Eval(fmt.Sprintf("__v3d && __v3d.pick(%q)", spotID(a.selPort)))
	}
}

// chargerStageModel picks the 3D asset for an A2687 variant. The charger
// reports its hardware product code after connecting; preserve the base model
// when it does not identify a special edition.
func (a *App) chargerStageModel(ds anker.DeviceSnapshot) string {
	if os.Getenv("ANKER_WUKONG_3D_DEBUG") != "" {
		return "a2687-wukong"
	}
	if ds.ID != "" {
		if enabled, ok := a.st.Prefs().WukongEditions[ds.ID]; ok {
			if enabled {
				return "a2687-wukong"
			}
			return "a2687"
		}
	}
	identity := strings.ToUpper(ds.ProductCode + " " + ds.DeviceName + " " + ds.Name)
	if strings.Contains(identity, "WUKONG") ||
		strings.Contains(identity, "BLACKMYTH") ||
		strings.Contains(identity, "黑神话") ||
		strings.Contains(identity, "悟空") {
		return "a2687-wukong"
	}
	return "a2687"
}

// toggleWukongAppearance flips the local 3D skin for one charger. It never
// sends a setting to the physical device.
func (a *App) toggleWukongAppearance(c *ui.Context, ds anker.DeviceSnapshot) {
	if ds.ID == "" {
		return
	}
	current := a.st.Prefs().WukongEditions[ds.ID]
	next := !current
	if err := a.st.Update(func(p *store.Prefs) {
		if p.WukongEditions == nil {
			p.WukongEditions = make(map[string]bool)
		}
		p.WukongEditions[ds.ID] = next
	}); err != nil {
		c.Toast("外观设置保存失败")
		return
	}
	if next {
		c.Toast("已切换为悟空联名外观")
	} else {
		c.Toast("已切换为基础款外观")
	}
	a.refresh()
}

// StageState answers the viewer page's /sync poll: the model and spot its
// window's stage last pushed. A page that finished loading after the push
// missed the Eval (the first frame races the page's module script), so it
// polls and catches up. Safe from any goroutine.
func (a *App) StageState(page *mygo.Page) (model, spot string) {
	a.stageMu.Lock()
	defer a.stageMu.Unlock()
	switch {
	case a.wvPanel != nil && page == a.wvPanel.Page():
		model, spot = a.wvPanelModel, a.wvPanelSpot
	case a.wvMain != nil && page == a.wvMain.Page():
		model, spot = a.wvMainModel, a.wvMainSpot
	default:
		return "", ""
	}
	if spot == "\x00" {
		spot = ""
	}
	return model, spotID(spot)
}

// setSelPort selects a dock port row, or clears it when it was selected.
// Main thread only.
func (a *App) setSelPort(id string) {
	if a.selPort == id {
		a.selPort = ""
		return
	}
	a.selPort = id
}

// PickPort selects or clears a port spot from the viewer's hotspot click.
// Safe from any goroutine: the change happens in the windows' update.
func (a *App) PickPort(id string) {
	next := ""
	first := true
	for _, w := range []*mygo.Window{a.win, a.mainWin} {
		if w == nil {
			continue
		}
		w.Update(func() {
			if first {
				first = false
				if a.selPort == id {
					next = ""
				} else {
					next = id
				}
			}
			a.selPort = next
			a.refresh()
		})
	}
}
