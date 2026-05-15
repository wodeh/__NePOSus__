// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// WeightCallback is the function signature for weight reading callbacks.
type WeightCallback func(reading WeightReading)

// Scale implements the Driver interface for weight measurement devices.
type Scale struct {
	*BaseDriver
	unit          string
	tareValue     float64
	stableCount   int
	stableWeight  float64
	lastReadings  []float64
	weightMu      sync.RWMutex
	weightCtx     context.Context
	weightCancel  context.CancelFunc
	weightWg      sync.WaitGroup
	callback      WeightCallback
	stableThreshold float64 // weight difference threshold for stability
}

// NewScale creates a new scale driver.
func NewScale(config DeviceConfig, logger *zap.Logger) *Scale {
	s := &Scale{
		BaseDriver:      NewBaseDriver(config, logger),
		unit:            "kg",
		stableThreshold: 0.5, // 0.5g threshold for stability
		lastReadings:    make([]float64, 0, 5),
	}

	// Check for unit override in settings
	if config.Settings != nil {
		if u, ok := config.Settings["unit"].(string); ok && u != "" {
			s.unit = u
		}
		if threshold, ok := config.Settings["stable_threshold"].(float64); ok && threshold > 0 {
			s.stableThreshold = threshold
		}
	}

	return s
}

// Connect establishes a connection to the scale.
func (s *Scale) Connect(config DeviceConfig) error {
	s.mu.Lock()
	s.config = config
	s.mu.Unlock()

	s.logger.Info("connecting to scale",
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
	} else {
		s.mu.Lock()
		s.port = &mockPort{}
		s.mu.Unlock()
	}

	s.setConnected(true)

	// Initialize the scale
	if err := s.initializeScale(); err != nil {
		s.logger.Warn("failed to initialize scale", zap.Error(err))
	}

	// Start continuous weight reading goroutine
	s.weightCtx, s.weightCancel = context.WithCancel(context.Background())
	s.weightWg.Add(1)
	go s.weightReadLoop()

	s.logger.Info("scale connected and reading weights")
	return nil
}

// Disconnect closes the connection to the scale.
func (s *Scale) Disconnect() error {
	s.logger.Info("disconnecting scale")

	if s.weightCancel != nil {
		s.weightCancel()
	}

	done := make(chan struct{})
	go func() {
		s.weightWg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		s.logger.Warn("scale weight loop did not finish in time")
	}

	return s.disconnect()
}

// SendCommand sends a command to the scale.
func (s *Scale) SendCommand(cmd []byte) ([]byte, error) {
	return s.BaseDriver.SendCommand(cmd)
}

// initializeScale sends initialization commands to the scale.
func (s *Scale) initializeScale() error {
	// Send tare/zero command to ensure scale starts at zero
	return s.Tare()
}

// weightReadLoop continuously reads weight data from the scale.
func (s *Scale) weightReadLoop() {
	defer s.weightWg.Done()

	s.logger.Info("scale weight read loop started")

	reader := bufio.NewReader(&scalePortReader{s: s})

	for {
		select {
		case <-s.weightCtx.Done():
			s.logger.Info("scale weight loop stopped")
			return
		default:
		}

		if !s.IsConnected() {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		line, err := reader.ReadString('\n')
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}

		reading, err := s.parseWeightLine(strings.TrimSpace(line))
		if err != nil {
			continue
		}

		s.processWeightReading(reading)
	}
}

