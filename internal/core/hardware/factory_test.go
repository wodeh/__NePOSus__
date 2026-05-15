package hardware

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newTestLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

func TestDriverFactory_CreateDriver(t *testing.T) {
	factory := NewDriverFactory(newTestLogger())

	tests := []struct {
		name           string
		deviceType     DeviceType
		connectionType ConnectionType
		wantErr        bool
		errContains    string
	}{
		{"printer-serial", DevicePrinter, ConnectionSerial, false, ""},
		{"printer-usb", DevicePrinter, ConnectionUSB, false, ""},
		{"printer-network", DevicePrinter, ConnectionNetwork, false, ""},
		{"scanner-serial", DeviceScanner, ConnectionSerial, false, ""},
		{"scanner-usb", DeviceScanner, ConnectionUSB, false, ""},
		{"scale-serial", DeviceScale, ConnectionSerial, false, ""},
		{"drawer-serial", DeviceDrawer, ConnectionSerial, false, ""},
		{"display-serial", DeviceDisplay, ConnectionSerial, false, ""},
		{"terminal-network", DeviceTerminal, ConnectionNetwork, false, ""},
		{"kds-network", DeviceKDSDisplay, ConnectionNetwork, false, ""},
		{"invalid-device", "invalid", ConnectionSerial, true, "unsupported device type"},
		{"invalid-connection", DevicePrinter, "invalid", true, "unsupported connection type"},
		{"terminal-serial", DeviceTerminal, ConnectionSerial, true, "requires network connection"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			driver, err := factory.CreateDriver(tt.deviceType, tt.connectionType)
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errContains)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, driver)
			assert.Equal(t, tt.deviceType, driver.GetDeviceType())
			assert.Equal(t, tt.connectionType, driver.GetConnectionType())
		})
	}
}

func TestDriverFactory_CreateDriverForConfig(t *testing.T) {
	factory := NewDriverFactory(newTestLogger())

	config := DeviceConfig{
		Name:           "Test Printer",
		DeviceType:     DevicePrinter,
		ConnectionType: ConnectionSerial,
		Port:           "COM3",
		BaudRate:       9600,
	}

	driver, err := factory.CreateDriverForConfig(config)
	require.NoError(t, err)
	assert.NotNil(t, driver)
	assert.Equal(t, DevicePrinter, driver.GetDeviceType())
}

func TestDriverFactory_SupportedDeviceTypes(t *testing.T) {
	factory := NewDriverFactory(newTestLogger())
	types := factory.SupportedDeviceTypes()

	assert.Len(t, types, 7)
	assert.Contains(t, types, DevicePrinter)
	assert.Contains(t, types, DeviceScanner)
	assert.Contains(t, types, DeviceScale)
	assert.Contains(t, types, DeviceDrawer)
	assert.Contains(t, types, DeviceDisplay)
	assert.Contains(t, types, DeviceTerminal)
	assert.Contains(t, types, DeviceKDSDisplay)
}

func TestDriverFactory_SupportedConnectionTypes(t *testing.T) {
	factory := NewDriverFactory(newTestLogger())
	types := factory.SupportedConnectionTypes()

	assert.Len(t, types, 5)
	assert.Contains(t, types, ConnectionUSB)
	assert.Contains(t, types, ConnectionSerial)
	assert.Contains(t, types, ConnectionBLE)
	assert.Contains(t, types, ConnectionNetwork)
	assert.Contains(t, types, ConnectionBluetooth)
}

func TestDriverFactory_IsSupported(t *testing.T) {
	factory := NewDriverFactory(newTestLogger())

	assert.True(t, factory.IsSupported(DevicePrinter, ConnectionSerial))
	assert.True(t, factory.IsSupported(DeviceScanner, ConnectionUSB))
	assert.False(t, factory.IsSupported("invalid", ConnectionSerial))
	assert.False(t, factory.IsSupported(DevicePrinter, "invalid"))
}

func TestESCPOSPrinter_Interface(t *testing.T) {
	config := DeviceConfig{
		Name:           "Test Printer",
		DeviceType:     DevicePrinter,
		ConnectionType: ConnectionSerial,
		Port:           "COM3",
	}
	printer := NewESCPOSPrinter(config, newTestLogger())

	// Verify interface implementation
	var _ Driver = printer
	var _ ReceiptPrinter = printer

	assert.Equal(t, DevicePrinter, printer.GetDeviceType())
	assert.Equal(t, ConnectionSerial, printer.GetConnectionType())

	status := printer.GetStatus()
	assert.False(t, status.Connected)
}

