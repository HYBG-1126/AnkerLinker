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

// Dock is the official A83B5 Thunderbolt 5 dock render, square with
// transparency.
//
//go:embed dock-a83b5.png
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
