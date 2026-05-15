// Package pagination provides offset- and cursor-based pagination helpers
// for database queries and HTTP API responses.
package pagination

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// Offset-based pagination
// ---------------------------------------------------------------------------

// Page represents offset-based pagination parameters and metadata.
type Page struct {
	// Number is the 1-based page number.
	Number int `json:"page"`

	// Size is the number of items per page.
	Size int `json:"page_size"`

	// Total is the total number of items across all pages.
	Total int64 `json:"total"`

	// TotalPages is the computed total number of pages.
	TotalPages int64 `json:"total_pages"`

	// HasNext reports whether a next page exists.
	HasNext bool `json:"has_next"`

	// HasPrev reports whether a previous page exists.
	HasPrev bool `json:"has_prev"`
}

// Default values for page size.
const (
	DefaultPageSize = 20
	MinPageSize     = 1
	MaxPageSize     = 100
)

// NewPage creates a validated Page from raw request parameters.
func NewPage(pageNum, pageSize int) *Page {
	if pageNum < 1 {
		pageNum = 1
	}
	if pageSize < MinPageSize {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return &Page{
		Number:     pageNum,
		Size:       pageSize,
		Total:      0,
		TotalPages: 0,
		HasNext:    false,
		HasPrev:    false,
	}
}

// NewPageFromStrings creates a Page from string query parameters,
// applying defaults when values are missing or invalid.
func NewPageFromStrings(pageStr, sizeStr string) *Page {
	pageNum, _ := strconv.Atoi(pageStr)
	pageSize, _ := strconv.Atoi(sizeStr)
	return NewPage(pageNum, pageSize)
}

// Offset returns the SQL OFFSET value.
func (p *Page) Offset() int {
	if p == nil {
		return 0
	}
	return (p.Number - 1) * p.Size
}

// Limit returns the SQL LIMIT value.
func (p *Page) Limit() int {
	if p == nil || p.Size < 1 {
		return DefaultPageSize
	}
	return p.Size
}

// SetTotal computes derived fields (TotalPages, HasNext, HasPrev) from
// the total item count.
func (p *Page) SetTotal(total int64) *Page {
	p.Total = total
	if total <= 0 {
		p.TotalPages = 0
		p.HasNext = false
		p.HasPrev = p.Number > 1
		return p
	}
	p.TotalPages = int64(math.Ceil(float64(total) / float64(p.Size)))
	if p.TotalPages < 1 {
		p.TotalPages = 1
	}
	p.HasNext = int64(p.Number) < p.TotalPages
	p.HasPrev = p.Number > 1
	return p
}

// NextPage returns a new Page for the next page, or nil if there is none.
func (p *Page) NextPage() *Page {
	if !p.HasNext {
		return nil
	}
	next := *p
	next.Number++
	next.HasPrev = true
	next.HasNext = int64(next.Number) < next.TotalPages
	return &next
}

// PrevPage returns a new Page for the previous page, or nil if there is none.
func (p *Page) PrevPage() *Page {
	if !p.HasPrev {
		return nil
	}
	prev := *p
	prev.Number--
	prev.HasNext = true
	prev.HasPrev = prev.Number > 1
	return &prev
}

// SliceBounds returns the start and end indices for slicing an
// in-memory slice, clamped to the slice length.
func (p *Page) SliceBounds(sliceLen int) (start, end int) {
	start = p.Offset()
	if start > sliceLen {
		start = sliceLen
	}
	end = start + p.Size
	if end > sliceLen {
		end = sliceLen
	}
	return start, end
}

// ---------------------------------------------------------------------------
// Cursor-based pagination
// ---------------------------------------------------------------------------

// CursorPage represents cursor-based pagination parameters.
type CursorPage struct {
	// Cursor is the opaque cursor string from the client.
	Cursor string `json:"cursor,omitempty"`

	// Size is the number of items to return.
	Size int `json:"page_size"`

	// Direction is "next" or "prev".
	Direction string `json:"direction,omitempty"`
}

// NewCursorPage creates a validated CursorPage from request parameters.
func NewCursorPage(cursor string, size int, direction string) *CursorPage {
	if size < MinPageSize {
		size = DefaultPageSize
	}
	if size > MaxPageSize {
		size = MaxPageSize
	}
	if direction != "prev" {
		direction = "next"
	}
	return &CursorPage{
		Cursor:    cursor,
		Size:      size,
		Direction: direction,
	}
}

// HasCursor reports whether a cursor was provided.
func (cp *CursorPage) HasCursor() bool {
	return cp != nil && cp.Cursor != ""
}

// CursorData holds the decoded cursor components.
type CursorData struct {
	ID         string
	SortValue  string
	SortColumn string
	Direction  string
}

// EncodeCursor creates a URL-safe cursor string from an ID and sort value.
func EncodeCursor(id, sortValue string) string {
	if id == "" {
		return ""
	}
	raw := fmt.Sprintf("%s|%s", id, sortValue)
	return base64Encode(raw)
}

// DecodeCursor extracts ID and sort value from a cursor string.
func DecodeCursor(cursor string) (id, sortValue string, err error) {
	if cursor == "" {
		return "", "", nil
	}
	decoded, err := base64Decode(cursor)
	if err != nil {
		return "", "", fmt.Errorf("invalid cursor encoding: %w", err)
	}
	parts := strings.SplitN(decoded, "|", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid cursor format")
	}
	return parts[0], parts[1], nil
}

// EncodeCursorFull creates a cursor with an additional sort column name.
func EncodeCursorFull(id, sortValue, sortColumn, direction string) string {
	raw := fmt.Sprintf("%s|%s|%s|%s", id, sortValue, sortColumn, direction)
	return base64Encode(raw)
}

// DecodeCursorFull extracts all components from a full cursor string.
func DecodeCursorFull(cursor string) (*CursorData, error) {
	if cursor == "" {
		return nil, nil
	}
	decoded, err := base64Decode(cursor)
	if err != nil {
		return nil, fmt.Errorf("invalid cursor: %w", err)
	}
	parts := strings.Split(decoded, "|")
	if len(parts) < 2 {
		return nil, fmt.Errorf("invalid cursor format: need at least 2 parts")
	}
	data := &CursorData{
		ID:        parts[0],
		SortValue: parts[1],
	}
	if len(parts) > 2 {
		data.SortColumn = parts[2]
	}
	if len(parts) > 3 {
		data.Direction = parts[3]
	}
	return data, nil
}

// CursorResult wraps paginated data with cursor information.
type CursorResult struct {
	Data       interface{} `json:"data"`
	NextCursor string      `json:"next_cursor,omitempty"`
	PrevCursor string      `json:"prev_cursor,omitempty"`
	HasMore    bool        `json:"has_more"`
	Total      int64       `json:"total,omitempty"`
}

// NewCursorResult creates a CursorResult with the appropriate cursors.
func NewCursorResult(data interface{}, items []Cursorable, hasMore bool, total int64) CursorResult {
	result := CursorResult{
		Data:    data,
		HasMore: hasMore,
		Total:   total,
	}
	if len(items) > 0 {
		result.NextCursor = items[len(items)-1].Cursor()
	}
	if len(items) > 0 {
		result.PrevCursor = items[0].Cursor()
	}
	return result
}

// Cursorable is the interface that items must implement for cursor pagination.
type Cursorable interface {
	Cursor() string
}

// ---------------------------------------------------------------------------
// Sort and order helpers
// ---------------------------------------------------------------------------

// SortOrder represents a sort direction.
type SortOrder string

const (
	SortAsc  SortOrder = "ASC"
	SortDesc SortOrder = "DESC"
)

// SortField represents a single sort criterion.
type SortField struct {
	Column    string    `json:"column"`
	Direction SortOrder `json:"direction"`
}

// ParseSort parses a comma-separated sort string (e.g., "name:asc,created_at:desc")
// into a slice of SortField.
func ParseSort(sortStr string) []SortField {
	if sortStr == "" {
		return nil
	}
	var result []SortField
	for _, part := range strings.Split(sortStr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		sf := SortField{
			Direction: SortAsc,
		}
		if idx := strings.LastIndex(part, ":"); idx > 0 {
			sf.Column = strings.TrimSpace(part[:idx])
			dir := strings.ToLower(strings.TrimSpace(part[idx+1:]))
			if dir == "desc" || dir == "descending" || dir == "-" {
				sf.Direction = SortDesc
			}
		} else if strings.HasPrefix(part, "-") {
			sf.Column = strings.TrimSpace(part[1:])
			sf.Direction = SortDesc
		} else if strings.HasPrefix(part, "+") {
			sf.Column = strings.TrimSpace(part[1:])
			sf.Direction = SortAsc
		} else {
			sf.Column = part
		}
		result = append(result, sf)
	}
	return result
}

// ToOrderClause converts SortField slice to a SQL ORDER BY clause.
func ToOrderClause(fields []SortField) string {
	if len(fields) == 0 {
		return ""
	}
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = fmt.Sprintf("%s %s", sanitizeColumn(f.Column), f.Direction)
	}
	return "ORDER BY " + strings.Join(parts, ", ")
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// base64Encode encodes a string using a URL-safe base64 variant
// (no padding, hyphen + underscore alphabet).
func base64Encode(s string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	var result strings.Builder
	var buf uint32
	var bufLen int

	for _, b := range []byte(s) {
		buf = (buf << 8) | uint32(b)
		bufLen += 8
		for bufLen >= 6 {
			bufLen -= 6
			idx := (buf >> bufLen) & 0x3F
			result.WriteByte(alphabet[idx])
		}
	}

	if bufLen > 0 {
		buf <<= 6 - bufLen
		idx := buf & 0x3F
		result.WriteByte(alphabet[idx])
	}

	return result.String()
}

// base64Decode decodes a URL-safe base64 string (no padding).
func base64Decode(s string) (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	decodeMap := make(map[byte]uint32, 64)
	for i := 0; i < len(alphabet); i++ {
		decodeMap[alphabet[i]] = uint32(i)
	}

	var buf uint32
	var bufLen int
	var result strings.Builder

	for i := 0; i < len(s); i++ {
		v, ok := decodeMap[s[i]]
		if !ok {
			return "", fmt.Errorf("invalid base64 character: %q", s[i])
		}
		buf = (buf << 6) | v
		bufLen += 6
		for bufLen >= 8 {
			bufLen -= 8
			result.WriteByte(byte((buf >> bufLen) & 0xFF))
		}
	}

	return result.String(), nil
}

// sanitizeColumn ensures a column name contains only safe characters.
func sanitizeColumn(name string) string {
	var result strings.Builder
	for i, r := range name {
		if i == 0 && r >= '0' && r <= '9' {
			result.WriteRune('_')
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			result.WriteRune(r)
		}
	}
	return result.String()
}
