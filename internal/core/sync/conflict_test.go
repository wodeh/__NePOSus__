package sync

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newTestLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

func TestConflictResolver_Resolve_LastWriteWins(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())
	now := time.Now().UTC()

	local := map[string]interface{}{
		"name":       "Product A",
		"updated_at": now.Format(time.RFC3339Nano),
	}
	server := map[string]interface{}{
		"name":       "Product B",
		"updated_at": now.Add(-1 * time.Hour).Format(time.RFC3339Nano),
	}

	result, err := resolver.Resolve(local, server, "product", StrategyLastWriteWins)
	require.NoError(t, err)
	assert.Equal(t, "Product A", result["name"])
}

func TestConflictResolver_Resolve_ServerWins(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	local := map[string]interface{}{"name": "Local Product", "price": 10.0}
	server := map[string]interface{}{"name": "Server Product", "price": 15.0}

	result, err := resolver.Resolve(local, server, "transaction", StrategyServerWins)
	require.NoError(t, err)
	assert.Equal(t, "Server Product", result["name"])
	assert.Equal(t, float64(15.0), result["price"])
}

func TestConflictResolver_Resolve_ClientWins(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	local := map[string]interface{}{"name": "Local Product", "price": 10.0}
	server := map[string]interface{}{"name": "Server Product", "price": 15.0}

	result, err := resolver.Resolve(local, server, "product", StrategyClientWins)
	require.NoError(t, err)
	assert.Equal(t, "Local Product", result["name"])
	assert.Equal(t, float64(10.0), result["price"])
}

func TestConflictResolver_Resolve_Merge(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	local := map[string]interface{}{
		"name":  "Product",
		"price": 10.0,
		"stock": 50,
	}
	server := map[string]interface{}{
		"name":  "Product",
		"price": 15.0,
		"color": "blue",
	}

	result, err := resolver.Resolve(local, server, "product", StrategyMerge)
	require.NoError(t, err)
	assert.Equal(t, "Product", result["name"])
	// Price should come from server (financial field)
	assert.Equal(t, float64(15.0), result["price"])
	// Stock preserved from local
	assert.Equal(t, float64(50), result["stock"])
	// Color added from server
	assert.Equal(t, "blue", result["color"])
}

func TestConflictResolver_Resolve_InvalidStrategy(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	_, err := resolver.Resolve(
		map[string]interface{}{"a": 1},
		map[string]interface{}{"b": 2},
		"product",
		ConflictStrategy("invalid"),
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid conflict strategy")
}

func TestConflictResolver_Resolve_Merge_InventoryQuantities(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	local := map[string]interface{}{
		"product_id": "P1",
		"quantity":   float64(100),
		"location":   "LOC-A",
	}
	server := map[string]interface{}{
		"product_id": "P1",
		"quantity":   float64(50),
		"location":   "LOC-B",
	}

	result, err := resolver.Resolve(local, server, "inventory_adjustment", StrategyMerge)
	require.NoError(t, err)
	// Quantities should be summed for inventory
	assert.Equal(t, float64(150), result["quantity"])
	assert.Equal(t, "LOC-A", result["location"])
}

func TestConflictResolver_Resolve_LastWriteWins_ServerNewer(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())
	now := time.Now().UTC()

	local := map[string]interface{}{
		"name":       "Local",
		"updated_at": now.Add(-2 * time.Hour).Format(time.RFC3339Nano),
	}
	server := map[string]interface{}{
		"name":       "Server",
		"updated_at": now.Add(-1 * time.Hour).Format(time.RFC3339Nano),
	}

	result, err := resolver.Resolve(local, server, "product", StrategyLastWriteWins)
	require.NoError(t, err)
	assert.Equal(t, "Server", result["name"])
}

func TestConflictResolver_Resolve_LastWriteWins_NoTimestamps(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	local := map[string]interface{}{"name": "Local"}
	server := map[string]interface{}{"name": "Server"}

	// No timestamps available - should default to server wins
	result, err := resolver.Resolve(local, server, "product", StrategyLastWriteWins)
	require.NoError(t, err)
	assert.Equal(t, "Server", result["name"])
}

func TestConflictResolver_DetectConflict(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	local := map[string]interface{}{
		"name":  "Product A",
		"price": 10.0,
		"color": "red",
	}
	server := map[string]interface{}{
		"name":  "Product B",
		"price": 10.0,
		"color": "blue",
	}

	hasConflict, conflicts := resolver.DetectConflict(local, server)
	assert.True(t, hasConflict)
	assert.Len(t, conflicts, 2) // name and color differ

	// No conflict
	noConflictLocal := map[string]interface{}{"name": "Same", "price": 10.0}
	noConflictServer := map[string]interface{}{"name": "Same", "price": 10.0}

	hasConflict, conflicts = resolver.DetectConflict(noConflictLocal, noConflictServer)
	assert.False(t, hasConflict)
	assert.Len(t, conflicts, 0)
}

