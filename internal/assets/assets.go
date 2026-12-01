// Package assets embeds the images the interface draws and the tray icon.
package assets

import _ "embed"

// Tray is the menu bar template icon (black on transparent).
//
//go:embed trayTemplate@2x.png
var Tray []byte

// Device is the official A2687 render, 504×729, the canvas the cable
// overlays share.
//
//go:embed device-a2687.png
var Device []byte

// DeviceThumb is the small card and banner render.
//
//go:embed device-a2687-thumb.png
var DeviceThumb []byte

// Dock is the official A83B5 diagram crop, 1445×1320: the front and back
// of the dock with every port labelled, on its own dark background.
//
//go:embed dock-a83b5-ports.jpg
var Dock []byte

// CableC1, CableC2 and CableC3 are the cable overlays on the device canvas.
var (
	//go:embed cable-c1.png
	CableC1 []byte
	//go:embed cable-c2.png
	CableC2 []byte
	//go:embed cable-c3.png
	CableC3 []byte
)

// Logo is the Anker mark used in the profile page and the about dialog.
//
//go:embed anker-logo.svg
var Logo []byte
