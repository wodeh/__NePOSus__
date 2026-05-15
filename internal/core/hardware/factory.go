// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"fmt"

	"go.uber.org/zap"
)

// DriverFactory creates hardware driver instances based on device type and connection type.
type DriverFactory struct {
	logger *zap.Logger
}

// NewDriverFactory creates a new DriverFactory.
func NewDriverFactory(logger *zap.Logger) *DriverFactory {
	return &DriverFactory{
		logger: logger.With(zap.String("component", "driver_factory")),
	}
}

// CreateDriver creates a new Driver instance based on the device and connection type.
// Returns an error if the combination is not supported.
func (f *DriverFactory) CreateDriver(deviceType DeviceType, connectionType ConnectionType) (Driver, error) {
	config := DeviceConfig{
		DeviceType:     deviceType,
		ConnectionType: connectionType,
	}

	f.logger.Debug("creating driver",
		zap.String("device_type", string(deviceType)),
		zap.String("connection_type", string(connectionType)),
	)

	if !deviceType.Valid() {
		return nil, fmt.Errorf("unsupported device type: %s", deviceType)
	}

	if !connectionType.Valid() {
		return nil, fmt.Errorf("unsupported connection type: %s", connectionType)
	}

	switch deviceType {
	case DevicePrinter:
		return NewESCPOSPrinter(config, f.logger), nil

	case DeviceScanner:
		return NewBarcodeScanner(config, f.logger), nil

	case DeviceScale:
		return NewScale(config, f.logger), nil

	case DeviceDrawer:
		return NewCashDrawer(config, f.logger), nil

	case DeviceDisplay:
		return NewCustomerDisplay(config, f.logger), nil

	case DeviceTerminal, DeviceKDSDisplay:
		// Terminal and KDS display use network-based drivers
		if connectionType != ConnectionNetwork {
			return nil, fmt.Errorf("device type %s requires network connection, got %s",
				deviceType, connectionType)
		}
		return NewNetworkDevice(config, f.logger), nil

	default:
		return nil, fmt.Errorf("no driver implementation for device type: %s", deviceType)
	}
}

// CreateDriverForConfig creates a driver using a full DeviceConfig.
func (f *DriverFactory) CreateDriverForConfig(config DeviceConfig) (Driver, error) {
	return f.CreateDriver(config.DeviceType, config.ConnectionType)
}

// SupportedDeviceTypes returns the list of supported device types.
func (f *DriverFactory) SupportedDeviceTypes() []DeviceType {
	return []DeviceType{
		DevicePrinter,
		DeviceScanner,
		DeviceScale,
		DeviceDrawer,
		DeviceDisplay,
		DeviceTerminal,
		DeviceKDSDisplay,
	}
}

// SupportedConnectionTypes returns the list of supported connection types.
func (f *DriverFactory) SupportedConnectionTypes() []ConnectionType {
	return []ConnectionType{
		ConnectionUSB,
		ConnectionSerial,
		ConnectionBLE,
		ConnectionNetwork,
		ConnectionBluetooth,
	}
}

// IsSupported checks if a device type and connection type combination is supported.
func (f *DriverFactory) IsSupported(deviceType DeviceType, connectionType ConnectionType) bool {
	_, err := f.CreateDriver(deviceType, connectionType)
	return err == nil
}

// NetworkDevice is a generic driver for network-connected POS devices (terminal, KDS).
type NetworkDevice struct {
	*BaseDriver
}

// NewNetworkDevice creates a new network device driver.
func NewNetworkDevice(config DeviceConfig, logger *zap.Logger) *NetworkDevice {
	return &NetworkDevice{
		BaseDriver: NewBaseDriver(config, logger),
	}
}

// Connect establishes a network connection to the device.
func (nd *NetworkDevice) Connect(config DeviceConfig) error {
	nd.mu.Lock()
	nd.config = config
	nd.mu.Unlock()

	nd.logger.Info("connecting to network device",
		zap.String("ip_address", config.IPAddress),
		zap.String("device_type", string(config.DeviceType)),
	)

	// Network connection implementation would go here
	// This is a placeholder that uses mock port
	nd.mu.Lock()
	nd.port = &mockPort{}
	nd.mu.Unlock()

	nd.setConnected(true)
	nd.logger.Info("network device connected")
	return nil
}

// Disconnect closes the network connection.
func (nd *NetworkDevice) Disconnect() error {
	nd.logger.Info("disconnecting network device")
	return nd.disconnect()
}

// SendCommand sends a command to the network device.
func (nd *NetworkDevice) SendCommand(cmd []byte) ([]byte, error) {
	return nd.BaseDriver.SendCommand(cmd)
}

// CustomerDisplay is a driver for customer-facing pole displays.
type CustomerDisplay struct {
	*BaseDriver
	lines     []string
	maxLines  int
	maxChars  int
}

