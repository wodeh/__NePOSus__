package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/nexus/pos/internal/api"
	"github.com/nexus/pos/internal/config"
	"github.com/nexus/pos/internal/db"
	"github.com/nexus/pos/internal/shared"

	// Core services
	"github.com/nexus/pos/internal/core/audit"
	"github.com/nexus/pos/internal/core/auth"
	"github.com/nexus/pos/internal/core/checkout"
	"github.com/nexus/pos/internal/core/customer"
	"github.com/nexus/pos/internal/core/employee"
	"github.com/nexus/pos/internal/core/feature"
	"github.com/nexus/pos/internal/core/hardware"
	"github.com/nexus/pos/internal/core/inventory"
	"github.com/nexus/pos/internal/core/payment"
	"github.com/nexus/pos/internal/core/sync"

	// PMS
	"github.com/nexus/pos/internal/pms"

	// Verticals
	"github.com/nexus/pos/internal/verticals/hospitality"
	"github.com/nexus/pos/internal/verticals/restaurant"
	"github.com/nexus/pos/internal/verticals/retail"
)

func main() {
	// 1. Load configuration
	cfg, err := config.Load()
	if err != nil {
		panic("failed to load configuration: " + err.Error())
	}

	// 2. Initialize logger
	log := initLogger(cfg.App.Environment)
	defer log.Sync()

	log.Info("starting NeXuS POS API server",
		zap.String("name", cfg.App.Name),
		zap.String("version", cfg.App.Version),
		zap.String("environment", cfg.App.Environment),
	)

	// 3. Connect to Redis
	database, err := db.NewDatabase(cfg, log)
	if err != nil {
		log.Error("failed to connect to databases", zap.Error(err))
		os.Exit(1)
	}
	defer database.Close()

	// 4. Initialize all services (dependency injection)
	// In production, these would have real implementations. Here we use nil placeholders
	// that will be replaced with actual service implementations.
	var (
		featureRegistry  feature.Registry       = &featureRegistryStub{}
		authService      auth.Service           = &authServiceStub{}
		txService        checkout.TransactionService = &transactionServiceStub{}
		paymentService   payment.Service        = &paymentServiceStub{}
		inventoryService inventory.Service      = &inventoryServiceStub{}
		customerService  customer.Service       = &customerServiceStub{}
		employeeService  employee.Service       = &employeeServiceStub{}
		auditService     audit.Service          = &auditServiceStub{}
		hwManager        hardware.Manager       = &hardwareManagerStub{}
		syncQueue        sync.QueueService      = &syncQueueStub{}
		pmsAdapter       pms.Adapter            = &pmsAdapterStub{}
		pmsFolioService  pms.FolioService       = &pmsFolioServiceStub{}
		hospitalitySvc   hospitality.Service    = &hospitalityServiceStub{}
		restaurantSvc    restaurant.Service     = &restaurantServiceStub{}
		retailSvc        retail.Service         = &retailServiceStub{}
	)

	// 5. Create Fiber server
	server := api.NewServer(
		cfg, log,
		featureRegistry, authService,
		txService, paymentService,
		inventoryService, customerService,
		employeeService, auditService,
		hwManager, syncQueue,
		pmsAdapter, pmsFolioService,
		hospitalitySvc, restaurantSvc,
		retailSvc, database,
	)

	// 6. Setup and register routes
	server.Setup()
	server.RegisterRoutes()

	// 7. Start server with graceful shutdown
	addr := cfg.Server.Addr()

	// Start server in a goroutine
	serverErr := make(chan error, 1)
	go func() {
		log.Info("HTTP server listening", zap.String("addr", addr))
		serverErr <- server.Listen(addr)
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		if err != nil {
			log.Error("server error", zap.Error(err))
			os.Exit(1)
		}
	case sig := <-quit:
		log.Info("shutdown signal received", zap.String("signal", sig.String()))
	}

	// Graceful shutdown
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("server shutdown error", zap.Error(err))
	}

	log.Info("server stopped gracefully")
}

