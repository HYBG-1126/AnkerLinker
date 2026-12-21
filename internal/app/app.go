// Package app draws AnkerLinker's window and wires it to the charger
// controller.
package app

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/assets"
	"ankerlinker/internal/dock"
	"ankerlinker/internal/store"
)

// device is the multi-charger controller the interface drives. The real one
// is *anker.Controller; tests give a fake.
type device interface {
	Snapshot() anker.Snapshot
	SetOnChange(func())
	Start()
	Stop()
	ScanNow()
	ConnectDevice(id string)
	ConnectToNearby(id string)
	DisconnectDevice(id string)
	ForgetDevice(id string)
	SetCustomName(id string, name string)
	SetPortPower(id string, index int, on bool) bool
	SetPortTimer(id string, index, seconds int) bool
	SetChargingMode(id string, mode int) bool
	SetSetting(id string, kind string, value int) bool
	SetPortTimerOn(id string, index int, on bool)
	UploadCover(id string, data []byte) bool
	CancelCover(id string)
}

// dockSource is the dock reader the interface shows beside the chargers.
// The real one is *dock.Controller; tests give a fake.
type dockSource interface {
	Snapshot() []dock.Info
	SetOnChange(func())
	Start()
	Stop()
	Ready() <-chan struct{}
	// HostModel is the Mac itself, the device behind a dock's upstream
	// port, e.g. "MacBook Pro · Apple M4 Max".
	HostModel() string
}

type pageID int

const (
	pageDevices pageID = iota
	pageDevice
	pageRealtime
	pageSettings
	pageProtocols
	pageScreensaver
	pageLogs
	pageDock
	pageAppSettings
)

// App is the state the window's view reads and its handlers change.
type App struct {
	dev            device
	docks          dockSource
	st             *store.Store
	tray           *mygo.Tray
	win            *mygo.Window
	mainWin        *mygo.Window
	refreshPending atomic.Bool

	snap anker.Snapshot
	// dockSnap is the Thunderbolt docks the system currently reports.
	dockSnap []dock.Info
	// selID is the charger or dock the detail, realtime, settings and logs
	// pages show.
	selID string
	// selPort is the dock port row the user picked to spot on the port
	// diagram; "" shows no marker.
	selPort string

	page pageID
	tab  int // 0 设备, 1 我的
	port int
	// stack holds the pages back returns through.
	stack []pageID
	// buildWin is the window whose view is being built right now; the
	// stage builders read it to reach that window's 3D web view.
	buildWin *mygo.Window

	addOpen          bool
	modeOpen         bool
	timerOpen        bool
	brightOpen       bool
	screenOffOpen    bool
	rotationOpen     bool
	renameOpen       bool
	forgetOpen       bool
	aboutOpen        bool
	chargersOpen     bool
	docksOpen        bool
	hideLaunchWindow bool
	hideTrayPower    bool
	restoreOpen      bool
	protocolsOpen    bool
	bright           float64
	renameName       string
	coverImage       *ui.Bitmap
	coverData        []byte
	coverDevice      string
	coverFilename    string
	coverError       string
	coverPicking     bool
	coverConfirm     bool
	coverRemove      bool
	coverLoading     bool
	coverLibraries   map[string][]coverTile
	coverLoaded      map[string]bool
	coverLoadError   bool

	chargersScroll           ui.ScrollState
	docksScroll              ui.ScrollState
	sidebarSelectionRevealed bool

	logsScroll ui.ScrollState
	logLen     int

	imgDevice *ui.Bitmap
	imgThumb  *ui.Bitmap
	imgDock   *ui.Bitmap
	imgCables [anker.PortCount]*ui.Bitmap
	logo      *ui.SVG

	// wvPanel and wvMain are each window's 3D stage, one web view per
	// window showing either model depending on the page in front. The
	// model and spot strings remember what the page already shows so the
	// view only pushes changes; a nil web view (tests, creation failure)
	// falls back to the 2D artwork.
	wvPanel      *mygo.WebView
	wvMain       *mygo.WebView
	wvPanelModel string
	wvMainModel  string
	wvPanelSpot  string
	wvMainSpot   string
	// stageMu guards the four stage strings above: written on the main
	// thread while building, read by the /sync handler on its own goroutine.
	stageMu sync.Mutex

	version string

	// checkUpdates opens the updater's window; tests replace it.
	checkUpdates func()
}

// viewerURL is the embedded model-viewer page every stage web view loads;
// the model itself is picked per page through syncStage.
const viewerURL = "anker3d://app/viewer/viewer.html"

// New builds the app around a charger controller, a dock reader and the
// preferences store.
func New(dev device, docks dockSource, st *store.Store) *App {
	prefs := st.Prefs()
	return &App{
		dev: dev, docks: docks, st: st, version: "0.1.0",
		chargersOpen: true, docksOpen: true,
		hideLaunchWindow: prefs.HideLaunchWindow, hideTrayPower: prefs.HideTrayPower,
	}
}