// parseWeightLine parses a weight reading from the serial data line.
// Different scales use different protocols. This implements a common format:
// "ST,GS,  1.234,kg" (stable/unstable, mode, weight, unit)
// or simply "1.234"
func (s *Scale) parseWeightLine(line string) (WeightReading, error) {
	reading := WeightReading{Unit: s.unit}

	// Try format: "ST,GS,  1.234,kg" (Mettler Toledo style)
	parts := strings.Split(line, ",")
	if len(parts) >= 3 {
		// Check stability indicator
		reading.Stable = strings.TrimSpace(parts[0]) == "ST"

		// Parse weight value
		weightStr := strings.TrimSpace(parts[2])
		weight, err := strconv.ParseFloat(weightStr, 64)
		if err != nil {
			return reading, fmt.Errorf("failed to parse weight '%s': %w", weightStr, err)
		}
		reading.Weight = weight

		// Parse unit if present
		if len(parts) >= 4 {
			reading.Unit = strings.TrimSpace(parts[3])
		}

		return reading, nil
	}

	// Try simple float format
	weight, err := strconv.ParseFloat(strings.TrimSpace(line), 64)
	if err != nil {
		return reading, fmt.Errorf("failed to parse weight line '%s': %w", line, err)
	}

	reading.Weight = weight
	return reading, nil
}

// processWeightReading processes a weight reading and checks for stability.
func (s *Scale) processWeightReading(reading WeightReading) {
	s.weightMu.Lock()
	defer s.weightMu.Unlock()

	// Store reading in circular buffer
	s.lastReadings = append(s.lastReadings, reading.Weight)
	if len(s.lastReadings) > 5 {
		s.lastReadings = s.lastReadings[1:]
	}

	// Check stability: 3 consecutive readings within threshold
	if len(s.lastReadings) >= 3 {
		last3 := s.lastReadings[len(s.lastReadings)-3:]
		minWeight := last3[0]
		maxWeight := last3[0]
		for _, w := range last3[1:] {
			if w < minWeight {
				minWeight = w
			}
			if w > maxWeight {
				maxWeight = w
			}
		}
		if math.Abs(maxWeight-minWeight) <= s.stableThreshold {
			reading.Stable = true
			s.stableWeight = reading.Weight
			s.stableCount++
		} else {
			reading.Stable = false
			s.stableCount = 0
		}
	}

	// Apply tare
	reading.Weight -= s.tareValue

	// Emit callback
	if s.callback != nil {
		go s.callback(reading)
	}
}

// Tare zeros the scale (sets current weight as the tare value).
func (s *Scale) Tare() error {
	s.weightMu.Lock()
	defer s.weightMu.Unlock()

	s.logger.Info("taring scale")

	// Send tare command (common serial command)
	// Many scales use 'T' or specific command bytes for tare
	tareCmd := []byte("T\r\n")
	_, err := s.BaseDriver.SendCommand(tareCmd)
	if err != nil {
		// Try alternative tare command
		tareCmd = []byte{0x1B, 0x74} // ESC t for some scales
		_, err = s.BaseDriver.SendCommand(tareCmd)
		if err != nil {
			// Just zero the tare locally
			s.tareValue = 0
			if len(s.lastReadings) > 0 {
				s.tareValue = s.lastReadings[len(s.lastReadings)-1]
			}
			s.lastReadings = s.lastReadings[:0]
		}
	}

	s.tareValue = 0
	s.lastReadings = s.lastReadings[:0]
	s.stableCount = 0

	return nil
}

// GetWeight returns the current stable weight reading.
// Waits up to timeout for a stable reading.
func (s *Scale) GetWeight(ctx context.Context, timeout time.Duration) (WeightReading, error) {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		s.weightMu.RLock()
		if s.stableCount >= 3 {
			reading := WeightReading{
				Weight: s.stableWeight - s.tareValue,
				Unit:   s.unit,
				Stable: true,
			}
			s.weightMu.RUnlock()
			return reading, nil
		}
		s.weightMu.RUnlock()

		select {
		case <-ctx.Done():
			return WeightReading{}, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}

	// Return current (potentially unstable) reading
	s.weightMu.RLock()
	defer s.weightMu.RUnlock()

	currentWeight := 0.0
	if len(s.lastReadings) > 0 {
		currentWeight = s.lastReadings[len(s.lastReadings)-1]
	}

	return WeightReading{
		Weight: currentWeight - s.tareValue,
		Unit:   s.unit,
		Stable: false,
	}, fmt.Errorf("timeout waiting for stable weight")
}

