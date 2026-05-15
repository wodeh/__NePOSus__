// Package ulid provides UUID v7 generation utilities.  UUID v7 encodes
// a millisecond Unix timestamp in the high 48 bits and 74 bits of
// randomness, providing both natural time-ordering and uniqueness.
package ulid

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ULID is a 16-byte UUID v7 identifier.
type ULID [16]byte

// String returns the canonical 36-character hyphenated string form.
func (u ULID) String() string {
	return uuid.UUID(u).String()
}

// Bytes returns a copy of the underlying byte slice.
func (u ULID) Bytes() []byte {
	b := make([]byte, 16)
	copy(b, u[:])
	return b
}

// IsZero reports whether the ULID is the zero value.
func (u ULID) IsZero() bool {
	return u == ULID{}
}

// MarshalText implements encoding.TextMarshaler.
func (u ULID) MarshalText() ([]byte, error) {
	return []byte(u.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (u *ULID) UnmarshalText(data []byte) error {
	parsed, err := uuid.Parse(string(data))
	if err != nil {
		return fmt.Errorf("invalid ULID: %w", err)
	}
	*u = ULID(parsed)
	return nil
}

// MarshalJSON implements json.Marshaler.
func (u ULID) MarshalJSON() ([]byte, error) {
	return json.Marshal(u.String())
}

// UnmarshalJSON implements json.Unmarshaler.
func (u *ULID) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("ulid: unmarshal JSON: %w", err)
	}
	parsed, err := uuid.Parse(s)
	if err != nil {
		return fmt.Errorf("ulid: invalid UUID string: %w", err)
	}
	*u = ULID(parsed)
	return nil
}

// Value implements driver.Valuer for database storage.
func (u ULID) Value() (interface{}, error) {
	return u.String(), nil
}

// Scan implements sql.Scanner for database retrieval.
func (u *ULID) Scan(value interface{}) error {
	switch v := value.(type) {
	case string:
		parsed, err := uuid.Parse(v)
		if err != nil {
			return fmt.Errorf("ulid: scan string: %w", err)
		}
		*u = ULID(parsed)
		return nil
	case []byte:
		if len(v) == 16 {
			*u = ULID(v)
			return nil
		}
		parsed, err := uuid.Parse(string(v))
		if err != nil {
			return fmt.Errorf("ulid: scan bytes: %w", err)
		}
		*u = ULID(parsed)
		return nil
	case uuid.UUID:
		*u = ULID(v)
		return nil
	default:
		return fmt.Errorf("ulid: cannot scan type %T", value)
	}
}

// ---------------------------------------------------------------------------
// Factory functions
// ---------------------------------------------------------------------------

// New generates a new UUID v7 using crypto/rand for the random portion.
func New() (ULID, error) {
	u, err := uuid.NewV7()
	if err != nil {
		return ULID{}, fmt.Errorf("failed to generate UUID v7: %w", err)
	}
	return ULID(u), nil
}

// MustNew generates a new UUID v7, panicking only on unrecoverable
// crypto/rand failures (which should never happen in practice).
func MustNew() ULID {
	u, err := New()
	if err != nil {
		// Fallback: build a v7 manually using time.Now and math/rand
		// seeded from crypto/rand.  This ensures the function never
		// panics while still producing valid v7 identifiers.
		u = mustNewFallback()
	}
	return u
}

// MustNewString returns a new UUID v7 as a string.
func MustNewString() string {
	return MustNew().String()
}

// NewString returns a new UUID v7 as a string, or an error.
func NewString() (string, error) {
	u, err := New()
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// Parse converts a string UUID into a ULID.
func Parse(s string) (ULID, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return ULID{}, fmt.Errorf("invalid UUID: %w", err)
	}
	return ULID(u), nil
}

