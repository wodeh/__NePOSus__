// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Manager defines the interface for hardware device management.
type Manager interface {
	Discover() ([]DiscoveredDevice, error)
	RegisterDevice(ctx context.Context, config DeviceConfig) (string, error)
	GetDevice(ctx context.Context, id string) (*Device, error)
	GetDevices(ctx context.Context) ([]Device, error)
	ConnectDevice(ctx context.Context, id string) error
	DisconnectDevice(ctx context.Context, id string) error
	GetDeviceStatus(ctx context.Context, id string) (*DeviceStatus, error)
	SendToDevice(ctx context.Context, id string, cmd []byte) ([]byte, error)
	PrintReceipt(ctx context.Context, deviceID string, data ReceiptData) error
	MonitorHealth(ctx context.Context)
	UnregisterDevice(ctx context.Context, id string) error
}

// DeviceManager implements the Manager interface for hardware device management.
type DeviceManager struct {
	mu       sync.RWMutex
	devices  map[string]*Device
	factory  *DriverFactory
	logger   *zap.Logger
	configDir string
	healthCtx   context.Context
	healthCancel context.CancelFunc
	healthWg     sync.WaitGroup
	healthInterval time.Duration
	reconnectInterval time.Duration
}

// NewDeviceManager creates a new DeviceManager.
func NewDeviceManager(configDir string, logger *zap.Logger) *DeviceManager {
	return &DeviceManager{
		devices:           make(map[string]*Device),
		factory:           NewDriverFactory(logger),
		logger:            logger.With(zap.String("component", "device_manager")),
		configDir:         configDir,
		healthInterval:    30 * time.Second,
		reconnectInterval: 5 * time.Second,
	}
}

// Discover scans for available hardware devices on the system.
func (dm *DeviceManager) Discover() ([]DiscoveredDevice, error) {
	dm.logger.Info("starting device discovery")

	var discovered []DiscoveredDevice

	// Scan serial ports
	serialDevices := dm.discoverSerialPorts()
	discovered = append(discovered, serialDevices...)

	// Scan network devices
	networkDevices := dm.discoverNetworkDevices()
	discovered = append(discovered, networkDevices...)

	// Scan USB devices
	usbDevices := dm.discoverUSBDevices()
	discovered = append(discovered, usbDevices...)

	dm.logger.Info("device discovery completed", zap.Int("devices_found", len(discovered)))
	return discovered, nil
}

// discoverSerialPorts scans for serial port devices.
func (dm *DeviceManager) discoverSerialPorts() []DiscoveredDevice {
	var devices []DiscoveredDevice

	// Common serial port patterns
	portPatterns := []string{
		"/dev/ttyUSB*",
		"/dev/ttyACM*",
		"/dev/ttyS*",
		"/dev/cu.*",
		"COM*",
	}

	for _, pattern := range portPatterns {
		ports, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, port := range ports {
			// Try to identify the device type from the port
			deviceType := dm.identifySerialDevice(port)
			devices = append(devices, DiscoveredDevice{
				Name:           fmt.Sprintf("Serial %s", deviceType),
				DeviceType:     deviceType,
				ConnectionType: ConnectionSerial,
				Port:           port,
			})
		}
	}

	return devices
}

// discoverNetworkDevices scans for network-connected POS devices.
func (dm *DeviceManager) discoverNetworkDevices() []DiscoveredDevice {
	var devices []DiscoveredDevice

	// Common POS network device ports
	// In production, this would use SSDP, mDNS, or network scanning
	dm.logger.Debug("network device discovery not fully implemented")

	return devices
}

