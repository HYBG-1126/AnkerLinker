// AnkerLinker is a menu bar panel that finds, connects to and controls an
// Anker Prime charger over Bluetooth.
package main

import (
	"path/filepath"

	"github.com/egoist/mygo"

	"ankerlinker/internal/anker"
	"ankerlinker/internal/app"
	"ankerlinker/internal/dock"
	"ankerlinker/internal/store"
	"ankerlinker/modules/ble"
)

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetName("AnkerLinker")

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
	app.New(dev, docks, st).Run()
}