// Run creates the tray icon and the floating panel, then runs the app.
func (a *App) Run() {
	a.checkUpdates = updater.CheckForUpdates
	mygo.App.WhenReady(func() {
		mygo.App.SetName("AnkerLinker")
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
		mygo.App.OnWindowAllClosed(func() {})
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			a.dev.Stop()
			a.docks.Stop()
		})

		if v := mygo.App.Version(); v != "" {
			a.version = v
		}
		a.loadAssets()
		a.createTray()
		a.createWindow()
		a.createMainWindow()

		a.refresh()
		a.dev.SetOnChange(a.notify)
		a.docks.SetOnChange(a.notify)
		mygo.App.OnActivate(func(bool) { a.showMain() })
		a.dev.Start()
		a.docks.Start()
		go func() {
			<-a.docks.Ready()
			a.notify()
		}()
		if !a.hideLaunchWindow {
			time.AfterFunc(400*time.Millisecond, func() { mygo.RunOnMain(a.showMain) })
		}
		if os.Getenv("ANKER_3D_DEBUG") != "" {
			time.AfterFunc(2*time.Second, a.debugSelectDock)
		}
		if os.Getenv("ANKER_UPDATES_DEBUG") != "" {
			time.AfterFunc(3*time.Second, a.checkForUpdates)
		}
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
}

// debugSelectDock selects the first dock once the dock list is in, driving
// the packaged app to the dock page for the 3D stage checks. refresh()
// fills selID with a charger by itself, so this overrides it.
func (a *App) debugSelectDock() {
	if a.mainWin == nil {
		return
	}
	for i := 0; i < 10; i++ {
		a.mainWin.Update(func() {
			if len(a.dockSnap) > 0 {
				a.selID = a.dockSnap[0].UID
				a.page = pageDock
				// Also pick a port row so the selected-hotspot display can
				// be checked: the dot and its label only show then.
				if a.selPort == "" {
					a.selPort = "usb-c-front-1"
				}
				a.refresh()
			}
		})
		time.Sleep(time.Second)
	}
	// Then drive the panel to the charger page so both windows show their
	// stages with different models at once.
	if a.win != nil {
		a.win.Update(func() {
			if len(a.snap.Devices) > 0 {
				a.selID = a.snap.Devices[0].ID
				a.page = pageDevice
				a.stack = nil
			}
			a.win.Show()
		})
	}
}

func (a *App) loadAssets() {
	// Bitmaps are made once and kept on the GPU while the window shows.
	if b, err := ui.DecodeBitmap(assets.Device); err == nil {
		a.imgDevice = b
	}
	if b, err := ui.DecodeBitmap(assets.DeviceThumb); err == nil {
		a.imgThumb = b
	}
	if b, err := ui.DecodeBitmap(assets.Dock); err == nil {
		a.imgDock = b
	}
	for i, png := range [][]byte{assets.CableC1, assets.CableC2, assets.CableC3} {
		if b, err := ui.DecodeBitmap(png); err == nil {
			a.imgCables[i] = b
		}
	}
	a.logo = ui.MustParseSVG(assets.Logo)
}

func (a *App) createTray() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
		{Label: "显示快速面板", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
		mygo.Separator(),
		{Label: "退出 AnkerLinker", Accelerator: "CmdOrCtrl+Q", Click: func(*mygo.MenuItem, *mygo.Window) { a.quit() }},
	})
	t, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "ankerlinker",
		Icon:           assets.Tray,
		IconIsTemplate: true,
		ToolTip:        "AnkerLinker",
		Menu:           menu,
	})
	if err != nil {
		return
	}
	a.tray = t
	t.OnClick(func() {
		if a.win != nil && a.win.IsVisible() {
			a.win.Hide()
			return
		}
		a.show()
	})
}

func (a *App) createWindow() {
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "AnkerLinker",
		Width:             380,
		Height:            660,
		Hidden:            true,
		Frameless:         true,
		Transparent:       true,
		CornerRadius:      18,
		DisableShadow:     true,
		AlwaysOnTop:       true,
		Panel:             true,
		SkipTaskbar:       true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		Content:           ui.View(a.view),
	})
	a.win.OnBlur(func() {
		if a.win.IsVisible() {
			a.win.Hide()
		}
	})
	a.createStage(a.win, &a.wvPanel)
}

// createStage gives one window its 3D stage web view; the page loads the
// empty viewer shell and picks up a model when a stage first shows it.
// A failure leaves the web view nil and the stages on the 2D artwork.
func (a *App) createStage(w *mygo.Window, dst **mygo.WebView) {
	*dst = nil
	opts := mygo.WebViewOptions{
		URL:               viewerURL,
		Transparent:       true,
		ScrollToContainer: true,
	}
	if os.Getenv("ANKER_3D_DEBUG") != "" {
		opts.Page = mygo.PageOptions{DevTools: mygo.DevToolsEnabled}
	}
	wv, err := w.NewWebView(opts)
	if err != nil {
		return
	}
	*dst = wv
	if os.Getenv("ANKER_3D_DEBUG") != "" {
		wv.Page().OpenDevTools()
	}
}

