// internal/core/customer/customer_test.go
package customer

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// ---------- Mocks ----------

type mockCustomerRepo struct {
	customers      map[string]*Customer
	pointsTxs      map[string][]PointsTransaction
	consentHistory map[string][]ConsentSnapshot
}

func newMockCustomerRepo() *mockCustomerRepo {
	return &mockCustomerRepo{
		customers:      make(map[string]*Customer),
		pointsTxs:      make(map[string][]PointsTransaction),
		consentHistory: make(map[string][]ConsentSnapshot),
	}
}

func (m *mockCustomerRepo) CreateCustomer(ctx context.Context, c *Customer) error {
	m.customers[c.ID] = c
	return nil
}

func (m *mockCustomerRepo) GetCustomer(ctx context.Context, id string) (*Customer, error) {
	c, ok := m.customers[id]
	if !ok {
		return nil, assert.AnError
	}
	return c, nil
}

func (m *mockCustomerRepo) UpdateCustomer(ctx context.Context, c *Customer) error {
	m.customers[c.ID] = c
	return nil
}

func (m *mockCustomerRepo) DeleteCustomer(ctx context.Context, id string) error {
	delete(m.customers, id)
	return nil
}

func (m *mockCustomerRepo) ListCustomers(ctx context.Context, filter CustomerFilter) ([]Customer, int64, error) {
	var result []Customer
	for _, c := range m.customers {
		if filter.TenantID != "" && c.TenantID != filter.TenantID {
			continue
		}
		if filter.Type != nil && string(c.Type) != *filter.Type {
			continue
		}
		if filter.Tier != nil && string(c.Tier) != *filter.Tier {
			continue
		}
		result = append(result, *c)
	}
	return result, int64(len(result)), nil
}

func (m *mockCustomerRepo) SearchCustomers(ctx context.Context, tenantID, query string, limit int) ([]Customer, error) {
	var result []Customer
	for _, c := range m.customers {
		if c.TenantID == tenantID && (containsStr(c.FirstName, query) || containsStr(c.LastName, query) || c.Email == query) {
			result = append(result, *c)
		}
	}
	return result, nil
}

func (m *mockCustomerRepo) GetPointsBalance(ctx context.Context, customerID string) (int64, error) {
	c, ok := m.customers[customerID]
	if !ok {
		return 0, assert.AnError
	}
	return c.LoyaltyPoints, nil
}

func (m *mockCustomerRepo) AddPointsTransaction(ctx context.Context, tx *PointsTransaction) error {
	m.pointsTxs[tx.CustomerID] = append(m.pointsTxs[tx.CustomerID], *tx)
	c := m.customers[tx.CustomerID]
	if c != nil {
		c.LoyaltyPoints = tx.Balance
	}
	return nil
}

func (m *mockCustomerRepo) ListPointsTransactions(ctx context.Context, customerID string) ([]PointsTransaction, error) {
	return m.pointsTxs[customerID], nil
}

func (m *mockCustomerRepo) UpdateConsent(ctx context.Context, customerID string, consent map[string]bool) error {
	m.consentHistory[customerID] = append(m.consentHistory[customerID], ConsentSnapshot{
		Consent:   consent,
		Timestamp: time.Now().UTC(),
	})
	return nil
}

func (m *mockCustomerRepo) GetConsentHistory(ctx context.Context, customerID string) ([]ConsentSnapshot, error) {
	return m.consentHistory[customerID], nil
}

func (m *mockCustomerRepo) UpdateGDPRStatus(ctx context.Context, customerID string, status GDPRStatus) error {
	c, ok := m.customers[customerID]
	if !ok {
		return assert.AnError
	}
	c.GdprStatus = status
	return nil
}

func (m *mockCustomerRepo) MarkErased(ctx context.Context, customerID string) error {
	return nil
}

