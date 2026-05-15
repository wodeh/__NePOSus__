// Package audit provides immutable audit logging and SHA-256 chained ledger functionality.
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Service defines the interface for audit and ledger operations.
type Service interface {
	LogChange(ctx context.Context, log AuditLog) error
	LogTransaction(ctx context.Context, tx TransactionSnapshot) error
	GetAuditTrail(ctx context.Context, tableName, recordID string) ([]AuditLog, error)

	// Ledger
	AppendLedger(ctx context.Context, tenantID string, entryType string, data map[string]interface{}) (*LedgerEntry, error)
	VerifyLedger(ctx context.Context, tenantID string) (bool, int64, error)
	GetLedgerEntries(ctx context.Context, tenantID string, limit int) ([]LedgerEntry, error)
}

// AuditService implements the Service interface for audit logging and ledger management.
type AuditService struct {
	mu         sync.RWMutex
	logger     *zap.Logger
	hasher     *LedgerHasher
	snapBuilder *SnapshotBuilder

	// In-memory storage (replace with database in production)
	logs        []AuditLog
	ledger      []LedgerEntry
	tenantLedger map[string][]LedgerEntry // tenantID -> ledger entries

	// Hash chain storage: maps tenantID to the hash of the last ledger entry
	lastHashes  map[string]string
}

// NewAuditService creates a new AuditService.
func NewAuditService(logger *zap.Logger) *AuditService {
	return &AuditService{
		logger:       logger.With(zap.String("component", "audit_service")),
		hasher:       NewLedgerHasher(),
		snapBuilder:  NewSnapshotBuilder(),
		logs:         make([]AuditLog, 0),
		ledger:       make([]LedgerEntry, 0),
		tenantLedger: make(map[string][]LedgerEntry),
		lastHashes:   make(map[string]string),
	}
}

// LogChange records an audit log entry for a database change.
func (s *AuditService) LogChange(ctx context.Context, log AuditLog) error {
	if err := s.validateAuditLog(&log); err != nil {
		return err
	}

	if log.ID == "" {
		log.ID = generateEntryID()
	}
	if log.PerformedAt.IsZero() {
		log.PerformedAt = time.Now().UTC()
	}

	s.logger.Info("logging audit change",
		zap.String("id", log.ID),
		zap.String("table", log.TableName),
		zap.String("record_id", log.RecordID),
		zap.String("action", string(log.Action)),
		zap.String("tenant_id", log.TenantID),
		zap.String("performed_by", log.PerformedBy),
	)

	// Compute integrity hash for the audit log
	hash, err := s.snapBuilder.ComputeAuditLogHash(&log)
	if err != nil {
		s.logger.Warn("failed to compute audit log hash", zap.Error(err))
	}

	// Store hash in the log's session ID field for verification
	if hash != "" {
		log.SessionID = hash
	}

	s.mu.Lock()
	s.logs = append(s.logs, log)
	s.mu.Unlock()

	return nil
}

// LogTransaction records a transaction snapshot in the audit trail.
func (s *AuditService) LogTransaction(ctx context.Context, tx TransactionSnapshot) error {
	if tx.TransactionID == "" {
		return fmt.Errorf("transaction ID is required")
	}
	if tx.TenantID == "" {
		return fmt.Errorf("tenant ID is required")
	}
	if !tx.Action.Valid() {
		return fmt.Errorf("invalid audit action: %s", tx.Action)
	}

	if tx.PerformedAt.IsZero() {
		tx.PerformedAt = time.Now().UTC()
	}

	s.logger.Info("logging transaction snapshot",
		zap.String("transaction_id", tx.TransactionID),
		zap.String("tenant_id", tx.TenantID),
		zap.String("action", string(tx.Action)),
		zap.String("performed_by", tx.PerformedBy),
	)

	// Compute snapshot hash for integrity verification
	snapshotHash, err := s.snapBuilder.ComputeSnapshotHash(&tx)
	if err != nil {
		s.logger.Warn("failed to compute snapshot hash", zap.Error(err))
	}

	// Convert to AuditLog format
	oldValuesJSON, _ := json.Marshal(tx.Before)
	newValuesJSON, _ := json.Marshal(tx.After)

	log := AuditLog{
		ID:          generateEntryID(),
		TenantID:    tx.TenantID,
		TableName:   "transactions",
		RecordID:    tx.TransactionID,
		Action:      tx.Action,
		OldValues: map[string]interface{}{
			"state":   string(oldValuesJSON),
			"items":   tx.ItemsRemoved,
			"payments": tx.Payments,
		},
		NewValues: map[string]interface{}{
			"state":   string(newValuesJSON),
			"items":   tx.ItemsAdded,
			"payments": tx.Payments,
		},
		PerformedBy: tx.PerformedBy,
		PerformedAt: tx.PerformedAt,
		SessionID:   snapshotHash,
	}

	s.mu.Lock()
	s.logs = append(s.logs, log)
	s.mu.Unlock()

	return nil
}

// GetAuditTrail retrieves the audit trail for a specific record.
func (s *AuditService) GetAuditTrail(ctx context.Context, tableName, recordID string) ([]AuditLog, error) {
	if tableName == "" {
		return nil, fmt.Errorf("table name is required")
	}
	if recordID == "" {
		return nil, fmt.Errorf("record ID is required")
	}

	s.logger.Debug("getting audit trail",
		zap.String("table", tableName),
		zap.String("record_id", recordID),
	)

	s.mu.RLock()
	defer s.mu.RUnlock()

	var trail []AuditLog
	for _, log := range s.logs {
		if log.TableName == tableName && log.RecordID == recordID {
			trail = append(trail, log)
		}
	}

	// Sort by time ascending
	sort.Slice(trail, func(i, j int) bool {
		return trail[i].PerformedAt.Before(trail[j].PerformedAt)
	})

	return trail, nil
}

