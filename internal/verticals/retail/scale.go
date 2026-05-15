package retail

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ScaleRepository abstracts persistence for weight entries and scale configuration.
type ScaleRepository interface {
	GetScaleConfig(ctx context.Context, scaleID string) (*ScaleConfig, error)
	UpdateScaleConfig(ctx context.Context, config *ScaleConfig) error
	CreateWeightEntry(ctx context.Context, entry *WeightEntry) error
	GetWeightEntries(ctx context.Context, filter WeightEntryFilter) ([]WeightEntry, int, error)
	GetWeightEntryByID(ctx context.Context, id string) (*WeightEntry, error)
}

// ScaleReader abstracts the hardware interface to a physical scale.
type ScaleReader interface {
	ReadWeight(ctx context.Context, scaleID string) (float64, []float64, error)
	IsConnected(ctx context.Context, scaleID string) (bool, error)
}

// scaleService implements weight-based pricing with tare support.
type scaleService struct {
	repo       ScaleRepository
	reader     ScaleReader
	logger     *zap.Logger
}

// newScaleService creates a new scale service.
func newScaleService(repo ScaleRepository, reader ScaleReader, logger *zap.Logger) *scaleService {
	return &scaleService{
		repo:   repo,
		reader: reader,
		logger: logger,
	}
}

// Conversion factors to grams.
var weightToGrams = map[WeightUnit]float64{
	WeightUnitGram:     1.0,
	WeightUnitKilogram: 1000.0,
	WeightUnitOunce:    28.3495,
	WeightUnitPound:    453.592,
}

// GetWeightReading reads the current weight from a connected scale.
func (s *scaleService) GetWeightReading(ctx context.Context, scaleID string) (*WeightEntry, error) {
	config, err := s.repo.GetScaleConfig(ctx, scaleID)
	if err != nil {
		return nil, fmt.Errorf("get scale config: %w", err)
	}
	if config == nil {
		return nil, fmt.Errorf("scale %s not found", scaleID)
	}
	if !config.IsActive {
		return nil, fmt.Errorf("scale %s is not active", scaleID)
	}
	if config.IsOverdueForCalibration() {
		s.logger.Warn("scale is overdue for calibration", zap.String("scale_id", scaleID))
	}

	grossWeight, readings, err := s.reader.ReadWeight(ctx, scaleID)
	if err != nil {
		return nil, fmt.Errorf("read weight from scale %s: %w", scaleID, err)
	}

	entry := &WeightEntry{
		ID:         uuid.New().String(),
		ScaleID:    scaleID,
		TerminalID: config.TerminalID,
		GrossWeight: grossWeight,
		TareWeight: config.TarePreset,
		Unit:       config.Unit,
		UnitPrice:  0, // Caller must set product-specific price
		Currency:   "USD",
		IsManual:   false,
		Readings:   readings,
		PropertyID: config.PropertyID,
		OutletID:   config.OutletID,
		CreatedAt:  time.Now(),
	}

	entry.CalculatePrice()

	s.logger.Debug("weight reading captured",
		zap.String("scale_id", scaleID),
		zap.Float64("gross", grossWeight),
		zap.Float64("tare", config.TarePreset),
		zap.Float64("net", entry.NetWeight),
	)

	return entry, nil
}

// RecordWeightEntry saves a weight entry with full price calculation.
func (s *scaleService) RecordWeightEntry(ctx context.Context, entry *WeightEntry) (*WeightEntry, error) {
	if entry.ScaleID == "" {
		return nil, fmt.Errorf("scale_id is required")
	}
	if entry.UnitPrice < 0 {
		return nil, fmt.Errorf("unit_price cannot be negative")
	}
	if entry.Unit == "" {
		entry.Unit = WeightUnitGram
	}

	entry.ID = uuid.New().String()
	entry.CalculatePrice()
	entry.CreatedAt = time.Now()

	if entry.Currency == "" {
		entry.Currency = "USD"
	}

	// Round total price to 2 decimal places.
	entry.TotalPrice = math.Round(entry.TotalPrice*100) / 100

	if err := s.repo.CreateWeightEntry(ctx, entry); err != nil {
		return nil, fmt.Errorf("record weight entry: %w", err)
	}

	s.logger.Info("weight entry recorded",
		zap.String("entry_id", entry.ID),
		zap.String("scale_id", entry.ScaleID),
		zap.Float64("net_weight", entry.NetWeight),
		zap.Float64("unit_price", entry.UnitPrice),
		zap.Float64("total_price", entry.TotalPrice),
	)

	return entry, nil
}

