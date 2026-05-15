package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"
)

// AdyenGateway implements the Gateway interface for Adyen.
type AdyenGateway struct {
	apiKey        string
	merchantAccount string
	apiEndpoint   string
	testMode      bool
	logger        *zap.Logger
	webhookSecret string
	httpClient    *http.Client
}

// NewAdyenGateway creates a new Adyen gateway adapter.
func NewAdyenGateway(apiKey, merchantAccount string, testMode bool, logger *zap.Logger) (*AdyenGateway, error) {
	if apiKey == "" {
		return nil, errors.New("Adyen API key is required")
	}
	if merchantAccount == "" {
		return nil, errors.New("Adyen merchant account is required")
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	endpoint := "https://pal-live.adyen.com/pal/servlet/Payment/v68"
	if testMode {
		endpoint = "https://pal-test.adyen.com/pal/servlet/Payment/v68"
	}

	return &AdyenGateway{
		apiKey:          apiKey,
		merchantAccount: merchantAccount,
		apiEndpoint:     endpoint,
		testMode:        testMode,
		logger:          logger,
		httpClient:      &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// Adyen API request/response types.
type adyenPaymentRequest struct {
	MerchantAccount string                    `json:"merchantAccount"`
	Amount          adyenAmount               `json:"amount"`
	Reference       string                    `json:"reference"`
	PaymentMethod   adyenPaymentMethod        `json:"paymentMethod"`
	ShopperReference string                   `json:"shopperReference,omitempty"`
	ShopperEmail    string                    `json:"shopperEmail,omitempty"`
	ShopperIP       string                    `json:"shopperIP,omitempty"`
	ReturnURL       string                    `json:"returnUrl,omitempty"`
	Channel         string                    `json:"channel"`
	Metadata        map[string]string         `json:"metadata,omitempty"`
	BrowserInfo     *adyenBrowserInfo         `json:"browserInfo,omitempty"`
}

type adyenAmount struct {
	Currency string `json:"currency"`
	Value    int64  `json:"value"`
}

type adyenPaymentMethod struct {
	Type        string `json:"type"`
	Number      string `json:"number,omitempty"`
	ExpiryMonth string `json:"expiryMonth,omitempty"`
	ExpiryYear  string `json:"expiryYear,omitempty"`
	HolderName  string `json:"holderName,omitempty"`
	CVC         string `json:"cvc,omitempty"`
	EncryptedJSON string `json:"encryptedCardNumber,omitempty"`
	StoredPaymentMethodID string `json:`
}

type adyenBrowserInfo struct {
	UserAgent string `json:"userAgent"`
	AcceptHeader string `json:"acceptHeader"`
}

type adyenPaymentResponse struct {
	ResultCode        string            `json:"resultCode"`
	PSPReference      string            `json:"pspReference"`
	MerchantReference string            `json:"merchantReference"`
	RefusalReason     string            `json:"refusalReason,omitempty"`
	RefusalReasonCode string            `json:"refusalReasonCode,omitempty"`
	Action            *adyenAction      `json:"action,omitempty"`
	PaymentMethod     adyenPaymentMethodDetail `json:"paymentMethod,omitempty"`
}

type adyenPaymentMethodDetail struct {
	Type      string `json:"type"`
	LastFour  string `json:"lastFour,omitempty"`
	Brand     string `json:"brand,omitempty"`
	ExpiryMonth string `json:"expiryMonth,omitempty"`
	ExpiryYear string  `json:"expiryYear,omitempty"`
	HolderName string `json:"holderName,omitempty"`
}

type adyenAction struct {
	Type        string `json:"type"`
	PaymentData string `json:"paymentData,omitempty"`
	URL         string `json:"url,omitempty"`
	Method      string `json:"method,omitempty"`
	Data        map[string]interface{} `json:"data,omitempty"`
}

type adyenRefundRequest struct {
	MerchantAccount string      `json:"merchantAccount"`
	ModificationAmount adyenAmount `json:"modificationAmount"`
	OriginalReference  string      `json:"originalReference"`
	Reference          string      `json:"reference"`
}

type adyenRefundResponse struct {
	PSPReference string `json:"pspReference"`
	Response     string `json:"response"`
}

type adyenVoidRequest struct {
	MerchantAccount     string `json:"merchantAccount"`
	OriginalReference   string `json:"originalReference"`
	Reference           string `json:"reference"`
}

// Process processes a payment through Adyen.
func (ag *AdyenGateway) Process(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if req.Amount <= 0 {
		return nil, ErrInvalidAmount
	}

	ag.logger.Info("processing Adyen payment",
		zap.String("transaction_id", req.TransactionID),
		zap.Int64("amount", req.Amount),
		zap.String("currency", req.Currency),
	)

	adyenReq := adyenPaymentRequest{
		MerchantAccount: ag.merchantAccount,
		Amount: adyenAmount{
			Currency: req.Currency,
			Value:    req.Amount,
		},
		Reference: fmt.Sprintf("TX-%s-%s", req.TenantID, req.TransactionID),
		Channel:   "Web",
		Metadata: map[string]string{
			"tenant_id":      req.TenantID,
			"transaction_id": req.TransactionID,
		},
	}

	// Set payment method
	if req.Card != nil {
		adyenReq.PaymentMethod = adyenPaymentMethod{
			Type:        "scheme",
			Number:      req.Card.Number,
			ExpiryMonth: req.Card.ExpiryMonth,
			ExpiryYear:  req.Card.ExpiryYear,
			HolderName:  req.Card.CardholderName,
			CVC:         req.Card.CVC,
		}
		if req.UserAgent != "" {
			adyenReq.BrowserInfo = &adyenBrowserInfo{
				UserAgent:    req.UserAgent,
				AcceptHeader: "application/json",
			}
		}
	} else if req.Token != "" {
		adyenReq.PaymentMethod = adyenPaymentMethod{
			Type:        "scheme",
			StoredPaymentMethodID: req.Token,
		}
	}

	if req.CustomerID != "" {
		adyenReq.ShopperReference = req.CustomerID
	}
	if req.CustomerEmail != "" {
		adyenReq.ShopperEmail = req.CustomerEmail
	}
	if req.IP != "" {
		adyenReq.ShopperIP = req.IP
	}
	if req.ReturnURL != "" {
		adyenReq.ReturnURL = req.ReturnURL
	}

	// Make API request
	adyenResp, err := ag.makeAPIRequest(ctx, "/payments", adyenReq)
	if err != nil {
		ag.logger.Error("Adyen payment API request failed", zap.Error(err))
		return nil, fmt.Errorf("%w: %v", ErrGatewayError, err)
	}

	var resp adyenPaymentResponse
	if err := json.Unmarshal(adyenResp, &resp); err != nil {
		return nil, fmt.Errorf("%w: failed to parse Adyen response: %v", ErrGatewayError, err)
	}

	result := ag.mapPaymentResponse(&resp, req)

	// Handle 3DS if required
	if resp.ResultCode == "RedirectShopper" && resp.Action != nil {
		result.Status = PaymentStatusProcessing
		ag.logger.Info("Adyen payment requires 3DS redirect",
			zap.String("psp_reference", resp.PSPReference),
		)
	}

	ag.logger.Info("Adyen payment completed",
		zap.String("payment_id", result.PaymentID),
		zap.String("status", string(result.Status)),
		zap.String("result_code", resp.ResultCode),
	)

	return result, nil
}

// Refund refunds all or part of a payment through Adyen.
func (ag *AdyenGateway) Refund(ctx context.Context, paymentID string, amount int64) (*RefundResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if paymentID == "" {
		return nil, ErrPaymentNotFound
	}
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	ag.logger.Info("processing Adyen refund",
		zap.String("payment_id", paymentID),
		zap.Int64("amount", amount),
	)

	refundReq := adyenRefundRequest{
		MerchantAccount: ag.merchantAccount,
		ModificationAmount: adyenAmount{
			Currency: "USD", // Determine from original payment
			Value:    amount,
		},
		OriginalReference: paymentID,
		Reference:         fmt.Sprintf("REFUND-%s-%d", paymentID, time.Now().Unix()),
	}

	respBody, err := ag.makeAPIRequest(ctx, "/refund", refundReq)
	if err != nil {
		return nil, fmt.Errorf("%w: refund request failed: %v", ErrGatewayError, err)
	}

	var resp adyenRefundResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("%w: failed to parse refund response: %v", ErrGatewayError, err)
	}

	result := &RefundResult{
		RefundID:  resp.PSPReference,
		PaymentID: paymentID,
		Gateway:   "adyen",
		Amount:    amount,
		Reference: resp.PSPReference,
		CreatedAt: time.Now().UTC(),
	}

	if resp.Response == "[refund-received]" {
		result.Status = RefundStatusPending
	} else {
		result.Status = RefundStatusFailed
	}

	ag.logger.Info("Adyen refund completed",
		zap.String("refund_id", result.RefundID),
		zap.String("status", string(result.Status)),
	)

	return result, nil
}

// GetMethods returns the payment methods supported by Adyen.
func (ag *AdyenGateway) GetMethods(ctx context.Context) ([]PaymentMethodInfo, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	return []PaymentMethodInfo{
		{
			ID:          "adyen_card",
			Name:        "Credit/Debit Card",
			Method:      PaymentMethodCard,
			Gateway:     "adyen",
			Enabled:     true,
			Currencies:  []string{"USD", "EUR", "GBP", "CAD", "AUD"},
			MinAmount:   100,
			MaxAmount:   99999900,
			Requires3DS: true,
			Settings: map[string]interface{}{
				"supports_3ds": true,
			},
		},
		{
			ID:         "adyen_apple_pay",
			Name:       "Apple Pay",
			Method:     PaymentMethodCard,
			Gateway:    "adyen",
			Enabled:    true,
			Currencies: []string{"USD", "EUR", "GBP"},
			MinAmount:  100,
			MaxAmount:  99999900,
		},
		{
			ID:         "adyen_google_pay",
			Name:       "Google Pay",
			Method:     PaymentMethodCard,
			Gateway:    "adyen",
			Enabled:    true,
			Currencies: []string{"USD", "EUR", "GBP"},
			MinAmount:  100,
			MaxAmount:  99999900,
		},
	}, nil
}

// TokenizeCard tokenizes card data through Adyen for future use.
func (ag *AdyenGateway) TokenizeCard(ctx context.Context, card CardData) (*TokenResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	ag.logger.Info("tokenizing card via Adyen")

	// Adyen doesn't have a direct tokenization endpoint in the same way Stripe does.
	// Instead, we create a zero-amount payment with storePaymentMethod=true.
	adyenReq := adyenPaymentRequest{
		MerchantAccount: ag.merchantAccount,
		Amount: adyenAmount{
			Currency: "USD",
			Value:    0,
		},
		Reference: fmt.Sprintf("TOKENIZE-%d", time.Now().Unix()),
		Channel:   "Web",
		PaymentMethod: adyenPaymentMethod{
			Type:        "scheme",
			Number:      card.Number,
			ExpiryMonth: card.ExpiryMonth,
			ExpiryYear:  card.ExpiryYear,
			HolderName:  card.CardholderName,
			CVC:         card.CVC,
		},
	}

	respBody, err := ag.makeAPIRequest(ctx, "/payments", adyenReq)
	if err != nil {
		return nil, fmt.Errorf("%w: tokenization request failed: %v", ErrGatewayError, err)
	}

	var resp adyenPaymentResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("%w: failed to parse tokenization response: %v", ErrGatewayError, err)
	}

	result := &TokenResult{
		Gateway:        "adyen",
		CreatedAt:      time.Now().UTC(),
		CardLast4:      card.Number[len(card.Number)-4:],
		CardBrand:      ag.detectCardBrand(card.Number),
		CardExpiryMonth: card.ExpiryMonth,
		CardExpiryYear:  card.ExpiryYear,
		CardholderName:  card.CardholderName,
	}

	// Extract token from response if available
	if resp.PSPReference != "" {
		result.Token = resp.PSPReference
		result.Fingerprint = resp.PSPReference
	}

	if resp.PaymentMethod.LastFour != "" {
		result.CardLast4 = resp.PaymentMethod.LastFour
	}
	if resp.PaymentMethod.Brand != "" {
		result.CardBrand = resp.PaymentMethod.Brand
	}

	ag.logger.Info("card tokenized via Adyen", zap.String("token", result.Token))
	return result, nil
}

// Void cancels an authorized but not yet captured payment.
func (ag *AdyenGateway) Void(ctx context.Context, paymentID string) error {
	select {
	case <-ctx.Done():
		return ErrContextCanceled
	default:
	}

	if paymentID == "" {
		return ErrPaymentNotFound
	}

	ag.logger.Info("voiding Adyen payment", zap.String("payment_id", paymentID))

	voidReq := adyenVoidRequest{
		MerchantAccount:   ag.merchantAccount,
		OriginalReference: paymentID,
		Reference:         fmt.Sprintf("VOID-%s", paymentID),
	}

	_, err := ag.makeAPIRequest(ctx, "/cancel", voidReq)
	if err != nil {
		ag.logger.Warn("Adyen void failed", zap.Error(err))
		return fmt.Errorf("%w: %v", ErrVoidNotAllowed, err)
	}

	ag.logger.Info("Adyen payment voided", zap.String("payment_id", paymentID))
	return nil
}

// makeAPIRequest makes an HTTP request to the Adyen API.
func (ag *AdyenGateway) makeAPIRequest(ctx context.Context, path string, body interface{}) ([]byte, error) {
	url := ag.apiEndpoint + path

	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyJSON))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", ag.apiKey)

	resp, err := ag.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("API request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// mapPaymentResponse maps an Adyen payment response to our PaymentResult.
func (ag *AdyenGateway) mapPaymentResponse(resp *adyenPaymentResponse, req PaymentRequest) *PaymentResult {
	result := &PaymentResult{
		PaymentID:      resp.PSPReference,
		Gateway:        "adyen",
		Amount:         req.Amount,
		Currency:       req.Currency,
		Reference:      resp.PSPReference,
		TransactionRef: resp.MerchantReference,
		CreatedAt:      time.Now().UTC(),
		RawResponse:    make(map[string]interface{}),
	}

	// Map card details
	if resp.PaymentMethod.LastFour != "" {
		result.CardLast4 = resp.PaymentMethod.LastFour
	}
	if resp.PaymentMethod.Brand != "" {
		result.CardBrand = resp.PaymentMethod.Brand
	}
	if resp.PaymentMethod.ExpiryMonth != "" {
		result.CardExpiryMonth = resp.PaymentMethod.ExpiryMonth
	}
	if resp.PaymentMethod.ExpiryYear != "" {
		result.CardExpiryYear = resp.PaymentMethod.ExpiryYear
	}

	// Map status
	switch resp.ResultCode {
	case "Authorised":
		result.Status = PaymentStatusCompleted
		now := time.Now().UTC()
		result.CapturedAt = &now
	case "Pending":
		result.Status = PaymentStatusPending
	case "Received":
		result.Status = PaymentStatusProcessing
	case "Refused":
		result.Status = PaymentStatusFailed
		result.FailureCode = resp.RefusalReasonCode
		result.FailureMessage = resp.RefusalReason
	case "Error":
		result.Status = PaymentStatusFailed
		result.FailureMessage = resp.RefusalReason
	case "Cancelled":
		result.Status = PaymentStatusCancelled
	case "RedirectShopper":
		result.Status = PaymentStatusProcessing
	case "IdentifyShopper":
		result.Status = PaymentStatusProcessing
	default:
		result.Status = PaymentStatusPending
	}

	result.Method = PaymentMethodCard
	result.RawResponse["resultCode"] = resp.ResultCode
	result.RawResponse["refusalReason"] = resp.RefusalReason

	return result
}

// detectCardBrand detects the card brand from the card number.
func (ag *AdyenGateway) detectCardBrand(number string) string {
	if len(number) < 4 {
		return "unknown"
	}
	prefix := number[:2]
	prefix4 := ""
	if len(number) >= 4 {
		prefix4 = number[:4]
	}

	switch {
	case prefix == "34" || prefix == "37":
		return "amex"
	case prefix == "36" || prefix == "38":
		return "diners"
	case prefix == "51" || prefix == "52" || prefix == "53" || prefix == "54" || prefix == "55":
		return "mastercard"
	case prefix4 == "6011" || prefix == "65":
		return "discover"
	case prefix == "35":
		return "jcb"
	case prefix == "4":
		return "visa"
	default:
		return "unknown"
	}
}

// HandleWebhook processes an Adyen webhook event.
func (ag *AdyenGateway) HandleWebhook(ctx context.Context, payload []byte, signature string) (*WebhookEvent, error) {
	ag.logger.Info("processing Adyen webhook")

	// Verify HMAC signature if configured
	if ag.webhookSecret != "" {
		if !ag.verifyWebhookSignature(payload, signature) {
			return nil, errors.New("invalid webhook signature")
		}
	}

	var eventData map[string]interface{}
	if err := json.Unmarshal(payload, &eventData); err != nil {
		return nil, fmt.Errorf("failed to parse webhook payload: %w", err)
	}

	event := &WebhookEvent{
		Gateway:    "adyen",
		ReceivedAt: time.Now().UTC(),
		Signature:  signature,
		RawBody:    payload,
		Data:       eventData,
	}

	if eventCode, ok := eventData["eventCode"].(string); ok {
		event.EventType = eventCode
	}
	if pspRef, ok := eventData["pspReference"].(string); ok {
		event.PaymentID = pspRef
		event.ID = pspRef
	}

	ag.logger.Info("Adyen webhook processed",
		zap.String("event_type", event.EventType),
		zap.String("payment_id", event.PaymentID),
	)

	return event, nil
}

// verifyWebhookSignature verifies the HMAC signature of an Adyen webhook.
func (ag *AdyenGateway) verifyWebhookSignature(payload []byte, signature string) bool {
	mac := hmac.New(sha256.New, []byte(ag.webhookSecret))
	mac.Write(payload)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(signature), []byte(expected))
}

// IsTestMode reports whether the gateway is in test mode.
func (ag *AdyenGateway) IsTestMode() bool {
	return ag.testMode
}
