// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// BarcodeCallback is the function signature for barcode scan callbacks.
type BarcodeCallback func(data BarcodeData)

// SerialPortReader abstracts the serial port for the scanner.
type SerialPortReader interface {
	Read(p []byte) (n int, err error)
	Write(p []byte) (n int, err error)
	Close() error
}

// BarcodeScanner implements the Driver interface for barcode scanning devices.
type BarcodeScanner struct {
	*BaseDriver
	callback       BarcodeCallback
	readBuf        bytes.Buffer
	terminator     byte
	scanMu         sync.Mutex
	scanCtx        context.Context
	scanCancel     context.CancelFunc
	scanWg         sync.WaitGroup
}

// NewBarcodeScanner creates a new barcode scanner driver.
func NewBarcodeScanner(config DeviceConfig, logger *zap.Logger) *BarcodeScanner {
	return &BarcodeScanner{
		BaseDriver: NewBaseDriver(config, logger),
		terminator: '\n', // Default terminator
	}
}

// Connect establishes a connection to the barcode scanner.
func (s *BarcodeScanner) Connect(config DeviceConfig) error {
	s.mu.Lock()
	s.config = config
	s.mu.Unlock()

	s.logger.Info("connecting to barcode scanner",
		zap.String("port", config.Port),
		zap.Int("baud_rate", config.BaudRate),
	)

	if config.ConnectionType == ConnectionSerial {
		port, err := openSerialPort(config)
		if err != nil {
			s.recordError(err.Error())
			return fmt.Errorf("failed to open serial port %s: %w", config.Port, err)
		}
		s.mu.Lock()
		s.port = port
		s.mu.Unlock()
	} else if config.ConnectionType == ConnectionUSB {
		s.mu.Lock()
		s.port = &mockPort{}
		s.mu.Unlock()
	} else {
		s.mu.Lock()
		s.port = &mockPort{}
		s.mu.Unlock()
	}

	s.setConnected(true)

	// Start the continuous read goroutine
	s.scanCtx, s.scanCancel = context.WithCancel(context.Background())
	s.scanWg.Add(1)
	go s.readLoop()

	s.logger.Info("barcode scanner connected and reading")
	return nil
}

// Disconnect closes the connection to the scanner.
func (s *BarcodeScanner) Disconnect() error {
	s.logger.Info("disconnecting barcode scanner")

	// Cancel the read loop
	if s.scanCancel != nil {
		s.scanCancel()
	}

	// Wait for the read loop to finish
	done := make(chan struct{})
	go func() {
		s.scanWg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Goroutine finished cleanly
	case <-time.After(2 * time.Second):
		s.logger.Warn("scanner read loop did not finish in time")
	}

	return s.disconnect()
}

// SendCommand sends a command to the scanner.
// For scanners, commands are typically configuration barcodes or serial commands.
func (s *BarcodeScanner) SendCommand(cmd []byte) ([]byte, error) {
	return s.BaseDriver.SendCommand(cmd)
}

// OnBarcode registers a callback function to be called when a barcode is scanned.
func (s *BarcodeScanner) OnBarcode(callback BarcodeCallback) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	s.callback = callback
}

// SetTerminator sets the byte that terminates a barcode scan.
func (s *BarcodeScanner) SetTerminator(t byte) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	s.terminator = t
}

// readLoop continuously reads from the serial port and emits decoded barcodes.
func (s *BarcodeScanner) readLoop() {
	defer s.scanWg.Done()

	s.logger.Info("scanner read loop started")

	buf := make([]byte, 256)

	for {
		select {
		case <-s.scanCtx.Done():
			s.logger.Info("scanner read loop stopped")
			return
		default:
		}

		s.mu.RLock()
		port := s.port
		s.mu.RUnlock()

		if port == nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		n, err := port.Read(buf)
		if err != nil {
			s.logger.Warn("scanner read error", zap.Error(err))
			s.recordError(err.Error())
			time.Sleep(500 * time.Millisecond)
			continue
		}

		if n > 0 {
			s.processScanData(buf[:n])
		} else {
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// processScanData processes raw scan bytes, buffering until terminator is found.
func (s *BarcodeScanner) processScanData(data []byte) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()

	for _, b := range data {
		if b == s.terminator || b == '\r' {
			// Barcode complete
			barcode := s.readBuf.String()
			s.readBuf.Reset()

			if barcode != "" {
				s.emitBarcode(barcode)
			}
		} else {
			s.readBuf.WriteByte(b)
		}
	}
}

// emitBarcode decodes and emits a barcode via the callback.
func (s *BarcodeScanner) emitBarcode(data string) {
	barcode := BarcodeData{
		Data: data,
		Type: s.detectBarcodeType(data),
	}

	s.logger.Info("barcode scanned", zap.String("data", data), zap.String("type", barcode.Type))

	if s.callback != nil {
		go s.callback(barcode)
	}
}

// detectBarcodeType attempts to detect the barcode symbology from the data.
func (s *BarcodeScanner) detectBarcodeType(data string) string {
	length := len(data)

	// Check for digits only
	allDigits := true
	for _, c := range data {
		if c < '0' || c > '9' {
			allDigits = false
			break
		}
	}

	if allDigits {
		switch length {
		case 8:
			return "EAN8"
		case 12:
			return "UPC"
		case 13:
			return "EAN13"
		default:
			return "CODE128"
		}
	}

	// Check for alphanumeric (likely CODE128 or CODE39)
	hasSpecial := false
	for _, c := range data {
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) {
			hasSpecial = true
			break
		}
	}

	if hasSpecial {
		return "CODE128"
	}

	return "CODE39"
}

// SimulatedScan injects a barcode scan for testing purposes.
func (s *BarcodeScanner) SimulatedScan(data string) {
	s.emitBarcode(data)
}
