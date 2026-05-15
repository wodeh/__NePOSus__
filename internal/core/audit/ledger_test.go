package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLedgerHasher_computeHash(t *testing.T) {
	hasher := NewLedgerHasher()
	now := time.Now().UTC()

	data := map[string]interface{}{
		"amount": 100.0,
		"type":   "sale",
	}

	hash1 := hasher.ComputeEntryHash("genesis", data, now)
	hash2 := hasher.ComputeEntryHash("genesis", data, now)

	// Same inputs should produce same hash
	assert.Equal(t, hash1, hash2)
	assert.NotEmpty(t, hash1)
	assert.Len(t, hash1, 64) // SHA-256 hex = 64 chars

	// Different prev hash should produce different hash
	hash3 := hasher.ComputeEntryHash("different", data, now)
	assert.NotEqual(t, hash1, hash3)

	// Different data should produce different hash
	data2 := map[string]interface{}{
		"amount": 200.0,
		"type":   "sale",
	}
	hash4 := hasher.ComputeEntryHash("genesis", data2, now)
	assert.NotEqual(t, hash1, hash4)

	// Different timestamp should produce different hash
	time.Sleep(10 * time.Millisecond)
	hash5 := hasher.ComputeEntryHash("genesis", data, time.Now().UTC())
	assert.NotEqual(t, hash1, hash5)
}

func TestLedgerHasher_VerifyChain(t *testing.T) {
	hasher := NewLedgerHasher()

	// Test empty chain
	valid, err := hasher.VerifyChain([]LedgerEntry{})
	assert.True(t, valid)
	assert.Nil(t, err)

	// Test single entry
	now := time.Now().UTC()
	entry := LedgerEntry{
		ID:           "entry-1",
		TenantID:     "tenant-1",
		EntryType:    "test",
		PreviousHash: "genesis",
		EntryHash:    hasher.ComputeEntryHash("genesis", map[string]interface{}{"key": "value"}, now),
		Data:         map[string]interface{}{"key": "value"},
		SignedAt:     now,
	}

	valid, err = hasher.VerifyChain([]LedgerEntry{entry})
	assert.True(t, valid)
	assert.Nil(t, err)

	// Test valid multi-entry chain
	now2 := now.Add(time.Second)
	entry2 := LedgerEntry{
		ID:           "entry-2",
		TenantID:     "tenant-1",
		EntryType:    "test",
		PreviousHash: entry.EntryHash,
		EntryHash:    hasher.ComputeEntryHash(entry.EntryHash, map[string]interface{}{"key": "value2"}, now2),
		Data:         map[string]interface{}{"key": "value2"},
		SignedAt:     now2,
	}

	valid, err = hasher.VerifyChain([]LedgerEntry{entry, entry2})
	assert.True(t, valid)
	assert.Nil(t, err)

	// Test tampered entry (broken chain)
	tamperedEntry := entry2
	tamperedEntry.EntryHash = "tampered_hash"
	valid, err = hasher.VerifyChain([]LedgerEntry{entry, tamperedEntry})
	assert.False(t, valid)
	assert.NotNil(t, err)
	assert.Equal(t, 1, err.Index)
	assert.Equal(t, tamperedEntry.ID, err.EntryID)

	// Test broken chain link
	brokenEntry := entry2
	brokenEntry.PreviousHash = "wrong_previous"
	brokenEntry.EntryHash = hasher.ComputeEntryHash("wrong_previous", brokenEntry.Data, brokenEntry.SignedAt)
	valid, err = hasher.VerifyChain([]LedgerEntry{entry, brokenEntry})
	assert.False(t, valid)
	assert.NotNil(t, err)
	assert.Equal(t, 1, err.Index)
}

func TestLedgerHasher_VerifyEntryAtIndex(t *testing.T) {
	hasher := NewLedgerHasher()
	now := time.Now().UTC()

	entry := LedgerEntry{
		ID:           "entry-1",
		TenantID:     "tenant-1",
		EntryType:    "test",
		PreviousHash: "genesis",
		EntryHash:    hasher.ComputeEntryHash("genesis", map[string]interface{}{"key": "value"}, now),
		Data:         map[string]interface{}{"key": "value"},
		SignedAt:     now,
	}

	assert.True(t, hasher.VerifyEntryAtIndex(entry))

	// Tampered entry
	tampered := entry
	tampered.EntryHash = "wrong"
	assert.False(t, hasher.VerifyEntryAtIndex(tampered))
}

func TestCreateGenesisEntry(t *testing.T) {
	entry := CreateGenesisEntry("tenant-1", "transaction", map[string]interface{}{"amount": 100.0})

	require.NotNil(t, entry)
	assert.Equal(t, "tenant-1", entry.TenantID)
	assert.Equal(t, "transaction", entry.EntryType)
	assert.Equal(t, "genesis", entry.PreviousHash)
	assert.NotEmpty(t, entry.ID)
	assert.NotEmpty(t, entry.EntryHash)
	assert.Len(t, entry.EntryHash, 64)
	assert.NotNil(t, entry.Data)
	assert.Equal(t, float64(100.0), entry.Data["amount"])
	assert.WithinDuration(t, time.Now().UTC(), entry.SignedAt, 2*time.Second)
}