func (a *App) show() {
	if a.win == nil {
		return
	}
	if d := mygo.Screen.Displays(); len(d) > 0 {
		wa := d[0].WorkArea
		a.win.SetPosition(wa.X+wa.Width-380-16, wa.Y+16)
	}
	a.win.Show()
	a.win.Focus()
}

func (a *App) showMain() {
	if a.mainWin == nil || a.mainWin.IsDestroyed() {
		a.createMainWindow()
	}
	if a.mainWin == nil {
		return
	}
	if a.mainWin.IsMinimized() {
		a.mainWin.Restore()
	}
	mygo.App.Show()
	a.mainWin.Show()
	a.mainWin.Focus()
}

// notify queues one shared snapshot refresh for both windows.
func (a *App) notify() {
	// The panel is created before either controller starts and remains
	// available when the main window is closed or recreated.
	if a.win == nil || !a.refreshPending.CompareAndSwap(false, true) {
		return
	}
	a.win.Update(func() {
		// Changes published after this point can queue the next refresh.
		a.refreshPending.Store(false)
		a.refresh()
		if a.mainWin != nil {
			a.mainWin.Invalidate()
		}
	})
}

// refresh takes the controllers' state for the next frame.
func (a *App) refresh() {
	a.snap = a.dev.Snapshot()
	a.dockSnap = a.docks.Snapshot()
	if a.selID == "" {
		switch {
		case len(a.snap.Devices) > 0:
			a.selID = a.snap.Devices[0].ID
		case len(a.dockSnap) > 0:
			a.selID = a.dockSnap[0].UID
		}
	}
	if a.tray != nil {
		a.tray.SetToolTip(a.trayTip())
	}
}

func (a *App) trayTip() string {
	total := 0.0
	anyReady, anyReconnecting, anyLinked := false, false, false
	for _, d := range a.snap.Devices {
		if d.SessionReady {
			anyReady = true
			if d.TotalPower.Set && d.TotalPower.Value != nil {
				total += *d.TotalPower.Value
			}
		}
		if d.Reconnecting {
			anyReconnecting = true
		}
		if d.Linked {
			anyLinked = true
		}
	}
	switch {
	case anyReady && a.hideTrayPower:
		return "AnkerLinker · 已连接"
	case anyReady:
		return fmt.Sprintf("AnkerLinker · %.1f W", total)
	case anyReconnecting:
		return "AnkerLinker · 重连中"
	case anyLinked:
		return "AnkerLinker · 连接中"
	}
	return "AnkerLinker"
}

func (a *App) quit() {
	a.dev.Stop()
	a.docks.Stop()
	mygo.App.Quit()
}

// checkForUpdates opens the updater's window. Tests and builds that never
// registered the updater plugin leave checkUpdates nil, so the click is a
// no-op there.
func (a *App) checkForUpdates() {
	if a.checkUpdates != nil {
		a.checkUpdates()
	}
}

func (a *App) hide() {
	if a.win != nil {
		a.win.Hide()
	}
}

// cur is the charger the detail pages show; the zero value stands in when
// the selection is gone.
func (a *App) cur() anker.DeviceSnapshot {
	for _, d := range a.snap.Devices {
		if d.ID == a.selID {
			return d
		}
	}
	return anker.DeviceSnapshot{}
}

// curDock is the Thunderbolt dock the detail page shows; the zero value
// stands in when the selection is not a dock or is unplugged.
func (a *App) curDock() dock.Info {
	for _, d := range a.dockSnap {
		if d.UID == a.selID {
			return d
		}
	}
	return dock.Info{}
}

// dockShortName trims the parenthesised model suffix from a dock's name.
func dockShortName(name string) string {
	if i := strings.Index(name, " ("); i > 0 {
		return name[:i]
	}
	return name
}

// online reports whether one charger's data can be trusted right now.
func online(ds anker.DeviceSnapshot) bool {
	return ds.Linked || ds.SessionReady || ds.Reconnecting
}

func textOr(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func wattsText(opt anker.OptFloat) string {
	if !opt.Set || opt.Value == nil {
		return "--"
	}
	return fmt.Sprintf("%.1f", *opt.Value)
}

func voltsText(opt anker.OptFloat) string {
	if !opt.Set || opt.Value == nil {
		return "--V"
	}
	return fmt.Sprintf("%.1fV", *opt.Value)
}

func ampsText(opt anker.OptFloat) string {
	if !opt.Set || opt.Value == nil {
		return "--A"
	}
	return fmt.Sprintf("%.2fA", *opt.Value)
}

func modeLabel(mode int) string {
	switch mode {
	case 0:
		return "AI 模式"
	case 1:
		return "标准模式"
	case 4:
		return "自定义模式"
	}
	return "—"
}

func connectionText(ds anker.DeviceSnapshot) string {
	switch {
	case ds.SessionReady:
		return "已连接"
	case ds.Reconnecting:
		return "重连中"
	case ds.Linked:
		return "连接中"
	}
	return "未连接"
}