func initLogger(env string) *zap.Logger {
	var cfg zap.Config
	if env == "production" {
		cfg = zap.NewProductionConfig()
		cfg.EncoderConfig.TimeKey = "timestamp"
		cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	} else {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}

	logger, err := cfg.Build()
	if err != nil {
		panic("failed to initialize logger: " + err.Error())
	}
	return logger
}

// ===== Service Stubs =====
// These are minimal implementations that satisfy the interfaces.
// They allow the server to start without full service implementations.

// RequestContext extracts request context info for stubs.
func requestContext(ctx context.Context) string {
	return shared.TenantIDFromContext(ctx)
}

type featureRegistryStub struct{}

func (s *featureRegistryStub) LoadProfile(ctx context.Context, tenantID string) (*feature.BusinessProfile, error) {
	return &feature.BusinessProfile{TenantID: tenantID, Modules: []string{"core"}, Features: map[string]bool{"basic": true}}, nil
}
func (s *featureRegistryStub) IsModuleActive(module string) bool      { return true }
func (s *featureRegistryStub) IsFeatureEnabled(featureKey string, ctx feature.FeatureContext) bool { return true }
func (s *featureRegistryStub) GetActiveModules() []string             { return []string{"core"} }
func (s *featureRegistryStub) ValidateDependencies() error              { return nil }
func (s *featureRegistryStub) ReloadProfile(ctx context.Context, tenantID string) error { return nil }

type authServiceStub struct{}

func (s *authServiceStub) Register(ctx context.Context, tenantID string, req auth.RegisterRequest) (*auth.User, *auth.TokenPair, error) {
	return &auth.User{ID: "user-1", Email: req.Email}, &auth.TokenPair{AccessToken: "token", TokenType: "Bearer"}, nil
}
func (s *authServiceStub) Login(ctx context.Context, tenantID string, req auth.LoginRequest) (*auth.TokenPair, error) {
	return &auth.TokenPair{AccessToken: "token", TokenType: "Bearer"}, nil
}
func (s *authServiceStub) LoginWithPIN(ctx context.Context, tenantID string, req auth.LoginPINRequest) (*auth.TokenPair, error) {
	return &auth.TokenPair{AccessToken: "token", TokenType: "Bearer"}, nil
}
func (s *authServiceStub) RefreshToken(ctx context.Context, req auth.RefreshRequest) (*auth.TokenPair, error) {
	return &auth.TokenPair{AccessToken: "new-token", TokenType: "Bearer"}, nil
}
func (s *authServiceStub) Logout(ctx context.Context, tokenID string) error { return nil }
func (s *authServiceStub) ValidateToken(ctx context.Context, token string) (*auth.User, error) {
	return &auth.User{ID: "user-1"}, nil
}

type transactionServiceStub struct{}

func (s *transactionServiceStub) Create(ctx context.Context, tenantID string, req checkout.CreateTransactionRequest) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: "tx-1", TenantID: tenantID, Status: "open"}, nil
}
func (s *transactionServiceStub) AddItem(ctx context.Context, tenantID, txID string, item checkout.TransactionItem) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID}, nil
}
func (s *transactionServiceStub) RemoveItem(ctx context.Context, tenantID, txID, itemID string) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID}, nil
}
func (s *transactionServiceStub) ApplyDiscount(ctx context.Context, tenantID, txID string, discount checkout.Discount) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID}, nil
}
func (s *transactionServiceStub) Suspend(ctx context.Context, tenantID, txID string) (*checkout.SuspendToken, error) {
	return &checkout.SuspendToken{Token: "suspend-" + txID}, nil
}
func (s *transactionServiceStub) Resume(ctx context.Context, tenantID string, token checkout.SuspendToken) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: "tx-1", TenantID: tenantID, Status: "open"}, nil
}
func (s *transactionServiceStub) Void(ctx context.Context, tenantID, txID string, reason string) error { return nil }
func (s *transactionServiceStub) Complete(ctx context.Context, tenantID, txID string) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID, Status: "completed"}, nil
}
func (s *transactionServiceStub) Get(ctx context.Context, tenantID, txID string) (*checkout.Transaction, error) {
	return &checkout.Transaction{ID: txID, TenantID: tenantID, Status: "open"}, nil
}
func (s *transactionServiceStub) List(ctx context.Context, tenantID string, filter checkout.TransactionFilter) ([]checkout.Transaction, int64, error) {
	return []checkout.Transaction{{ID: "tx-1", TenantID: tenantID}}, 1, nil
}

