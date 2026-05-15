package payment

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	stripe "github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/charge"
	"github.com/stripe/stripe-go/v76/paymentintent"
	"github.com/stripe/stripe-go/v76/refund"
	"github.com/stripe/stripe-go/v76/token"
	"go.uber.org/zap"
)

// StripeGateway implements the Gateway interface for Stripe.
type StripeGateway struct {
	client    *stripe.APIConfiguration
	apiKey    string
	testMode  bool
	logger    *zap.Logger
	webhookSecret string
}

// NewStripeGateway creates a new Stripe gateway adapter.
func NewStripeGateway(apiKey string, testMode bool, logger *zap.Logger) (*StripeGateway, error) {
	if apiKey == "" {
		return nil, errors.New("Stripe API key is required")
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	stripe.Key = apiKey

	return &StripeGateway{
		apiKey:    apiKey,
		testMode:  testMode,
		logger:    logger,
	}, nil
}

// Process processes a payment through Stripe.
func (sg *StripeGateway) Process(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	if req.Amount <= 0 {
		return nil, ErrInvalidAmount
	}

	sg.logger.Info("processing Stripe payment",
		zap.String("transaction_id", req.TransactionID),
		zap.Int64("amount", req.Amount),
		zap.String("currency", req.Currency),
	)

	// Create a PaymentIntent for card payments
	if req.Card != nil || req.Token != "" {
		return sg.processCardPayment(ctx, req)
	}

	return nil, fmt.Errorf("%w: Stripe requires card data or token", ErrUnsupportedMethod)
}

// processCardPayment handles card-based payments through Stripe.
func (sg *StripeGateway) processCardPayment(ctx context.Context, req PaymentRequest) (*PaymentResult, error) {
	params := &stripe.PaymentIntentParams{
		Amount:   stripe.Int64(req.Amount),
		Currency: stripe.String(req.Currency),
		CaptureMethod: stripe.String("automatic"),
		Metadata: map[string]string{
			"transaction_id": req.TransactionID,
			"tenant_id":      req.TenantID,
		},
	}

	// Set confirmation method
	params.ConfirmationMethod = stripe.String("automatic")

	// Add card data if provided
	if req.Token != "" {
		params.AddPaymentMethodType("card")
		params.PaymentMethod = stripe.String(req.Token)
		params.Confirm = stripe.Bool(true)
	} else if req.Card != nil {
		// Create a one-time token from raw card data
		tokenParams := &stripe.TokenParams{
			Card: &stripe.CardParams{
				Number:   stripe.String(req.Card.Number),
				ExpMonth: stripe.String(req.Card.ExpiryMonth),
				ExpYear:  stripe.String(req.Card.ExpiryYear),
				CVC:      stripe.String(req.Card.CVC),
				Name:     stripe.String(req.Card.CardholderName),
			},
		}

		tok, err := token.New(tokenParams)
		if err != nil {
			sg.logger.Warn("failed to create Stripe token", zap.Error(err))
			return sg.mapStripeError(err)
		}

		params.AddPaymentMethodType("card")
		params.Token = stripe.String(tok.ID)
		params.Confirm = stripe.Bool(true)
	}

	if req.CustomerID != "" {
		params.Customer = stripe.String(req.CustomerID)
	}
	if req.CustomerEmail != "" {
		params.ReceiptEmail = stripe.String(req.CustomerEmail)
	}
	if req.IP != "" {
		params.AddExtraParam("payment_method_options[card][ip]", req.IP)
	}
	if req.ReturnURL != "" {
		params.ReturnURL = stripe.String(req.ReturnURL)
	}

	// Create and confirm the payment intent
	intent, err := paymentintent.New(params)
	if err != nil {
		sg.logger.Warn("Stripe payment failed", zap.Error(err))
		return sg.mapStripeError(err)
	}

	result := sg.paymentIntentToResult(intent)
	sg.logger.Info("Stripe payment completed",
		zap.String("payment_id", result.PaymentID),
		zap.String("status", string(result.Status)),
		zap.Int64("amount", result.Amount),
	)

	return result, nil
}

// Refund refunds all or part of a payment through Stripe.
func (sg *StripeGateway) Refund(ctx context.Context, paymentID string, amount int64) (*RefundResult, error) {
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

	sg.logger.Info("processing Stripe refund",
		zap.String("payment_id", paymentID),
		zap.Int64("amount", amount),
	)

	params := &stripe.RefundParams{
		PaymentIntent: stripe.String(paymentID),
		Amount:        stripe.Int64(amount),
	}

	ref, err := refund.New(params)
	if err != nil {
		sg.logger.Warn("Stripe refund failed", zap.Error(err))
		return nil, fmt.Errorf("%w: %v", ErrGatewayError, err)
	}

	result := &RefundResult{
		RefundID:  ref.ID,
		PaymentID: paymentID,
		Gateway:   "stripe",
		Amount:    amount,
		Reference: ref.ID,
		CreatedAt: time.Now().UTC(),
	}

	switch ref.Status {
	case stripe.RefundStatusSucceeded:
		result.Status = RefundStatusCompleted
	case stripe.RefundStatusFailed:
		result.Status = RefundStatusFailed
		if ref.FailureReason != "" {
			result.Reason = string(ref.FailureReason)
		}
	case stripe.RefundStatusPending:
		result.Status = RefundStatusPending
	default:
		result.Status = RefundStatusPending
	}

	sg.logger.Info("Stripe refund completed",
		zap.String("refund_id", result.RefundID),
		zap.String("status", string(result.Status)),
	)

	return result, nil
}

// GetMethods returns the payment methods supported by Stripe.
func (sg *StripeGateway) GetMethods(ctx context.Context) ([]PaymentMethodInfo, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	return []PaymentMethodInfo{
		{
			ID:          "stripe_card",
			Name:        "Credit/Debit Card",
			Method:      PaymentMethodCard,
			Gateway:     "stripe",
			Enabled:     true,
			Currencies:  []string{"USD", "EUR", "GBP", "CAD", "AUD", "JPY"},
			MinAmount:   50,    // $0.50 minimum
			MaxAmount:   99999900, // ~$1M maximum
			Requires3DS: true,
			Settings: map[string]interface{}{
				"capture_method":  "automatic",
				"confirm":         true,
			},
		},
		{
			ID:         "stripe_apple_pay",
			Name:       "Apple Pay",
			Method:     PaymentMethodCard,
			Gateway:    "stripe",
			Enabled:    true,
			Currencies: []string{"USD", "EUR", "GBP", "CAD"},
			MinAmount:  50,
			MaxAmount:  99999900,
		},
		{
			ID:         "stripe_google_pay",
			Name:       "Google Pay",
			Method:     PaymentMethodCard,
			Gateway:    "stripe",
			Enabled:    true,
			Currencies: []string{"USD", "EUR", "GBP", "CAD"},
			MinAmount:  50,
			MaxAmount:  99999900,
		},
	}, nil
}

// TokenizeCard tokenizes card data through Stripe for future use.
func (sg *StripeGateway) TokenizeCard(ctx context.Context, card CardData) (*TokenResult, error) {
	select {
	case <-ctx.Done():
		return nil, ErrContextCanceled
	default:
	}

	sg.logger.Info("tokenizing card via Stripe")

	params := &stripe.TokenParams{
		Card: &stripe.CardParams{
			Number:   stripe.String(card.Number),
			ExpMonth: stripe.String(card.ExpiryMonth),
			ExpYear:  stripe.String(card.ExpiryYear),
			CVC:      stripe.String(card.CVC),
			Name:     stripe.String(card.CardholderName),
		},
	}

	if card.PostalCode != "" {
		params.Card.AddressZIP = stripe.String(card.PostalCode)
	}
	if card.Country != "" {
		params.Card.AddressCountry = stripe.String(card.Country)
	}

	tok, err := token.New(params)
	if err != nil {
		sg.logger.Warn("Stripe card tokenization failed", zap.Error(err))
		return nil, fmt.Errorf("%w: %v", ErrGatewayError, err)
	}

	result := &TokenResult{
		Token:           tok.ID,
		Gateway:         "stripe",
		Fingerprint:     tok.Card.Fingerprint,
		CreatedAt:       time.Now().UTC(),
	}

	if tok.Card != nil {
		result.CardLast4 = tok.Card.Last4
		result.CardBrand = string(tok.Card.Brand)
		result.CardExpiryMonth = fmt.Sprintf("%02d", tok.Card.ExpMonth)
		result.CardExpiryYear = fmt.Sprintf("%d", tok.Card.ExpYear)
		result.Country = tok.Card.Country
		result.Funding = string(tok.Card.Funding)
		if tok.Card.Name != "" {
			result.CardholderName = tok.Card.Name
		}
	}

	sg.logger.Info("card tokenized via Stripe", zap.String("token", tok.ID))
	return result, nil
}

// Void cancels an authorized but not yet captured payment.
func (sg *StripeGateway) Void(ctx context.Context, paymentID string) error {
	select {
	case <-ctx.Done():
		return ErrContextCanceled
	default:
	}

	if paymentID == "" {
		return ErrPaymentNotFound
	}

	sg.logger.Info("voiding Stripe payment", zap.String("payment_id", paymentID))

	// In Stripe, a PaymentIntent can be cancelled
	params := &stripe.PaymentIntentCancelParams{}
	_, err := paymentintent.Cancel(paymentID, params)
	if err != nil {
		sg.logger.Warn("Stripe void failed", zap.Error(err))
		return fmt.Errorf("%w: %v", ErrVoidNotAllowed, err)
	}

	sg.logger.Info("Stripe payment voided", zap.String("payment_id", paymentID))
	return nil
}

// paymentIntentToResult converts a Stripe PaymentIntent to our PaymentResult.
func (sg *StripeGateway) paymentIntentToResult(intent *stripe.PaymentIntent) *PaymentResult {
	result := &PaymentResult{
		PaymentID:      intent.ID,
		Gateway:        "stripe",
		Amount:         intent.Amount,
		Currency:       intent.Currency,
		Reference:      intent.ID,
		TransactionRef: intent.TransferData.Destination,
		CreatedAt:      time.Now().UTC(),
		RawResponse:    make(map[string]interface{}),
	}

	// Map status
	switch intent.Status {
	case stripe.PaymentIntentStatusSucceeded:
		result.Status = PaymentStatusCompleted
		now := time.Now().UTC()
		result.CapturedAt = &now
	case stripe.PaymentIntentStatusRequiresAction:
		result.Status = PaymentStatusPending
		if intent.NextAction != nil && intent.NextAction.Type == "use_stripe_sdk" {
			result.Status = PaymentStatusProcessing
		}
	case stripe.PaymentIntentStatusRequiresConfirmation:
		result.Status = PaymentStatusPending
	case stripe.PaymentIntentStatusRequiresPaymentMethod:
		result.Status = PaymentStatusFailed
	case stripe.PaymentIntentStatusCanceled:
		result.Status = PaymentStatusCancelled
	case stripe.PaymentIntentStatusProcessing:
		result.Status = PaymentStatusProcessing
	default:
		result.Status = PaymentStatusPending
	}

	// Map payment method details
	if intent.Charges != nil && len(intent.Charges.Data) > 0 {
		charge := intent.Charges.Data[0]
		result.Reference = charge.ID
		if charge.PaymentMethodDetails != nil && charge.PaymentMethodDetails.Card != nil {
			card := charge.PaymentMethodDetails.Card
			result.CardLast4 = card.Last4
			result.CardBrand = string(card.Network)
			result.CardExpiryMonth = fmt.Sprintf("%02d", card.ExpMonth)
			result.CardExpiryYear = fmt.Sprintf("%d", card.ExpYear)
			if charge.PaymentMethodDetails.Card.Checks != nil {
				// Map any additional card checks if needed
			}
		}
		if charge.ReceiptURL != "" {
			result.ReceiptURL = charge.ReceiptURL
		}
		if charge.FailureCode != "" {
			result.FailureCode = charge.FailureCode
			result.FailureMessage = charge.FailureMessage
		}
	}

	// Determine method from PaymentIntent
	if len(intent.PaymentMethodTypes) > 0 {
		switch intent.PaymentMethodTypes[0] {
		case "card":
			result.Method = PaymentMethodCard
		default:
			result.Method = PaymentMethodCard
		}
	}

	return result
}

// mapStripeError converts a Stripe error to our error types.
func (sg *StripeGateway) mapStripeError(err error) (*PaymentResult, error) {
	var stripeErr *stripe.Error
	if errors.As(err, &stripeErr) {
		result := &PaymentResult{
			Status:   PaymentStatusFailed,
			Gateway:  "stripe",
			CreatedAt: time.Now().UTC(),
		}

		switch stripeErr.Code {
		case stripe.ErrorCodeCardDeclined:
			result.FailureCode = "card_declined"
			result.FailureMessage = stripeErr.Msg
			return result, fmt.Errorf("%w: %s", ErrPaymentDeclined, stripeErr.Msg)
		case stripe.ErrorCodeExpiredCard:
			result.FailureCode = "expired_card"
			result.FailureMessage = "The card has expired"
			return result, fmt.Errorf("%w: card expired", ErrInvalidCard)
		case stripe.ErrorCodeIncorrectCVC:
			result.FailureCode = "incorrect_cvc"
			result.FailureMessage = "The card's security code is incorrect"
			return result, fmt.Errorf("%w: incorrect CVC", ErrInvalidCard)
		case stripe.ErrorCodeProcessingError:
			result.FailureCode = "processing_error"
			result.FailureMessage = stripeErr.Msg
			return result, fmt.Errorf("%w: %s", ErrGatewayError, stripeErr.Msg)
		case stripe.ErrorCodeRateLimit:
			result.FailureCode = "rate_limit"
			result.FailureMessage = stripeErr.Msg
			return result, fmt.Errorf("%w: %s", ErrGatewayTimeout, stripeErr.Msg)
		default:
			result.FailureCode = string(stripeErr.Code)
			result.FailureMessage = stripeErr.Msg
			if stripeErr.DeclineCode != "" {
				result.FailureCode = stripeErr.DeclineCode
			}
			return result, fmt.Errorf("%w: %s", ErrGatewayError, stripeErr.Msg)
		}
	}

	return nil, fmt.Errorf("%w: %v", ErrGatewayError, err)
}

// HandleWebhook processes a Stripe webhook event.
func (sg *StripeGateway) HandleWebhook(ctx context.Context, payload []byte, signature string) (*WebhookEvent, error) {
	if sg.webhookSecret == "" {
		return nil, errors.New("webhook secret not configured")
	}

	event, err := stripe.ConstructEvent(payload, signature, sg.webhookSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to construct webhook event: %w", err)
	}

	result := &WebhookEvent{
		ID:         event.ID,
		Gateway:    "stripe",
		EventType:  string(event.Type),
		ReceivedAt: time.Now().UTC(),
		Signature:  signature,
		RawBody:    payload,
	}

	// Extract payment intent ID from the event data
	if event.Data != nil && event.Data.Object != nil {
		if pi, ok := event.Data.Object.(*stripe.PaymentIntent); ok {
			result.PaymentID = pi.ID
		}
	}

	sg.logger.Info("Stripe webhook received",
		zap.String("event_id", event.ID),
		zap.String("event_type", string(event.Type)),
	)

	return result, nil
}

// HTTPClient returns the HTTP client used by Stripe for testing/customization.
func (sg *StripeGateway) HTTPClient() *http.Client {
	return stripe.GetHTTPClient()
}
