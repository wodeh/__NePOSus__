package shared

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"

	"github.com/nexus/pos/pkg/ulid"
)

// ---------------------------------------------------------------------------
// ID Generation
// ---------------------------------------------------------------------------

// GenerateID creates a new UUID v7 identifier string.
func GenerateID() string {
	return ulid.MustNew().String()
}

// GenerateIDWithPrefix creates a new ID with the given prefix (e.g., "txn_").
func GenerateIDWithPrefix(prefix string) string {
	return prefix + GenerateID()
}

// ValidateID checks whether s is a valid UUID v7 string.
func ValidateID(s string) bool {
	return ulid.IsValid(s)
}

// ---------------------------------------------------------------------------
// Password hashing with Argon2id + bcrypt fallback
// ---------------------------------------------------------------------------

// PasswordConfig holds parameters for password hashing.
type PasswordConfig struct {
	Time    uint32
	Memory  uint32
	Threads uint8
	KeyLen  uint32
}

// DefaultPasswordConfig returns sensible default Argon2id parameters.
func DefaultPasswordConfig() PasswordConfig {
	return PasswordConfig{
		Time:    1,
		Memory:  65536,
		Threads: 4,
		KeyLen:  32,
	}
}

// HashPassword generates an Argon2id hash of the password.  The returned
// string is a PHC-formatted encoded hash suitable for storage in the DB.
func HashPassword(password string) (string, error) {
	if len(password) == 0 {
		return "", fmt.Errorf("password cannot be empty")
	}
	if len(password) > 72 {
		return "", fmt.Errorf("password exceeds maximum length of 72 characters")
	}

	cfg := DefaultPasswordConfig()

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("failed to generate salt: %w", err)
	}

	hash := argon2.IDKey([]byte(password), salt, cfg.Time, cfg.Memory, cfg.Threads, cfg.KeyLen)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	encodedHash := fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, cfg.Memory, cfg.Time, cfg.Threads, b64Salt, b64Hash,
	)

	return encodedHash, nil
}

// CheckPassword compares a password against an encoded hash.  It supports
// both Argon2id (preferred) and bcrypt (legacy) hashes.
func CheckPassword(password, encodedHash string) (bool, error) {
	if len(password) == 0 || encodedHash == "" {
		return false, fmt.Errorf("password and hash are required")
	}

	// Detect hash type by prefix.
	if strings.HasPrefix(encodedHash, "$argon2id$") {
		return checkArgon2id(password, encodedHash)
	}

	// Fall back to bcrypt.
	if strings.HasPrefix(encodedHash, "$2") {
		err := bcrypt.CompareHashAndPassword([]byte(encodedHash), []byte(password))
		if err == nil {
			return true, nil
		}
		if err == bcrypt.ErrMismatchedHashAndPassword {
			return false, nil
		}
		return false, fmt.Errorf("bcrypt comparison failed: %w", err)
	}

	return false, fmt.Errorf("unsupported hash format")
}

// checkArgon2id verifies an Argon2id hash against a password.
func checkArgon2id(password, encodedHash string) (bool, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 {
		return false, fmt.Errorf("invalid argon2id hash format")
	}

	var version int
	_, err := fmt.Sscanf(parts[2], "v=%d", &version)
	if err != nil {
		return false, fmt.Errorf("invalid argon2id version: %w", err)
	}
	if version != argon2.Version {
		return false, fmt.Errorf("argon2id version mismatch: expected %d, got %d", argon2.Version, version)
	}

	var memory, timeCost uint32
	var parallelism uint8
	_, err = fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &parallelism)
	if err != nil {
		return false, fmt.Errorf("invalid argon2id parameters: %w", err)
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("failed to decode salt: %w", err)
	}

	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("failed to decode hash: %w", err)
	}

	keyLen := uint32(len(expectedHash))
	actualHash := argon2.IDKey([]byte(password), salt, timeCost, memory, parallelism, keyLen)

	if subtle.ConstantTimeCompare(expectedHash, actualHash) == 1 {
		return true, nil
	}
	return false, nil
}

// ---------------------------------------------------------------------------
// Card PAN masking
// ---------------------------------------------------------------------------

// MaskCardPAN masks all but the last 4 digits of a card number.
// It handles both with and without spaces.
func MaskCardPAN(pan string) string {
	pan = strings.ReplaceAll(pan, " ", "")
	pan = strings.ReplaceAll(pan, "-", "")
	if len(pan) <= 4 {
		return pan
	}
	return strings.Repeat("*", len(pan)-4) + pan[len(pan)-4:]
}

// MaskCardPANFormatted masks a PAN but preserves the first 6 and last 4
// digits (common for receipt display).
func MaskCardPANFormatted(pan string) string {
	pan = strings.ReplaceAll(pan, " ", "")
	pan = strings.ReplaceAll(pan, "-", "")
	if len(pan) <= 10 {
		return MaskCardPAN(pan)
	}
	return pan[:6] + strings.Repeat("*", len(pan)-10) + pan[len(pan)-4:]
}