type paymentServiceStub struct{}

func (s *paymentServiceStub) Process(ctx context.Context, tenantID string, req payment.PaymentRequest) (*payment.PaymentResult, error) {
	return &payment.PaymentResult{PaymentID: "pay-1", Status: "approved"}, nil
}
func (s *paymentServiceStub) Refund(ctx context.Context, tenantID string, req payment.RefundRequest) (*payment.RefundResult, error) {
	return &payment.RefundResult{RefundID: "ref-1", Status: "approved"}, nil
}
func (s *paymentServiceStub) Split(ctx context.Context, tenantID string, req payment.SplitRequest) (*payment.PaymentResult, error) {
	return &payment.PaymentResult{PaymentID: "split-1", Status: "approved"}, nil
}
func (s *paymentServiceStub) GetMethods(ctx context.Context, tenantID string) ([]payment.PaymentMethod, error) {
	return []payment.PaymentMethod{{ID: "cash", Name: "Cash", Type: "cash", Enabled: true}}, nil
}
func (s *paymentServiceStub) Tokenize(ctx context.Context, tenantID string, card payment.CardData) (*payment.Token, error) {
	return &payment.Token{Token: "tok-1", Last4: "1234", Brand: "visa"}, nil
}

type inventoryServiceStub struct{}

func (s *inventoryServiceStub) CreateProduct(ctx context.Context, tenantID string, req inventory.CreateProductRequest) (*inventory.Product, error) {
	return &inventory.Product{ID: "prod-1", TenantID: tenantID, Name: req.Name}, nil
}
func (s *inventoryServiceStub) GetProduct(ctx context.Context, tenantID, productID string) (*inventory.Product, error) {
	return &inventory.Product{ID: productID, TenantID: tenantID}, nil
}
func (s *inventoryServiceStub) UpdateProduct(ctx context.Context, tenantID, productID string, req inventory.UpdateProductRequest) (*inventory.Product, error) {
	return &inventory.Product{ID: productID, TenantID: tenantID}, nil
}
func (s *inventoryServiceStub) DeleteProduct(ctx context.Context, tenantID, productID string) error { return nil }
func (s *inventoryServiceStub) ListProducts(ctx context.Context, tenantID string, filter inventory.ProductFilter) ([]inventory.Product, int64, error) {
	return []inventory.Product{{ID: "prod-1", TenantID: tenantID}}, 1, nil
}
func (s *inventoryServiceStub) SearchByBarcode(ctx context.Context, tenantID, barcode string) (*inventory.Product, error) {
	return &inventory.Product{ID: "prod-bar", TenantID: tenantID, Barcode: barcode}, nil
}
func (s *inventoryServiceStub) AdjustStock(ctx context.Context, tenantID string, adj inventory.StockAdjustment) (*inventory.Product, error) {
	return &inventory.Product{ID: adj.ProductID, TenantID: tenantID}, nil
}
func (s *inventoryServiceStub) GetLowStock(ctx context.Context, tenantID string) ([]inventory.Product, error) {
	return []inventory.Product{}, nil
}
func (s *inventoryServiceStub) CreateCategory(ctx context.Context, tenantID string, cat *inventory.Category) (*inventory.Category, error) {
	return &inventory.Category{ID: "cat-1", TenantID: tenantID, Name: cat.Name}, nil
}
func (s *inventoryServiceStub) GetCategory(ctx context.Context, tenantID, categoryID string) (*inventory.Category, error) {
	return &inventory.Category{ID: categoryID, TenantID: tenantID}, nil
}
func (s *inventoryServiceStub) ListCategories(ctx context.Context, tenantID string) ([]inventory.Category, error) {
	return []inventory.Category{{ID: "cat-1", TenantID: tenantID, Name: "Default"}}, nil
}
func (s *inventoryServiceStub) UpdateCategory(ctx context.Context, tenantID, categoryID string, cat *inventory.Category) (*inventory.Category, error) {
	return &inventory.Category{ID: categoryID, TenantID: tenantID}, nil
}
func (s *inventoryServiceStub) DeleteCategory(ctx context.Context, tenantID, categoryID string) error { return nil }