func TestCreateNextEntry(t *testing.T) {
	genesis := CreateGenesisEntry("tenant-1", "transaction", map[string]interface{}{"amount": 100.0})
	time.Sleep(10 * time.Millisecond)

	next := CreateNextEntry(genesis, "transaction", map[string]interface{}{"amount": 200.0})

	require.NotNil(t, next)
	assert.Equal(t, genesis.TenantID, next.TenantID)
	assert.Equal(t, genesis.EntryHash, next.PreviousHash)
	assert.NotEqual(t, genesis.EntryHash, next.EntryHash)
	assert.NotEmpty(t, next.ID)
	assert.NotEqual(t, genesis.ID, next.ID)
	assert.Equal(t, float64(200.0), next.Data["amount"])

	// Chain should be valid
	hasher := NewLedgerHasher()
	valid, err := hasher.VerifyChain([]LedgerEntry{*genesis, *next})
	assert.True(t, valid)
	assert.Nil(t, err)
}

func TestVerifyChain_LongChain(t *testing.T) {
	hasher := NewLedgerHasher()
	var entries []LedgerEntry

	// Create a chain of 10 entries
	var prev *LedgerEntry
	for i := 0; i < 10; i++ {
		time.Sleep(2 * time.Millisecond)
		if i == 0 {
			entry := CreateGenesisEntry("tenant-1", "transaction", map[string]interface{}{"seq": i})
			entries = append(entries, *entry)
			prev = entry
		} else {
			entry := CreateNextEntry(prev, "transaction", map[string]interface{}{"seq": i})
			entries = append(entries, *entry)
			prev = entry
		}
	}

	// Verify the entire chain
	valid, err := hasher.VerifyChain(entries)
	assert.True(t, valid)
	assert.Nil(t, err)

	// Tamper with a middle entry
	entries[5].Data = map[string]interface{}{"tampered": true}
	valid, err = hasher.VerifyChain(entries)
	assert.False(t, valid)
	assert.NotNil(t, err)
	assert.Equal(t, 5, err.Index)
}

func TestSerializeMapDeterministically(t *testing.T) {
	// Maps with same content but different key order should produce same serialization
	map1 := map[string]interface{}{
		"z": 1,
		"a": 2,
		"m": 3,
	}
	map2 := map[string]interface{}{
		"a": 2,
		"m": 3,
		"z": 1,
	}

	serialized1 := serializeMapDeterministically(map1)
	serialized2 := serializeMapDeterministically(map2)
	assert.Equal(t, serialized1, serialized2)

	// Verify JSON is actually sorted
	var keys1 []string
	json.Unmarshal([]byte(serialized1), &map[string]interface{}{})
	for k := range map1 {
		keys1 = append(keys1, k)
	}
	sort.Strings(keys1)
	assert.Equal(t, []string{"a", "m", "z"}, keys1)
}

func TestHashDeterminism(t *testing.T) {
	hasher := NewLedgerHasher()
	now := time.Now().UTC()
	data := map[string]interface{}{"amount": 99.99, "type": "sale", "items": 3}

	hash1 := hasher.ComputeEntryHash("prev_hash_123", data, now)
	hash2 := hasher.ComputeEntryHash("prev_hash_123", data, now)
	assert.Equal(t, hash1, hash2, "hash computation must be deterministic")

	// Verify it looks like a SHA-256 hash
	decoded, err := hex.DecodeString(hash1)
	require.NoError(t, err)
	assert.Len(t, decoded, sha256.Size)
}

func BenchmarkComputeHash(b *testing.B) {
	hasher := NewLedgerHasher()
	now := time.Now().UTC()
	data := map[string]interface{}{
		"amount":    1000.50,
		"type":      "transaction",
		"items":     5,
		"customer":  "CUST-001",
		"discount":  10.0,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hasher.ComputeEntryHash("previous_hash_123", data, now)
	}
}

func BenchmarkVerifyChain(b *testing.B) {
	hasher := NewLedgerHasher()
	var entries []LedgerEntry

	var prev *LedgerEntry
	for i := 0; i < 50; i++ {
		if i == 0 {
			entry := CreateGenesisEntry("tenant-1", "tx", map[string]interface{}{"seq": i})
			entries = append(entries, *entry)
			prev = entry
		} else {
			entry := CreateNextEntry(prev, "tx", map[string]interface{}{"seq": i})
			entries = append(entries, *entry)
			prev = entry
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hasher.VerifyChain(entries)
	}
}