func containsStr(s, substr string) bool {
	if len(substr) == 0 || len(s) == 0 {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func newTestCustomerService() (Service, *mockCustomerRepo) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	svc := NewService(repo, logger, "tenant-1")
	return svc, repo
}

// ---------- Customer CRUD Tests ----------

func TestCreateCustomer(t *testing.T) {
	svc, _, _ := newTestCustomerService()
	ctx := context.Background()

	req := CreateCustomerRequest{
		Type:      "loyalty",
		FirstName: "John",
		LastName:  "Doe",
		Email:     "john@example.com",
		Phone:     "+1234567890",
		Consent: map[string]bool{
			"marketing": true,
		},
	}

	c, err := svc.CreateCustomer(ctx, req)
	require.NoError(t, err)
	assert.NotEmpty(t, c.ID)
	assert.Equal(t, CustomerTypeLoyalty, c.Type)
	assert.Equal(t, "John", c.FirstName)
	assert.Equal(t, "Doe", c.LastName)
	assert.Equal(t, "john@example.com", c.Email)
	assert.Equal(t, int64(0), c.LoyaltyPoints)
	assert.Equal(t, LoyaltyTierBronze, c.Tier)
	assert.Equal(t, "tenant-1", c.TenantID)
}

func TestCreateCustomerValidation(t *testing.T) {
	svc, _, _ := newTestCustomerService()
	ctx := context.Background()

	// Missing type
	req := CreateCustomerRequest{
		FirstName: "No",
		LastName:  "Type",
	}
	_, err := svc.CreateCustomer(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "validation failed")
}

func TestGetCustomer(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:        "cust-1",
		TenantID:  "tenant-1",
		FirstName: "Jane",
		LastName:  "Smith",
		Email:     "jane@example.com",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	c, err := svc.GetCustomer(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, "Jane", c.FirstName)
	assert.Equal(t, "Smith", c.LastName)
}

func TestGetCustomerNotFound(t *testing.T) {
	svc, _, _ := newTestCustomerService()
	ctx := context.Background()

	_, err := svc.GetCustomer(ctx, "nonexistent")
	assert.Error(t, err)
}

func TestUpdateCustomer(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:        "cust-1",
		TenantID:  "tenant-1",
		FirstName: "Original",
		LastName:  "Name",
		Type:      CustomerTypeWalkIn,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	newName := "Updated"
	req := UpdateCustomerRequest{
		FirstName: &newName,
	}
	c, err := svc.UpdateCustomer(ctx, "cust-1", req)
	require.NoError(t, err)
	assert.Equal(t, "Updated", c.FirstName)
}

func TestDeleteCustomer(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		FirstName:  "ToDelete",
		GdprStatus: GDPRStatusActive,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}

	err := svc.DeleteCustomer(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, GDPRStatusErased, repo.customers["cust-1"].GdprStatus)
}