type customerServiceStub struct{}

func (s *customerServiceStub) CreateCustomer(ctx context.Context, tenantID string, req customer.CreateCustomerRequest) (*customer.Customer, error) {
	return &customer.Customer{ID: "cust-1", TenantID: tenantID, Email: req.Email}, nil
}
func (s *customerServiceStub) GetCustomer(ctx context.Context, tenantID, customerID string) (*customer.Customer, error) {
	return &customer.Customer{ID: customerID, TenantID: tenantID}, nil
}
func (s *customerServiceStub) UpdateCustomer(ctx context.Context, tenantID, customerID string, req customer.UpdateCustomerRequest) (*customer.Customer, error) {
	return &customer.Customer{ID: customerID, TenantID: tenantID}, nil
}
func (s *customerServiceStub) DeleteCustomer(ctx context.Context, tenantID, customerID string) error { return nil }
func (s *customerServiceStub) ListCustomers(ctx context.Context, tenantID string, filter customer.CustomerFilter) ([]customer.Customer, int64, error) {
	return []customer.Customer{{ID: "cust-1", TenantID: tenantID}}, 1, nil
}
func (s *customerServiceStub) GetLoyalty(ctx context.Context, tenantID, customerID string) (*customer.LoyaltyInfo, error) {
	return &customer.LoyaltyInfo{Points: 100, Tier: "gold"}, nil
}
func (s *customerServiceStub) AdjustLoyalty(ctx context.Context, tenantID, customerID string, req customer.LoyaltyAdjustRequest) (*customer.LoyaltyInfo, error) {
	return &customer.LoyaltyInfo{Points: 200, Tier: "gold"}, nil
}
func (s *customerServiceStub) ExportGDPR(ctx context.Context, tenantID, customerID string) (map[string]interface{}, error) {
	return map[string]interface{}{"customer_id": customerID, "data": "exported"}, nil
}
func (s *customerServiceStub) EraseGDPR(ctx context.Context, tenantID, customerID string) error { return nil }

type employeeServiceStub struct{}

func (s *employeeServiceStub) CreateEmployee(ctx context.Context, tenantID string, req employee.CreateEmployeeRequest) (*employee.Employee, error) {
	return &employee.Employee{ID: "emp-1", TenantID: tenantID, Email: req.Email}, nil
}
func (s *employeeServiceStub) GetEmployee(ctx context.Context, tenantID, employeeID string) (*employee.Employee, error) {
	return &employee.Employee{ID: employeeID, TenantID: tenantID}, nil
}
func (s *employeeServiceStub) UpdateEmployee(ctx context.Context, tenantID, employeeID string, req employee.UpdateEmployeeRequest) (*employee.Employee, error) {
	return &employee.Employee{ID: employeeID, TenantID: tenantID}, nil
}
func (s *employeeServiceStub) DeleteEmployee(ctx context.Context, tenantID, employeeID string) error { return nil }
func (s *employeeServiceStub) ListEmployees(ctx context.Context, tenantID string, filter employee.EmployeeFilter) ([]employee.Employee, int64, error) {
	return []employee.Employee{{ID: "emp-1", TenantID: tenantID}}, 1, nil
}
func (s *employeeServiceStub) OpenShift(ctx context.Context, tenantID string, req employee.OpenShiftRequest) (*employee.Shift, error) {
	return &employee.Shift{ID: "shift-1", TenantID: tenantID, Status: "open"}, nil
}
func (s *employeeServiceStub) CloseShift(ctx context.Context, tenantID, shiftID string, req employee.CloseShiftRequest) (*employee.Shift, error) {
	return &employee.Shift{ID: shiftID, TenantID: tenantID, Status: "closed"}, nil
}
func (s *employeeServiceStub) GetCurrentShift(ctx context.Context, tenantID, employeeID string) (*employee.Shift, error) {
	return &employee.Shift{ID: "shift-1", TenantID: tenantID, EmployeeID: employeeID, Status: "open"}, nil
}
func (s *employeeServiceStub) AddCashMovement(ctx context.Context, tenantID string, movement employee.CashMovement) (*employee.CashMovement, error) {
	return &employee.CashMovement{ID: "cm-1", ShiftID: movement.ShiftID}, nil
}