// AppendLedger appends a new entry to the SHA-256 chained ledger for a tenant.
func (s *AuditService) AppendLedger(ctx context.Context, tenantID string, entryType string, data map[string]interface{}) (*LedgerEntry, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("tenant ID is required")
	}
	if entryType == "" {
		return nil, fmt.Errorf("entry type is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	prevHash := s.lastHashes[tenantID]

	// If this is the first entry for the tenant, use "genesis"
	if prevHash == "" {
		prevHash = "genesis"
	}

	hash := s.hasher.ComputeEntryHash(prevHash, data, now)

	entry := &LedgerEntry{
		ID:           generateEntryID(),
		TenantID:     tenantID,
		EntryType:    entryType,
		PreviousHash: prevHash,
		EntryHash:    hash,
		Data:         deepCopyMap(data),
		SignedAt:     now,
		Signature:    s.signEntry(hash, tenantID, now),
	}

	// Store the entry
	s.ledger = append(s.ledger, *entry)
	s.tenantLedger[tenantID] = append(s.tenantLedger[tenantID], *entry)
	s.lastHashes[tenantID] = hash

	s.logger.Info("ledger entry appended",
		zap.String("tenant_id", tenantID),
		zap.String("entry_id", entry.ID),
		zap.String("entry_type", entryType),
		zap.String("hash", hash),
	)

	return entry, nil
}

// VerifyLedger verifies the integrity of the SHA-256 hash chain for a tenant.
// Returns (valid, lastVerifiedEntryCount, error).
func (s *AuditService) VerifyLedger(ctx context.Context, tenantID string) (bool, int64, error) {
	if tenantID == "" {
		return false, 0, fmt.Errorf("tenant ID is required")
	}

	s.mu.RLock()
	entries := make([]LedgerEntry, len(s.tenantLedger[tenantID]))
	copy(entries, s.tenantLedger[tenantID])
	s.mu.RUnlock()

	if len(entries) == 0 {
		return true, 0, nil
	}

	s.logger.Info("verifying ledger",
		zap.String("tenant_id", tenantID),
		zap.Int("entry_count", len(entries)),
	)

	valid, err := s.hasher.VerifyChain(entries)
	if err != nil {
		s.logger.Error("ledger verification failed",
			zap.String("tenant_id", tenantID),
			zap.Int("broken_index", err.Index),
			zap.String("entry_id", err.EntryID),
		)
		return false, int64(err.Index), err
	}

	if !valid {
		return false, 0, fmt.Errorf("ledger chain is invalid for tenant %s", tenantID)
	}

	s.logger.Info("ledger verified successfully",
		zap.String("tenant_id", tenantID),
		zap.Int("entries", len(entries)),
	)

	return true, int64(len(entries)), nil
}

// GetLedgerEntries retrieves ledger entries for a tenant with an optional limit.
func (s *AuditService) GetLedgerEntries(ctx context.Context, tenantID string, limit int) ([]LedgerEntry, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("tenant ID is required")
	}
	if limit <= 0 {
		limit = 100 // Default limit
	}

	s.mu.RLock()
	entries := s.tenantLedger[tenantID]

	// Return most recent entries up to limit
	start := 0
	if len(entries) > limit {
		start = len(entries) - limit
	}

	result := make([]LedgerEntry, 0, len(entries)-start)
	for i := len(entries) - 1; i >= start; i-- {
		entry := entries[i]
		result = append(result, LedgerEntry{
			ID:           entry.ID,
			TenantID:     entry.TenantID,
			EntryType:    entry.EntryType,
			PreviousHash: entry.PreviousHash,
			EntryHash:    entry.EntryHash,
			Data:         deepCopyMap(entry.Data),
			SignedAt:     entry.SignedAt,
			Signature:    entry.Signature,
		})
	}
	s.mu.RUnlock()

	return result, nil
}

// validateAuditLog validates an audit log entry.
func (s *AuditService) validateAuditLog(log *AuditLog) error {
	if log.TableName == "" {
		return fmt.Errorf("table name is required")
	}
	if log.RecordID == "" {
		return fmt.Errorf("record ID is required")
	}
	if !log.Action.Valid() {
		return fmt.Errorf("invalid audit action: %s", log.Action)
	}
	if log.TenantID == "" {
		return fmt.Errorf("tenant ID is required")
	}
	return nil
}

// signEntry creates a simple signature for a ledger entry.
// In production, this would use HMAC with a secret key or digital signatures.
func (s *AuditService) signEntry(hash, tenantID string, signedAt time.Time) string {
	h := sha256.New()
	h.Write([]byte(hash))
	h.Write([]byte(tenantID))
	h.Write([]byte(signedAt.UTC().Format(time.RFC3339Nano)))
	return hex.EncodeToString(h.Sum(nil))
}

// GetAuditLogs retrieves all audit logs with optional filtering.
func (s *AuditService) GetAuditLogs(ctx context.Context, tenantID string, limit int) ([]AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []AuditLog
	for i := len(s.logs) - 1; i >= 0; i-- {
		if tenantID == "" || s.logs[i].TenantID == tenantID {
			result = append(result, s.logs[i])
			if limit > 0 && len(result) >= limit {
				break
			}
		}
	}
	return result, nil
}

// GetTenantLedgerHash returns the hash of the last ledger entry for a tenant.
func (s *AuditService) GetTenantLedgerHash(tenantID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastHashes[tenantID]
}