// NewCustomerDisplay creates a new customer display driver.
func NewCustomerDisplay(config DeviceConfig, logger *zap.Logger) *CustomerDisplay {
	cd := &CustomerDisplay{
		BaseDriver: NewBaseDriver(config, logger),
		maxLines:   2,
		maxChars:   20,
	}

	if config.Settings != nil {
		if ml, ok := config.Settings["max_lines"].(int); ok && ml > 0 {
			cd.maxLines = ml
		}
		if mc, ok := config.Settings["max_chars"].(int); ok && mc > 0 {
			cd.maxChars = mc
		}
	}

	cd.lines = make([]string, cd.maxLines)
	return cd
}

// Connect establishes a connection to the customer display.
func (cd *CustomerDisplay) Connect(config DeviceConfig) error {
	cd.mu.Lock()
	cd.config = config
	cd.mu.Unlock()

	cd.logger.Info("connecting to customer display", zap.String("port", config.Port))

	if config.ConnectionType == ConnectionSerial {
		port, err := openSerialPort(config)
		if err != nil {
			cd.recordError(err.Error())
			return fmt.Errorf("failed to open serial port %s: %w", config.Port, err)
		}
		cd.mu.Lock()
		cd.port = port
		cd.mu.Unlock()
	} else if config.ConnectionType == ConnectionUSB {
		cd.mu.Lock()
		cd.port = &mockPort{}
		cd.mu.Unlock()
	} else {
		cd.mu.Lock()
		cd.port = &mockPort{}
		cd.mu.Unlock()
	}

	cd.setConnected(true)

	// Clear display on connect
	cd.Clear()

	cd.logger.Info("customer display connected")
	return nil
}

// Disconnect closes the connection to the customer display.
func (cd *CustomerDisplay) Disconnect() error {
	cd.logger.Info("disconnecting customer display")
	return cd.disconnect()
}

// SendCommand sends a command to the customer display.
func (cd *CustomerDisplay) SendCommand(cmd []byte) ([]byte, error) {
	return cd.BaseDriver.SendCommand(cmd)
}

// Clear clears the display.
func (cd *CustomerDisplay) Clear() error {
	cmd := []byte{0x1B, 0x5B, 0x32, 0x4A} // ESC [ 2 J (clear screen)
	_, err := cd.SendCommand(cmd)
	if err != nil {
		return fmt.Errorf("failed to clear display: %w", err)
	}

	for i := range cd.lines {
		cd.lines[i] = ""
	}
	return nil
}

// ShowLine displays text on the specified line (0-indexed).
func (cd *CustomerDisplay) ShowLine(line int, text string) error {
	if line < 0 || line >= cd.maxLines {
		return fmt.Errorf("invalid line number %d (must be 0-%d)", line, cd.maxLines-1)
	}

	truncated := text
	if len(text) > cd.maxChars {
		truncated = text[:cd.maxChars]
	}

	cd.lines[line] = truncated

	// ESC/POS display command: position cursor and write text
	// ESC Q n A text CR: show text on line n
	cmd := append([]byte{0x1B, 0x51, byte(line + 1), 0x00}, []byte(truncated)...)
	cmd = append(cmd, 0x0D)

	_, err := cd.SendCommand(cmd)
	if err != nil {
		return fmt.Errorf("failed to show text on line %d: %w", line, err)
	}

	return nil
}

// ShowText displays text across all lines, wrapping as needed.
func (cd *CustomerDisplay) ShowText(text string) error {
	if err := cd.Clear(); err != nil {
		return err
	}

	words := splitIntoChunks(text, cd.maxChars)
	for i, chunk := range words {
		if i >= cd.maxLines {
			break
		}
		if err := cd.ShowLine(i, chunk); err != nil {
			return err
		}
	}
	return nil
}

// ShowPrice displays a price with a label on the customer display.
func (cd *CustomerDisplay) ShowPrice(label string, price float64) error {
	if err := cd.Clear(); err != nil {
		return err
	}

	line0 := label
	if len(line0) > cd.maxChars {
		line0 = line0[:cd.maxChars]
	}

	line1 := fmt.Sprintf("%.2f", price)
	if len(line1) > cd.maxChars {
		line1 = line1[:cd.maxChars]
	}

	if err := cd.ShowLine(0, line0); err != nil {
		return err
	}
	return cd.ShowLine(1, line1)
}

// splitIntoChunks splits text into chunks of maxLen characters.
func splitIntoChunks(text string, maxLen int) []string {
	if len(text) <= maxLen {
		return []string{text}
	}

	var chunks []string
	for len(text) > 0 {
		if len(text) <= maxLen {
			chunks = append(chunks, text)
			break
		}
		chunks = append(chunks, text[:maxLen])
		text = text[maxLen:]
	}
	return chunks
}