func TestConflictResolver_mergeNumericField(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	// Inventory quantities should be summed
	result := resolver.mergeNumericField("quantity", float64(100), float64(50), "inventory_adjustment")
	assert.Equal(t, float64(150), result)

	result = resolver.mergeNumericField("stock", float64(10), float64(20), "product")
	assert.Equal(t, float64(30), result)

	// Financial fields should use server value
	result = resolver.mergeNumericField("price", float64(10), float64(15), "product")
	assert.Equal(t, float64(15), result)

	result = resolver.mergeNumericField("total", float64(100), float64(120), "transaction")
	assert.Equal(t, float64(120), result)

	// Generic numeric: use larger value
	result = resolver.mergeNumericField("count", float64(5), float64(3), "unknown")
	assert.Equal(t, float64(5), result)
}

func TestConflictResolver_mergeArrayField(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	local := []interface{}{"a", "b", "c"}
	server := []interface{}{"b", "c", "d"}

	result := resolver.mergeArrayField(local, server)
	assert.Len(t, result, 4) // a, b, c, d (deduplicated)
	assert.Contains(t, result, "a")
	assert.Contains(t, result, "b")
	assert.Contains(t, result, "c")
	assert.Contains(t, result, "d")
}

func TestConflictResolver_mergeStringField(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())

	// Customer profiles: prefer non-empty and longer
	result := resolver.mergeStringField("name", "John", "Johnny", "customer")
	assert.Equal(t, "Johnny", result) // Longer wins for customer

	result = resolver.mergeStringField("email", "", "test@example.com", "customer")
	assert.Equal(t, "test@example.com", result) // Non-empty wins

	// Default: use server if non-empty
	result = resolver.mergeStringField("status", "active", "inactive", "product")
	assert.Equal(t, "inactive", result)

	// Server empty, local non-empty
	result = resolver.mergeStringField("note", "important", "", "product")
	assert.Equal(t, "important", result)
}

func TestConflictResolver_extractTimestamp(t *testing.T) {
	resolver := NewConflictResolver(newTestLogger())
	now := time.Now().UTC().Truncate(time.Second)

	// RFC3339Nano format
	data := map[string]interface{}{
		"updated_at": now.Format(time.RFC3339Nano),
	}
	result := resolver.extractTimestamp(data)
	assert.WithinDuration(t, now, result, time.Second)

	// RFC3339 format
	data = map[string]interface{}{
		"updated_at": now.Format(time.RFC3339),
	}
	result = resolver.extractTimestamp(data)
	assert.WithinDuration(t, now, result, time.Second)

	// time.Time type
	data = map[string]interface{}{
		"updated_at": now,
	}
	result = resolver.extractTimestamp(data)
	assert.WithinDuration(t, now, result, time.Second)

	// Unix timestamp
	data = map[string]interface{}{
		"updated_at": now.Unix(),
	}
	result = resolver.extractTimestamp(data)
	assert.WithinDuration(t, now, result, time.Second)

	// No timestamp
	data = map[string]interface{}{"name": "test"}
	result = resolver.extractTimestamp(data)
	assert.True(t, result.IsZero())
}

func TestDeepCopyMap(t *testing.T) {
	original := map[string]interface{}{
		"name":  "Product",
		"price": 10.0,
		"tags":  []interface{}{"tag1", "tag2"},
		"meta": map[string]interface{}{
			"key": "value",
		},
	}

	copy := deepCopyMap(original)
	assert.Equal(t, original["name"], copy["name"])
	assert.Equal(t, original["price"], copy["price"])

	// Verify deep copy - modifications should not affect original
	copy["name"] = "Modified"
	copy["meta"].(map[string]interface{})["key"] = "modified"
	assert.Equal(t, "Product", original["name"])
	assert.Equal(t, "value", original["meta"].(map[string]interface{})["key"])
}

func TestDeepCopyValue(t *testing.T) {
	// String
	assert.Equal(t, "test", deepCopyValue("test"))

	// Int
	assert.Equal(t, 42, deepCopyValue(42))

	// Float
	assert.Equal(t, 3.14, deepCopyValue(3.14))

	// Bool
	assert.Equal(t, true, deepCopyValue(true))

	// Nil
	assert.Nil(t, deepCopyValue(nil))

	// Map
	m := map[string]interface{}{"a": 1}
	copied := deepCopyValue(m)
	assert.Equal(t, m, copied)

	// Slice
	s := []interface{}{"a", "b"}
	copied = deepCopyValue(s)
	assert.Equal(t, s, copied)

	// Nested map slice
	ms := []map[string]interface{}{{"k": "v"}}
	copied = deepCopyValue(ms)
	assert.Equal(t, ms, copied)
}
