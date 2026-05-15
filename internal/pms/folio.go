package pms

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// FolioService encapsulates all folio-related business logic, including
// charge posting with idempotency, balance retrieval, and reconciliation.
type FolioService struct {
	adapter Adapter
	logger  *zap.Logger
	queue   SyncQueue
}

// SyncQueue abstracts the offline queue for charges that fail to post immediately.
type SyncQueue interface {
	EnqueueCharge(ctx context.Context, charge *FolioCharge) error
	GetPendingCharges(ctx context.Context, limit int) ([]FolioCharge, error)
	MarkChargeProcessed(ctx context.Context, chargeID string, pmsRef string) error
	MarkChargeFailed(ctx context.Context, chargeID string, errMsg string) error
}

// NewFolioService creates a new FolioService.
func NewFolioService(adapter Adapter, queue SyncQueue, logger *zap.Logger) *FolioService {
	return &FolioService{
		adapter: adapter,
		logger:  logger,
		queue:   queue,
	}
}

// GetActiveFolios returns all currently open folios for a property.
func (s *FolioService) GetActiveFolios(ctx context.Context, propertyID string) ([]Folio, error) {
	filter := FolioFilter{
		Status:     []FolioStatus{FolioStatusActive, FolioStatusCheckedIn},
		PropertyID: propertyID,
		Limit:      500,
	}

	folios, total, err := s.adapter.GetFolios(ctx, filter)
	if err != nil {
		s.logger.Error("failed to get active folios", zap.Error(err), zap.String("property_id", propertyID))
		return nil, fmt.Errorf("get active folios: %w", err)
	}

	s.logger.Info("active folios retrieved", zap.Int("total", total), zap.String("property_id", propertyID))
	return folios, nil
}

// GetFoliosByRoom returns the active folio(s) associated with a room number.
func (s *FolioService) GetFoliosByRoom(ctx context.Context, roomNumber string) ([]Folio, error) {
	filter := FolioFilter{
		Status:     []FolioStatus{FolioStatusActive, FolioStatusCheckedIn},
		RoomNumber: roomNumber,
		Limit:      10,
	}

	folios, _, err := s.adapter.GetFolios(ctx, filter)
	if err != nil {
		s.logger.Error("failed to get folios by room", zap.Error(err), zap.String("room_number", roomNumber))
		return nil, fmt.Errorf("get folios by room %s: %w", roomNumber, err)
	}

	return folios, nil
}

// GetFolioBalance returns the current balance of a folio.
func (s *FolioService) GetFolioBalance(ctx context.Context, folioID string) (float64, string, error) {
	folio, err := s.adapter.GetFolio(ctx, folioID)
	if err != nil {
		s.logger.Error("failed to get folio balance", zap.Error(err), zap.String("folio_id", folioID))
		return 0, "", fmt.Errorf("get folio balance: %w", err)
	}

	return folio.Balance, folio.Currency, nil
}

// PostCharge posts a charge to a folio with full idempotency guarantee.
// If the PMS is unreachable, the charge is queued for later retry.
func (s *FolioService) PostCharge(ctx context.Context, req ChargeRequest) (*FolioCharge, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid charge request: %w", err)
	}

	if req.IdempotencyKey == "" {
		req.IdempotencyKey = uuid.New().String()
	}

	s.logger.Info("posting charge to folio",
		zap.String("folio_id", req.FolioID),
		zap.Float64("amount", req.Amount),
		zap.String("idempotency_key", req.IdempotencyKey),
	)

	charge, err := s.adapter.PostChargeToFolio(ctx, req)
	if err != nil {
		// If the PMS is down or the circuit breaker is open, queue for later.
		if err == ErrPMSUnavailable || err == ErrCircuitOpen {
			s.logger.Warn("PMS unavailable, queuing charge offline",
				zap.String("folio_id", req.FolioID),
				zap.String("idempotency_key", req.IdempotencyKey),
			)
			charge.Status = ChargeStatusQueued
			charge.ErrorMessage = err.Error()
			if queueErr := s.queue.EnqueueCharge(ctx, charge); queueErr != nil {
				s.logger.Error("failed to enqueue charge", zap.Error(queueErr))
				return charge, fmt.Errorf("post charge failed and queue failed: %w", queueErr)
			}
			return charge, fmt.Errorf("charge queued for retry: %w", err)
		}

		// Duplicate charges are not errors — return the existing charge.
		if err == ErrDuplicateCharge {
			s.logger.Info("duplicate charge detected, returning existing",
				zap.String("idempotency_key", req.IdempotencyKey),
			)
			charge.Status = ChargeStatusPosted
			return charge, nil
		}

		s.logger.Error("charge post failed",
			zap.Error(err),
			zap.String("folio_id", req.FolioID),
		)
		return charge, fmt.Errorf("post charge: %w", err)
	}

	s.logger.Info("charge posted successfully",
		zap.String("charge_id", charge.ID),
		zap.String("pms_reference", charge.PMSReference),
		zap.Float64("total", charge.Total),
	)
	return charge, nil
}

