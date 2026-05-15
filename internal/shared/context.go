package shared

import "context"

// ContextWithValue wraps context.WithValue with a type-safe key.
func ContextWithValue(ctx context.Context, key ContextKey, val string) context.Context {
	return context.WithValue(ctx, key, val)
}
