# NeXuS POS Go Backend

> **Production-Ready Modular POS Backend** | Go 1.22 | Fiber v2 | Ent ORM  
> **Architecture**: Plugin-based, Multi-tenant, Offline-first, PCI-DSS L1 Ready

---

## Quick Start

```bash
# 1. Start infrastructure
docker-compose up -d postgres redis

# 2. Run migrations
make migrate-up

# 3. Start API server
go run ./cmd/api

# 4. Start sync worker (in another terminal)
go run ./cmd/sync-worker
```

---

## Project Stats

| Metric | Value |
|--------|-------|
| Go source files | 132 |
| Test files | 28 |
| Total Go lines | 45,277 |
| SQL migrations | 2 files, 1,144 lines |
| **Total** | **162 files, ~46,000 lines** |

---

## Module Map

```
cmd/
  api/                    # API server (main.go)
  sync-worker/            # Background sync worker (main.go)

internal/
  config/                 # 15-sub-config struct with env validation
  shared/                 # Errors, types, utils, logger, response envelope
  db/                     # Connection pool, tenant schema resolution
  middleware/             # JWT auth, RBAC, tenant, feature guards, logging

  core/
    feature/              # FeatureRegistry + guards + module dependencies
    auth/                 # JWT + OAuth2 + PIN + biometric + RBAC (8 roles)
    checkout/             # Transactions: idempotency, suspend/resume/void
    payment/              # Stripe + Adyen adapters, split bills, wallets
    inventory/            # Products, categories, stock, low-stock alerts
    customer/             # CRM, loyalty tiers, GDPR export/erasure
    employee/             # RBAC, shifts, cash reconciliation
    audit/                # SHA-256 immutable ledger, tamper detection
    hardware/             # ESC/POS printer, scanner, scale, drawer
    sync/                 # Offline queue, background worker, conflict resolution

  pms/                    # NeXuS PMS: OAuth2, circuit breaker, folio, guest sync

  verticals/
    hospitality/          # Room service, spa, therapist scheduling
    restaurant/           # Tables, KDS, QR ordering, bill splitting
    retail/               # Weight scales, shelf labels, warranty, self-checkout

  api/                    # 14 Fiber handlers + server setup

ent/schema/               # 19 Ent entities with edges, indexes, mixins
database/migrations/      # PostgreSQL init with RLS, partitions, triggers
pkg/                      # ULID gen, pagination helpers
tests/                    # Integration + unit tests
```

---

## Technology Stack

| Layer | Technology |
|-------|-----------|
| Framework | Fiber v2 (fast, Express-like) |
| ORM | Ent (schema-first, code generation) |
| Database | PostgreSQL 16 (multi-tenant schemas + RLS) |
| Cache | Redis 7 (sessions, feature flags, idempotency) |
| Auth | JWT v5 + bcrypt + OAuth2 + PIN + biometric |
| Validation | go-playground/validator |
| Logging | Uber Zap |
| Hardware | Go interfaces + serial/USB/BLE |
| Offline | SQLite queue + goroutine worker |
| Payments | Stripe + Adyen SDKs |
| PMS | go-resty + sony/gobreaker circuit breaker |

---

## Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| **Go over Node.js** | Your NeXuS PMS is Go — shared domain models, team context, single runtime |
| **Fiber over Gin** | Slightly faster, built-in WebSocket support, more middleware |
| **Ent over GORM** | Schema-first, type-safe, better multi-tenant support |
| **Schema-per-tenant** | Strongest isolation, clean separation, easy backup per tenant |
| **Money as int64 cents** | No float rounding errors, PCI-DSS compliant |
| **SHA-256 chained ledger** | Tamper-evident audit trail, append-only |
| **Circuit breaker for PMS** | Prevents cascade failures, auto-recovery |
| **Idempotency everywhere** | UUID keys, 24h Redis retention — safe retries |

---

## Feature Activation Matrix

Features are controlled by `business_profile.active_modules` — only loaded modules execute:

| Module | Hotel | Restaurant | Retail | Services |
|--------|-------|-----------|--------|----------|
| core (checkout, payment, inventory, CRM, employee, audit) | Yes | Yes | Yes | Yes |
| feature (registry, guards) | Yes | Yes | Yes | Yes |
| hardware (printer, scanner, scale, drawer) | Yes | Yes | Yes | Yes |
| sync (offline queue, worker) | Yes | Yes | Yes | Yes |
| **pms** | **Yes** | No | No | No |
| **hospitality** | **Yes** | No | No | No |
| **restaurant** | No | **Yes** | No | No |
| **retail** | No | No | **Yes** | No |

---

## Running Tests

```bash
# Unit tests
go test ./internal/...

# Integration tests (requires Docker)
go test -tags=integration ./tests/integration/...

# All tests
go test -v -race ./...
```

---

## API Endpoints

```
POST   /api/v1/auth/register
POST   /api/v1/auth/login
POST   /api/v1/auth/pin
POST   /api/v1/auth/refresh
POST   /api/v1/auth/logout

POST   /api/v1/checkout/transactions
GET    /api/v1/checkout/transactions/:id
POST   /api/v1/checkout/transactions/:id/suspend
POST   /api/v1/checkout/transactions/:id/resume
POST   /api/v1/checkout/transactions/:id/void

POST   /api/v1/payments/process
POST   /api/v1/payments/refund
POST   /api/v1/payments/split
GET    /api/v1/payments/methods

GET    /api/v1/inventory/products
POST   /api/v1/inventory/products
GET    /api/v1/inventory/products/:id
POST   /api/v1/inventory/adjust
GET    /api/v1/inventory/low-stock

GET    /api/v1/customers
POST   /api/v1/customers
GET    /api/v1/customers/:id/loyalty
POST   /api/v1/customers/:id/loyalty/adjust

POST   /api/v1/employees/shifts/open
POST   /api/v1/employees/shifts/:id/close

GET    /api/v1/audit/logs
GET    /api/v1/audit/ledger

GET    /api/v1/hardware/devices
POST   /api/v1/hardware/devices/:id/print

GET    /api/v1/sync/queue/stats
POST   /api/v1/sync/trigger

GET    /api/v1/pms/folios
POST   /api/v1/pms/folios/:id/charge
GET    /api/v1/pms/guests

POST   /api/v1/hospitality/room-service
POST   /api/v1/hospitality/spa/bookings

GET    /api/v1/restaurant/tables
POST   /api/v1/restaurant/orders
GET    /api/v1/restaurant/kds/queue
POST   /api/v1/restaurant/orders/:id/split

POST   /api/v1/retail/weight
POST   /api/v1/retail/labels
GET    /api/v1/retail/warranties

GET    /health
GET    /health/live
GET    /health/ready
```

---

## License

Internal — Engineering Reference | Copyright 2025 NeXuS Systems