// discoverUSBDevices scans for USB-connected POS devices.
func (dm *DeviceManager) discoverUSBDevices() []DiscoveredDevice {
	var devices []DiscoveredDevice

	// In production, this would use libusb or sysfs to enumerate USB devices
	// For common POS peripherals, known VID/PID pairs:
	knownDevices := []struct {
		VID  string
		PID  string
		Name string
		Type DeviceType
	}{
		{"0x04b8", "0x0202", "EPSON TM-T88V", DevicePrinter},
		{"0x0dd4", "0x0156", "Star TSP100", DevicePrinter},
		{"0x05e0", "0x1200", "Symbol Barcode Scanner", DeviceScanner},
	}

	// Check /sys/bus/usb/devices for Linux
	usbPath := "/sys/bus/usb/devices"
	entries, err := os.ReadDir(usbPath)
	if err != nil {
		return devices
	}

	for _, entry := range entries {
		vidFile := filepath.Join(usbPath, entry.Name(), "idVendor")
		pidFile := filepath.Join(usbPath, entry.Name(), "idProduct")

		vidBytes, err1 := os.ReadFile(vidFile)
		pidBytes, err2 := os.ReadFile(pidFile)
		if err1 != nil || err2 != nil {
			continue
		}

		vid := string(vidBytes)
		pid := string(pidBytes)

		for _, known := range knownDevices {
			if vid == known.VID && pid == known.PID {
				devices = append(devices, DiscoveredDevice{
					Name:           known.Name,
					DeviceType:     known.Type,
					ConnectionType: ConnectionUSB,
					VID:            vid,
					PID:            pid,
				})
			}
		}
	}

	return devices
}

// identifySerialDevice attempts to identify a device type from its serial port name.
func (dm *DeviceManager) identifySerialDevice(port string) DeviceType {
	// Heuristic: common port naming conventions
	// ttyUSB* is often used for USB-to-serial adapters (scales, printers)
	// ttyACM* is often used for CDC ACM devices (scanners)
	if containsSubstring(port, "ACM") {
		return DeviceScanner
	}
	return DevicePrinter // Default assumption
}

// RegisterDevice registers a new device with the manager.
func (dm *DeviceManager) RegisterDevice(ctx context.Context, config DeviceConfig) (string, error) {
	if config.Name == "" {
		return "", fmt.Errorf("device name is required")
	}
	if !config.DeviceType.Valid() {
		return "", fmt.Errorf("invalid device type: %s", config.DeviceType)
	}
	if !config.ConnectionType.Valid() {
		return "", fmt.Errorf("invalid connection type: %s", config.ConnectionType)
	}

	id := generateDeviceID(config)

	dm.logger.Info("registering device",
		zap.String("id", id),
		zap.String("name", config.Name),
		zap.String("type", string(config.DeviceType)),
	)

	driver, err := dm.factory.CreateDriver(config.DeviceType, config.ConnectionType)
	if err != nil {
		return "", fmt.Errorf("failed to create driver: %w", err)
	}

	device := &Device{
		ID:        id,
		Config:    config,
		Status:    DeviceStatus{Connected: false},
		Driver:    driver,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	dm.mu.Lock()
	dm.devices[id] = device
	dm.mu.Unlock()

	// Persist device configuration
	if err := dm.saveDeviceConfig(device); err != nil {
		dm.logger.Warn("failed to persist device config", zap.Error(err))
	}

	return id, nil
}

// UnregisterDevice removes a device from the manager.
func (dm *DeviceManager) UnregisterDevice(ctx context.Context, id string) error {
	dm.mu.Lock()
	device, exists := dm.devices[id]
	if !exists {
		dm.mu.Unlock()
		return fmt.Errorf("device not found: %s", id)
	}

	// Disconnect if connected
	if device.Status.Connected {
		device.Driver.Disconnect()
	}

	delete(dm.devices, id)
	dm.mu.Unlock()

	dm.logger.Info("unregistered device", zap.String("id", id))
	return nil
}

// GetDevice returns a device by ID.
func (dm *DeviceManager) GetDevice(ctx context.Context, id string) (*Device, error) {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	device, exists := dm.devices[id]
	if !exists {
		return nil, fmt.Errorf("device not found: %s", id)
	}

	// Return a copy
	return &Device{
		ID:        device.ID,
		Config:    device.Config,
		Status:    device.Status,
		CreatedAt: device.CreatedAt,
		UpdatedAt: device.UpdatedAt,
	}, nil
}

// GetDevices returns all registered devices.
func (dm *DeviceManager) GetDevices(ctx context.Context) ([]Device, error) {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	devices := make([]Device, 0, len(dm.devices))
	for _, d := range dm.devices {
		devices = append(devices, Device{
			ID:        d.ID,
			Config:    d.Config,
			Status:    d.Status,
			CreatedAt: d.CreatedAt,
			UpdatedAt: d.UpdatedAt,
		})
	}

	return devices, nil
}

// ConnectDevice connects a registered device.
func (dm *DeviceManager) ConnectDevice(ctx context.Context, id string) error {
	dm.mu.RLock()
	device, exists := dm.devices[id]
	dm.mu.RUnlock()

	if !exists {
		return fmt.Errorf("device not found: %s", id)
	}

	if device.Status.Connected {
		dm.logger.Debug("device already connected", zap.String("id", id))
		return nil
	}

	dm.logger.Info("connecting device", zap.String("id", id))

	if err := device.Driver.Connect(device.Config); err != nil {
		return fmt.Errorf("failed to connect device %s: %w", id, err)
	}

	// Update status
	dm.mu.Lock()
	device.Status = device.Driver.GetStatus()
	device.UpdatedAt = time.Now()
	dm.mu.Unlock()

	dm.logger.Info("device connected", zap.String("id", id))
	return nil
}

// DisconnectDevice disconnects a registered device.
func (dm *DeviceManager) DisconnectDevice(ctx context.Context, id string) error {
	dm.mu.RLock()
	device, exists := dm.devices[id]
	dm.mu.RUnlock()

	if !exists {
		return fmt.Errorf("device not found: %s", id)
	}

	dm.logger.Info("disconnecting device", zap.String("id", id))

	if err := device.Driver.Disconnect(); err != nil {
		return fmt.Errorf("failed to disconnect device %s: %w", id, err)
	}

	dm.mu.Lock()
	device.Status = device.Driver.GetStatus()
	device.UpdatedAt = time.Now()
	dm.mu.Unlock()

	return nil
}

// GetDeviceStatus returns the status of a device.
func (dm *DeviceManager) GetDeviceStatus(ctx context.Context, id string) (*DeviceStatus, error) {
	dm.mu.RLock()
	device, exists := dm.devices[id]
	dm.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("device not found: %s", id)
	}

	status := device.Driver.GetStatus()
	return &status, nil
}