// ---------------------------------------------------------------------------
// Idempotency key generation
// ---------------------------------------------------------------------------

// GenerateIdempotencyKey creates a unique idempotency key suitable for
// payment and mutation endpoints.
func GenerateIdempotencyKey() string {
	timestamp := time.Now().UTC().Format("20060102T150405.000")
	randomBytes := make([]byte, 8)
	_, _ = rand.Read(randomBytes)
	random := base64.RawURLEncoding.EncodeToString(randomBytes)
	return fmt.Sprintf("idemp_%s_%s", timestamp, random)
}

// IsValidIdempotencyKey validates the format of an idempotency key.
func IsValidIdempotencyKey(key string) bool {
	matched, _ := regexp.MatchString(`^idemp_\d{8}T\d{6}\.\d{3}_[A-Za-z0-9_-]+$`, key)
	return matched
}

// ---------------------------------------------------------------------------
// Pointer helpers
// ---------------------------------------------------------------------------

// Ptr returns a pointer to v.
func Ptr[T any](v T) *T {
	return &v
}

// PtrOrNil returns a pointer to v, or nil if v is the zero value.
func PtrOrNil[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

// Deref safely dereferences a pointer, returning the zero value if nil.
func Deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// DerefOr returns the dereferenced value or a default if nil.
func DerefOr[T any](p *T, def T) T {
	if p == nil {
		return def
	}
	return *p
}

// ---------------------------------------------------------------------------
// Slice helpers
// ---------------------------------------------------------------------------

// Contains reports whether slice contains value.
func Contains[T comparable](slice []T, value T) bool {
	for _, v := range slice {
		if v == value {
			return true
		}
	}
	return false
}

// ContainsFunc reports whether slice contains a value matching the predicate.
func ContainsFunc[T any](slice []T, fn func(T) bool) bool {
	for _, v := range slice {
		if fn(v) {
			return true
		}
	}
	return false
}

// Filter returns a new slice with elements matching the predicate.
func Filter[T any](slice []T, fn func(T) bool) []T {
	result := make([]T, 0, len(slice))
	for _, v := range slice {
		if fn(v) {
			result = append(result, v)
		}
	}
	return result
}

// Map transforms each element of slice using fn.
func Map[T, R any](slice []T, fn func(T) R) []R {
	result := make([]R, len(slice))
	for i, v := range slice {
		result[i] = fn(v)
	}
	return result
}

// Reduce applies a reducing function over the slice.
func Reduce[T, R any](slice []T, initial R, fn func(R, T) R) R {
	acc := initial
	for _, v := range slice {
		acc = fn(acc, v)
	}
	return acc
}

// Unique returns a deduplicated slice preserving order.
func Unique[T comparable](slice []T) []T {
	seen := make(map[T]struct{}, len(slice))
	result := make([]T, 0, len(slice))
	for _, v := range slice {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			result = append(result, v)
		}
	}
	return result
}

// Chunk splits a slice into chunks of size n (last chunk may be smaller).
func Chunk[T any](slice []T, n int) [][]T {
	if n <= 0 {
		return nil
	}
	var result [][]T
	for i := 0; i < len(slice); i += n {
		end := i + n
		if end > len(slice) {
			end = len(slice)
		}
		result = append(result, slice[i:end])
	}
	return result
}

// ---------------------------------------------------------------------------
// String helpers
// ---------------------------------------------------------------------------

// Coalesce returns the first non-empty string from the provided arguments.
func Coalesce(strs ...string) string {
	for _, s := range strs {
		if s != "" {
			return s
		}
	}
	return ""
}

// Truncate truncates s to maxLen characters, appending ellipsis if truncated.
func Truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// Slugify converts a string to a URL-friendly slug.
func Slugify(s string) string {
	s = strings.ToLower(s)
	re := regexp.MustCompile(`[^a-z0-9]+`)
	s = re.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}

// ---------------------------------------------------------------------------
// Time helpers
// ---------------------------------------------------------------------------

// NowUTC returns the current UTC time.
func NowUTC() time.Time {
	return time.Now().UTC()
}

// FormatISO8601 formats a time in ISO 8601 / RFC3339 format.
func FormatISO8601(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// StartOfDay returns the start of the day for the given time.
func StartOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// EndOfDay returns the end of the day for the given time.
func EndOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 23, 59, 59, 999999999, t.Location())
}

// ---------------------------------------------------------------------------
// JSON helpers
// ---------------------------------------------------------------------------

// ToJSONBytes marshals v to JSON bytes.
func ToJSONBytes(v interface{}) ([]byte, error) {
	return json.Marshal(v)
}

// ToJSONString marshals v to a JSON string.
func ToJSONString(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// FromJSONBytes unmarshals JSON bytes into v.
func FromJSONBytes(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

// SafeJSONMarshal marshals v to JSON, returning "null" on error.
func SafeJSONMarshal(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}
