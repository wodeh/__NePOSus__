package pms

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/google/uuid"
	"github.com/sony/gobreaker"
	"go.uber.org/zap"
)

const (
	cbMaxRequests   uint32        = 5
	cbInterval      time.Duration = 30 * time.Second
	cbTimeout       time.Duration = 60 * time.Second
	backoffBase                   = 1 * time.Second
	backoffMax                    = 30 * time.Second
	backoffMaxRetries             = 3
)

// tokenResponse mirrors the OAuth2 client-credentials JSON response.
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

// NeXuSAdapter is the production adapter for the NeXuS PMS REST API.
type NeXuSAdapter struct {
	baseURL        string
	clientID       string
	clientSecret   string
	httpClient     *resty.Client
	breaker        *gobreaker.CircuitBreaker
	logger         *zap.Logger

	mu             sync.RWMutex
	accessToken    string
	tokenExpiry    time.Time
	mockMode       bool
}

// NewNeXuSAdapter creates a fully configured adapter with circuit breaker,
// exponential backoff, and optional mock mode.
func NewNeXuSAdapter(logger *zap.Logger) *NeXuSAdapter {
	baseURL := getEnv("PMS_BASE_URL", "https://pms.nexus.example.com/v1")
	clientID := getEnv("PMS_CLIENT_ID", "")
	clientSecret := getEnv("PMS_CLIENT_SECRET", "")
	mockMode := getEnv("PMS_MOCK", "false") == "true"

	httpClient := resty.New().
		SetTimeout(30 * time.Second).
		SetRetryCount(backoffMaxRetries).
		SetRetryWaitTime(backoffBase).
		SetRetryMaxWaitTime(backoffMax).
		AddRetryCondition(func(r *resty.Response, err error) bool {
			return err != nil || r.StatusCode() >= 500 || r.StatusCode() == 429
		})

	cbSettings := gobreaker.Settings{
		Name:        "nexus-pms",
		MaxRequests: cbMaxRequests,
		Interval:    cbInterval,
		Timeout:     cbTimeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
			return counts.Requests >= 3 && failureRatio >= 0.6
		},
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			logger.Info("circuit breaker state change",
				zap.String("name", name),
				zap.String("from", from.String()),
				zap.String("to", to.String()),
			)
		},
	}

	return &NeXuSAdapter{
		baseURL:      baseURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		httpClient:   httpClient,
		breaker:      gobreaker.NewCircuitBreaker(cbSettings),
		logger:       logger,
		mockMode:     mockMode,
	}
}

// Name returns the adapter name.
func (a *NeXuSAdapter) Name() string { return "NeXuS PMS" }

// Version returns the adapter version.
func (a *NeXuSAdapter) Version() string { return "1.0.0" }

// Authenticate performs OAuth2 client-credentials flow.
func (a *NeXuSAdapter) Authenticate(ctx context.Context) error {
	if a.mockMode {
		a.mu.Lock()
		a.accessToken = "mock-token-" + uuid.New().String()
		a.tokenExpiry = time.Now().Add(1 * time.Hour)
		a.mu.Unlock()
		a.logger.Info("mock authentication succeeded")
		return nil
	}

	if a.clientID == "" || a.clientSecret == "" {
		return fmt.Errorf("%w: client_id and client_secret required", ErrAuthFailed)
	}

	resp, err := a.httpClient.R().
		SetContext(ctx).
		SetFormData(map[string]string{
			"grant_type":    "client_credentials",
			"client_id":     a.clientID,
			"client_secret": a.clientSecret,
		}).
		SetResult(&tokenResponse{}).
		Post(a.baseURL + "/oauth/token")

	if err != nil {
		a.logger.Error("oauth token request failed", zap.Error(err))
		return fmt.Errorf("%w: %v", ErrAuthFailed, err)
	}

	if resp.IsError() {
		a.logger.Error("oauth token request returned error",
			zap.Int("status", resp.StatusCode()),
			zap.String("body", string(resp.Body())),
		)
		return fmt.Errorf("%w: HTTP %d", ErrAuthFailed, resp.StatusCode())
	}

	token := resp.Result().(*tokenResponse)
	a.mu.Lock()
	a.accessToken = token.AccessToken
	a.tokenExpiry = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second).Add(-2 * time.Minute)
	a.mu.Unlock()

	a.logger.Info("oauth authentication succeeded", zap.String("token_type", token.TokenType))
	return nil
}

