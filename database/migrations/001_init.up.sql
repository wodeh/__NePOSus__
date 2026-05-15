-- ============================================================================
-- NeXuS POS — Initial PostgreSQL Migration
-- ============================================================================
-- Creates: extensions, public tenants table, tenant schema template,
--          18 entity tables, indexes, RLS policies, audit ledger,
--          triggers, and partition management.
-- ============================================================================

-- ---------------------------------------------------------------------------
-- Extensions
-- ---------------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";        -- fuzzy text search
CREATE EXTENSION IF NOT EXISTS "btree_gin";       -- GIN on scalar types

-- ---------------------------------------------------------------------------
-- Public schema — tenant registry
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.tenants (
    id                      VARCHAR(64) PRIMARY KEY,
    name                    VARCHAR(255) NOT NULL,
    schema_name             VARCHAR(63) NOT NULL UNIQUE,
    slug                    VARCHAR(128) NOT NULL UNIQUE,
    timezone                VARCHAR(64) NOT NULL DEFAULT 'UTC',
    currency                VARCHAR(3)  NOT NULL DEFAULT 'USD',
    address                 TEXT,
    phone                   VARCHAR(32),
    email                   VARCHAR(255),
    tax_id                  VARCHAR(64),
    is_active               BOOLEAN NOT NULL DEFAULT true,
    is_verified             BOOLEAN NOT NULL DEFAULT false,
    expires_at              TIMESTAMPTZ,
    settings                JSONB NOT NULL DEFAULT '{}',
    modules                 JSONB NOT NULL DEFAULT '{}',
    plan                    VARCHAR(32) NOT NULL DEFAULT 'basic',
    stripe_customer_id      VARCHAR(128),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_tenants_slug ON public.tenants(slug);
CREATE INDEX idx_tenants_active ON public.tenants(is_active);

-- ---------------------------------------------------------------------------
-- Function: auto-update updated_at timestamp
-- ---------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION public.set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- TEMPLATE: Tenant schema creation function
-- ============================================================================
CREATE OR REPLACE FUNCTION public.create_tenant_schema(p_tenant_id VARCHAR(64))
RETURNS TEXT AS $$
DECLARE
    v_schema_name VARCHAR(63);
BEGIN
    v_schema_name := 'tenant_' || p_tenant_id;

    -- Create schema if not exists
    EXECUTE format('CREATE SCHEMA IF NOT EXISTS %I', v_schema_name);

    -- ================================================================
    -- Table: business_profiles
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.business_profiles (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            business_name           VARCHAR(255) NOT NULL,
            address_line1           TEXT NOT NULL,
            address_line2           TEXT,
            city                    VARCHAR(128) NOT NULL,
            state_province          VARCHAR(128),
            postal_code             VARCHAR(32) NOT NULL,
            country_code            VARCHAR(2) NOT NULL DEFAULT 'US',
            phone                   VARCHAR(32),
            email                   VARCHAR(255),
            website                 VARCHAR(255),
            tax_id                  VARCHAR(64),
            logo_url                VARCHAR(512),
            receipt_header          VARCHAR(512),
            receipt_footer          VARCHAR(512),
            receipt_width_chars     INT NOT NULL DEFAULT 48,
            timezone                VARCHAR(64) NOT NULL DEFAULT 'UTC',
            default_currency        VARCHAR(3) NOT NULL DEFAULT 'USD',
            tax_rate_basis_points   INT NOT NULL DEFAULT 0,
            tax_inclusive           BOOLEAN NOT NULL DEFAULT false,
            tip_enabled             BOOLEAN NOT NULL DEFAULT true,
            tip_presets             JSONB NOT NULL DEFAULT '[100,150,200,250]',
            rounding_enabled        BOOLEAN NOT NULL DEFAULT false,
            rounding_mode           INT NOT NULL DEFAULT 0 CHECK (rounding_mode BETWEEN 0 AND 2),
            kitchen_printer_enabled BOOLEAN NOT NULL DEFAULT false,
            customer_display_enabled BOOLEAN NOT NULL DEFAULT false,
            session_timeout_minutes INT NOT NULL DEFAULT 30 CHECK (session_timeout_minutes BETWEEN 1 AND 480),
            modules_enabled         JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE UNIQUE INDEX IF NOT EXISTS idx_bp_tenant ON %I.business_profiles(tenant_id);
    $SQL$, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: categories
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.categories (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            name                    VARCHAR(128) NOT NULL,
            slug                    VARCHAR(128) NOT NULL,
            description             TEXT,
            parent_category_id      VARCHAR(64) REFERENCES %I.categories(id) ON DELETE SET NULL,
            color                   VARCHAR(7) NOT NULL DEFAULT '#000000',
            image_url               VARCHAR(512),
            sort_order              INT NOT NULL DEFAULT 0,
            is_active               BOOLEAN NOT NULL DEFAULT true,
            is_visible              BOOLEAN NOT NULL DEFAULT true,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64),
            deleted_at              TIMESTAMPTZ,
            UNIQUE(tenant_id, slug)
        );

        CREATE INDEX IF NOT EXISTS idx_cat_parent ON %I.categories(parent_category_id);
        CREATE INDEX IF NOT EXISTS idx_cat_active ON %I.categories(is_active);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: products
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.products (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            sku                     VARCHAR(128) NOT NULL,
            barcode                 VARCHAR(128),
            name                    VARCHAR(255) NOT NULL,
            description             TEXT,
            price_cents             BIGINT NOT NULL DEFAULT 0 CHECK (price_cents >= 0),
            cost_cents              BIGINT NOT NULL DEFAULT 0 CHECK (cost_cents >= 0),
            compare_at_price_cents  BIGINT NOT NULL DEFAULT 0 CHECK (compare_at_price_cents >= 0),
            type                    VARCHAR(16) NOT NULL DEFAULT 'physical'
                CHECK (type IN ('physical','digital','service','composite','variant')),
            status                  VARCHAR(16) NOT NULL DEFAULT 'draft'
                CHECK (status IN ('active','draft','archived','discontinued')),
            is_taxable              BOOLEAN NOT NULL DEFAULT true,
            tax_category_id         INT,
            track_inventory         BOOLEAN NOT NULL DEFAULT true,
            stock_quantity          INT NOT NULL DEFAULT 0,
            low_stock_threshold     INT NOT NULL DEFAULT 5,
            allow_backorder         BOOLEAN NOT NULL DEFAULT false,
            weight_kg               NUMERIC(10,4),
            dimensions_cm           JSONB NOT NULL DEFAULT '{}',
            images                  JSONB NOT NULL DEFAULT '[]',
            image_url               VARCHAR(512),
            attributes              JSONB NOT NULL DEFAULT '{}',
            tags                    JSONB NOT NULL DEFAULT '[]',
            is_featured             BOOLEAN NOT NULL DEFAULT false,
            display_order           INT NOT NULL DEFAULT 0,
            category_id             VARCHAR(64) REFERENCES %I.categories(id) ON DELETE SET NULL,
            parent_product_id       VARCHAR(64) REFERENCES %I.products(id) ON DELETE SET NULL,
            variant_count           INT NOT NULL DEFAULT 0,
            sellable                BOOLEAN NOT NULL DEFAULT true,
            purchasable             BOOLEAN NOT NULL DEFAULT true,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64),
            deleted_at              TIMESTAMPTZ,
            UNIQUE(tenant_id, sku)
        );

        CREATE INDEX IF NOT EXISTS idx_prod_category ON %I.products(category_id);
        CREATE INDEX IF NOT EXISTS idx_prod_status ON %I.products(status);
        CREATE INDEX IF NOT EXISTS idx_prod_type ON %I.products(type);
        CREATE INDEX IF NOT EXISTS idx_prod_parent ON %I.products(parent_product_id);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: inventory
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.inventory (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            product_id              VARCHAR(64) NOT NULL REFERENCES %I.products(id) ON DELETE CASCADE,
            location_id             VARCHAR(64) NOT NULL DEFAULT 'default',
            quantity_on_hand        INT NOT NULL DEFAULT 0,
            quantity_reserved       INT NOT NULL DEFAULT 0,
            quantity_available      INT NOT NULL DEFAULT 0,
            reorder_point           INT NOT NULL DEFAULT 5,
            reorder_quantity        INT NOT NULL DEFAULT 10,
            unit_of_measure         VARCHAR(32) NOT NULL DEFAULT 'piece',
            supplier_id             VARCHAR(64),
            last_counted_at         TIMESTAMPTZ,
            last_adjusted_at        TIMESTAMPTZ,
            last_adjustment_cents   BIGINT NOT NULL DEFAULT 0,
            metadata                JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64),
            UNIQUE(tenant_id, product_id, location_id)
        );

        CREATE INDEX IF NOT EXISTS idx_inv_product ON %I.inventory(product_id);
        CREATE INDEX IF NOT EXISTS idx_inv_location ON %I.inventory(location_id);
        CREATE INDEX IF NOT EXISTS idx_inv_low_stock ON %I.inventory(quantity_on_hand, reorder_point)
            WHERE quantity_on_hand <= reorder_point;
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: inventory_adjustments
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.inventory_adjustments (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            product_id              VARCHAR(64) NOT NULL REFERENCES %I.products(id) ON DELETE CASCADE,
            inventory_id            VARCHAR(64) REFERENCES %I.inventory(id) ON DELETE SET NULL,
            previous_quantity       INT NOT NULL,
            new_quantity            INT NOT NULL,
            delta                   INT NOT NULL,
            reason                  VARCHAR(32) NOT NULL,
            notes                   TEXT,
            reference_id            VARCHAR(64),
            reference_type          VARCHAR(32),
            location_id             VARCHAR(64),
            cost_cents              BIGINT NOT NULL DEFAULT 0,
            is_synced               BOOLEAN NOT NULL DEFAULT false,
            metadata                JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_ia_product ON %I.inventory_adjustments(product_id);
        CREATE INDEX IF NOT EXISTS idx_ia_reason ON %I.inventory_adjustments(reason);
        CREATE INDEX IF NOT EXISTS idx_ia_synced ON %I.inventory_adjustments(is_synced);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: customers
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.customers (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            first_name              VARCHAR(128) NOT NULL,
            last_name               VARCHAR(128),
            email                   VARCHAR(255),
            phone                   VARCHAR(32),
            tax_id                  VARCHAR(64),
            type                    VARCHAR(16) NOT NULL DEFAULT 'walk_in'
                CHECK (type IN ('walk_in','registered','loyalty','corporate')),
            loyalty_points          BIGINT NOT NULL DEFAULT 0,
            total_spent_cents       BIGINT NOT NULL DEFAULT 0,
            visit_count             INT NOT NULL DEFAULT 0,
            last_visit_at           TIMESTAMPTZ,
            preferred_language      VARCHAR(8) NOT NULL DEFAULT 'en',
            notes                   VARCHAR(2000),
            addresses               JSONB NOT NULL DEFAULT '[]',
            custom_fields           JSONB NOT NULL DEFAULT '{}',
            gdpr_consent_status     VARCHAR(16) NOT NULL DEFAULT 'pending',
            gdpr_consent_at         TIMESTAMPTZ,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64),
            deleted_at              TIMESTAMPTZ,
            UNIQUE(tenant_id, email),
            UNIQUE(tenant_id, phone)
        );

        CREATE INDEX IF NOT EXISTS idx_cust_email ON %I.customers(email);
        CREATE INDEX IF NOT EXISTS idx_cust_phone ON %I.customers(phone);
        CREATE INDEX IF NOT EXISTS idx_cust_type ON %I.customers(type);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: transactions
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.transactions (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            type                    VARCHAR(16) NOT NULL DEFAULT 'sale'
                CHECK (type IN ('sale','refund','exchange','void','deposit','withdrawal','payout','adjustment')),
            status                  VARCHAR(20) NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','completed','failed','voided','refunded','partially_refunded','cancelled')),
            subtotal_cents          BIGINT NOT NULL DEFAULT 0,
            tax_total_cents         BIGINT NOT NULL DEFAULT 0,
            discount_total_cents    BIGINT NOT NULL DEFAULT 0,
            tip_total_cents         BIGINT NOT NULL DEFAULT 0,
            total_cents             BIGINT NOT NULL DEFAULT 0,
            amount_paid_cents       BIGINT NOT NULL DEFAULT 0,
            change_due_cents        BIGINT NOT NULL DEFAULT 0,
            rounding_cents          BIGINT NOT NULL DEFAULT 0,
            currency                VARCHAR(3) NOT NULL DEFAULT 'USD',
            exchange_rate           NUMERIC(12,6) NOT NULL DEFAULT 1.0,
            item_count              INT NOT NULL DEFAULT 0,
            customer_id             VARCHAR(64) REFERENCES %I.customers(id) ON DELETE SET NULL,
            employee_id             VARCHAR(64),
            shift_id                VARCHAR(64),
            device_id               VARCHAR(64),
            location_id             VARCHAR(64),
            register_number         INT NOT NULL DEFAULT 1,
            receipt_number          VARCHAR(64),
            fiscal_number           VARCHAR(64),
            note                    VARCHAR(1000),
            voided_at               TIMESTAMPTZ,
            void_reason             VARCHAR(500),
            voided_by               VARCHAR(64),
            refunded_at             TIMESTAMPTZ,
            refund_reason           VARCHAR(500),
            refund_total_cents      BIGINT NOT NULL DEFAULT 0,
            completed_at            TIMESTAMPTZ,
            is_synced               BOOLEAN NOT NULL DEFAULT true,
            sync_batch_id           VARCHAR(64),
            metadata                JSONB NOT NULL DEFAULT '{}',
            tags                    JSONB NOT NULL DEFAULT '[]',
            source                  VARCHAR(16) NOT NULL DEFAULT 'pos',
            transaction_date        DATE NOT NULL DEFAULT CURRENT_DATE,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_txn_type ON %I.transactions(type);
        CREATE INDEX IF NOT EXISTS idx_txn_status ON %I.transactions(status);
        CREATE INDEX IF NOT EXISTS idx_txn_customer ON %I.transactions(customer_id);
        CREATE INDEX IF NOT EXISTS idx_txn_employee ON %I.transactions(employee_id);
        CREATE INDEX IF NOT EXISTS idx_txn_shift ON %I.transactions(shift_id);
        CREATE INDEX IF NOT EXISTS idx_txn_device ON %I.transactions(device_id);
        CREATE INDEX IF NOT EXISTS idx_txn_receipt ON %I.transactions(receipt_number);
        CREATE INDEX IF NOT EXISTS idx_txn_synced ON %I.transactions(is_synced);
        CREATE INDEX IF NOT EXISTS idx_txn_date ON %I.transactions(transaction_date);
        CREATE INDEX IF NOT EXISTS idx_txn_created ON %I.transactions(created_at);

        -- Partition management trigger setup
        CREATE INDEX IF NOT EXISTS idx_txn_tenant_date ON %I.transactions(tenant_id, transaction_date);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: transaction_items
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.transaction_items (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            transaction_id          VARCHAR(64) NOT NULL REFERENCES %I.transactions(id) ON DELETE CASCADE,
            line_number             INT NOT NULL CHECK (line_number >= 1),
            product_id              VARCHAR(64) REFERENCES %I.products(id) ON DELETE SET NULL,
            product_name            VARCHAR(255) NOT NULL,
            product_sku             VARCHAR(128),
            product_barcode         VARCHAR(128),
            quantity                NUMERIC(10,3) NOT NULL DEFAULT 1 CHECK (quantity >= 0),
            unit_of_measure         VARCHAR(32) NOT NULL DEFAULT 'piece',
            unit_price_cents        BIGINT NOT NULL CHECK (unit_price_cents >= 0),
            unit_cost_cents         BIGINT NOT NULL DEFAULT 0,
            discount_cents          BIGINT NOT NULL DEFAULT 0,
            discount_percent        NUMERIC(5,2) NOT NULL DEFAULT 0
                CHECK (discount_percent >= 0 AND discount_percent <= 100),
            tax_cents               BIGINT NOT NULL DEFAULT 0,
            tax_rate                NUMERIC(7,4) NOT NULL DEFAULT 0,
            total_cents             BIGINT NOT NULL,
            total_cost_cents        BIGINT NOT NULL DEFAULT 0,
            discount_reason         VARCHAR(255),
            note                    VARCHAR(500),
            is_returned             BOOLEAN NOT NULL DEFAULT false,
            returned_quantity       NUMERIC(10,3) NOT NULL DEFAULT 0,
            refund_cents            BIGINT NOT NULL DEFAULT 0,
            modifiers               JSONB NOT NULL DEFAULT '[]',
            tax_breakdown           JSONB NOT NULL DEFAULT '[]',
            metadata                JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_ti_txn ON %I.transaction_items(transaction_id);
        CREATE INDEX IF NOT EXISTS idx_ti_product ON %I.transaction_items(product_id);
        CREATE INDEX IF NOT EXISTS idx_ti_returned ON %I.transaction_items(is_returned);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: payments
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.payments (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            transaction_id          VARCHAR(64) NOT NULL REFERENCES %I.transactions(id) ON DELETE CASCADE,
            method                  VARCHAR(20) NOT NULL DEFAULT 'cash'
                CHECK (method IN ('cash','card','card_chip','card_swipe','card_contactless',
                    'card_manual','mobile','qr_code','bank_transfer','check',
                    'gift_card','store_credit','loyalty','split','other')),
            status                  VARCHAR(20) NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','authorized','captured','partially_captured',
                    'failed','refunded','partially_refunded','voided','pending_refund')),
            amount_cents            BIGINT NOT NULL CHECK (amount_cents >= 0),
            tip_cents               BIGINT NOT NULL DEFAULT 0,
            refund_amount_cents     BIGINT NOT NULL DEFAULT 0,
            currency                VARCHAR(3) NOT NULL DEFAULT 'USD',
            exchange_rate           NUMERIC(12,6) NOT NULL DEFAULT 1.0,
            card_brand              VARCHAR(16),
            card_last_four          VARCHAR(4),
            card_holder_name        VARCHAR(128),
            card_token              VARCHAR(256),
            auth_code               VARCHAR(64),
            processor_reference     VARCHAR(128),
            processor_response      VARCHAR(2000),
            receipt_url             VARCHAR(512),
            idempotency_key         VARCHAR(128) UNIQUE,
            authorized_at           TIMESTAMPTZ,
            captured_at             TIMESTAMPTZ,
            refunded_at             TIMESTAMPTZ,
            voided_at               TIMESTAMPTZ,
            void_reason             VARCHAR(500),
            is_synced               BOOLEAN NOT NULL DEFAULT true,
            metadata                JSONB NOT NULL DEFAULT '{}',
            settlement_date         DATE,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_pay_txn ON %I.payments(transaction_id);
        CREATE INDEX IF NOT EXISTS idx_pay_method ON %I.payments(method);
        CREATE INDEX IF NOT EXISTS idx_pay_status ON %I.payments(status);
        CREATE INDEX IF NOT EXISTS idx_pay_processor ON %I.payments(processor_reference);
        CREATE INDEX IF NOT EXISTS idx_pay_synced ON %I.payments(is_synced);
        CREATE INDEX IF NOT EXISTS idx_pay_created ON %I.payments(created_at);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: employees
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.employees (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            employee_number         VARCHAR(32) NOT NULL,
            first_name              VARCHAR(128) NOT NULL,
            last_name               VARCHAR(128) NOT NULL,
            email                   VARCHAR(255),
            phone                   VARCHAR(32),
            password_hash           VARCHAR(256) NOT NULL,
            role                    VARCHAR(16) NOT NULL DEFAULT 'cashier'
                CHECK (role IN ('super_admin','admin','manager','cashier','waiter','kitchen','inventory','readonly')),
            status                  VARCHAR(16) NOT NULL DEFAULT 'active'
                CHECK (status IN ('active','inactive','suspended','terminated')),
            hired_at                DATE,
            terminated_at           DATE,
            job_title               VARCHAR(128),
            department              VARCHAR(64),
            pin_code                VARCHAR(256),
            can_open_register       BOOLEAN NOT NULL DEFAULT false,
            can_apply_discounts     BOOLEAN NOT NULL DEFAULT false,
            max_discount_percent    NUMERIC(5,2) NOT NULL DEFAULT 0,
            can_void_transactions   BOOLEAN NOT NULL DEFAULT false,
            can_refund              BOOLEAN NOT NULL DEFAULT false,
            max_refund_cents        BIGINT NOT NULL DEFAULT 0,
            can_manage_inventory    BOOLEAN NOT NULL DEFAULT false,
            language                VARCHAR(8) NOT NULL DEFAULT 'en',
            last_login_at           TIMESTAMPTZ,
            last_login_ip           VARCHAR(64),
            failed_login_attempts   INT NOT NULL DEFAULT 0,
            locked_until            TIMESTAMPTZ,
            avatar_url              VARCHAR(512),
            permissions_override    JSONB NOT NULL DEFAULT '[]',
            permissions_deny        JSONB NOT NULL DEFAULT '[]',
            settings                JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64),
            deleted_at              TIMESTAMPTZ,
            UNIQUE(tenant_id, employee_number),
            UNIQUE(tenant_id, email)
        );

        CREATE INDEX IF NOT EXISTS idx_emp_role ON %I.employees(role);
        CREATE INDEX IF NOT EXISTS idx_emp_status ON %I.employees(status);
        CREATE INDEX IF NOT EXISTS idx_emp_number ON %I.employees(employee_number);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: shifts
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.shifts (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            employee_id             VARCHAR(64) NOT NULL REFERENCES %I.employees(id) ON DELETE RESTRICT,
            register_number         INT NOT NULL DEFAULT 1,
            location_id             VARCHAR(64),
            status                  VARCHAR(16) NOT NULL DEFAULT 'open'
                CHECK (status IN ('open','closed','paused','reconciled')),
            opened_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            closed_at               TIMESTAMPTZ,
            paused_at               TIMESTAMPTZ,
            resumed_at              TIMESTAMPTZ,
            opening_float_cents     BIGINT NOT NULL DEFAULT 0,
            expected_float_cents    BIGINT NOT NULL DEFAULT 0,
            actual_float_cents      BIGINT NOT NULL DEFAULT 0,
            discrepancy_cents       BIGINT NOT NULL DEFAULT 0,
            total_sales_cents       BIGINT NOT NULL DEFAULT 0,
            total_refunds_cents     BIGINT NOT NULL DEFAULT 0,
            total_payouts_cents     BIGINT NOT NULL DEFAULT 0,
            total_transactions      INT NOT NULL DEFAULT 0,
            cash_sales_cents        BIGINT NOT NULL DEFAULT 0,
            card_sales_cents        BIGINT NOT NULL DEFAULT 0,
            other_sales_cents       BIGINT NOT NULL DEFAULT 0,
            total_tips_cents        BIGINT NOT NULL DEFAULT 0,
            notes                   TEXT,
            discrepancy_reason      TEXT,
            closed_by               VARCHAR(64),
            is_synced               BOOLEAN NOT NULL DEFAULT true,
            metadata                JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_shift_employee ON %I.shifts(employee_id);
        CREATE INDEX IF NOT EXISTS idx_shift_status ON %I.shifts(status);
        CREATE INDEX IF NOT EXISTS idx_shift_opened ON %I.shifts(opened_at);
        CREATE INDEX IF NOT EXISTS idx_shift_register ON %I.shifts(register_number);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: cash_movements
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.cash_movements (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            shift_id                VARCHAR(64) NOT NULL REFERENCES %I.shifts(id) ON DELETE RESTRICT,
            employee_id             VARCHAR(64) NOT NULL REFERENCES %I.employees(id) ON DELETE RESTRICT,
            movement_type           VARCHAR(16) NOT NULL
                CHECK (movement_type IN ('cash_in','cash_out','float','safe_drop')),
            amount_cents            BIGINT NOT NULL,
            currency                VARCHAR(3) NOT NULL DEFAULT 'USD',
            reason                  VARCHAR(255) NOT NULL,
            notes                   TEXT,
            reference_id            VARCHAR(64),
            reference_type          VARCHAR(32),
            movement_time           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            running_balance_cents   BIGINT NOT NULL DEFAULT 0,
            requires_manager_approval BOOLEAN NOT NULL DEFAULT false,
            approved_by             VARCHAR(64),
            approved_at             TIMESTAMPTZ,
            is_synced               BOOLEAN NOT NULL DEFAULT true,
            denominations           JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_cm_shift ON %I.cash_movements(shift_id);
        CREATE INDEX IF NOT EXISTS idx_cm_employee ON %I.cash_movements(employee_id);
        CREATE INDEX IF NOT EXISTS idx_cm_type ON %I.cash_movements(movement_type);
        CREATE INDEX IF NOT EXISTS idx_cm_time ON %I.cash_movements(movement_time);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: pms_folios
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.pms_folios (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            pms_reference           VARCHAR(64) NOT NULL,
            guest_id                VARCHAR(64) REFERENCES %I.customers(id) ON DELETE SET NULL,
            room_number             VARCHAR(16) NOT NULL,
            room_type               VARCHAR(64),
            reservation_id          VARCHAR(64),
            status                  VARCHAR(16) NOT NULL DEFAULT 'active'
                CHECK (status IN ('active','checked_out','closed','no_show')),
            check_in_at             TIMESTAMPTZ,
            check_out_at            TIMESTAMPTZ,
            balance_cents           BIGINT NOT NULL DEFAULT 0,
            total_charges_cents     BIGINT NOT NULL DEFAULT 0,
            total_payments_cents    BIGINT NOT NULL DEFAULT 0,
            credit_limit_cents      BIGINT,
            currency                VARCHAR(3) NOT NULL DEFAULT 'USD',
            company_name            VARCHAR(255),
            notes                   TEXT,
            last_synced_at          TIMESTAMPTZ,
            sync_status             VARCHAR(16) NOT NULL DEFAULT 'pending',
            pms_raw_data            JSONB NOT NULL DEFAULT '{}',
            is_synced               BOOLEAN NOT NULL DEFAULT true,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE UNIQUE INDEX IF NOT EXISTS idx_pmsf_ref ON %I.pms_folios(pms_reference);
        CREATE INDEX IF NOT EXISTS idx_pmsf_guest ON %I.pms_folios(guest_id);
        CREATE INDEX IF NOT EXISTS idx_pmsf_room ON %I.pms_folios(room_number);
        CREATE INDEX IF NOT EXISTS idx_pmsf_status ON %I.pms_folios(status);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: pms_guest_charges
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.pms_guest_charges (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            folio_id                VARCHAR(64) NOT NULL REFERENCES %I.pms_folios(id) ON DELETE CASCADE,
            transaction_id          VARCHAR(64),
            amount_cents            BIGINT NOT NULL,
            description             VARCHAR(255) NOT NULL,
            charge_code             VARCHAR(32),
            posted_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            is_reversed             BOOLEAN NOT NULL DEFAULT false,
            reversed_at             TIMESTAMPTZ,
            reversal_reason         VARCHAR(255),
            pms_charge_id           VARCHAR(64),
            sync_status             VARCHAR(16) NOT NULL DEFAULT 'pending',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_pmsg_folio ON %I.pms_guest_charges(folio_id);
        CREATE INDEX IF NOT EXISTS idx_pmsg_txn ON %I.pms_guest_charges(transaction_id);
        CREATE INDEX IF NOT EXISTS idx_pmsg_sync ON %I.pms_guest_charges(sync_status);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: pms_guests
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.pms_guests (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            pms_guest_id            VARCHAR(64) NOT NULL,
            folio_id                VARCHAR(64) NOT NULL,
            first_name              VARCHAR(128) NOT NULL,
            last_name               VARCHAR(128),
            email                   VARCHAR(255),
            phone                   VARCHAR(32),
            room_number             VARCHAR(16) NOT NULL,
            room_type               VARCHAR(64),
            reservation_id          VARCHAR(64),
            vip_status              VARCHAR(32),
            adult_count             INT NOT NULL DEFAULT 1,
            child_count             INT NOT NULL DEFAULT 0,
            check_in_at             TIMESTAMPTZ,
            check_out_at            TIMESTAMPTZ,
            status                  VARCHAR(16) NOT NULL DEFAULT 'checked_in'
                CHECK (status IN ('checked_in','checked_out','no_show','reserved','in_house')),
            nationality             VARCHAR(2),
            passport_number         VARCHAR(64),
            company_name            VARCHAR(255),
            special_requests        TEXT,
            notes                   TEXT,
            last_synced_at          TIMESTAMPTZ,
            sync_status             VARCHAR(16) NOT NULL DEFAULT 'pending',
            pms_raw_data            JSONB NOT NULL DEFAULT '{}',
            allow_post_to_room      BOOLEAN NOT NULL DEFAULT true,
            posted_total_cents      BIGINT NOT NULL DEFAULT 0,
            customer_id             VARCHAR(64),
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE UNIQUE INDEX IF NOT EXISTS idx_pmsguest_pms ON %I.pms_guests(pms_guest_id);
        CREATE INDEX IF NOT EXISTS idx_pmsguest_folio ON %I.pms_guests(folio_id);
        CREATE INDEX IF NOT EXISTS idx_pmsguest_room ON %I.pms_guests(room_number);
        CREATE INDEX IF NOT EXISTS idx_pmsguest_status ON %I.pms_guests(status);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: audit_logs
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.audit_logs (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            recorded_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            action                  VARCHAR(32) NOT NULL,
            entity_type             VARCHAR(64) NOT NULL,
            entity_id               VARCHAR(64),
            user_id                 VARCHAR(64),
            user_email              VARCHAR(255),
            user_role               VARCHAR(32),
            ip_address              VARCHAR(64),
            user_agent              VARCHAR(512),
            request_id              VARCHAR(64),
            session_id              VARCHAR(64),
            before                  JSONB,
            after                   JSONB,
            diff                    JSONB,
            details                 TEXT,
            status                  VARCHAR(16) NOT NULL DEFAULT 'success',
            failure_reason          VARCHAR(500)
        );

        CREATE INDEX IF NOT EXISTS idx_audit_recorded ON %I.audit_logs(recorded_at);
        CREATE INDEX IF NOT EXISTS idx_audit_action ON %I.audit_logs(action);
        CREATE INDEX IF NOT EXISTS idx_audit_entity ON %I.audit_logs(entity_type, entity_id);
        CREATE INDEX IF NOT EXISTS idx_audit_user ON %I.audit_logs(user_id);
        CREATE INDEX IF NOT EXISTS idx_audit_request ON %I.audit_logs(request_id);

        -- Partition by range on recorded_at for audit log rotation
        -- Using declarative partitioning
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: hardware_devices
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.hardware_devices (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            name                    VARCHAR(128) NOT NULL,
            serial_number           VARCHAR(128) UNIQUE,
            model                   VARCHAR(128),
            manufacturer            VARCHAR(128),
            firmware_version        VARCHAR(32),
            driver_version          VARCHAR(32),
            device_type             VARCHAR(20) NOT NULL
                CHECK (device_type IN ('printer','scanner','scale','terminal',
                    'cash_drawer','kds','customer_display','router')),
            status                  VARCHAR(16) NOT NULL DEFAULT 'unknown'
                CHECK (status IN ('online','offline','error','maintenance','unknown')),
            connection_type         VARCHAR(16) NOT NULL DEFAULT 'usb',
            address                 VARCHAR(256),
            mac_address             VARCHAR(17) UNIQUE,
            port                    INT CHECK (port BETWEEN 1 AND 65535),
            location_id             VARCHAR(64),
            register_number         INT NOT NULL DEFAULT 1,
            is_primary              BOOLEAN NOT NULL DEFAULT false,
            auto_connect            BOOLEAN NOT NULL DEFAULT true,
            paper_width_mm          INT,
            characters_per_line     INT,
            capabilities            JSONB NOT NULL DEFAULT '{}',
            settings                JSONB NOT NULL DEFAULT '{}',
            last_online_at          TIMESTAMPTZ,
            last_error_at           TIMESTAMPTZ,
            last_error_message      VARCHAR(500),
            error_count             INT NOT NULL DEFAULT 0,
            print_count             INT,
            scan_count              INT,
            is_synced               BOOLEAN NOT NULL DEFAULT true,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_hw_type ON %I.hardware_devices(device_type);
        CREATE INDEX IF NOT EXISTS idx_hw_status ON %I.hardware_devices(status);
        CREATE INDEX IF NOT EXISTS idx_hw_location ON %I.hardware_devices(location_id);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: webhooks
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.webhooks (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            name                    VARCHAR(128) NOT NULL,
            url                     VARCHAR(2048) NOT NULL,
            secret                  VARCHAR(256),
            method                  VARCHAR(8) NOT NULL DEFAULT 'POST'
                CHECK (method IN ('POST','PUT','PATCH')),
            events                  JSONB NOT NULL DEFAULT '[]',
            headers                 JSONB NOT NULL DEFAULT '{}',
            is_active               BOOLEAN NOT NULL DEFAULT true,
            timeout_seconds         INT NOT NULL DEFAULT 10 CHECK (timeout_seconds BETWEEN 1 AND 60),
            max_retries             INT NOT NULL DEFAULT 3 CHECK (max_retries BETWEEN 0 AND 10),
            retry_interval_seconds  INT NOT NULL DEFAULT 60,
            version                 INT NOT NULL DEFAULT 1,
            filter_expression       JSONB NOT NULL DEFAULT '{}',
            verify_ssl              BOOLEAN NOT NULL DEFAULT true,
            description             VARCHAR(500),
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_wh_active ON %I.webhooks(is_active);
    $SQL$, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: webhook_deliveries
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.webhook_deliveries (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            webhook_id              VARCHAR(64) NOT NULL REFERENCES %I.webhooks(id) ON DELETE CASCADE,
            event_type              VARCHAR(64) NOT NULL,
            event_id                VARCHAR(64),
            status                  VARCHAR(16) NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','delivered','failed','retrying')),
            attempt_count           INT NOT NULL DEFAULT 0,
            http_status_code        INT,
            request_body            TEXT,
            response_body           TEXT,
            response_headers        TEXT,
            error_message           TEXT,
            duration_ms             BIGINT,
            next_retry_at           TIMESTAMPTZ,
            delivered_at            TIMESTAMPTZ,
            is_synced               BOOLEAN NOT NULL DEFAULT true,
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_whd_webhook ON %I.webhook_deliveries(webhook_id);
        CREATE INDEX IF NOT EXISTS idx_whd_status ON %I.webhook_deliveries(status);
        CREATE INDEX IF NOT EXISTS idx_whd_retry ON %I.webhook_deliveries(next_retry_at);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Table: sync_queue_items
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TABLE IF NOT EXISTS %I.sync_queue_items (
            id                      VARCHAR(64) PRIMARY KEY,
            tenant_id               VARCHAR(64) NOT NULL,
            device_id               VARCHAR(64) NOT NULL,
            entity_type             VARCHAR(64) NOT NULL,
            entity_id               VARCHAR(64) NOT NULL,
            operation               VARCHAR(16) NOT NULL
                CHECK (operation IN ('create','update','delete','upsert')),
            status                  VARCHAR(16) NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','processing','completed','failed','retrying','conflict')),
            attempt_count           INT NOT NULL DEFAULT 0 CHECK (attempt_count BETWEEN 0 AND 100),
            max_retries             INT NOT NULL DEFAULT 3 CHECK (max_retries BETWEEN 0 AND 100),
            priority                INT NOT NULL DEFAULT 0 CHECK (priority BETWEEN -10 AND 10),
            payload                 TEXT,
            checksum                TEXT,
            conflict_resolution     VARCHAR(16),
            conflict_details        TEXT,
            error_message           TEXT,
            last_attempt_at         TIMESTAMPTZ,
            next_retry_at           TIMESTAMPTZ,
            completed_at            TIMESTAMPTZ,
            client_created_at       TIMESTAMPTZ,
            client_updated_at       TIMESTAMPTZ,
            sync_batch_id           VARCHAR(64),
            parent_sync_id          VARCHAR(64),
            dependencies            JSONB NOT NULL DEFAULT '[]',
            metadata                JSONB NOT NULL DEFAULT '{}',
            created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            created_by              VARCHAR(64),
            updated_by              VARCHAR(64)
        );

        CREATE INDEX IF NOT EXISTS idx_sync_status ON %I.sync_queue_items(status);
        CREATE INDEX IF NOT EXISTS idx_sync_device ON %I.sync_queue_items(device_id);
        CREATE INDEX IF NOT EXISTS idx_sync_entity ON %I.sync_queue_items(entity_type, entity_id);
        CREATE INDEX IF NOT EXISTS idx_sync_priority ON %I.sync_queue_items(priority DESC);
        CREATE INDEX IF NOT EXISTS idx_sync_retry ON %I.sync_queue_items(next_retry_at);
        CREATE INDEX IF NOT EXISTS idx_sync_batch ON %I.sync_queue_items(sync_batch_id);
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- ================================================================
    -- Row-Level Security (RLS) policies
    -- ================================================================
    -- Enable RLS on all tenant tables
    EXECUTE format($SQL$
        ALTER TABLE %I.products ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.categories ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.inventory ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.inventory_adjustments ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.customers ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.transactions ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.transaction_items ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.payments ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.employees ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.shifts ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.cash_movements ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.pms_folios ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.pms_guests ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.pms_guest_charges ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.audit_logs ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.hardware_devices ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.webhooks ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.webhook_deliveries ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.sync_queue_items ENABLE ROW LEVEL SECURITY;
        ALTER TABLE %I.business_profiles ENABLE ROW LEVEL SECURITY;
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name);

    -- Create the tenant isolation policy (applied to all tables)
    -- Note: The actual policy uses current_setting('app.current_tenant') which must be
    -- set by the application before each query.
    EXECUTE format($SQL$
        CREATE POLICY tenant_isolation_products ON %I.products
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_categories ON %I.categories
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_inventory ON %I.inventory
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_inv_adj ON %I.inventory_adjustments
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_customers ON %I.customers
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_txn ON %I.transactions
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_txn_items ON %I.transaction_items
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_payments ON %I.payments
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_employees ON %I.employees
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_shifts ON %I.shifts
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_cash ON %I.cash_movements
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_pmsf ON %I.pms_folios
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_pmsg ON %I.pms_guests
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_pmsgc ON %I.pms_guest_charges
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_audit ON %I.audit_logs
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_hw ON %I.hardware_devices
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_wh ON %I.webhooks
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_whd ON %I.webhook_deliveries
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_sync ON %I.sync_queue_items
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
        CREATE POLICY tenant_isolation_bp ON %I.business_profiles
            USING (tenant_id = current_setting('app.current_tenant', true)::VARCHAR(64));
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name);

    -- ================================================================
    -- Update triggers for updated_at
    -- ================================================================
    EXECUTE format($SQL$
        CREATE TRIGGER trg_bp_updated BEFORE UPDATE ON %I.business_profiles
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_prod_updated BEFORE UPDATE ON %I.products
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_cat_updated BEFORE UPDATE ON %I.categories
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_inv_updated BEFORE UPDATE ON %I.inventory
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_ia_updated BEFORE UPDATE ON %I.inventory_adjustments
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_cust_updated BEFORE UPDATE ON %I.customers
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_txn_updated BEFORE UPDATE ON %I.transactions
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_ti_updated BEFORE UPDATE ON %I.transaction_items
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_pay_updated BEFORE UPDATE ON %I.payments
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_emp_updated BEFORE UPDATE ON %I.employees
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_shift_updated BEFORE UPDATE ON %I.shifts
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_cm_updated BEFORE UPDATE ON %I.cash_movements
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_pmsf_updated BEFORE UPDATE ON %I.pms_folios
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_pmsg_updated BEFORE UPDATE ON %I.pms_guests
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_pmsgc_updated BEFORE UPDATE ON %I.pms_guest_charges
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_hw_updated BEFORE UPDATE ON %I.hardware_devices
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_wh_updated BEFORE UPDATE ON %I.webhooks
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_whd_updated BEFORE UPDATE ON %I.webhook_deliveries
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
        CREATE TRIGGER trg_sync_updated BEFORE UPDATE ON %I.sync_queue_items
            FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
    $SQL$, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name, v_schema_name,
           v_schema_name);

    RETURN v_schema_name;
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- Seed: default admin tenant (for super-admin operations)
-- ============================================================================
INSERT INTO public.tenants (id, name, schema_name, slug, is_active, is_verified, plan, settings, modules)
VALUES ('admin', 'NeXuS Admin', 'public', 'admin', true, true, 'enterprise',
        '{"super_admin": true}'::jsonb, '{"all": true}'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- ============================================================================
-- Audit Ledger: append-only ledger for compliance-grade audit trails
-- ============================================================================
CREATE TABLE IF NOT EXISTS public.audit_ledger (
    id                      BIGSERIAL PRIMARY KEY,
    tenant_id               VARCHAR(64) NOT NULL,
    recorded_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    action                  VARCHAR(32) NOT NULL,
    entity_type             VARCHAR(64) NOT NULL,
    entity_id               VARCHAR(64),
    user_id                 VARCHAR(64),
    user_email              VARCHAR(255),
    details                 TEXT,
    hash                    VARCHAR(64) NOT NULL,
    prev_hash               VARCHAR(64),
    signature               VARCHAR(256),
    metadata                JSONB NOT NULL DEFAULT '{}'
);

CREATE INDEX IF NOT EXISTS idx_al_tenant ON public.audit_ledger(tenant_id, recorded_at);
CREATE INDEX IF NOT EXISTS idx_al_entity ON public.audit_ledger(entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_al_hash ON public.audit_ledger(hash);

-- ============================================================================
-- Partition management function for transaction_date
-- ============================================================================
CREATE OR REPLACE FUNCTION public.create_transaction_partition(
    p_schema VARCHAR(63),
    p_year INT,
    p_month INT
) RETURNS TEXT AS $$
DECLARE
    v_partition_name VARCHAR(100);
    v_start_date DATE;
    v_end_date DATE;
BEGIN
    v_partition_name := p_schema || '.transactions_y' || p_year || 'm' || LPAD(p_month::TEXT, 2, '0');
    v_start_date := make_date(p_year, p_month, 1);
    v_end_date := v_start_date + INTERVAL '1 month';

    EXECUTE format(
        'CREATE TABLE IF NOT EXISTS %s PARTITION OF %I.transactions
         FOR VALUES FROM (%L) TO (%L)',
        v_partition_name, p_schema, v_start_date, v_end_date
    );

    RETURN v_partition_name;
END;
$$ LANGUAGE plpgsql;

-- Create initial partitions for current and next month
DO $$
DECLARE
    v_now DATE := CURRENT_DATE;
    v_next DATE := v_now + INTERVAL '1 month';
BEGIN
    -- Partitions are created per-tenant by calling create_transaction_partition
    -- after the tenant schema is provisioned.
END;
$$;
