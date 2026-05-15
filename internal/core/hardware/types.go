// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"time"
)

// DeviceType represents the category of POS hardware device.
type DeviceType string

const (
	DevicePrinter    DeviceType = "printer"
	DeviceScanner    DeviceType = "scanner"
	DeviceScale      DeviceType = "scale"
	DeviceDrawer     DeviceType = "drawer"
	DeviceTerminal   DeviceType = "terminal"
	DeviceDisplay    DeviceType = "display"
	DeviceKDSDisplay DeviceType = "kds_display"
)

// ConnectionType represents the physical connection method for a device.
type ConnectionType string

const (
	ConnectionUSB       ConnectionType = "usb"
	ConnectionSerial    ConnectionType = "serial"
	ConnectionBLE       ConnectionType = "ble"
	ConnectionNetwork   ConnectionType = "network"
	ConnectionBluetooth ConnectionType = "bluetooth"
)

// DeviceStatus represents the runtime status of a hardware device.
type DeviceStatus struct {
	Connected     bool
	LastConnected *time.Time
	LastError     *string
	BatteryLevel  *int    // for BLE devices
	PaperLevel    *string // for printers: full, low, empty
}

// DeviceConfig holds the configuration for connecting to a hardware device.
type DeviceConfig struct {
	Name           string
	DeviceType     DeviceType
	ConnectionType ConnectionType
	Port           string // COM3, /dev/ttyUSB0, etc.
	IPAddress      string // for network devices
	BaudRate       int    // for serial devices
	VID            string // USB vendor ID
	PID            string // USB product ID
	Settings       map[string]interface{}
}

// ReceiptLine represents a single line on a printed receipt.
type ReceiptLine struct {
	Text      string
	Quantity  float64
	Price     float64
	Bold      bool
	Align     string // left, center, right
	IsDivider bool
}

// ReceiptTotals holds the total amounts for a receipt.
type ReceiptTotals struct {
	Subtotal float64
	Tax      float64
	Discount float64
	Total    float64
	Paid     float64
	Change   float64
}

// ReceiptData contains all information needed to print a receipt.
type ReceiptData struct {
	Header  string
	Lines   []ReceiptLine
	Totals  ReceiptTotals
	Footer  string
	Barcode string
	QRCode  string
}

// BarcodeData represents a scanned or generated barcode.
type BarcodeData struct {
	Type string // EAN13, EAN8, UPC, CODE128, QR
	Data string
}

// WeightReading represents a weight measurement from a scale.
type WeightReading struct {
	Weight float64
	Unit   string // kg, g, lb, oz
	Stable bool
}

// DiscoveredDevice represents a device discovered during auto-discovery.
type DiscoveredDevice struct {
	Name           string
	DeviceType     DeviceType
	ConnectionType ConnectionType
	Port           string
	IPAddress      string
	VID            string
	PID            string
	SerialNumber   string
}

// Device represents a registered hardware device with runtime state.
type Device struct {
	ID        string
	Config    DeviceConfig
	Status    DeviceStatus
	Driver    Driver
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ReceiptPrinter defines the interface for receipt printing devices.
type ReceiptPrinter interface {
	Driver
	PrintReceipt(data ReceiptData) error
	CutPaper(partial bool) error
	OpenDrawer() error
	GetPrinterStatus() (paper, cover, err bool)
}

// Valid returns true if the DeviceType is recognized.
func (d DeviceType) Valid() bool {
	switch d {
	case DevicePrinter, DeviceScanner, DeviceScale, DeviceDrawer,
		DeviceTerminal, DeviceDisplay, DeviceKDSDisplay:
		return true
	default:
		return false
	}
}

// String returns the string representation of the DeviceType.
func (d DeviceType) String() string {
	return string(d)
}

// Valid returns true if the ConnectionType is recognized.
func (c ConnectionType) Valid() bool {
	switch c {
	case ConnectionUSB, ConnectionSerial, ConnectionBLE,
		ConnectionNetwork, ConnectionBluetooth:
		return true
	default:
		return false
	}
}

// String returns the string representation of the ConnectionType.
func (c ConnectionType) String() string {
	return string(c)
}
