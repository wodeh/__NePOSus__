# SPEC.md — NeXuS Modular POS System

## 1. System Overview

A modular, plugin-based POS system supporting two deployment modes:
- **NeXuS PMS Hospitality Module**: Deeply integrated into NeXuS Property Management System for hotels, resorts, villas, spas, etc.
- **Standalone Multi-Business POS**: Configurable, industry-agnostic POS for restaurants, supermarkets, retail, services.

All features dynamically activated by a centralized `business_profile` configuration. Irrelevant features are never exposed.

## 2. Architecture Principles

- **Modular Monolith + Plugins**: Core engine loads only enabled vertical modules at runtime
- **Multi-Tenancy**: Schema-per-tenant PostgreSQL with Row-Level Security fallback
- **Cloud-Native + Offline-First**: Sync queue, SQLite/IndexedDB fallback, conflict resolution
- **PCI-DSS Level 1, GDPR/CCPA, SOC 2**: End-to-end encryption, tokenization, audit trails
- **SOLID, Clean Architecture, 12-Factor App**: Strict separation of concerns

## 3. Module Structure

```
core/                    # Universal: checkout, payments, users, audit, reporting
├── auth/               # JWT + OAuth2 + OIDC + biometric PIN
├── checkout/           # Cart, transactions, idempotency, draft/suspend/resume
├── payment/            # Tokenization, split bills, multi-gateway
├── inventory/          # Stock tracking, weight, batch, expiry
├── customer/           # CRM, loyalty, profiles
├── employee/           # RBAC, shifts, permissions
├── audit/              # Immutable ledger, tamper-proof logs
├── reporting/          # BI dashboards, exports
├── hardware/           # Abstracted driver interface
└── sync/               # Offline queue, background worker

pms-integration/         # NeXuS PMS module
├── folio/              # Guest folio charging, room posting
├── guest/              # Guest profile sync
├── outlet/             # Multi-outlet management
├── sync/               # PMS bidirectional sync, conflict resolution
└── seasonal/           # Dynamic pricing, package billing

verticals/
├── hospitality/        # Hotel/resort POS (folio, room service, spa)
├── restaurant/         # Dine-in, KDS, table management, QR ordering
├── retail/             # Supermarket, shelf labels, weight, barcode
└── services/           # Appointments, invoicing, general

hardware/
├── interfaces/         # Abstract driver contracts
├── printers/           # ESC/POS, thermal, label
├── scanners/           # Barcode, RFID
├── scales/             # Weight integration
├── drawers/            # Cash drawer
├── terminals/          # NFC, EMV, PMS terminal
└── ble-usb/           # WebSerial, WebUSB, BLE adapters

integrations/
├── erp/                # SAP, Oracle, MS Dynamics
├── accounting/         # QuickBooks, Xero, Sage
├── ecommerce/          # Shopify, WooCommerce
├── messaging/          # SMS, WhatsApp
├── webhooks/           # Event-driven outbound
└── gateways/           # Payment provider adapters
```

## 4. Business Profile Configuration

Central schema controlling all feature activation:

```typescript
interface BusinessProfile {
  tenantId: string;
  businessType: 'hotel' | 'resort' | 'villa' | 'restaurant' | 'supermarket' | 'retail' | 'services' | 'general';
  activeModules: ModuleName[];
  features: FeatureConfig;
  pmsConfig?: PMSIntegrationConfig;
  hardware: HardwareProfile;
  integrations: IntegrationConfig;
  branding: WhiteLabelConfig;
}
```

Module activation map (ONLY these modules per vertical):
- Hotel/Resort: core + pms-integration + hospitality + hardware + integrations
- Restaurant: core + restaurant + hardware (limited) + integrations
- Supermarket/Retail: core + retail + hardware (full) + integrations
- Services/General: core + services + hardware (basic) + integrations

## 5. Technology Stack

- **Backend**: NestJS (Node.js) + PostgreSQL + Redis + SQLite (offline)
- **Frontend**: Next.js + Tailwind + PWA + Service Workers
- **Mobile/Desktop**: React Native + Electron
- **Real-time**: WebSockets (Socket.io)
- **Auth**: JWT + OAuth2 + OIDC + biometric/PIN
- **Payments**: Stripe + Adyen SDKs, EMV/NFC terminal APIs
- **Infra**: Docker + Kubernetes + Terraform + AWS/GCP + Prometheus/Grafana

## 6. Database Strategy

- **Multi-tenant**: Schema-per-tenant with shared `public` schema for tenant metadata
- **RLS**: Row-level security policies on all tenant tables
- **Offline**: SQLite per-device with deterministic sync
- **Partitioning**: Time-based partitioning for transactions, audit_logs
- **Archival**: Automated S3 archival for data > 2 years

## 7. API Strategy

- **Primary**: REST (OpenAPI 3.0)
- **Complex Queries**: GraphQL (optional)
- **Real-time**: WebSockets
- **Events**: Webhooks for outbound integrations
- **Hardware**: Abstracted driver interface (TypeScript interfaces)

## 8. Security Requirements

- PCI-DSS Level 1: Tokenization (never store raw PAN)
- GDPR/CCPA: Right to erasure, data portability, consent tracking
- SOC 2: Access controls, change management, monitoring
- End-to-end encryption: AES-256-GCM for data at rest, TLS 1.3 in transit
- RBAC: Role-based access with resource-level permissions
- Audit: Immutable ledger for all financial transactions

## 9. Offline Strategy

- Service Worker caches UI assets + API responses
- SQLite/IndexedDB for local transaction queue
- Background sync worker processes queue when online
- Conflict resolution: Last-write-wins with merge strategy for non-conflicting fields
- Idempotency keys prevent duplicate transactions on sync

## 10. Compliance Matrix

| Requirement | Implementation |
|-------------|---------------|
| PCI-DSS L1 | Tokenization via Adyen/Stripe, never store PAN |
| GDPR | Consent tracking, right to erasure, data export |
| SOC 2 | RBAC, audit trails, change management |
| Encryption | AES-256-GCM at rest, TLS 1.3 in transit |
| Backup | Automated S3, point-in-time recovery |
| DR | Multi-AZ, RPO < 5min, RTO < 30min |