// token returns the current access token, refreshing if necessary.
func (a *NeXuSAdapter) token(ctx context.Context) (string, error) {
	a.mu.RLock()
	tok := a.accessToken
	exp := a.tokenExpiry
	a.mu.RUnlock()

	if tok != "" && time.Now().Before(exp) {
		return tok, nil
	}

	if err := a.Authenticate(ctx); err != nil {
		return "", err
	}

	a.mu.RLock()
	tok = a.accessToken
	a.mu.RUnlock()
	return tok, nil
}

// execute wraps the given function with circuit breaker and offline fallback logic.
func (a *NeXuSAdapter) execute(ctx context.Context, fn func() error) error {
	if a.mockMode {
		return fn()
	}

	_, err := a.breaker.Execute(func() (interface{}, error) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		tok, err := a.token(ctx)
		if err != nil {
			return nil, err
		}
		a.httpClient.SetAuthToken(tok)
		return nil, fn()
	})

	if err != nil {
		if err == gobreaker.ErrOpenState {
			return fmt.Errorf("%w: circuit breaker open", ErrPMSUnavailable)
		}
		if err == gobreaker.ErrTooManyRequests {
			return fmt.Errorf("%w: too many requests", ErrPMSUnavailable)
		}
	}
	return err
}

// GetFolios retrieves folios from the PMS with filtering and pagination.
func (a *NeXuSAdapter) GetFolios(ctx context.Context, filter FolioFilter) ([]Folio, int, error) {
	if a.mockMode {
		return a.mockFolios(filter), 1, nil
	}

	var result struct {
		Data  []Folio `json:"data"`
		Total int     `json:"total"`
	}

	err := a.execute(ctx, func() error {
		params := map[string]string{}
		if filter.RoomNumber != "" {
			params["room_number"] = filter.RoomNumber
		}
		if filter.GuestName != "" {
			params["guest_name"] = filter.GuestName
		}
		if filter.PropertyID != "" {
			params["property_id"] = filter.PropertyID
		}
		if filter.Limit > 0 {
			params["limit"] = fmt.Sprintf("%d", filter.Limit)
		}
		if filter.Offset > 0 {
			params["offset"] = fmt.Sprintf("%d", filter.Offset)
		}
		if len(filter.Status) > 0 {
			for _, s := range filter.Status {
				params["status"] = string(s)
			}
		}

		resp, err := a.httpClient.R().
			SetContext(ctx).
			SetQueryParams(params).
			SetResult(&result).
			Get(a.baseURL + "/folios")
		if err != nil {
			return err
		}
		if resp.IsError() {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode(), string(resp.Body()))
		}
		return nil
	})

	if err != nil {
		a.logger.Error("get folios failed", zap.Error(err))
		return nil, 0, err
	}

	return result.Data, result.Total, nil
}

