// Package sync provides offline synchronization queue and conflict resolution.
package sync

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"go.uber.org/zap"
)

// Resolver defines the interface for conflict resolution strategies.
type Resolver interface {
	Resolve(local, server map[string]interface{}, entityType string, strategy ConflictStrategy) (map[string]interface{}, error)
}

// ConflictResolver implements multiple conflict resolution strategies.
type ConflictResolver struct {
	logger *zap.Logger
}

// NewConflictResolver creates a new ConflictResolver.
func NewConflictResolver(logger *zap.Logger) *ConflictResolver {
	return &ConflictResolver{
		logger: logger.With(zap.String("component", "conflict_resolver")),
	}
}

// Resolve applies the specified conflict resolution strategy.
func (cr *ConflictResolver) Resolve(local, server map[string]interface{}, entityType string, strategy ConflictStrategy) (map[string]interface{}, error) {
	if !strategy.Valid() {
		return nil, fmt.Errorf("invalid conflict strategy: %s", strategy)
	}

	cr.logger.Debug("resolving conflict",
		zap.String("entity_type", entityType),
		zap.String("strategy", string(strategy)),
	)

	switch strategy {
	case StrategyLastWriteWins:
		return cr.resolveLastWriteWins(local, server, entityType)
	case StrategyServerWins:
		return cr.resolveServerWins(local, server)
	case StrategyClientWins:
		return cr.resolveClientWins(local, server)
	case StrategyMerge:
		return cr.resolveMerge(local, server, entityType)
	default:
		return nil, fmt.Errorf("unimplemented strategy: %s", strategy)
	}
}

// resolveLastWriteWins compares timestamps and returns the most recent version.
// Falls back to server wins if no timestamp can be found.
func (cr *ConflictResolver) resolveLastWriteWins(local, server map[string]interface{}, entityType string) (map[string]interface{}, error) {
	localTime := cr.extractTimestamp(local)
	serverTime := cr.extractTimestamp(server)

	cr.logger.Debug("last-write-wins resolution",
		zap.Time("local_time", localTime),
		zap.Time("server_time", serverTime),
	)

	if localTime.IsZero() && serverTime.IsZero() {
		// No timestamps available - default to server wins for safety
		cr.logger.Warn("no timestamps available, defaulting to server_wins")
		return cr.resolveServerWins(local, server)
	}

	if localTime.After(serverTime) {
		cr.logger.Info("local wins (newer timestamp)",
			zap.Time("local", localTime),
			zap.Time("server", serverTime),
		)
		return deepCopyMap(local), nil
	}

	cr.logger.Info("server wins (newer or equal timestamp)",
		zap.Time("local", localTime),
		zap.Time("server", serverTime),
	)
	return deepCopyMap(server), nil
}

// resolveServerWins always uses the server version.
// This is the default for financial data (transactions, payments).
func (cr *ConflictResolver) resolveServerWins(local, server map[string]interface{}) (map[string]interface{}, error) {
	cr.logger.Info("server wins resolution")
	return deepCopyMap(server), nil
}

// resolveClientWins always uses the client (local) version.
func (cr *ConflictResolver) resolveClientWins(local, server map[string]interface{}) (map[string]interface{}, error) {
	cr.logger.Info("client wins resolution")
	return deepCopyMap(local), nil
}

// resolveMerge performs a field-level merge of non-conflicting fields.
// For conflicting fields, applies strategy-specific resolution:
//   - Numeric fields are summed (for inventory quantities from different locations)
//   - Arrays are merged (deduplicated)
//   - Customer profile fields are merged individually (last-write per field)
func (cr *ConflictResolver) resolveMerge(local, server map[string]interface{}, entityType string) (map[string]interface{}, error) {
	cr.logger.Info("merge resolution", zap.String("entity_type", entityType))

	result := make(map[string]interface{})

	// Copy all local fields
	for k, v := range local {
		result[k] = deepCopyValue(v)
	}

	// Merge server fields
	for key, serverVal := range server {
		localVal, exists := result[key]
		if !exists {
			// Field only exists on server - add it
			result[key] = deepCopyValue(serverVal)
			continue
		}

		// Field exists in both - apply field-level merge
		mergedVal := cr.mergeField(key, localVal, serverVal, entityType)
		result[key] = mergedVal
	}

	return result, nil
}

