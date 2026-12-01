package app

import (
	"ankerlinker/internal/store"
)

// usbRowFor attributes a hub port path to a port row. The user's own
// calibration wins over the built-in table, and an empty override hides a
// built-in mapping the user disproved by calibrating that port elsewhere.
func (a *App) usbRowFor(path string) (string, bool) {
	if a.st != nil {
		if row, ok := a.st.Prefs().USBCalibration[path]; ok {
			return row, row != ""
		}
	}
	row, ok := usbPortMap[path]
	return row, ok
}

// usbPresent reports whether a USB device with this name is attached to
// any dock right now.
func (a *App) usbPresent(name string) bool {
	for _, dk := range a.dockSnap {
		for _, u := range dk.USB {
			if u.Name == name {
				return true
			}
		}
	}
	return false
}

// applyCalib records that the named device sits behind the given port row:
// its current hub path is bound to the row, and every other path bound to
// the same row is released, so a port stays tied to one hub path. The
// result is persisted with the preferences.
func (a *App) applyCalib(name, row string) {
	a.calibDev = ""
	path := ""
	for _, dk := range a.dockSnap {
		for _, u := range dk.USB {
			if u.Name == name && u.HubPath != "" {
				path = u.HubPath
			}
		}
	}
	if path == "" || a.st == nil {
		return
	}
	overrides := map[string]string{}
	for p, r := range a.st.Prefs().USBCalibration {
		overrides[p] = r
	}
	// 内置表里指向同一端口的路径让位：已有用户归属的路径不动。
	for p, r := range usbPortMap {
		if _, ok := overrides[p]; !ok && r == row {
			overrides[p] = ""
		}
	}
	for p, r := range overrides {
		if r == row && p != path {
			overrides[p] = ""
		}
	}
	overrides[path] = row
	a.st.Update(func(p *store.Prefs) { p.USBCalibration = overrides })
}