// ReconcileFolios performs a balance reconciliation between local charges and PMS folios.
// It returns any folios where the local total differs from the PMS balance.
func (s *FolioService) ReconcileFolios(ctx context.Context, propertyID string) (*ReconcileResult, error) {
	folios, err := s.GetActiveFolios(ctx, propertyID)
	if err != nil {
		return nil, fmt.Errorf("reconcile folios: %w", err)
	}

	result := &ReconcileResult{
		CheckedAt:    time.Now(),
		PropertyID:   propertyID,
		TotalFolios:  len(folios),
	}

	for _, folio := range folios {
		pmsFolio, err := s.adapter.GetFolio(ctx, folio.ID)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("folio %s: %v", folio.ID, err))
			result.Mismatched++
			continue
		}

		if folio.Balance != pmsFolio.Balance {
			diff := pmsFolio.Balance - folio.Balance
			result.Discrepancies = append(result.Discrepancies, FolioDiscrepancy{
				FolioID:       folio.ID,
				LocalBalance:  folio.Balance,
				PMSBalance:    pmsFolio.Balance,
				Difference:    diff,
			})
			result.Mismatched++
			s.logger.Warn("folio balance mismatch",
				zap.String("folio_id", folio.ID),
				zap.Float64("local", folio.Balance),
				zap.Float64("pms", pmsFolio.Balance),
				zap.Float64("diff", diff),
			)
		}
	}

	result.Matched = result.TotalFolios - result.Mismatched
	s.logger.Info("folio reconciliation complete",
		zap.Int("total", result.TotalFolios),
		zap.Int("matched", result.Matched),
		zap.Int("mismatched", result.Mismatched),
	)

	return result, nil
}

// ProcessQueuedCharges retries all pending charges in the sync queue.
func (s *FolioService) ProcessQueuedCharges(ctx context.Context, batchSize int) (int, int, error) {
	charges, err := s.queue.GetPendingCharges(ctx, batchSize)
	if err != nil {
		return 0, 0, fmt.Errorf("get pending charges: %w", err)
	}

	var successCount, failCount int
	for _, charge := range charges {
		req := ChargeRequest{
			FolioID:        charge.FolioID,
			Description:    charge.Description,
			Amount:         charge.Amount,
			Quantity:       charge.Quantity,
			Category:       charge.Category,
			RevenueCode:    charge.RevenueCode,
			OutletID:       charge.OutletID,
			IdempotencyKey: charge.IdempotencyKey,
		}

		posted, err := s.adapter.PostChargeToFolio(ctx, req)
		if err != nil {
			s.logger.Warn("queued charge retry failed",
				zap.String("charge_id", charge.ID),
				zap.Error(err),
			)
			if markErr := s.queue.MarkChargeFailed(ctx, charge.ID, err.Error()); markErr != nil {
				s.logger.Error("failed to mark charge failed", zap.Error(markErr))
			}
			failCount++
			continue
		}

		if markErr := s.queue.MarkChargeProcessed(ctx, charge.ID, posted.PMSReference); markErr != nil {
			s.logger.Error("failed to mark charge processed", zap.Error(markErr))
		}
		successCount++
	}

	s.logger.Info("queued charges processed",
		zap.Int("success", successCount),
		zap.Int("failed", failCount),
		zap.Int("total", len(charges)),
	)
	return successCount, failCount, nil
}

// ReconcileResult holds the output of a folio reconciliation run.
type ReconcileResult struct {
	CheckedAt     time.Time           `json:"checked_at"`
	PropertyID    string              `json:"property_id"`
	TotalFolios   int                 `json:"total_folios"`
	Matched       int                 `json:"matched"`
	Mismatched    int                 `json:"mismatched"`
	Discrepancies []FolioDiscrepancy  `json:"discrepancies,omitempty"`
	Errors        []string            `json:"errors,omitempty"`
}

// FolioDiscrepancy records a single folio balance mismatch.
type FolioDiscrepancy struct {
	FolioID      string  `json:"folio_id"`
	LocalBalance float64 `json:"local_balance"`
	PMSBalance   float64 `json:"pms_balance"`
	Difference   float64 `json:"difference"`
}