// mergeField merges a single field based on its type and the entity type.
func (cr *ConflictResolver) mergeField(fieldName string, localVal, serverVal interface{}, entityType string) interface{} {
	localType := reflect.TypeOf(localVal)
	serverType := reflect.TypeOf(serverVal)

	// If types don't match, use server value
	if localType != serverType {
		cr.logger.Debug("type mismatch, using server value",
			zap.String("field", fieldName),
		)
		return deepCopyValue(serverVal)
	}

	switch val := localVal.(type) {
	case float64:
		return cr.mergeNumericField(fieldName, val, serverVal.(float64), entityType)
	case int:
		return cr.mergeNumericField(fieldName, float64(val), float64(serverVal.(int)), entityType)
	case int64:
		return cr.mergeNumericField(fieldName, float64(val), float64(serverVal.(int64)), entityType)
	case []interface{}:
		return cr.mergeArrayField(val, serverVal.([]interface{}))
	case map[string]interface{}:
		merged, _ := cr.resolveMerge(val, serverVal.(map[string]interface{}), entityType)
		return merged
	case string:
		return cr.mergeStringField(fieldName, val, serverVal.(string), entityType)
	case bool:
		// For booleans, use server value (later state typically wins)
		return serverVal
	default:
		return deepCopyValue(serverVal)
	}
}

// mergeNumericField merges numeric fields based on entity type.
// For inventory quantities, sums the values (different locations).
// For prices/amounts, uses server value.
func (cr *ConflictResolver) mergeNumericField(fieldName string, localVal, serverVal float64, entityType string) float64 {
	// Inventory quantities from different locations should be summed
	if entityType == "inventory_adjustment" || entityType == "product" {
		quantityFields := map[string]bool{
			"quantity": true, "stock": true, "qty": true,
			"on_hand": true, "available": true, "reserved": true,
		}
		if quantityFields[fieldName] {
			sum := localVal + serverVal
			cr.logger.Debug("summing inventory quantities",
				zap.String("field", fieldName),
				zap.Float64("local", localVal),
				zap.Float64("server", serverVal),
				zap.Float64("sum", sum),
			)
			return sum
		}
	}

	// For financial fields, use server value
	financialFields := map[string]bool{
		"price": true, "cost": true, "total": true, "amount": true,
		"discount": true, "tax": true, "subtotal": true,
	}
	if financialFields[fieldName] {
		return serverVal
	}

	// Default: use the larger value (safety margin for quantities)
	if localVal > serverVal {
		return localVal
	}
	return serverVal
}

// mergeArrayField merges two arrays, deduplicating values.
func (cr *ConflictResolver) mergeArrayField(localArr, serverArr []interface{}) []interface{} {
	seen := make(map[string]bool)
	result := make([]interface{}, 0, len(localArr)+len(serverArr))

	// Add all local items
	for _, item := range localArr {
		key := fmt.Sprintf("%v", item)
		if !seen[key] {
			seen[key] = true
			result = append(result, deepCopyValue(item))
		}
	}

	// Add unique server items
	for _, item := range serverArr {
		key := fmt.Sprintf("%v", item)
		if !seen[key] {
			seen[key] = true
			result = append(result, deepCopyValue(item))
		}
	}

	return result
}

// mergeStringField merges string fields with field-specific logic.
// For customer profiles, uses the most recent (non-empty) value.
func (cr *ConflictResolver) mergeStringField(fieldName, localVal, serverVal, entityType string) string {
	// For customer profiles, prefer non-empty values
	if entityType == "customer" {
		if localVal == "" {
			return serverVal
		}
		if serverVal == "" {
			return localVal
		}
		// Both non-empty: use longer string as heuristic for completeness
		if len(localVal) >= len(serverVal) {
			return localVal
		}
		return serverVal
	}

	// Default: use server value for string fields
	if serverVal != "" {
		return serverVal
	}
	return localVal
}