// GetFolio fetches a single folio by ID.
func (a *NeXuSAdapter) GetFolio(ctx context.Context, folioID string) (*Folio, error) {
	if a.mockMode {
		folios, _, _ := a.GetFolios(ctx, FolioFilter{Limit: 100})
		for _, f := range folios {
			if f.ID == folioID || f.PMSReference == folioID {
				return &f, nil
			}
		}
		return nil, ErrFolioNotFound
	}

	var folio Folio
	err := a.execute(ctx, func() error {
		resp, err := a.httpClient.R().
			SetContext(ctx).
			SetResult(&folio).
			Get(a.baseURL + "/folios/" + folioID)
		if err != nil {
			return err
		}
		if resp.StatusCode() == 404 {
			return ErrFolioNotFound
		}
		if resp.IsError() {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode(), string(resp.Body()))
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return &folio, nil
}

// GetGuestByRoom returns the active guest for a room.
func (a *NeXuSAdapter) GetGuestByRoom(ctx context.Context, roomNumber string) (*Guest, error) {
	if a.mockMode {
		guests, _, _ := a.SearchGuests(ctx, GuestFilter{RoomNumber: roomNumber, Limit: 1})
		if len(guests) > 0 {
			return &guests[0], nil
		}
		return nil, ErrGuestNotFound
	}

	var guest Guest
	err := a.execute(ctx, func() error {
		resp, err := a.httpClient.R().
			SetContext(ctx).
			SetQueryParam("room_number", roomNumber).
			SetQueryParam("status", string(GuestStatusCheckedIn)).
			SetResult(&guest).
			Get(a.baseURL + "/guests/active")
		if err != nil {
			return err
		}
		if resp.StatusCode() == 404 {
			return ErrGuestNotFound
		}
		if resp.IsError() {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode(), string(resp.Body()))
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return &guest, nil
}

// SearchGuests searches guests by name, email, or room.
func (a *NeXuSAdapter) SearchGuests(ctx context.Context, filter GuestFilter) ([]Guest, int, error) {
	if a.mockMode {
		return a.mockGuests(filter), 2, nil
	}

	var result struct {
		Data  []Guest `json:"data"`
		Total int     `json:"total"`
	}

	err := a.execute(ctx, func() error {
		params := map[string]string{}
		if filter.RoomNumber != "" {
			params["room_number"] = filter.RoomNumber
		}
		if filter.Name != "" {
			params["name"] = filter.Name
		}
		if filter.Email != "" {
			params["email"] = filter.Email
		}
		if filter.FolioID != "" {
			params["folio_id"] = filter.FolioID
		}
		if filter.Limit > 0 {
			params["limit"] = fmt.Sprintf("%d", filter.Limit)
		}
		if filter.Offset > 0 {
			params["offset"] = fmt.Sprintf("%d", filter.Offset)
		}

		resp, err := a.httpClient.R().
			SetContext(ctx).
			SetQueryParams(params).
			SetResult(&result).
			Get(a.baseURL + "/guests/search")
		if err != nil {
			return err
		}
		if resp.IsError() {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode(), string(resp.Body()))
		}
		return nil
	})

	if err != nil {
		return nil, 0, err
	}
	return result.Data, result.Total, nil
}

// PostChargeToFolio posts a charge with idempotency key. On PMS failure, it falls
// back to the offline sync queue so the charge can be retried later.
func (a *NeXuSAdapter) PostChargeToFolio(ctx context.Context, req ChargeRequest) (*FolioCharge, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	if req.IdempotencyKey == "" {
		req.IdempotencyKey = uuid.New().String()
	}

	charge := &FolioCharge{
		ID:             uuid.New().String(),
		FolioID:        req.FolioID,
		IdempotencyKey: req.IdempotencyKey,
		Description:    req.Description,
		Amount:         req.Amount,
		Quantity:       req.Quantity,
		Total:          req.Amount * float64(req.Quantity),
		Category:       req.Category,
		RevenueCode:    req.RevenueCode,
		OutletID:       req.OutletID,
		Status:         ChargeStatusPending,
		CreatedAt:      time.Now(),
	}

	if a.mockMode {
		now := time.Now()
		charge.Status = ChargeStatusPosted
		charge.PMSReference = "MOCK-CHG-" + uuid.New().String()[:8]
		charge.PostedAt = &now
		a.logger.Info("mock charge posted",
			zap.String("folio_id", req.FolioID),
			zap.Float64("amount", req.Amount),
		)
		return charge, nil
	}

	postErr := a.execute(ctx, func() error {
		body := map[string]interface{}{
			"folio_id":        req.FolioID,
			"description":     req.Description,
			"amount":          req.Amount,
			"quantity":        req.Quantity,
			"total":           charge.Total,
			"category":        req.Category,
			"revenue_code":    req.RevenueCode,
			"outlet_id":       req.OutletID,
			"idempotency_key": req.IdempotencyKey,
		}
		if req.StaffID != "" {
			body["staff_id"] = req.StaffID
		}

		resp, err := a.httpClient.R().
			SetContext(ctx).
			SetBody(body).
			SetResult(charge).
			Post(a.baseURL + "/folios/" + req.FolioID + "/charges")
		if err != nil {
			return err
		}
		if resp.StatusCode() == 409 {
			return ErrDuplicateCharge
		}
		if resp.IsError() {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode(), string(resp.Body()))
		}
		charge.Status = ChargeStatusPosted
		now := time.Now()
		charge.PostedAt = &now
		return nil
	})

	if postErr != nil {
		a.logger.Warn("charge post failed, queuing offline",
			zap.Error(postErr),
			zap.String("folio_id", req.FolioID),
			zap.String("idempotency_key", req.IdempotencyKey),
		)
		charge.Status = ChargeStatusQueued
		charge.ErrorMessage = postErr.Error()
		// The caller (FolioService) is responsible for persisting to the sync queue.
		return charge, postErr
	}

	return charge, nil
}

// SyncGuests performs a full or incremental guest synchronization.
func (a *NeXuSAdapter) SyncGuests(ctx context.Context, incremental bool, progress chan<- SyncProgress) error {
	defer close(progress)

	prog := SyncProgress{
		ID:        uuid.New().String(),
		StartedAt: time.Now(),
		Status:    "running",
	}

	if a.mockMode {
		prog.TotalRecords = 2
		for i := 0; i < 2; i++ {
			prog.Processed++
			prog.Inserted++
			progress <- prog
		}
		now := time.Now()
		prog.CompletedAt = &now
		prog.Status = "completed"
		progress <- prog
		return nil
	}

	var since *time.Time
	if incremental {
		t := time.Now().Add(-1 * time.Hour)
		since = &t
	}

	offset := 0
	limit := 100
	for {
		select {
		case <-ctx.Done():
			prog.Status = "cancelled"
			progress <- prog
			return ctx.Err()
		default:
		}

		var batch struct {
			Data  []Guest `json:"data"`
			Total int     `json:"total"`
		}

		err := a.execute(ctx, func() error {
			params := map[string]string{
				"limit":  fmt.Sprintf("%d", limit),
				"offset": fmt.Sprintf("%d", offset),
			}
			if since != nil {
				params["since"] = since.Format(time.RFC3339)
			}

			resp, err := a.httpClient.R().
				SetContext(ctx).
				SetQueryParams(params).
				SetResult(&batch).
				Get(a.baseURL + "/guests")
			if err != nil {
				return err
			}
			if resp.IsError() {
				return fmt.Errorf("HTTP %d", resp.StatusCode())
			}
			return nil
		})

		if err != nil {
			prog.Status = "failed"
			prog.Errors = append(prog.Errors, err.Error())
			progress <- prog
			return err
		}

		if prog.TotalRecords == 0 {
			prog.TotalRecords = batch.Total
		}

		for _, g := range batch.Data {
			prog.Processed++
			// In production, persist via repository.
			if g.LastSyncAt == nil {
				prog.Inserted++
			} else {
				prog.Updated++
			}
		}

		progress <- prog

		if len(batch.Data) < limit {
			break
		}
		offset += limit
	}

	now := time.Now()
	prog.CompletedAt = &now
	prog.Status = "completed"
	progress <- prog

	return nil
}

// HandleWebhook processes incoming PMS webhook events.
func (a *NeXuSAdapter) HandleWebhook(ctx context.Context, payload []byte, headers map[string]string) (string, map[string]interface{}, error) {
	eventType := headers["X-Nexus-Event-Type"]
	if eventType == "" {
		eventType = headers["x-nexus-event-type"]
	}
	if eventType == "" {
		return "", nil, fmt.Errorf("%w: missing X-Nexus-Event-Type header", ErrWebhookInvalid)
	}

	var data map[string]interface{}
	if err := json.Unmarshal(payload, &data); err != nil {
		return "", nil, fmt.Errorf("%w: %v", ErrWebhookInvalid, err)
	}

	switch eventType {
	case "guest.checkin", "guest.checkout", "guest.updated",
		"folio.charge_posted", "folio.closed":
		a.logger.Info("webhook received",
			zap.String("event_type", eventType),
			zap.String("payload", string(payload)),
		)
		return eventType, data, nil
	default:
		return eventType, data, fmt.Errorf("%w: %s", ErrWebhookTypeUnknown, eventType)
	}
}

// mock helpers

func (a *NeXuSAdapter) mockFolios(filter FolioFilter) []Folio {
	now := time.Now()
	folios := []Folio{
		{
			ID:            "FOL-001",
			PMSReference:  "NEX-2024-0001",
			GuestID:       "GST-001",
			GuestName:     "John Smith",
			RoomNumber:    "101",
			ReservationID: "RES-001",
			Status:        FolioStatusCheckedIn,
			Balance:       450.00,
			CreditLimit:   1000.00,
			Currency:      "USD",
			CheckIn:       &now,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		{
			ID:            "FOL-002",
			PMSReference:  "NEX-2024-0002",
			GuestID:       "GST-002",
			GuestName:     "Jane Doe",
			RoomNumber:    "205",
			ReservationID: "RES-002",
			Status:        FolioStatusCheckedIn,
			Balance:       120.50,
			CreditLimit:   500.00,
			Currency:      "USD",
			CheckIn:       &now,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
	}

	var result []Folio
	for _, f := range folios {
		if filter.RoomNumber != "" && f.RoomNumber != filter.RoomNumber {
			continue
		}
		if filter.GuestName != "" && f.GuestName != filter.GuestName {
			continue
		}
		if len(filter.Status) > 0 {
			match := false
			for _, s := range filter.Status {
				if f.Status == s {
					match = true
					break
				}
			}
			if !match {
				continue
			}
		}
		result = append(result, f)
	}
	return result
}

func (a *NeXuSAdapter) mockGuests(filter GuestFilter) []Guest {
	now := time.Now()
	guests := []Guest{
		{
			ID:           "GST-001",
			PMSReference: "NEX-G-001",
			Salutation:   "Mr.",
			FirstName:    "John",
			LastName:     "Smith",
			Email:        "john.smith@example.com",
			Phone:        "+1-555-0101",
			Language:     "en",
			VIPCode:      "GOLD",
			RoomNumber:   "101",
			FolioID:      "FOL-001",
			Status:       GuestStatusCheckedIn,
			LastSyncAt:   &now,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
		{
			ID:           "GST-002",
			PMSReference: "NEX-G-002",
			Salutation:   "Ms.",
			FirstName:    "Jane",
			LastName:     "Doe",
			Email:        "jane.doe@example.com",
			Phone:        "+1-555-0102",
			Language:     "en",
			VIPCode:      "SILVER",
			RoomNumber:   "205",
			FolioID:      "FOL-002",
			Status:       GuestStatusCheckedIn,
			LastSyncAt:   &now,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
	}

	var result []Guest
	for _, g := range guests {
		if filter.RoomNumber != "" && g.RoomNumber != filter.RoomNumber {
			continue
		}
		if filter.Name != "" && g.FullName() != filter.Name {
			continue
		}
		if filter.Email != "" && g.Email != filter.Email {
			continue
		}
		if filter.FolioID != "" && g.FolioID != filter.FolioID {
			continue
		}
		if len(filter.Status) > 0 {
			match := false
			for _, s := range filter.Status {
				if g.Status == s {
					match = true
					break
				}
			}
			if !match {
				continue
			}
		}
		result = append(result, g)
	}
	return result
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
