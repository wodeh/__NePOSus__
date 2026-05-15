// internal/core/employee/shift_reconcile.go
package employee

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// DefaultDiscrepancyThreshold is the default threshold (in cents) for triggering a discrepancy alert.
const DefaultDiscrepancyThreshold = 500 // $5.00

// ShiftReconciler performs end-of-shift reconciliation.
type ShiftReconciler struct {
	repo      Repository
	logger    *zap.Logger
	threshold int64 // cents, the alert threshold
}

// NewShiftReconciler creates a new shift reconciler.
func NewShiftReconciler(repo Repository, logger *zap.Logger, threshold int64) *ShiftReconciler {
	if threshold <= 0 {
		threshold = DefaultDiscrepancyThreshold
	}
	return &ShiftReconciler{
		repo:      repo,
		logger:    logger,
		threshold: threshold,
	}
}

// Reconcile calculates the expected cash, compares with actual, and generates a report.
func (r *ShiftReconciler) Reconcile(ctx context.Context, shiftID string, actualCash int64) (*ReconciliationReport, error) {
	if shiftID == "" {
		return nil, fmt.Errorf("shift_id is required")
	}

	shift, err := r.repo.GetShift(ctx, shiftID)
	if err != nil {
		r.logger.Error("Reconcile fetch shift failed", zap.Error(err))
		return nil, fmt.Errorf("shift not found: %w", err)
	}

	if shift.Status != ShiftStatusOpen {
		return nil, fmt.Errorf("shift is not open: %s", shift.Status)
	}

	// Load all cash movements
	movements, err := r.repo.ListCashMovements(ctx, shiftID)
	if err != nil {
		r.logger.Error("Reconcile fetch movements failed", zap.Error(err))
		return nil, fmt.Errorf("fetch movements: %w", err)
	}
	shift.Movements = movements

	// Calculate reconciliation values
	startingCash := shift.StartingCash
	netMovements := shift.NetCashMovements()
	expectedCash := shift.ExpectedCashAtClose()
	difference := actualCash - expectedCash

	var diffStatus string
	if difference == 0 {
		diffStatus = "balanced"
	} else if difference > 0 {
		diffStatus = "overage"
	} else {
		diffStatus = "shortage"
	}

	needsAlert := r.NeedsAlert(difference)

	report := &ReconciliationReport{
		ShiftID:          shiftID,
		StartingCash:     startingCash,
		NetMovements:     netMovements,
		ExpectedCash:     expectedCash,
		ActualCash:       actualCash,
		CashDifference:   difference,
		DifferenceStatus: diffStatus,
		MovementCount:    len(movements),
		GeneratedAt:      time.Now().UTC(),
		AlertThreshold:   r.threshold,
		NeedsAlert:       needsAlert,
	}

	r.logger.Info("Shift reconciled",
		zap.String("shift_id", shiftID),
		zap.Int64("expected", expectedCash),
		zap.Int64("actual", actualCash),
		zap.Int64("difference", difference),
		zap.String("status", diffStatus),
		zap.Bool("needs_alert", needsAlert),
	)

	return report, nil
}

// NeedsAlert returns true if the cash difference exceeds the alert threshold.
func (r *ShiftReconciler) NeedsAlert(difference int64) bool {
	if difference < 0 {
		difference = -difference
	}
	return difference > r.threshold
}

// SetThreshold updates the discrepancy alert threshold.
func (r *ShiftReconciler) SetThreshold(threshold int64) {
	if threshold > 0 {
		r.threshold = threshold
		r.logger.Info("Reconciler threshold updated", zap.Int64("threshold_cents", threshold))
	}
}

// GetThreshold returns the current alert threshold in cents.
func (r *ShiftReconciler) GetThreshold() int64 {
	return r.threshold
}

// DiscrepancyType classifies a cash difference.
type DiscrepancyType string

const (
	DiscrepancyNone    DiscrepancyType = "none"
	DiscrepancyMinor   DiscrepancyType = "minor"   // Within 2x threshold
	DiscrepancyMajor   DiscrepancyType = "major"   // 2-5x threshold
	DiscrepancySevere  DiscrepancyType = "severe"  // >5x threshold
)

// ClassifyDiscrepancy categorizes the severity of a cash difference.
func (r *ShiftReconciler) ClassifyDiscrepancy(difference int64) DiscrepancyType {
	if difference < 0 {
		difference = -difference
	}
	if difference == 0 {
		return DiscrepancyNone
	}
	if difference <= r.threshold*2 {
		return DiscrepancyMinor
	}
	if difference <= r.threshold*5 {
		return DiscrepancyMajor
	}
	return DiscrepancySevere
}