// SendToDevice sends a raw command to a device.
func (dm *DeviceManager) SendToDevice(ctx context.Context, id string, cmd []byte) ([]byte, error) {
	dm.mu.RLock()
	device, exists := dm.devices[id]
	dm.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("device not found: %s", id)
	}

	if !device.Status.Connected {
		return nil, fmt.Errorf("device not connected: %s", id)
	}

	resp, err := device.Driver.SendCommand(cmd)
	if err != nil {
		return nil, fmt.Errorf("command failed on device %s: %w", id, err)
	}

	return resp, nil
}

// PrintReceipt prints a receipt using the specified printer device.
func (dm *DeviceManager) PrintReceipt(ctx context.Context, deviceID string, data ReceiptData) error {
	dm.mu.RLock()
	device, exists := dm.devices[deviceID]
	dm.mu.RUnlock()

	if !exists {
		return fmt.Errorf("device not found: %s", deviceID)
	}

	if device.Config.DeviceType != DevicePrinter {
		return fmt.Errorf("device %s is not a printer (type: %s)", deviceID, device.Config.DeviceType)
	}

	// Ensure device is connected
	if !device.Status.Connected {
		if err := dm.ConnectDevice(ctx, deviceID); err != nil {
			return fmt.Errorf("failed to connect printer %s: %w", deviceID, err)
		}
	}

	// Get the printer driver
	printer, ok := device.Driver.(ReceiptPrinter)
	if !ok {
		return fmt.Errorf("device %s driver does not implement ReceiptPrinter", deviceID)
	}

	if err := printer.PrintReceipt(data); err != nil {
		return fmt.Errorf("failed to print receipt on device %s: %w", deviceID, err)
	}

	dm.logger.Info("receipt printed", zap.String("device_id", deviceID))
	return nil
}

// MonitorHealth starts a goroutine that periodically checks device health and auto-reconnects.
func (dm *DeviceManager) MonitorHealth(ctx context.Context) {
	dm.mu.Lock()
	if dm.healthCancel != nil {
		dm.mu.Unlock()
		dm.logger.Warn("health monitor already running")
		return
	}
	dm.healthCtx, dm.healthCancel = context.WithCancel(ctx)
	dm.mu.Unlock()

	dm.healthWg.Add(1)
	go dm.healthMonitorLoop()

	dm.logger.Info("device health monitor started")
}