// extractTimestamp attempts to extract a timestamp from the data.
func (cr *ConflictResolver) extractTimestamp(data map[string]interface{}) time.Time {
	timestampFields := []string{
		"updated_at", "modified_at", "timestamp", "performed_at",
		"synced_at", "last_modified", "changed_at",
	}

	for _, field := range timestampFields {
		if val, exists := data[field]; exists {
			switch v := val.(type) {
			case time.Time:
				return v
			case string:
				// Try to parse various time formats
				for _, layout := range []string{
					time.RFC3339Nano,
					time.RFC3339,
					"2006-01-02T15:04:05",
					"2006-01-02 15:04:05",
					time.RFC1123,
				} {
					if t, err := time.Parse(layout, v); err == nil {
						return t
					}
				}
			case float64:
				// Unix timestamp
				return time.Unix(int64(v), 0)
			case int64:
				return time.Unix(v, 0)
			}
		}
	}

	return time.Time{}
}

// DetectConflict checks if two versions of the same entity have conflicting changes.
// Returns true and the conflicting fields if a conflict is detected.
func (cr *ConflictResolver) DetectConflict(local, server map[string]interface{}) (bool, []ConflictField) {
	var conflicts []ConflictField

	allKeys := make(map[string]bool)
	for k := range local {
		allKeys[k] = true
	}
	for k := range server {
		allKeys[k] = true
	}

	for key := range allKeys {
		localVal, localExists := local[key]
		serverVal, serverExists := server[key]

		if !localExists || !serverExists {
			// Field exists in one but not the other - potential conflict
			// Only report if both exist but are different
			if localExists && serverExists {
				if !reflect.DeepEqual(localVal, serverVal) {
					conflicts = append(conflicts, ConflictField{
						Field:       key,
						LocalValue:  localVal,
						ServerValue: serverVal,
						Resolution:  "",
					})
				}
			}
			continue
		}

		if !reflect.DeepEqual(localVal, serverVal) {
			conflicts = append(conflicts, ConflictField{
				Field:       key,
				LocalValue:  localVal,
				ServerValue: serverVal,
				Resolution:  "",
			})
		}
	}

	return len(conflicts) > 0, conflicts
}

// DefaultStrategyForEntity returns the default conflict strategy for an entity type.
func DefaultStrategyForEntity(entityType string) ConflictStrategy {
	switch entityType {
	case "transaction", "payment", "refund":
		return StrategyServerWins
	case "inventory_adjustment":
		return StrategyMerge
	case "customer":
		return StrategyMerge
	case "product":
		return StrategyLastWriteWins
	default:
		return StrategyLastWriteWins
	}
}

// deepCopyMap creates a deep copy of a map[string]interface{}.
func deepCopyMap(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	result := make(map[string]interface{}, len(m))
	for k, v := range m {
		result[k] = deepCopyValue(v)
	}
	return result
}

// deepCopyValue creates a deep copy of an interface{} value.
func deepCopyValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}

	switch val := v.(type) {
	case map[string]interface{}:
		return deepCopyMap(val)
	case []interface{}:
		result := make([]interface{}, len(val))
		for i, item := range val {
			result[i] = deepCopyValue(item)
		}
		return result
	case []map[string]interface{}:
		result := make([]map[string]interface{}, len(val))
		for i, item := range val {
			result[i] = deepCopyMap(item)
		}
		return result
	case string, int, int64, float64, bool:
		return val
	default:
		// For other types, use JSON marshal/unmarshal as fallback
		b, err := json.Marshal(val)
		if err != nil {
			return val
		}
		var result interface{}
		if err := json.Unmarshal(b, &result); err != nil {
			return val
		}
		return result
	}
}