func TestListCustomers(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["c1"] = &Customer{ID: "c1", TenantID: "tenant-1", FirstName: "Alice", Type: CustomerTypeLoyalty, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	repo.customers["c2"] = &Customer{ID: "c2", TenantID: "tenant-1", FirstName: "Bob", Type: CustomerTypeWalkIn, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}

	customers, total, err := svc.ListCustomers(ctx, CustomerFilter{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, customers, 2)
	assert.Equal(t, int64(2), total)
}

func TestSearchCustomers(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["c1"] = &Customer{ID: "c1", TenantID: "tenant-1", FirstName: "Alice", LastName: "Wonder", Email: "alice@wonder.com", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	repo.customers["c2"] = &Customer{ID: "c2", TenantID: "tenant-1", FirstName: "Bob", LastName: "Builder", Email: "bob@builder.com", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}

	results, err := svc.SearchCustomers(ctx, "Alice", 10)
	require.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, "Alice", results[0].FirstName)
}

// ---------- Loyalty Tests ----------

func TestGetLoyaltyPoints(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		FirstName:     "Loyal",
		LoyaltyPoints: 500,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	points, err := svc.GetLoyaltyPoints(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, int64(500), points)
}

func TestAdjustLoyaltyPoints_Earn(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		FirstName:     "Test",
		LoyaltyPoints: 500,
		Tier:          LoyaltyTierBronze,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	err := svc.AdjustLoyaltyPoints(ctx, "cust-1", 300, "Purchase bonus")
	require.NoError(t, err)
	assert.Equal(t, int64(800), repo.customers["cust-1"].LoyaltyPoints)
}

func TestAdjustLoyaltyPoints_Redeem(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		FirstName:     "Test",
		LoyaltyPoints: 500,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	err := svc.AdjustLoyaltyPoints(ctx, "cust-1", -200, "Redeemed for discount")
	require.NoError(t, err)
	assert.Equal(t, int64(300), repo.customers["cust-1"].LoyaltyPoints)
}

func TestAdjustLoyaltyPoints_Insufficient(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		FirstName:     "Test",
		LoyaltyPoints: 100,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	err := svc.AdjustLoyaltyPoints(ctx, "cust-1", -200, "Over-redeem")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "insufficient loyalty points")
}

func TestGetLoyaltyTier(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-bronze"] = &Customer{ID: "cust-bronze", TenantID: "tenant-1", LoyaltyPoints: 500, Tier: LoyaltyTierBronze, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	repo.customers["cust-gold"] = &Customer{ID: "cust-gold", TenantID: "tenant-1", LoyaltyPoints: 6000, Tier: LoyaltyTierGold, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}

	tier, err := svc.GetLoyaltyTier(ctx, "cust-bronze")
	require.NoError(t, err)
	assert.Equal(t, LoyaltyTierBronze, tier)

	tier, err = svc.GetLoyaltyTier(ctx, "cust-gold")
	require.NoError(t, err)
	assert.Equal(t, LoyaltyTierGold, tier)
}

// ---------- GDPR Tests ----------

func TestUpdateConsent(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		FirstName:  "Consent",
		GdprStatus: GDPRStatusActive,
		Consent:    DefaultConsent(),
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}

	err := svc.UpdateConsent(ctx, "cust-1", map[string]bool{
		"marketing": true,
		"analytics": true,
	})
	require.NoError(t, err)
	assert.True(t, repo.customers["cust-1"].Consent["marketing"])
	assert.True(t, repo.customers["cust-1"].Consent["analytics"])
}

func TestExportData(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		FirstName:  "Export",
		LastName:   "Me",
		Email:      "export@example.com",
		GdprStatus: GDPRStatusActive,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	repo.pointsTxs["cust-1"] = []PointsTransaction{
		{ID: "tx-1", CustomerID: "cust-1", Delta: 100, Balance: 100, Reason: "Purchase", CreatedAt: time.Now().UTC()},
	}

	export, err := svc.ExportData(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, "Export", export.Customer.FirstName)
	assert.Len(t, export.PointsHistory, 1)
	assert.Equal(t, int64(100), export.PointsHistory[0].Delta)
	assert.False(t, export.ExportedAt.IsZero())
}

func TestRequestErasure(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		FirstName:  "Erase",
		GdprStatus: GDPRStatusActive,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}

	req, err := svc.RequestErasure(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, "pending", req.Status)
	assert.Equal(t, "cust-1", req.CustomerID)
	assert.Equal(t, GDPRStatusErasureRequested, repo.customers["cust-1"].GdprStatus)
}

func TestRequestErasureAlreadyPending(t *testing.T) {
	svc, repo, _ := newTestCustomerService()
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		FirstName:  "Erase",
		GdprStatus: GDPRStatusErasureRequested,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}

	_, err := svc.RequestErasure(ctx, "cust-1")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already pending")
}

// ---------- Loyalty Engine Tests ----------

func TestCalculateTier(t *testing.T) {
	assert.Equal(t, LoyaltyTierBronze, CalculateTier(0))
	assert.Equal(t, LoyaltyTierBronze, CalculateTier(500))
	assert.Equal(t, LoyaltyTierSilver, CalculateTier(1000))
	assert.Equal(t, LoyaltyTierSilver, CalculateTier(4999))
	assert.Equal(t, LoyaltyTierGold, CalculateTier(5000))
	assert.Equal(t, LoyaltyTierGold, CalculateTier(19999))
	assert.Equal(t, LoyaltyTierPlatinum, CalculateTier(20000))
	assert.Equal(t, LoyaltyTierPlatinum, CalculateTier(50000))
}

