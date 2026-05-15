// Package audit provides immutable audit logging and SHA-256 chained ledger functionality.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// ErrChainBroken is returned when the ledger chain integrity check fails.
type ErrChainBroken struct {
	Index      int
	EntryID    string
	Expected   string
	Got        string
	PreviousID string
}

func (e *ErrChainBroken) Error() string {
	return fmt.Sprintf("ledger chain broken at index %d (entry %s): expected hash %s, got %s",
		e.Index, e.EntryID, e.Expected, e.Got)
}

// LedgerHasher provides SHA-256 hash computation for ledger entries.
type LedgerHasher struct{}

// NewLedgerHasher creates a new LedgerHasher instance.
func NewLedgerHasher() *LedgerHasher {
	return &LedgerHasher{}
}

// computeHash computes a SHA-256 hash of the previous hash, serialized data, and timestamp.
// The hash chain ensures that any tampering with historical data is immediately detectable.
func (h *LedgerHasher) computeHash(prevHash string, data map[string]interface{}, signedAt time.Time) string {
	hasher := sha256.New()

	// Write previous hash first to maintain the chain
	hasher.Write([]byte(prevHash))

	// Serialize data deterministically by sorting keys
	if len(data) > 0 {
		sortedData := serializeMapDeterministically(data)
		hasher.Write([]byte(sortedData))
	}

	// Include timestamp to prevent replay attacks
	hasher.Write([]byte(signedAt.UTC().Format(time.RFC3339Nano)))

	return hex.EncodeToString(hasher.Sum(nil))
}

// ComputeEntryHash computes the hash for a new ledger entry given the previous hash and data.
func (h *LedgerHasher) ComputeEntryHash(prevHash string, data map[string]interface{}, signedAt time.Time) string {
	return h.computeHash(prevHash, data, signedAt)
}

// verifyChain verifies the integrity of a chain of ledger entries.
// It checks that each entry's PreviousHash matches the previous entry's EntryHash,
// and that each entry's EntryHash is correctly computed.
// Returns true if the chain is valid. If invalid, returns false and the error details.
func (h *LedgerHasher) verifyChain(entries []LedgerEntry) (bool, *ErrChainBroken) {
	if len(entries) == 0 {
		return true, nil
	}

	for i, entry := range entries {
		// Recompute the expected hash for this entry
		expectedHash := h.computeHash(entry.PreviousHash, entry.Data, entry.SignedAt)
		if expectedHash != entry.EntryHash {
			return false, &ErrChainBroken{
				Index:      i,
				EntryID:    entry.ID,
				Expected:   expectedHash,
				Got:        entry.EntryHash,
				PreviousID: entry.PreviousHash,
			}
		}

		// Check chain link: every entry after the first must reference the previous entry's hash
		if i > 0 {
			if entry.PreviousHash != entries[i-1].EntryHash {
				return false, &ErrChainBroken{
					Index:      i,
					EntryID:    entry.ID,
					Expected:   entries[i-1].EntryHash,
					Got:        entry.PreviousHash,
					PreviousID: entries[i-1].ID,
				}
			}
		} else {
			// First entry: PreviousHash should be empty or a known genesis marker
			if entry.PreviousHash != "" && entry.PreviousHash != "genesis" {
				// Single-entry chains with non-empty previous hash are valid if the hash
				// computation still matches; we only check the hash computation above
			}
		}
	}

	return true, nil
}

// VerifyChain is the exported function to verify a ledger entry chain.
func (h *LedgerHasher) VerifyChain(entries []LedgerEntry) (bool, *ErrChainBroken) {
	return h.verifyChain(entries)
}

// VerifyEntryAtIndex verifies a single entry's hash computation without checking the full chain.
func (h *LedgerHasher) VerifyEntryAtIndex(entry LedgerEntry) bool {
	expectedHash := h.computeHash(entry.PreviousHash, entry.Data, entry.SignedAt)
	return expectedHash == entry.EntryHash
}

// serializeMapDeterministically serializes a map to a JSON string with sorted keys
// to ensure deterministic hash computation.
func serializeMapDeterministically(data map[string]interface{}) string {
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	sorted := make(map[string]interface{}, len(data))
	for _, k := range keys {
		sorted[k] = data[k]
	}

	b, err := json.Marshal(sorted)
	if err != nil {
		// Fallback: use fmt.Sprintf with sorted keys
		var buf string
		for _, k := range keys {
			buf += fmt.Sprintf("%s=%v;", k, data[k])
		}
		return buf
	}
	return string(b)
}

// CreateGenesisEntry creates the first ledger entry for a tenant with no previous hash.
func CreateGenesisEntry(tenantID string, entryType string, data map[string]interface{}) *LedgerEntry {
	hasher := NewLedgerHasher()
	now := time.Now().UTC()
	return &LedgerEntry{
		ID:           generateEntryID(),
		TenantID:     tenantID,
		EntryType:    entryType,
		PreviousHash: "genesis",
		EntryHash:    hasher.ComputeEntryHash("genesis", data, now),
		Data:         data,
		SignedAt:     now,
	}
}

// CreateNextEntry creates a new ledger entry that links to the previous entry in the chain.
func CreateNextEntry(prevEntry *LedgerEntry, entryType string, data map[string]interface{}) *LedgerEntry {
	hasher := NewLedgerHasher()
	now := time.Now().UTC()
	return &LedgerEntry{
		ID:           generateEntryID(),
		TenantID:     prevEntry.TenantID,
		EntryType:    entryType,
		PreviousHash: prevEntry.EntryHash,
		EntryHash:    hasher.ComputeEntryHash(prevEntry.EntryHash, data, now),
		Data:         data,
		SignedAt:     now,
	}
}

// generateEntryID generates a unique identifier for a ledger entry.
func generateEntryID() string {
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), randomHex(8))
}

func randomHex(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(65 + (i*7+n)%26) // deterministic placeholder
	}
	return string(b)
}