// healthMonitorLoop runs the periodic health check and auto-reconnect logic.
func (dm *DeviceManager) healthMonitorLoop() {
	defer dm.healthWg.Done()

	reconnectTimers := make(map[string]*time.Timer)
	reconnectDelays := make(map[string]time.Duration)

	ticker := time.NewTicker(dm.healthInterval)
	defer ticker.Stop()

	for {
		select {
		case <-dm.healthCtx.Done():
			dm.logger.Info("health monitor stopped")
			return
		case <-ticker.C:
		}

		dm.checkDeviceHealth(reconnectTimers, reconnectDelays)
	}
}

// checkDeviceHealth checks all devices and attempts reconnection for disconnected ones.
func (dm *DeviceManager) checkDeviceHealth(reconnectTimers map[string]*time.Timer, reconnectDelays map[string]time.Duration) {
	dm.mu.RLock()
	devices := make([]*Device, 0, len(dm.devices))
	for _, d := range dm.devices {
		devices = append(devices, d)
	}
	dm.mu.RUnlock()

	for _, device := range devices {
		status := device.Driver.GetStatus()

		// Update stored status
		dm.mu.Lock()
		device.Status = status
		dm.mu.Unlock()

		if status.Connected {
			// Reset reconnect delay on successful connection
			delete(reconnectDelays, device.ID)
			if timer, exists := reconnectTimers[device.ID]; exists {
				timer.Stop()
				delete(reconnectTimers, device.ID)
			}
			continue
		}

		// Device is disconnected - schedule reconnect
		if _, scheduled := reconnectTimers[device.ID]; !scheduled {
			delay := dm.getReconnectDelay(device.ID, reconnectDelays)
			dm.logger.Info("scheduling device reconnect",
				zap.String("device_id", device.ID),
				zap.Duration("delay", delay),
			)

			reconnectTimers[device.ID] = time.AfterFunc(delay, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()

				if err := dm.ConnectDevice(ctx, device.ID); err != nil {
					dm.logger.Warn("auto-reconnect failed",
						zap.String("device_id", device.ID),
						zap.Error(err),
					)
				} else {
					dm.logger.Info("auto-reconnect succeeded",
						zap.String("device_id", device.ID),
					)
					delete(reconnectDelays, device.ID)
				}

				delete(reconnectTimers, device.ID)
			})
		}
	}
}

// getReconnectDelay returns the reconnect delay for a device using exponential backoff.
// Starts at 5s, doubles each attempt, capped at 60s.
func (dm *DeviceManager) getReconnectDelay(deviceID string, reconnectDelays map[string]time.Duration) time.Duration {
	delay, exists := reconnectDelays[deviceID]
	if !exists {
		delay = dm.reconnectInterval // 5s initial
	} else {
		delay *= 2 // Exponential backoff
		if delay > 60*time.Second {
			delay = 60 * time.Second // Cap at 60s
		}
	}
	reconnectDelays[deviceID] = delay
	return delay
}

// StopHealthMonitor stops the health monitoring goroutine.
func (dm *DeviceManager) StopHealthMonitor() {
	dm.mu.Lock()
	if dm.healthCancel != nil {
		dm.healthCancel()
		dm.healthCancel = nil
	}
	dm.mu.Unlock()

	done := make(chan struct{})
	go func() {
		dm.healthWg.Wait()
		close(done)
	}()

	select {
	case <-done:
		dm.logger.Info("health monitor stopped")
	case <-time.After(5 * time.Second):
		dm.logger.Warn("health monitor did not stop in time")
	}
}

// saveDeviceConfig persists device configuration to disk.
func (dm *DeviceManager) saveDeviceConfig(device *Device) error {
	if dm.configDir == "" {
		return nil
	}

	if err := os.MkdirAll(dm.configDir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	configPath := filepath.Join(dm.configDir, fmt.Sprintf("%s.json", device.ID))
	data, err := json.MarshalIndent(device.Config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal device config: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write device config: %w", err)
	}

	return nil
}

// generateDeviceID generates a unique device ID from the configuration.
func generateDeviceID(config DeviceConfig) string {
	hash := fmt.Sprintf("%s_%s_%s_%d",
		config.DeviceType,
		config.ConnectionType,
		config.Port,
		time.Now().UnixNano(),
	)
	// Simple hash for ID generation
	return fmt.Sprintf("dev_%x", hash)[:16] + fmt.Sprintf("_%d", time.Now().UnixNano())[:8]
}

func containsSubstring(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