func TestPointsToNextTier(t *testing.T) {
	tier, needed := PointsToNextTier(500)
	assert.Equal(t, LoyaltyTierSilver, tier)
	assert.Equal(t, int64(500), needed)

	tier, needed = PointsToNextTier(1000)
	assert.Equal(t, LoyaltyTierGold, tier)
	assert.Equal(t, int64(4000), needed)

	tier, needed = PointsToNextTier(5000)
	assert.Equal(t, LoyaltyTierPlatinum, tier)
	assert.Equal(t, int64(15000), needed)

	tier, needed = PointsToNextTier(25000)
	assert.Equal(t, LoyaltyTierPlatinum, tier)
	assert.Equal(t, int64(0), needed)
}

func TestCalculatePointsEarned(t *testing.T) {
	// $10 spent at bronze = 10 points
	assert.Equal(t, int64(10), CalculatePointsEarned(1000, LoyaltyTierBronze))
	// $10 spent at silver (1.25x) = 12 points
	assert.Equal(t, int64(12), CalculatePointsEarned(1000, LoyaltyTierSilver))
	// $10 spent at gold (1.5x) = 15 points
	assert.Equal(t, int64(15), CalculatePointsEarned(1000, LoyaltyTierGold))
	// $10 spent at platinum (2x) = 20 points
	assert.Equal(t, int64(20), CalculatePointsEarned(1000, LoyaltyTierPlatinum))
}

func TestIsRedeemable(t *testing.T) {
	assert.NoError(t, IsRedeemable(1000, 500))
	assert.NoError(t, IsRedeemable(500, 500))
	assert.Error(t, IsRedeemable(400, 500))
	assert.Error(t, IsRedeemable(-100, 500))
	assert.Error(t, IsRedeemable(1000, 0))
}