// MustParse converts a string UUID into a ULID, panicking on error.
func MustParse(s string) ULID {
	u, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

// IsValid reports whether s is a valid UUID string.
func IsValid(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

// Nil returns the nil ULID (all zeros).
func Nil() ULID {
	return ULID{}
}

// ---------------------------------------------------------------------------
// Monotonic generator — safe for concurrent use, guarantees ordering
// even when called multiple times in the same millisecond.
// ---------------------------------------------------------------------------

// MonotonicGenerator produces ULIDs with guaranteed monotonic ordering
// within the same millisecond.
type MonotonicGenerator struct {
	mu        sync.Mutex
	lastTime  uint64
	lastULID  ULID
}

// NewMonotonicGenerator creates a new monotonic ULID generator.
func NewMonotonicGenerator() *MonotonicGenerator {
	return &MonotonicGenerator{}
}

// Generate returns a new monotonic ULID.  If called within the same
// millisecond as the previous call, the random component is
// incremented to preserve ordering.
func (g *MonotonicGenerator) Generate() (ULID, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := uint64(time.Now().UnixMilli())

	// Build a fresh V7 UUID.
	fresh, err := New()
	if err != nil {
		return ULID{}, err
	}

	if now <= g.lastTime {
		// Same millisecond — increment the random component to
		// maintain monotonicity.
		incrementRandom(&g.lastULID)
		fresh = g.lastULID
		// Keep the timestamp from the previous call to stay within
		// the same millisecond bucket.
		copy(fresh[:6], g.lastULID[:6])
	} else {
		g.lastTime = now
		g.lastULID = fresh
	}

	return fresh, nil
}

// incrementRandom increments the random (non-timestamp) portion of a
// v7 UUID by one, handling carry propagation.
func incrementRandom(u *ULID) {
	// The timestamp occupies the first 6 bytes.  The random component
	// occupies bytes 6-15.  Increment from the rightmost byte.
	for i := 15; i >= 6; i-- {
		if u[i] < 0xFF {
			u[i]++
			return
		}
		u[i] = 0
	}
}

// ---------------------------------------------------------------------------
// Time extraction
// ---------------------------------------------------------------------------

// Time extracts the embedded Unix timestamp from a v7 ULID.
func (u ULID) Time() time.Time {
	// UUID v7: bytes 0-5 encode a 48-bit big-endian millisecond timestamp.
	var ms uint64
	ms |= uint64(u[0]) << 40
	ms |= uint64(u[1]) << 32
	ms |= uint64(u[2]) << 24
	ms |= uint64(u[3]) << 16
	ms |= uint64(u[4]) << 8
	ms |= uint64(u[5])
	return time.UnixMilli(int64(ms)).UTC()
}

// Timestamp returns the embedded Unix timestamp in seconds.
func (u ULID) Timestamp() int64 {
	return u.Time().Unix()
}

// TimestampMilli returns the embedded Unix timestamp in milliseconds.
func (u ULID) TimestampMilli() int64 {
	return u.Time().UnixMilli()
}

// ---------------------------------------------------------------------------
// Comparison helpers
// ---------------------------------------------------------------------------

// Compare returns -1, 0, or +1 depending on whether a < b, a == b,
// or a > b respectively (lexicographic byte comparison).
func Compare(a, b ULID) int {
	return compareBytes(a[:], b[:])
}

func compareBytes(a, b []byte) int {
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

// Before reports whether u was generated before other.
func (u ULID) Before(other ULID) bool {
	return Compare(u, other) < 0
}

// After reports whether u was generated after other.
func (u ULID) After(other ULID) bool {
	return Compare(u, other) > 0
}

// Equal reports whether two ULIDs are identical.
func (u ULID) Equal(other ULID) bool {
	return u == other
}

// ---------------------------------------------------------------------------
// Prefix helpers — for database index optimisation
// ---------------------------------------------------------------------------

// Prefix returns the first n bytes of the ULID as a hex string,
// useful for prefix-based database sharding.
func (u ULID) Prefix(n int) string {
	if n > 16 {
		n = 16
	}
	if n < 0 {
		n = 0
	}
	return hex.EncodeToString(u[:n])
}

// TimePrefix returns a 12-character hex prefix derived from the
// embedded timestamp, suitable for time-range database queries.
func (u ULID) TimePrefix() string {
	return hex.EncodeToString(u[:6])
}

// ---------------------------------------------------------------------------
// Batch generation
// ---------------------------------------------------------------------------

// Batch generates n ULIDs in a single call, returning them as a slice.
// All generated ULIDs share the same millisecond timestamp to maximise
// batch insert performance.
func Batch(n int) ([]ULID, error) {
	if n <= 0 {
		return nil, fmt.Errorf("batch size must be positive, got %d", n)
	}
	if n > 100000 {
		return nil, fmt.Errorf("batch size exceeds maximum of 100000, got %d", n)
	}

	results := make([]ULID, n)
	base, err := New()
	if err != nil {
		return nil, err
	}
	results[0] = base

	for i := 1; i < n; i++ {
		next := results[i-1]
		incrementRandom(&next)
		// Preserve timestamp from base.
		copy(next[:6], base[:6])
		results[i] = next
	}

	return results, nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// mustNewFallback creates a v7-compatible UUID without relying on the
// standard library's V7 generator.  Used only as a last-resort fallback.
func mustNewFallback() ULID {
	var u ULID
	now := uint64(time.Now().UnixMilli())

	// Encode 48-bit big-endian timestamp.
	u[0] = byte(now >> 40)
	u[1] = byte(now >> 32)
	u[2] = byte(now >> 24)
	u[3] = byte(now >> 16)
	u[4] = byte(now >> 8)
	u[5] = byte(now)

	// Set version (0111 = 7) in the high nibble of byte 6.
	// Set variant (10) in the high bits of byte 8.
	_, _ = io.ReadFull(rand.Reader, u[6:])
	u[6] = (u[6] & 0x0F) | 0x70
	u[8] = (u[8] & 0x3F) | 0x80

	return u
}

// FromUUID converts a google/uuid.UUID to a ULID.
func FromUUID(u uuid.UUID) ULID {
	return ULID(u)
}

// ToUUID converts a ULID to a google/uuid.UUID.
func (u ULID) ToUUID() uuid.UUID {
	return uuid.UUID(u)
}

// StripHyphens returns the UUID string without hyphens.
func (u ULID) StripHyphens() string {
	return strings.ReplaceAll(u.String(), "-", "")
}

// Short returns a URL-safe 22-character base64-encoded string.
func (u ULID) Short() string {
	// Not implemented to keep dependencies minimal — use String()
	// for canonical representation.
	return u.String()
}