func TestBarcodeScanner_Interface(t *testing.T) {
	config := DeviceConfig{
		Name:           "Test Scanner",
		DeviceType:     DeviceScanner,
		ConnectionType: ConnectionSerial,
		Port:           "COM4",
	}
	scanner := NewBarcodeScanner(config, newTestLogger())

	var _ Driver = scanner

	assert.Equal(t, DeviceScanner, scanner.GetDeviceType())
	assert.Equal(t, ConnectionSerial, scanner.GetConnectionType())
}

func TestScale_Interface(t *testing.T) {
	config := DeviceConfig{
		Name:           "Test Scale",
		DeviceType:     DeviceScale,
		ConnectionType: ConnectionSerial,
		Port:           "COM5",
	}
	scale := NewScale(config, newTestLogger())

	var _ Driver = scale

	assert.Equal(t, DeviceScale, scale.GetDeviceType())
	assert.Equal(t, ConnectionSerial, scale.GetConnectionType())
	assert.Equal(t, "kg", scale.GetUnit())
}

func TestScale_WithUnitSetting(t *testing.T) {
	config := DeviceConfig{
		Name:           "Test Scale",
		DeviceType:     DeviceScale,
		ConnectionType: ConnectionSerial,
		Port:           "COM5",
		Settings: map[string]interface{}{
			"unit":             "lb",
			"stable_threshold": 0.2,
		},
	}
	scale := NewScale(config, newTestLogger())

	assert.Equal(t, "lb", scale.GetUnit())
}

func TestCashDrawer_Interface(t *testing.T) {
	config := DeviceConfig{
		Name:           "Test Drawer",
		DeviceType:     DeviceDrawer,
		ConnectionType: ConnectionSerial,
		Port:           "COM6",
	}
	drawer := NewCashDrawer(config, newTestLogger())

	var _ Driver = drawer

	assert.Equal(t, DeviceDrawer, drawer.GetDeviceType())
	assert.Equal(t, ConnectionSerial, drawer.GetConnectionType())
}

func TestCustomerDisplay_Interface(t *testing.T) {
	config := DeviceConfig{
		Name:           "Test Display",
		DeviceType:     DeviceDisplay,
		ConnectionType: ConnectionSerial,
		Port:           "COM7",
	}
	display := NewCustomerDisplay(config, newTestLogger())

	var _ Driver = display

	assert.Equal(t, DeviceDisplay, display.GetDeviceType())
}

func TestNetworkDevice_Interface(t *testing.T) {
	config := DeviceConfig{
		Name:           "Test Terminal",
		DeviceType:     DeviceTerminal,
		ConnectionType: ConnectionNetwork,
		IPAddress:      "192.168.1.100",
	}
	device := NewNetworkDevice(config, newTestLogger())

	var _ Driver = device

	assert.Equal(t, DeviceTerminal, device.GetDeviceType())
	assert.Equal(t, ConnectionNetwork, device.GetConnectionType())
}

func TestDeviceType_Valid(t *testing.T) {
	assert.True(t, DevicePrinter.Valid())
	assert.True(t, DeviceScanner.Valid())
	assert.True(t, DeviceScale.Valid())
	assert.True(t, DeviceDrawer.Valid())
	assert.True(t, DeviceTerminal.Valid())
	assert.True(t, DeviceDisplay.Valid())
	assert.True(t, DeviceKDSDisplay.Valid())
	assert.False(t, DeviceType("invalid").Valid())
}

func TestConnectionType_Valid(t *testing.T) {
	assert.True(t, ConnectionUSB.Valid())
	assert.True(t, ConnectionSerial.Valid())
	assert.True(t, ConnectionBLE.Valid())
	assert.True(t, ConnectionNetwork.Valid())
	assert.True(t, ConnectionBluetooth.Valid())
	assert.False(t, ConnectionType("invalid").Valid())
}