type auditServiceStub struct{}

func (s *auditServiceStub) LogAction(ctx context.Context, tenantID string, log audit.AuditLog) (*audit.AuditLog, error) {
	return &audit.AuditLog{ID: "log-1", TenantID: tenantID}, nil
}
func (s *auditServiceStub) GetAuditTrail(ctx context.Context, tenantID string, filter audit.AuditFilter) ([]audit.AuditLog, int64, error) {
	return []audit.AuditLog{{ID: "log-1", TenantID: tenantID}}, 1, nil
}
func (s *auditServiceStub) GetLedgerEntries(ctx context.Context, tenantID string, filter audit.LedgerFilter) ([]audit.LedgerEntry, int64, error) {
	return []audit.LedgerEntry{{ID: "le-1", TenantID: tenantID}}, 1, nil
}
func (s *auditServiceStub) VerifyLedger(ctx context.Context, tenantID string, startDate, endDate time.Time) (bool, []audit.LedgerEntry, error) {
	return true, []audit.LedgerEntry{}, nil
}

type hardwareManagerStub struct{}

func (s *hardwareManagerStub) CreateDevice(ctx context.Context, tenantID string, req hardware.CreateDeviceRequest) (*hardware.Device, error) {
	return &hardware.Device{ID: "dev-1", TenantID: tenantID, Name: req.Name}, nil
}
func (s *hardwareManagerStub) GetDevice(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID}, nil
}
func (s *hardwareManagerStub) UpdateDevice(ctx context.Context, tenantID, deviceID string, device *hardware.Device) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID}, nil
}
func (s *hardwareManagerStub) DeleteDevice(ctx context.Context, tenantID, deviceID string) error { return nil }
func (s *hardwareManagerStub) ListDevices(ctx context.Context, tenantID string, filter hardware.DeviceFilter) ([]hardware.Device, int64, error) {
	return []hardware.Device{{ID: "dev-1", TenantID: tenantID}}, 1, nil
}
func (s *hardwareManagerStub) Connect(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID, Status: hardware.DeviceStatusOnline}, nil
}
func (s *hardwareManagerStub) Disconnect(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID, Status: hardware.DeviceStatusOffline}, nil
}
func (s *hardwareManagerStub) PrintReceipt(ctx context.Context, tenantID, deviceID string, receipt hardware.ReceiptData) error { return nil }
func (s *hardwareManagerStub) GetDeviceStatus(ctx context.Context, tenantID, deviceID string) (*hardware.Device, error) {
	return &hardware.Device{ID: deviceID, TenantID: tenantID, Status: hardware.DeviceStatusOnline}, nil
}

type syncQueueStub struct{}

func (s *syncQueueStub) Enqueue(ctx context.Context, tenantID string, item sync.SyncItem) (*sync.SyncItem, error) {
	return &sync.SyncItem{ID: "sync-1", TenantID: tenantID}, nil
}
func (s *syncQueueStub) Dequeue(ctx context.Context, tenantID string, limit int) ([]sync.SyncItem, error) {
	return []sync.SyncItem{}, nil
}
func (s *syncQueueStub) GetQueue(ctx context.Context, tenantID string, status string, page, pageSize int) ([]sync.SyncItem, int64, error) {
	return []sync.SyncItem{{ID: "sync-1", TenantID: tenantID}}, 1, nil
}
func (s *syncQueueStub) GetQueueStats(ctx context.Context, tenantID string) (*sync.QueueStats, error) {
	return &sync.QueueStats{Total: 0, Pending: 0}, nil
}
func (s *syncQueueStub) ProcessItem(ctx context.Context, tenantID, itemID string) error { return nil }
func (s *syncQueueStub) RetryItem(ctx context.Context, tenantID, itemID string) error   { return nil }
func (s *syncQueueStub) GetFailedItems(ctx context.Context, tenantID string, page, pageSize int) ([]sync.SyncItem, int64, error) {
	return []sync.SyncItem{}, 0, nil
}

