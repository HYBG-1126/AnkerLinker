// AnkerLinker is a menu bar panel that finds, connects to and controls an
// Anker Prime charger over Bluetooth.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/app"
	"ankerlinker/internal/dock"
	"ankerlinker/internal/store"
	"ankerlinker/modules/ble"
)

// viewerFS carries the 3D models and the model-viewer page the windows
// show through the anker3d protocol below; they never ship as loose files.
//
//go:embed resources/viewer resources/3D
var viewerFS embed.FS

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetName("AnkerLinker")
	// The update window is native UI and speaks the app's language, which
	// is Chinese whatever the system uses.
	mygo.Use(native.New(updater.Options{Language: "zh-Hans"}))

	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		panic(err)
	}
	logDir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		panic(err)
	}

	st := store.Open(filepath.Join(dataDir, "prefs.json"))

	central, err := ble.NewCentral()
	if err != nil {
		panic(err)
	}
	dev := anker.New(central, st, filepath.Join(logDir, "connection.log"))
	docks := dock.New()
	a := app.New(dev, docks, st)

	// anker3d://app/… serves the embedded viewer tree; clicking a hotspot
	// fetches anker3d://app/cmd?sel=<port id>, which routes into the app.
	// It must be registered before the windows that use it are created.
	sub, err := fs.Sub(viewerFS, "resources")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/cmd", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		a.PickPort(r.URL.Query().Get("sel"))
		w.WriteHeader(http.StatusNoContent)
	})
	// The viewer page polls /sync for the model and spot its window shows,
	// catching up after a load that raced the push evals.
	mux.HandleFunc("/sync", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		model, spot := a.StageState(mygo.CallerPage(r.Context()))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"model":%q,"spot":%q}`, model, spot)
	})
	// The viewer's ES module script and the GLB fetch are CORS-mode loads,
	// and WebKit gives pages of custom schemes a null origin, so every
	// response must carry an allow-all origin header or they are refused.
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mygo.FileServer(sub).ServeHTTP(w, r)
	}))
	mygo.Protocol.Handle("anker3d", mux)

	a.Run()
}