func TestDeviceStatus_Copy(t *testing.T) {
	now := time.Now()
	errMsg := "test error"
	battery := 75

	status := DeviceStatus{
		Connected:     true,
		LastConnected: &now,
		LastError:     &errMsg,
		BatteryLevel:  &battery,
	}

	// GetStatus from BaseDriver creates a copy
	config := DeviceConfig{DeviceType: DevicePrinter, ConnectionType: ConnectionSerial}
	driver := NewBaseDriver(config, newTestLogger())

	// We can't directly set the status, but we can verify copy methods
	copyTime := copyTimePtr(&now)
	assert.Equal(t, now, *copyTime)
	assert.NotSame(t, &now, copyTime)
}

func TestReceiptData(t *testing.T) {
	data := ReceiptData{
		Header:  "My Store",
		Lines:   []ReceiptLine{{Text: "Item 1", Quantity: 2, Price: 5.0}},
		Totals:  ReceiptTotals{Total: 10.0},
		Footer:  "Thank you",
		Barcode: "1234567890123",
		QRCode:  "https://example.com",
	}

	assert.Equal(t, "My Store", data.Header)
	assert.Len(t, data.Lines, 1)
	assert.Equal(t, float64(10.0), data.Totals.Total)
}

func TestBarcodeData(t *testing.T) {
	data := BarcodeData{Type: "EAN13", Data: "1234567890123"}
	assert.Equal(t, "EAN13", data.Type)
	assert.Equal(t, "1234567890123", data.Data)
}

func TestWeightReading(t *testing.T) {
	reading := WeightReading{Weight: 1.5, Unit: "kg", Stable: true}
	assert.Equal(t, float64(1.5), reading.Weight)
	assert.Equal(t, "kg", reading.Unit)
	assert.True(t, reading.Stable)
}

func TestDiscoveredDevice(t *testing.T) {
	device := DiscoveredDevice{
		Name:           "Test Device",
		DeviceType:     DevicePrinter,
		ConnectionType: ConnectionUSB,
		Port:           "COM3",
		VID:            "0x04b8",
		PID:            "0x0202",
		SerialNumber:   "SN12345",
	}

	assert.Equal(t, "Test Device", device.Name)
	assert.Equal(t, DevicePrinter, device.DeviceType)
	assert.Equal(t, "SN12345", device.SerialNumber)
}

func TestReceiptLine(t *testing.T) {
	line := ReceiptLine{
		Text:      "Test Item",
		Quantity:  3,
		Price:     9.99,
		Bold:      true,
		Align:     "center",
		IsDivider: false,
	}

	assert.Equal(t, "Test Item", line.Text)
	assert.Equal(t, float64(3), line.Quantity)
	assert.Equal(t, float64(9.99), line.Price)
	assert.True(t, line.Bold)
	assert.Equal(t, "center", line.Align)
}

func TestReceiptTotals(t *testing.T) {
	totals := ReceiptTotals{
		Subtotal: 100.0,
		Tax:      10.0,
		Discount: 5.0,
		Total:    105.0,
		Paid:     120.0,
		Change:   15.0,
	}

	assert.Equal(t, float64(105.0), totals.Total)
	assert.Equal(t, float64(15.0), totals.Change)
}

func TestESCPOSCommands(t *testing.T) {
	// Verify ESC/POS command constants
	assert.Equal(t, []byte{0x1B, 0x40}, CmdInitialize)
	assert.Equal(t, []byte{0x1B, 0x61, 0x00}, CmdAlignLeft)
	assert.Equal(t, []byte{0x1B, 0x61, 0x01}, CmdAlignCenter)
	assert.Equal(t, []byte{0x1B, 0x61, 0x02}, CmdAlignRight)
	assert.Equal(t, []byte{0x1B, 0x45, 0x01}, CmdBoldOn)
	assert.Equal(t, []byte{0x1B, 0x45, 0x00}, CmdBoldOff)
	assert.Equal(t, []byte{0x1D, 0x56, 0x00}, CmdCutFull)
	assert.Equal(t, []byte{0x1D, 0x56, 0x01}, CmdCutPartial)
	assert.Equal(t, []byte{0x1B, 0x70}, CmdDrawerKick)
	assert.Equal(t, byte(0x00), BarcodeTypeUPCA)
	assert.Equal(t, byte(0x02), BarcodeTypeEAN13)
	assert.Equal(t, byte(0x03), BarcodeTypeEAN8)
	assert.Equal(t, byte(0x08), BarcodeTypeCODE128)
}