type pmsAdapterStub struct{}

func (s *pmsAdapterStub) Authenticate(ctx context.Context) (*pms.AuthToken, error) {
	return &pms.AuthToken{Token: "pms-token"}, nil
}
func (s *pmsAdapterStub) GetFolios(ctx context.Context, tenantID string, filter pms.FolioFilter) ([]pms.Folio, int64, error) {
	return []pms.Folio{{ID: "f-1", RoomNumber: "101"}}, 1, nil
}
func (s *pmsAdapterStub) GetFolioByID(ctx context.Context, tenantID, folioID string) (*pms.Folio, error) {
	return &pms.Folio{ID: folioID, RoomNumber: "101"}, nil
}
func (s *pmsAdapterStub) GetGuestByRoom(ctx context.Context, tenantID, roomNumber string) (*pms.Guest, error) {
	return &pms.Guest{ID: "g-1", Name: "John Doe", RoomNumber: roomNumber}, nil
}
func (s *pmsAdapterStub) SearchGuests(ctx context.Context, tenantID, query string) ([]pms.Guest, error) {
	return []pms.Guest{{ID: "g-1", Name: query}}, nil
}
func (s *pmsAdapterStub) PostChargeToFolio(ctx context.Context, tenantID, folioID string, charge pms.FolioCharge) (*pms.Charge, error) {
	return &pms.Charge{ID: "c-1", Description: charge.Description, Amount: charge.Amount}, nil
}
func (s *pmsAdapterStub) SyncGuests(ctx context.Context, tenantID string, since time.Time) ([]pms.Guest, error) {
	return []pms.Guest{}, nil
}
func (s *pmsAdapterStub) HandleWebhook(ctx context.Context, tenantID string, payload []byte) error { return nil }

type pmsFolioServiceStub struct{}

func (s *pmsFolioServiceStub) GetFolios(ctx context.Context, tenantID string, filter pms.FolioFilter) ([]pms.Folio, int64, error) {
	return []pms.Folio{{ID: "f-1"}}, 1, nil
}
func (s *pmsFolioServiceStub) PostCharge(ctx context.Context, tenantID, folioID string, charge pms.FolioCharge) (*pms.Charge, error) {
	return &pms.Charge{ID: "c-1", Amount: charge.Amount}, nil
}
func (s *pmsFolioServiceStub) SearchGuests(ctx context.Context, tenantID, query string) ([]pms.Guest, error) {
	return []pms.Guest{{ID: "g-1", Name: query}}, nil
}
func (s *pmsFolioServiceStub) Sync(ctx context.Context, tenantID string) error { return nil }

type hospitalityServiceStub struct{}

func (s *hospitalityServiceStub) CreateRoomServiceOrder(ctx context.Context, tenantID string, order hospitality.RoomServiceOrder) (*hospitality.RoomServiceOrder, error) {
	return &hospitality.RoomServiceOrder{ID: "rs-1", TenantID: tenantID, RoomNumber: order.RoomNumber}, nil
}
func (s *hospitalityServiceStub) GetRoomServiceOrders(ctx context.Context, tenantID string, status string, page, pageSize int) ([]hospitality.RoomServiceOrder, int64, error) {
	return []hospitality.RoomServiceOrder{{ID: "rs-1", TenantID: tenantID}}, 1, nil
}
func (s *hospitalityServiceStub) UpdateRoomServiceStatus(ctx context.Context, tenantID, orderID, status string) (*hospitality.RoomServiceOrder, error) {
	return &hospitality.RoomServiceOrder{ID: orderID, TenantID: tenantID, Status: status}, nil
}
func (s *hospitalityServiceStub) CreateSpaBooking(ctx context.Context, tenantID string, booking hospitality.SpaBooking) (*hospitality.SpaBooking, error) {
	return &hospitality.SpaBooking{ID: "spa-1", TenantID: tenantID, Service: booking.Service}, nil
}
func (s *hospitalityServiceStub) GetSpaBookings(ctx context.Context, tenantID string, date string, page, pageSize int) ([]hospitality.SpaBooking, int64, error) {
	return []hospitality.SpaBooking{{ID: "spa-1", TenantID: tenantID}}, 1, nil
}
func (s *hospitalityServiceStub) UpdateSpaBooking(ctx context.Context, tenantID, bookingID string, updates map[string]interface{}) (*hospitality.SpaBooking, error) {
	return &hospitality.SpaBooking{ID: bookingID, TenantID: tenantID}, nil
}

