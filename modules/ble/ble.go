// Package ble is a native module: the CoreBluetooth central the app drives,
// implemented in Swift (modules/ble/swift).
package ble

import (
	"context"
	"iter"
)

// State mirrors CBCentralManagerState.
type State int

const (
	StateUnknown State = iota
	StateResetting
	StateUnsupported
	StateUnauthorized
	StatePoweredOff
	StatePoweredOn
)

// EventKind names what an Event reports.
type EventKind string

const (
	// KindState is the central's power and authorization state.
	KindState EventKind = "state"
	// KindDiscovered is one peripheral seen while scanning.
	KindDiscovered EventKind = "discovered"
	// KindConnected is the peripheral just connected.
	KindConnected EventKind = "connected"
	// KindDisconnected is the peripheral that went away.
	KindDisconnected EventKind = "disconnected"
	// KindServices lists the peripheral's service UUIDs.
	KindServices EventKind = "services"
	// KindDetails lists one service's characteristics.
	KindDetails EventKind = "details"
	// KindNotification carries characteristic data.
	KindNotification EventKind = "notification"
	// KindWritten acknowledges a write with response.
	KindWritten EventKind = "written"
	// KindFailure reports an operation that failed.
	KindFailure EventKind = "failure"
)

// Characteristic describes what one characteristic supports.
type Characteristic struct {
	UUID                 string
	Write                bool
	WriteWithoutResponse bool
	Notify               bool
}

// Event is one report from the central.
type Event struct {
	Kind            EventKind
	State           State
	ID              string
	Name            string
	RSSI            int
	Services        []string
	Characteristics []Characteristic
	CharUUID        string
	Data            []byte
	Error           string
}

// Central is a CoreBluetooth central: scanning, one connection at a time,
// GATT discovery, notifications and writes.
//
//mygo:native
type Central interface {
	// Events streams state changes, discoveries and notifications until ctx
	// is done or the loop breaks.
	Events(ctx context.Context) iter.Seq2[Event, error]
	// Scan starts a central scan; an empty serviceUUID scans everything.
	Scan(serviceUUID string) error
	// StopScan stops scanning.
	StopScan() error
	// Connect connects to the peripheral with the given identifier.
	Connect(id string) error
	// Disconnect drops the current connection.
	Disconnect() error
	// DiscoverServices asks the connected peripheral for its services.
	DiscoverServices() error
	// DiscoverDetails asks for the characteristics of one service.
	DiscoverDetails(serviceUUID string) error
	// SetNotify subscribes or unsubscribes to a characteristic.
	SetNotify(serviceUUID string, charUUID string, enable bool) error
	// Write sends data to a characteristic.
	Write(serviceUUID string, charUUID string, data []byte, withResponse bool) error
	// Shutdown stops scanning, drops the connection and releases the
	// central; the Events stream ends.
	Shutdown() error
}
