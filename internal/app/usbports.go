package app

import (
	"strings"

	"ankerlinker/internal/dock"
)

// a83b5USBPorts is the fixed internal USB hub wiring of the A83B5. Hub
// port 4 fans out to the five USB-A/USB-C connectors and the card
// reader; root ports 2 and 3 are the USB fallback paths of the two
// Thunderbolt 5 downstream connectors.
var a83b5USBPorts = map[string]string{
	"4.1":   "usb-c-front-1",
	"4.3":   "usb-a-front",
	"4.4":   "usb-c-front-2",
	"4.2.1": "usb-a-back-1",
	"4.2.2": "usb-a-back-2",
	"4.2.3": "card-reader",
	"2":     "tb-down-1",
	"3":     "tb-down-2",
}

// autoUSBRow finds the A83B5 connector behind a device from its hub path.
// A hub plugged into a connector puts its children below the connector's
// path, so the longest matching prefix still belongs to that connector.
func autoUSBRow(path string) (string, bool) {
	path = strings.TrimPrefix(path, "usb2:")
	path = strings.TrimPrefix(path, "usb3:")
	var row string
	var best int
	for prefix, candidate := range a83b5USBPorts {
		if path != prefix && !strings.HasPrefix(path, prefix+".") {
			continue
		}
		if len(prefix) > best {
			row, best = candidate, len(prefix)
		}
	}
	return row, row != ""
}

// usbPortRow is the automatic connector attribution used by the dock UI.
func usbPortRow(u dock.USBDevice) (string, bool) {
	return autoUSBRow(u.PortPath())
}
