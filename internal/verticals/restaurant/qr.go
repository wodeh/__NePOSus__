package restaurant

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// QRSessionRepository manages QR code session tokens.
type QRSessionRepository interface {
	StoreSession(ctx context.Context, sessionToken string, data *QRCodeData, ttl time.Duration) error
	GetSession(ctx context.Context, sessionToken string) (*QRCodeData, error)
	DeleteSession(ctx context.Context, sessionToken string) error
}

// qrService handles QR code generation and session management for table ordering.
type qrService struct {
	repo      QRSessionRepository
	tableSvc  *tableService
	orderSvc  *orderService
	baseURL   string
	logger    *zap.Logger
}

// newQRService creates a QR code service.
func newQRService(repo QRSessionRepository, tableSvc *tableService, orderSvc *orderService, baseURL string, logger *zap.Logger) *qrService {
	if baseURL == "" {
		baseURL = "https://order.nexus.example.com"
	}
	return &qrService{
		repo:     repo,
		tableSvc: tableSvc,
		orderSvc: orderSvc,
		baseURL:  baseURL,
		logger:   logger,
	}
}

// GenerateQRCode creates a QR code data payload for a table.
// The returned QRCodeData can be serialized to JSON and encoded into a QR image.
func (s *qrService) GenerateQRCode(ctx context.Context, tableID string) (*QRCodeData, error) {
	table, err := s.tableSvc.GetTable(ctx, tableID)
	if err != nil {
		return nil, fmt.Errorf("generate QR code: %w", err)
	}
	if table == nil {
		return nil, fmt.Errorf("table %s not found", tableID)
	}

	// Generate a secure random session token.
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("generate session token: %w", err)
	}
	sessionToken := base64.URLEncoding.EncodeToString(tokenBytes)

	// Session valid for 4 hours.
	expiresAt := time.Now().Add(4 * time.Hour)

	qrData := &QRCodeData{
		TableID:      tableID,
		TableNumber:  table.Number,
		PropertyID:   table.PropertyID,
		OutletID:     table.OutletID,
		BaseURL:      s.baseURL,
		SessionToken: sessionToken,
		ExpiresAt:    expiresAt,
	}

	// Store session server-side.
	if err := s.repo.StoreSession(ctx, sessionToken, qrData, 4*time.Hour); err != nil {
		return nil, fmt.Errorf("store QR session: %w", err)
	}

	s.logger.Info("QR code generated",
		zap.String("table_id", tableID),
		zap.String("table_number", table.Number),
		zap.Time("expires_at", expiresAt),
	)

	return qrData, nil
}

// ValidateQRSession validates a QR code session token and returns the associated data.
func (s *qrService) ValidateQRSession(ctx context.Context, sessionToken string) (*QRCodeData, error) {
	if sessionToken == "" {
		return nil, fmt.Errorf("session token is required")
	}

	data, err := s.repo.GetSession(ctx, sessionToken)
	if err != nil {
		return nil, fmt.Errorf("validate QR session: %w", err)
	}
	if data == nil {
		return nil, fmt.Errorf("invalid or expired session token")
	}

	if time.Now().After(data.ExpiresAt) {
		_ = s.repo.DeleteSession(ctx, sessionToken)
		return nil, fmt.Errorf("QR session has expired")
	}

	return data, nil
}

// CreateOrderFromQR creates a restaurant order from a validated QR session.
func (s *qrService) CreateOrderFromQR(ctx context.Context, qrData *QRCodeData, items []OrderItem) (*Order, error) {
	if qrData == nil {
		return nil, fmt.Errorf("QR data is required")
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("at least one item is required")
	}

	// Validate the session is still active.
	_, err := s.ValidateQRSession(ctx, qrData.SessionToken)
	if err != nil {
		return nil, fmt.Errorf("QR session invalid: %w", err)
	}

	// Create the order linked to the table from QR data.
	order := &Order{
		ID:         uuid.New().String(),
		TableID:    &qrData.TableID,
		TableNumber: qrData.TableNumber,
		GuestCount:  1, // Default for QR orders, can be updated later.
		OrderType:  OrderTypeDineIn,
		Status:     OrderStatusOpen,
		Items:      items,
		Currency:   "USD",
		PropertyID: qrData.PropertyID,
		OutletID:   qrData.OutletID,
		Notes:      fmt.Sprintf("QR order - Table %s", qrData.TableNumber),
	}

	created, err := s.orderSvc.CreateOrder(ctx, order)
	if err != nil {
		return nil, fmt.Errorf("create order from QR: %w", err)
	}

	s.logger.Info("order created from QR",
		zap.String("order_id", created.ID),
		zap.String("table_id", qrData.TableID),
		zap.String("table_number", qrData.TableNumber),
		zap.Int("item_count", len(items)),
	)

	return created, nil
}

// GenerateQRPayloadJSON returns the JSON payload to embed in a QR code image.
func (s *qrService) GenerateQRPayloadJSON(qrData *QRCodeData) (string, error) {
	payload := map[string]interface{}{
		"t": qrData.TableID,        // table_id
		"s": qrData.SessionToken,   // session token
		"u": qrData.BaseURL,        // base URL
		"e": qrData.ExpiresAt.Unix(), // expiry timestamp
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal QR payload: %w", err)
	}

	return string(jsonBytes), nil
}

// GetOrderingURL returns the full URL a guest should open after scanning the QR code.
func (s *qrService) GetOrderingURL(qrData *QRCodeData) string {
	return fmt.Sprintf("%s/menu?t=%s&s=%s",
		qrData.BaseURL,
		qrData.TableID,
		qrData.SessionToken,
	)
}

// RotateSessionToken generates a new session token for an existing table session,
// invalidating the old one. Call this periodically for security.
func (s *qrService) RotateSessionToken(ctx context.Context, oldToken string) (*QRCodeData, error) {
	oldData, err := s.repo.GetSession(ctx, oldToken)
	if err != nil {
		return nil, fmt.Errorf("rotate session: %w", err)
	}
	if oldData == nil {
		return nil, fmt.Errorf("old session not found")
	}

	// Delete old session.
	_ = s.repo.DeleteSession(ctx, oldToken)

	// Generate a new one for the same table.
	return s.GenerateQRCode(ctx, oldData.TableID)
}