// ReconcileAndClose performs full reconciliation and closes the shift in one operation.
func (r *ShiftReconciler) ReconcileAndClose(ctx context.Context, shiftID string, actualCash int64, notes string) (*ReconciliationReport, *Shift, error) {
	report, err := r.Reconcile(ctx, shiftID, actualCash)
	if err != nil {
		return nil, nil, fmt.Errorf("reconcile: %w", err)
	}
	report.Notes = notes

	shift, err := r.repo.GetShift(ctx, shiftID)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch shift for close: %w", err)
	}

	if shift.Status != ShiftStatusOpen {
		return nil, nil, fmt.Errorf("shift is not open: %s", shift.Status)
	}

	movements, err := r.repo.ListCashMovements(ctx, shiftID)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch movements: %w", err)
	}
	shift.Movements = movements

	now := time.Now().UTC()
	expectedCash := shift.ExpectedCashAtClose()
	diff := actualCash - expectedCash

	shift.ClosedAt = &now
	shift.ExpectedCash = expectedCash
	shift.ActualCash = &actualCash
	shift.CashDifference = &diff
	shift.Status = ShiftStatusClosed

	if err := r.repo.UpdateShift(ctx, shift); err != nil {
		r.logger.Error("ReconcileAndClose shift update failed", zap.Error(err))
		return report, nil, fmt.Errorf("close shift: %w", err)
	}

	r.logger.Info("Shift reconciled and closed",
		zap.String("shift_id", shiftID),
		zap.String("discrepancy_type", string(r.ClassifyDiscrepancy(diff))),
		zap.Int64("difference", diff),
	)

	return report, shift, nil
}

// DailySummary provides a summary of all shifts for a given date range.
type DailySummary struct {
	Date             string        `json:"date"`
	TotalShifts      int           `json:"total_shifts"`
	TotalBalanced    int           `json:"total_balanced"`
	TotalOverages    int           `json:"total_overages"`
	TotalShortages   int           `json:"total_shortages"`
	TotalExpected    int64         `json:"total_expected_cents"`
	TotalActual      int64         `json:"total_actual_cents"`
	TotalDifference  int64         `json:"total_difference_cents"`
	TotalPayIns      int64         `json:"total_pay_ins_cents"`
	TotalPayOuts     int64         `json:"total_pay_outs_cents"`
	LongestShift     time.Duration `json:"longest_shift"`
	AverageShift     time.Duration `json:"average_shift"`
}

// SummarizeDaily generates a daily summary of closed shifts.
func (r *ShiftReconciler) SummarizeDaily(ctx context.Context, tenantID string, date time.Time) (*DailySummary, error) {
	from := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)

	status := string(ShiftStatusClosed)
	shifts, _, err := r.repo.ListShifts(ctx, ShiftFilter{
		TenantID: tenantID,
		Status:   &status,
		From:     &from,
		To:       &to,
		Limit:    1000,
	})
	if err != nil {
		r.logger.Error("SummarizeDaily failed", zap.Error(err))
		return nil, fmt.Errorf("list shifts: %w", err)
	}

	summary := &DailySummary{
		Date: from.Format("2006-01-02"),
	}

	var totalDuration time.Duration
	for _, shift := range shifts {
		summary.TotalShifts++

		if shift.ActualCash != nil && shift.CashDifference != nil {
			summary.TotalExpected += shift.ExpectedCash
			summary.TotalActual += *shift.ActualCash
			summary.TotalDifference += *shift.CashDifference

			if *shift.CashDifference == 0 {
				summary.TotalBalanced++
			} else if *shift.CashDifference > 0 {
				summary.TotalOverages++
			} else {
				summary.TotalShortages++
			}
		}

		movements, err := r.repo.ListCashMovements(ctx, shift.ID)
		if err == nil {
			for _, mov := range movements {
				if mov.Amount > 0 {
					summary.TotalPayIns += mov.Amount
				} else {
					summary.TotalPayOuts += -mov.Amount
				}
			}
		}

		var duration time.Duration
		if shift.ClosedAt != nil {
			duration = shift.ClosedAt.Sub(shift.OpenedAt)
		}
		totalDuration += duration
		if duration > summary.LongestShift {
			summary.LongestShift = duration
		}
	}

	if summary.TotalShifts > 0 {
		summary.AverageShift = totalDuration / time.Duration(summary.TotalShifts)
	}

	r.logger.Info("Daily summary generated",
		zap.String("date", summary.Date),
		zap.Int("total_shifts", summary.TotalShifts),
	)
	return summary, nil
}

// Alert represents a discrepancy alert.
type Alert struct {
	ShiftID      string    `json:"shift_id"`
	EmployeeID   string    `json:"employee_id"`
	Difference   int64     `json:"difference_cents"`
	Severity     string    `json:"severity"`
	Threshold    int64     `json:"threshold_cents"`
	AlertedAt    time.Time `json:"alerted_at"`
}

// CheckAndAlert checks a shift for discrepancies and returns an alert if needed.
func (r *ShiftReconciler) CheckAndAlert(ctx context.Context, shiftID string, actualCash int64) (*Alert, error) {
	report, err := r.Reconcile(ctx, shiftID, actualCash)
	if err != nil {
		return nil, err
	}

	if !report.NeedsAlert {
		return nil, nil // No alert needed
	}

	shift, err := r.repo.GetShift(ctx, shiftID)
	if err != nil {
		return nil, fmt.Errorf("fetch shift for alert: %w", err)
	}

	severity := string(r.ClassifyDiscrepancy(report.CashDifference))

	alert := &Alert{
		ShiftID:     shiftID,
		EmployeeID:  shift.EmployeeID,
		Difference:  report.CashDifference,
		Severity:    severity,
		Threshold:   r.threshold,
		AlertedAt:   time.Now().UTC(),
	}

	r.logger.Warn("Discrepancy alert",
		zap.String("shift_id", shiftID),
		zap.Int64("difference", report.CashDifference),
		zap.String("severity", severity),
	)

	return alert, nil
}
