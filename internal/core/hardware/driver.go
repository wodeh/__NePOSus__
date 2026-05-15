// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Driver defines the base interface for all hardware device drivers.
type Driver interface {
	Connect(config DeviceConfig) error
	Disconnect() error
	GetStatus() DeviceStatus
	SendCommand(cmd []byte) ([]byte, error)
	GetDeviceType() DeviceType
	GetConnectionType() ConnectionType
}

// BaseDriver provides common functionality shared by all driver implementations.
type BaseDriver struct {
	mu       sync.RWMutex
	config   DeviceConfig
	status   DeviceStatus
	logger   *zap.Logger
	port     SerialPort
	connected bool
}

// SerialPort abstracts the underlying serial port for testing purposes.
type SerialPort interface {
	Read(p []byte) (n int, err error)
	Write(p []byte) (n int, err error)
	Close() error
}

// NewBaseDriver creates a new BaseDriver with the given configuration and logger.
func NewBaseDriver(config DeviceConfig, logger *zap.Logger) *BaseDriver {
	return &BaseDriver{
		config: config,
		logger: logger.With(
			zap.String("device_type", string(config.DeviceType)),
			zap.String("connection", string(config.ConnectionType)),
			zap.String("port", config.Port),
		),
		status: DeviceStatus{
			Connected: false,
		},
	}
}

// GetStatus returns the current device status in a thread-safe manner.
func (bd *BaseDriver) GetStatus() DeviceStatus {
	bd.mu.RLock()
	defer bd.mu.RUnlock()
	return DeviceStatus{
		Connected:     bd.status.Connected,
		LastConnected: copyTimePtr(bd.status.LastConnected),
		LastError:     copyStrPtr(bd.status.LastError),
		BatteryLevel:  copyIntPtr(bd.status.BatteryLevel),
		PaperLevel:    copyStrPtr(bd.status.PaperLevel),
	}
}

// updateStatus updates the device status in a thread-safe manner.
func (bd *BaseDriver) updateStatus(fn func(*DeviceStatus)) {
	bd.mu.Lock()
	defer bd.mu.Unlock()
	fn(&bd.status)
}

// setConnected sets the connected state and records the timestamp.
func (bd *BaseDriver) setConnected(connected bool) {
	bd.mu.Lock()
	defer bd.mu.Unlock()
	bd.connected = connected
	bd.status.Connected = connected
	if connected {
		now := time.Now()
		bd.status.LastConnected = &now
	}
}

// recordError records an error in the device status.
func (bd *BaseDriver) recordError(err string) {
	bd.mu.Lock()
	defer bd.mu.Unlock()
	bd.status.LastError = &err
	bd.status.Connected = false
	bd.connected = false
}

// GetDeviceType returns the device type from the configuration.
func (bd *BaseDriver) GetDeviceType() DeviceType {
	return bd.config.DeviceType
}

// GetConnectionType returns the connection type from the configuration.
func (bd *BaseDriver) GetConnectionType() ConnectionType {
	return bd.config.ConnectionType
}

// GetConfig returns a copy of the device configuration.
func (bd *BaseDriver) GetConfig() DeviceConfig {
	bd.mu.RLock()
	defer bd.mu.RUnlock()
	return bd.config
}

// IsConnected returns true if the device is currently connected.
func (bd *BaseDriver) IsConnected() bool {
	bd.mu.RLock()
	defer bd.mu.RUnlock()
	return bd.connected
}

// SendCommand is the base implementation that writes a command to the serial port.
// Concrete drivers should override this to add protocol-specific behavior.
func (bd *BaseDriver) SendCommand(cmd []byte) ([]byte, error) {
	bd.mu.Lock()
	defer bd.mu.Unlock()

	if !bd.connected || bd.port == nil {
		return nil, fmt.Errorf("device not connected: %s", bd.config.Name)
	}

	if len(cmd) == 0 {
		return nil, fmt.Errorf("empty command")
	}

	bd.logger.Debug("sending command", zap.Int("bytes", len(cmd)))

	n, err := bd.port.Write(cmd)
	if err != nil {
		bd.status.LastError = &[]string{err.Error()}[0]
		return nil, fmt.Errorf("failed to write command: %w", err)
	}

	bd.logger.Debug("command written", zap.Int("bytes_written", n))

	// Read response with timeout
	// Some devices don't respond, so an empty response is acceptable
	response := make([]byte, 1024)
	bd.mu.Unlock()
	// Small delay to allow device to process
	time.Sleep(50 * time.Millisecond)
	bd.mu.Lock()

	if bd.port == nil {
		return []byte{}, nil
	}

	// Use non-blocking read pattern
	// Try to read but don't wait forever
	n, err = bd.port.Read(response)
	if err != nil {
		// No response is OK for many commands
		return []byte{}, nil
	}

	return response[:n], nil
}

// disconnect closes the serial port and updates the status.
func (bd *BaseDriver) disconnect() error {
	bd.mu.Lock()
	defer bd.mu.Unlock()

	bd.connected = false
	bd.status.Connected = false

	if bd.port != nil {
		err := bd.port.Close()
		bd.port = nil
		if err != nil {
			return fmt.Errorf("failed to close port: %w", err)
		}
	}

	bd.logger.Info("device disconnected")
	return nil
}

// Helper functions for pointer copying

func copyTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func copyStrPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func copyIntPtr(i *int) *int {
	if i == nil {
		return nil
	}
	v := *i
	return &v
}
