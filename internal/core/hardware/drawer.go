// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// DrawerEvent represents a cash drawer event (open or close).
type DrawerEvent string

const (
	DrawerEventOpened DrawerEvent = "opened"
	DrawerEventClosed DrawerEvent = "closed"
	DrawerEventError  DrawerEvent = "error"
)

// DrawerCallback is the function signature for drawer event callbacks.
type DrawerCallback func(event DrawerEvent)

// CashDrawer implements the Driver interface for cash drawer devices.
type CashDrawer struct {
	*BaseDriver
	eventCallback DrawerCallback
	monitorCtx    context.Context
	monitorCancel context.CancelFunc
	monitorWg     sync.WaitGroup
	openState     bool
	stateMu       sync.RWMutex
	kickMethod    string // "printer" or "serial"
}

// NewCashDrawer creates a new cash drawer driver.
func NewCashDrawer(config DeviceConfig, logger *zap.Logger) *CashDrawer {
	d := &CashDrawer{
		BaseDriver: NewBaseDriver(config, logger),
		kickMethod: "printer",
	}

	// Determine kick method from config settings
	if config.Settings != nil {
		if method, ok := config.Settings["kick_method"].(string); ok {
			d.kickMethod = method
		}
	}

	// Default to serial kick if port is a serial port
	if config.ConnectionType == ConnectionSerial && config.Port != "" {
		d.kickMethod = "serial"
	}

	return d
}

// Connect establishes a connection to the cash drawer.
func (d *CashDrawer) Connect(config DeviceConfig) error {
	d.mu.Lock()
	d.config = config
	d.mu.Unlock()

	d.logger.Info("connecting to cash drawer",
		zap.String("port", config.Port),
		zap.String("kick_method", d.kickMethod),
	)

	if config.ConnectionType == ConnectionSerial {
		port, err := openSerialPort(config)
		if err != nil {
			d.recordError(err.Error())
			return fmt.Errorf("failed to open serial port %s: %w", config.Port, err)
		}
		d.mu.Lock()
		d.port = port
		d.mu.Unlock()
	} else {
		d.mu.Lock()
		d.port = &mockPort{}
		d.mu.Unlock()
	}

	d.setConnected(true)
	d.openState = false

	// Start drawer state monitoring if sensor is available
	if d.hasSensor() {
		d.monitorCtx, d.monitorCancel = context.WithCancel(context.Background())
		d.monitorWg.Add(1)
		go d.stateMonitorLoop()
	}

	d.logger.Info("cash drawer connected")
	return nil
}

// Disconnect closes the connection to the cash drawer.
func (d *CashDrawer) Disconnect() error {
	d.logger.Info("disconnecting cash drawer")

	if d.monitorCancel != nil {
		d.monitorCancel()
	}

	done := make(chan struct{})
	go func() {
		d.monitorWg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		d.logger.Warn("drawer monitor loop did not finish in time")
	}

	return d.disconnect()
}

// SendCommand sends a command to the cash drawer.
func (d *CashDrawer) SendCommand(cmd []byte) ([]byte, error) {
	return d.BaseDriver.SendCommand(cmd)
}

// OpenDrawer sends a command to open the cash drawer.
func (d *CashDrawer) Open() error {
	if !d.IsConnected() {
		return fmt.Errorf("cash drawer not connected")
	}

	d.logger.Info("opening cash drawer", zap.String("method", d.kickMethod))

	var cmd []byte

	switch d.kickMethod {
	case "printer":
		// ESC/POS drawer kick command: ESC p pin onTime offTime
		// pin=0 (pin 2), onTime=100ms (0x64), offTime=100ms (0x64)
		cmd = []byte{0x1B, 0x70, 0x00, 0x64, 0x64}
	case "serial":
		// Direct serial command to trigger solenoid
		// Many drawer controllers use DTR/RTS signals
		cmd = []byte{0xFF, 0x01, 0x00}
	default:
		cmd = []byte{0x1B, 0x70, 0x00, 0x64, 0x64}
	}

	_, err := d.SendCommand(cmd)
	if err != nil {
		d.stateMu.Lock()
		d.openState = false
		d.stateMu.Unlock()
		d.emitEvent(DrawerEventError)
		return fmt.Errorf("failed to open drawer: %w", err)
	}

	d.stateMu.Lock()
	d.openState = true
	d.stateMu.Unlock()

	d.logger.Info("cash drawer opened successfully")
	d.emitEvent(DrawerEventOpened)

	return nil
}

// GetOpenState returns true if the drawer is currently open.
// This requires a drawer sensor to be connected.
func (d *CashDrawer) GetOpenState() (bool, error) {
	d.stateMu.RLock()
	defer d.stateMu.RUnlock()

	if !d.hasSensor() {
		// Without a sensor, return the last known state
		return d.openState, nil
	}

	// Query the drawer sensor via serial port
	sensorState, err := d.querySensor()
	if err != nil {
		return d.openState, err
	}

	return sensorState, nil
}

// OnDrawerEvent registers a callback for drawer open/close events.
func (d *CashDrawer) OnDrawerEvent(callback DrawerCallback) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	d.eventCallback = callback
}

// hasSensor returns true if the drawer configuration indicates a sensor is available.
func (d *CashDrawer) hasSensor() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.config.Settings == nil {
		return false
	}

	hasSensor, ok := d.config.Settings["has_sensor"].(bool)
	return ok && hasSensor
}

// querySensor reads the drawer open/close sensor state.
func (d *CashDrawer) querySensor() (bool, error) {
	// Send a sensor query command
	// Common protocol: send a query byte and read the response
	queryCmd := []byte{0x1B, 0x76} // ESC v for some drawer controllers

	resp, err := d.SendCommand(queryCmd)
	if err != nil {
		return false, fmt.Errorf("failed to query drawer sensor: %w", err)
	}

	if len(resp) == 0 {
		return false, fmt.Errorf("no response from drawer sensor")
	}

	// Interpret response: bit 0 typically indicates drawer state
	// 0 = closed, 1 = open (varies by hardware)
	isOpen := (resp[0] & 0x01) != 0
	return isOpen, nil
}

// stateMonitorLoop periodically checks the drawer state and emits events on change.
func (d *CashDrawer) stateMonitorLoop() {
	defer d.monitorWg.Done()

	d.logger.Info("drawer state monitor started")

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var lastState bool

	for {
		select {
		case <-d.monitorCtx.Done():
			d.logger.Info("drawer state monitor stopped")
			return
		case <-ticker.C:
		}

		currentState, err := d.querySensor()
		if err != nil {
			continue
		}

		d.stateMu.Lock()
		d.openState = currentState
		d.stateMu.Unlock()

		if currentState != lastState {
			if currentState {
				d.emitEvent(DrawerEventOpened)
			} else {
				d.emitEvent(DrawerEventClosed)
			}
			lastState = currentState
		}
	}
}

// emitEvent calls the registered event callback if one exists.
func (d *CashDrawer) emitEvent(event DrawerEvent) {
	d.stateMu.RLock()
	callback := d.eventCallback
	d.stateMu.RUnlock()

	if callback != nil {
		go callback(event)
	}
}