type restaurantServiceStub struct{}

func (s *restaurantServiceStub) GetTables(ctx context.Context, tenantID, section string) ([]restaurant.Table, error) {
	return []restaurant.Table{{ID: "t-1", TenantID: tenantID, Number: "1"}}, nil
}
func (s *restaurantServiceStub) CreateTable(ctx context.Context, tenantID string, req restaurant.CreateTableRequest) (*restaurant.Table, error) {
	return &restaurant.Table{ID: "t-1", TenantID: tenantID, Number: req.Number, Name: req.Name}, nil
}
func (s *restaurantServiceStub) UpdateTableStatus(ctx context.Context, tenantID, tableID, status string) (*restaurant.Table, error) {
	return &restaurant.Table{ID: tableID, TenantID: tenantID, Status: status}, nil
}
func (s *restaurantServiceStub) CreateOrder(ctx context.Context, tenantID string, order restaurant.Order) (*restaurant.Order, error) {
	return &restaurant.Order{ID: "o-1", TenantID: tenantID, TableID: order.TableID}, nil
}
func (s *restaurantServiceStub) GetOrder(ctx context.Context, tenantID, orderID string) (*restaurant.Order, error) {
	return &restaurant.Order{ID: orderID, TenantID: tenantID}, nil
}
func (s *restaurantServiceStub) UpdateOrder(ctx context.Context, tenantID, orderID string, updates map[string]interface{}) (*restaurant.Order, error) {
	return &restaurant.Order{ID: orderID, TenantID: tenantID}, nil
}
func (s *restaurantServiceStub) GetKDSQueue(ctx context.Context, tenantID string, status string) ([]restaurant.KDSItem, error) {
	return []restaurant.KDSItem{{ID: "kds-1", TenantID: tenantID}}, nil
}
func (s *restaurantServiceStub) UpdateKDSItemStatus(ctx context.Context, tenantID, itemID, status string) (*restaurant.KDSItem, error) {
	return &restaurant.KDSItem{ID: itemID, TenantID: tenantID, Status: status}, nil
}
func (s *restaurantServiceStub) SplitOrder(ctx context.Context, tenantID, orderID string, req restaurant.SplitOrderRequest) ([]restaurant.Order, error) {
	return []restaurant.Order{{ID: "o-1a", TenantID: tenantID}, {ID: "o-1b", TenantID: tenantID}}, nil
}

type retailServiceStub struct{}

func (s *retailServiceStub) CaptureWeight(ctx context.Context, tenantID string, measurement retail.WeightMeasurement) (*retail.WeightMeasurement, error) {
	return &retail.WeightMeasurement{ID: "wm-1", TenantID: tenantID, ProductID: measurement.ProductID}, nil
}
func (s *retailServiceStub) PrintLabels(ctx context.Context, tenantID string, req retail.LabelRequest) (int, error) {
	return req.Quantity, nil
}
func (s *retailServiceStub) RegisterWarranty(ctx context.Context, tenantID string, req retail.WarrantyRequest) (*retail.Warranty, error) {
	return &retail.Warranty{ID: "w-1", TenantID: tenantID, ProductID: req.ProductID}, nil
}
func (s *retailServiceStub) GetWarranty(ctx context.Context, tenantID, warrantyID string) (*retail.Warranty, error) {
	return &retail.Warranty{ID: warrantyID, TenantID: tenantID}, nil
}
func (s *retailServiceStub) ListWarranties(ctx context.Context, tenantID, productID, customerID string) ([]retail.Warranty, error) {
	return []retail.Warranty{{ID: "w-1", TenantID: tenantID}}, nil
}
