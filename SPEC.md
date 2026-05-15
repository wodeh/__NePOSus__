# SPEC.md — NeXuS POS Go Backend

## 1. Overview
Complete Go backend for the NeXuS Modular POS system. Fiber web framework, Ent ORM, PostgreSQL multi-tenant, plugin-based architecture.

## 2. Technology Stack
- **Framework**: Fiber v2 (github.com/gofiber/fiber/v2)
- **ORM**: Ent (entgo.io/ent) with PostgreSQL
- **Cache**: Redis (github.com/redis/go-redis/v9)
- **Auth**: golang-jwt/jwt/v5, bcrypt, OAuth2 (golang.org/x/oauth2)
- **Validation**: go-playground/validator/v10
- **Config**: caarlos0/env + godotenv
- **Logging**: uber-go/zap
- **DB Migrations**: golang-migrate/migrate/v4
- **Testing**: stretchr/testify, testcontainers-go
- **WebSockets**: gorilla/websocket
- **Hardware**: Go interfaces + serial (github.com/tarm/serial) / USB
- **HTTP Client**: go-resty/resty/v2 (for PMS integration)
- **Circuit Breaker**: sony/gobreaker
- **Rate Limiting**: golang.org/x/time/rate

## 3. Project Structure
```
nexus-pos-go/
├── cmd/
│   ├── api/              # API server (main.go)
│   └── sync-worker/      # Background sync worker (main.go)
├── ent/
│   ├── schema/           # Ent schema files (*.go)
│   └── generate.go       # Ent generation trigger
├── database/
│   └── migrations/       # SQL migrations (*.up.sql, *.down.sql)
├── internal/
│   ├── core/
│   │   ├── feature/      # FeatureRegistry service + middleware
│   │   ├── checkout/     # Transaction service
│   │   ├── payment/      # Payment gateway abstraction
│   │   ├── inventory/    # Inventory service
│   │   ├── customer/     # Customer/CRM service
│   │   ├── employee/     # Employee RBAC + shifts
│   │   ├── audit/        # Immutable SHA-256 ledger
│   │   ├── hardware/     # Hardware abstraction
│   │   └── sync/         # Offline queue + sync worker
│   ├── pms/              # NeXuS PMS integration
│   ├── verticals/
│   │   ├── hospitality/  # Hotel/resort features
│   │   ├── restaurant/   # Restaurant features
│   │   └── retail/       # Retail features
│   ├── api/              # HTTP handlers (Fiber)
│   ├── middleware/       # Auth, tenant, feature guards, logging
│   ├── config/           # Configuration structs + loading
│   ├── db/               # Database connection, tenant resolution
│   └── shared/           # Errors, types, utils, logger
├── pkg/                  # Public shared packages
├── docker-compose.yml
├── Dockerfile
├── go.mod
├── Makefile
└── .env.example
```

## 4. Interface Contracts

### 4.1 Feature Registry
```go
type FeatureRegistry interface {
    LoadProfile(ctx context.Context, tenantID string) (*BusinessProfile, error)
    IsModuleActive(module string) bool
    IsFeatureEnabled(featureKey string, ctx FeatureContext) bool
    GetActiveModules() []string
    ValidateDependencies() error
    ReloadProfile(ctx context.Context, tenantID string) error
}
```

### 4.2 Transaction Service
```go
type TransactionService interface {
    Create(ctx context.Context, req CreateTransactionRequest) (*Transaction, error)
    AddItem(ctx context.Context, txID string, item TransactionItem) (*Transaction, error)
    RemoveItem(ctx context.Context, txID, itemID string) (*Transaction, error)
    ApplyDiscount(ctx context.Context, txID string, discount Discount) (*Transaction, error)
    Suspend(ctx context.Context, txID string) (*SuspendToken, error)
    Resume(ctx context.Context, token SuspendToken) (*Transaction, error)
    Void(ctx context.Context, txID string, reason string) error
    Complete(ctx context.Context, txID string) (*Transaction, error)
    Get(ctx context.Context, txID string) (*Transaction, error)
    List(ctx context.Context, filter TransactionFilter) ([]Transaction, error)
}
```

### 4.3 Payment Gateway
```go
type PaymentGateway interface {
    Process(ctx context.Context, req PaymentRequest) (*PaymentResult, error)
    Refund(ctx context.Context, paymentID string, amount float64) (*RefundResult, error)
    GetMethods(ctx context.Context) ([]PaymentMethod, error)
    Tokenize(ctx context.Context, cardData CardData) (*Token, error)
}
```

### 4.4 Hardware Driver
```go
type HardwareDriver interface {
    Connect(config DeviceConfig) error
    Disconnect() error
    GetStatus() DeviceStatus
    SendCommand(cmd []byte) ([]byte, error)
}

type ReceiptPrinter interface {
    HardwareDriver
    PrintReceipt(receipt ReceiptData) error
    CutPaper(partial bool) error
    OpenDrawer() error
}
```

### 4.5 PMS Adapter
```go
type PMSAdapter interface {
    Authenticate(ctx context.Context) (*AuthToken, error)
    GetFolios(ctx context.Context, filter FolioFilter) ([]Folio, error)
    GetGuestByRoom(ctx context.Context, roomNumber string) (*Guest, error)
    SearchGuests(ctx context.Context, query string) ([]Guest, error)
    PostChargeToFolio(ctx context.Context, folioID string, charge FolioCharge) (*FolioCharge, error)
    SyncGuests(ctx context.Context, since time.Time) ([]Guest, error)
    HandleWebhook(ctx context.Context, payload []byte) error
}
```

## 5. Multi-Tenancy
- PostgreSQL schema-per-tenant with `public` shared schema
- RLS policies on all tenant-scoped tables
- Tenant resolution: subdomain (`{tenant}.pos.nexus.com`) or `X-Tenant-ID` header
- Connection pool per tenant schema via `SET search_path`

## 6. Offline Sync
- SQLite per-device sync queue
- Priority-based processing: transactions(1), inventory(2), logs(3)
- Idempotency keys (UUID) for duplicate prevention
- Conflict resolution: last-write-wins + field-level merge
- Background sync worker with exponential backoff

## 7. Key Rules
- Every file must compile with `go build ./...`
- Every service has interface + implementation + test
- Use context.Context for all operations
- Return errors, never panic in production code
- Use Uber zap for structured logging
- All handlers return JSON with consistent envelope: `{success, data, error, meta}`