func TestLoyaltyEngineEarnPoints(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	engine := NewLoyaltyEngine(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		FirstName:     "Test",
		LoyaltyPoints: 500,
		Tier:          LoyaltyTierBronze,
		GdprStatus:    GDPRStatusActive,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	tx, err := engine.EarnPoints(ctx, "cust-1", 2000, "TX-001") // $20 spent
	require.NoError(t, err)
	assert.Equal(t, int64(20), tx.Delta) // 20 points for $20 at 1x
	assert.Equal(t, int64(520), tx.Balance)
}

func TestLoyaltyEngineRedeemPoints(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	engine := NewLoyaltyEngine(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		FirstName:     "Test",
		LoyaltyPoints: 1000,
		Tier:          LoyaltyTierSilver,
		GdprStatus:    GDPRStatusActive,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	tx, err := engine.RedeemPoints(ctx, "cust-1", 200, "Discount applied", "TX-002")
	require.NoError(t, err)
	assert.Equal(t, int64(-200), tx.Delta)
	assert.Equal(t, int64(800), tx.Balance)
}

func TestLoyaltyEngineRedeemInsufficient(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	engine := NewLoyaltyEngine(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		FirstName:     "Test",
		LoyaltyPoints: 100,
		GdprStatus:    GDPRStatusActive,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	_, err := engine.RedeemPoints(ctx, "cust-1", 500, "Too much", "TX-003")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "insufficient")
}

func TestLoyaltyEngineGetProgress(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	engine := NewLoyaltyEngine(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:            "cust-1",
		TenantID:      "tenant-1",
		LoyaltyPoints: 2500,
		Tier:          LoyaltyTierSilver,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}

	progress, err := engine.GetProgress(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, LoyaltyTierSilver, progress.CurrentTier)
	assert.Equal(t, int64(2500), progress.CurrentPoints)
	assert.Equal(t, LoyaltyTierGold, progress.NextTier)
	assert.Equal(t, int64(2500), progress.PointsNeeded)
	assert.Equal(t, 1.25, progress.PointsMultiplier)
}

// ---------- GDPR Manager Tests ----------

func TestGDPRManagerHasConsent(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	gm := NewGDPRManager(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		GdprStatus: GDPRStatusActive,
		Consent: map[string]bool{
			"marketing": true,
			"analytics": false,
		},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	has, err := gm.HasConsent(ctx, "cust-1", ConsentMarketing)
	require.NoError(t, err)
	assert.True(t, has)

	has, err = gm.HasConsent(ctx, "cust-1", ConsentAnalytics)
	require.NoError(t, err)
	assert.False(t, has)
}

func TestGDPRManagerExportCustomerData(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	gm := NewGDPRManager(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		FirstName:  "Data",
		LastName:   "Subject",
		Email:      "data@example.com",
		GdprStatus: GDPRStatusActive,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	repo.pointsTxs["cust-1"] = []PointsTransaction{
		{ID: "tx-1", CustomerID: "cust-1", Delta: 100, Balance: 100, Reason: "Signup bonus", CreatedAt: time.Now().UTC()},
	}

	data, err := gm.ExportCustomerData(ctx, "cust-1")
	require.NoError(t, err)
	assert.NotNil(t, data)
	assert.Greater(t, len(data), 0)
	assert.Contains(t, string(data), "Data")
}

func TestGDPRManagerProcessErasure(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	gm := NewGDPRManager(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		FirstName:  "Erase",
		LastName:   "Me",
		Email:      "erase@example.com",
		GdprStatus: GDPRStatusActive,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}

	req, err := gm.ProcessErasure(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, "completed", req.Status)
	assert.Equal(t, GDPRStatusErased, repo.customers["cust-1"].GdprStatus)
	assert.Equal(t, "[REDACTED]", repo.customers["cust-1"].FirstName)
	assert.Equal(t, "", repo.customers["cust-1"].Phone)
}

func TestGDPRManagerIsDataProcessingAllowed(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	gm := NewGDPRManager(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		GdprStatus: GDPRStatusActive,
		Consent: map[string]bool{
			"marketing": true,
		},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	allowed, err := gm.IsDataProcessingAllowed(ctx, "cust-1", ConsentMarketing)
	require.NoError(t, err)
	assert.True(t, allowed)

	// Not allowed for analytics (no consent)
	allowed, err = gm.IsDataProcessingAllowed(ctx, "cust-1", ConsentAnalytics)
	require.NoError(t, err)
	assert.False(t, allowed)
}

func TestGDPRManagerGetSummary(t *testing.T) {
	repo := newMockCustomerRepo()
	logger := zap.NewNop()
	gm := NewGDPRManager(repo, logger)
	ctx := context.Background()

	repo.customers["cust-1"] = &Customer{
		ID:         "cust-1",
		TenantID:   "tenant-1",
		GdprStatus: GDPRStatusActive,
		Consent: map[string]bool{
			"marketing": true,
			"analytics": true,
		},
		UpdatedAt: time.Now().UTC(),
		CreatedAt: time.Now().UTC(),
	}

	summary, err := gm.GetGDPRSummary(ctx, "cust-1")
	require.NoError(t, err)
	assert.Equal(t, "cust-1", summary.CustomerID)
	assert.Equal(t, GDPRStatusActive, summary.GDPRStatus)
	assert.Equal(t, 2, summary.ConsentCount)
	assert.Equal(t, 4, summary.TotalPurposes)
	assert.True(t, summary.CanExport)
	assert.True(t, summary.CanErase)
}

func TestValidateConsentPurposes(t *testing.T) {
	assert.NoError(t, ValidateConsentPurposes(map[string]bool{
		"marketing":  true,
		"analytics":  true,
		"profiling":  false,
		"third_party_sharing": true,
	}))
	assert.Error(t, ValidateConsentPurposes(map[string]bool{
		"unknown_purpose": true,
	}))
}

func TestCustomerFullName(t *testing.T) {
	c := &Customer{FirstName: "John", LastName: "Doe"}
	assert.Equal(t, "John Doe", c.FullName())

	c = &Customer{FirstName: "Jane"}
	assert.Equal(t, "Jane", c.FullName())
}