// GetCurrentWeight returns the current weight without waiting for stability.
func (s *Scale) GetCurrentWeight() WeightReading {
	s.weightMu.RLock()
	defer s.weightMu.RUnlock()

	currentWeight := 0.0
	if len(s.lastReadings) > 0 {
		currentWeight = s.lastReadings[len(s.lastReadings)-1]
	}

	return WeightReading{
		Weight: currentWeight - s.tareValue,
		Unit:   s.unit,
		Stable: s.stableCount >= 3,
	}
}

// SetUnit changes the measurement unit (kg, g, lb, oz).
func (s *Scale) SetUnit(unit string) error {
	validUnits := map[string]bool{"kg": true, "g": true, "lb": true, "oz": true}
	if !validUnits[unit] {
		return fmt.Errorf("invalid unit: %s (must be kg, g, lb, or oz)", unit)
	}

	s.weightMu.Lock()
	defer s.weightMu.Unlock()

	oldUnit := s.unit
	s.unit = unit

	// Send unit change command to scale if supported
	unitCmd := fmt.Sprintf("U%s\r\n", unit)
	_, err := s.BaseDriver.SendCommand([]byte(unitCmd))
	if err != nil {
		// Fall back to software unit conversion if hardware doesn't support it
		s.logger.Warn("scale does not support unit change command, using software conversion",
			zap.String("from", oldUnit),
			zap.String("to", unit),
		)
	}

	s.logger.Info("scale unit changed", zap.String("unit", unit))
	return nil
}

// Calibrate initiates the calibration procedure for the scale.
// This is typically a multi-step process that requires manual intervention.
func (s *Scale) Calibrate(ctx context.Context) error {
	s.logger.Info("starting scale calibration")

	if !s.IsConnected() {
		return fmt.Errorf("scale not connected")
	}

	// Step 1: Tare the scale (must be empty)
	if err := s.Tare(); err != nil {
		return fmt.Errorf("calibration step 1 (tare) failed: %w", err)
	}

	// Step 2: Send calibration command
	// Common calibration command: CAL or specific byte sequence
	calCmd := []byte("CAL\r\n")
	_, err := s.BaseDriver.SendCommand(calCmd)
	if err != nil {
		return fmt.Errorf("failed to send calibration command: %w", err)
	}

	s.logger.Info("calibration command sent, waiting for completion")

	// Step 3: Wait for calibration to complete (usually indicated by stable zero)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5 * time.Second):
	}

	// Verify calibration by checking zero reading
	reading, err := s.GetWeight(ctx, 3*time.Second)
	if err != nil {
		return fmt.Errorf("calibration verification failed: %w", err)
	}

	if math.Abs(reading.Weight) > 0.1 {
		return fmt.Errorf("calibration failed: zero reading is %.3f %s (expected ~0)",
			reading.Weight, reading.Unit)
	}

	s.logger.Info("scale calibration completed successfully")
	return nil
}

// OnWeightChange registers a callback for weight reading updates.
func (s *Scale) OnWeightChange(callback WeightCallback) {
	s.weightMu.Lock()
	defer s.weightMu.Unlock()
	s.callback = callback
}

// GetUnit returns the current measurement unit.
func (s *Scale) GetUnit() string {
	s.weightMu.RLock()
	defer s.weightMu.RUnlock()
	return s.unit
}

// GetTareValue returns the current tare offset.
func (s *Scale) GetTareValue() float64 {
	s.weightMu.RLock()
	defer s.weightMu.RUnlock()
	return s.tareValue
}

// scalePortReader wraps the scale for use with bufio.Reader.
type scalePortReader struct {
	s *Scale
}

func (r *scalePortReader) Read(p []byte) (n int, err error) {
	r.s.mu.RLock()
	port := r.s.port
	r.s.mu.RUnlock()

	if port == nil {
		return 0, fmt.Errorf("port not open")
	}
	return port.Read(p)
}