// GetWeightHistory retrieves weight entries matching the filter.
func (s *scaleService) GetWeightHistory(ctx context.Context, filter WeightEntryFilter) ([]WeightEntry, int, error) {
	entries, count, err := s.repo.GetWeightEntries(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("get weight history: %w", err)
	}
	return entries, count, nil
}

// SetTare configures the tare weight for a scale.
func (s *scaleService) SetTare(ctx context.Context, scaleID string, tareWeight float64) error {
	if tareWeight < 0 {
		return fmt.Errorf("tare weight cannot be negative")
	}

	config, err := s.repo.GetScaleConfig(ctx, scaleID)
	if err != nil {
		return fmt.Errorf("set tare: %w", err)
	}
	if config == nil {
		return fmt.Errorf("scale %s not found", scaleID)
	}

	config.TarePreset = tareWeight
	config.UpdatedAt = time.Now()

	if err := s.repo.UpdateScaleConfig(ctx, config); err != nil {
		return fmt.Errorf("update scale tare: %w", err)
	}

	s.logger.Info("tare weight set", zap.String("scale_id", scaleID), zap.Float64("tare", tareWeight))
	return nil
}

// CalibrateScale records a calibration event.
func (s *scaleService) CalibrateScale(ctx context.Context, scaleID string) error {
	config, err := s.repo.GetScaleConfig(ctx, scaleID)
	if err != nil {
		return fmt.Errorf("calibrate scale: %w", err)
	}
	if config == nil {
		return fmt.Errorf("scale %s not found", scaleID)
	}

	now := time.Now()
	config.LastCalibratedAt = &now
	config.UpdatedAt = now

	if err := s.repo.UpdateScaleConfig(ctx, config); err != nil {
		return fmt.Errorf("record calibration: %w", err)
	}

	s.logger.Info("scale calibrated", zap.String("scale_id", scaleID), zap.Time("calibrated_at", now))
	return nil
}

// GetScaleConfig retrieves scale configuration.
func (s *scaleService) GetScaleConfig(ctx context.Context, scaleID string) (*ScaleConfig, error) {
	config, err := s.repo.GetScaleConfig(ctx, scaleID)
	if err != nil {
		return nil, fmt.Errorf("get scale config: %w", err)
	}
	if config == nil {
		return nil, fmt.Errorf("scale %s not found", scaleID)
	}
	return config, nil
}

// UpdateScaleConfig updates scale settings.
func (s *scaleService) UpdateScaleConfig(ctx context.Context, config *ScaleConfig) (*ScaleConfig, error) {
	if config.ScaleID == "" {
		return nil, fmt.Errorf("scale_id is required")
	}
	if config.MaxCapacity <= 0 {
		return nil, fmt.Errorf("max_capacity must be positive")
	}
	if config.Precision <= 0 {
		return nil, fmt.Errorf("precision must be positive")
	}

	config.UpdatedAt = time.Now()

	if err := s.repo.UpdateScaleConfig(ctx, config); err != nil {
		return nil, fmt.Errorf("update scale config: %w", err)
	}

	s.logger.Info("scale config updated", zap.String("scale_id", config.ScaleID))
	return config, nil
}

// ConvertWeight converts a weight value between units.
func (s *scaleService) ConvertWeight(ctx context.Context, value float64, fromUnit, toUnit WeightUnit) (float64, error) {
	if fromUnit == "" || toUnit == "" {
		return 0, fmt.Errorf("weight units must not be empty")
	}
	if value < 0 {
		return 0, fmt.Errorf("weight value cannot be negative")
	}

	fromFactor, ok := weightToGrams[fromUnit]
	if !ok {
		return 0, fmt.Errorf("unsupported source weight unit: %s", fromUnit)
	}

	toFactor, ok := weightToGrams[toUnit]
	if !ok {
		return 0, fmt.Errorf("unsupported target weight unit: %s", toUnit)
	}

	// Convert to grams then to target unit.
	grams := value * fromFactor
	result := grams / toFactor

	// Round to 4 decimal places for precision.
	result = math.Round(result*10000) / 10000

	return result, nil
}
