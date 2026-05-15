-- ============================================================================
-- NeXuS POS — Rollback: Initial PostgreSQL Migration
-- ============================================================================
-- Drops all objects created by 001_init.up.sql in correct dependency order.
-- ============================================================================

-- ---------------------------------------------------------------------------
-- Drop partition management function
-- ---------------------------------------------------------------------------
DROP FUNCTION IF EXISTS public.create_transaction_partition(VARCHAR(63), INT, INT);

-- ---------------------------------------------------------------------------
-- Drop audit ledger
-- ---------------------------------------------------------------------------
DROP TABLE IF EXISTS public.audit_ledger CASCADE;

-- ---------------------------------------------------------------------------
-- Drop tenant schemas (find all tenant_* schemas and drop them)
-- ---------------------------------------------------------------------------
DO $$
DECLARE
    schema_rec RECORD;
BEGIN
    FOR schema_rec IN
        SELECT schema_name
        FROM information_schema.schemata
        WHERE schema_name LIKE 'tenant_%'
    LOOP
        EXECUTE format('DROP SCHEMA IF EXISTS %I CASCADE', schema_rec.schema_name);
    END LOOP;
END;
$$;

-- ---------------------------------------------------------------------------
-- Drop tenant creation function
-- ---------------------------------------------------------------------------
DROP FUNCTION IF EXISTS public.create_tenant_schema(VARCHAR(64));

-- ---------------------------------------------------------------------------
-- Drop updated_at trigger function
-- ---------------------------------------------------------------------------
DROP FUNCTION IF EXISTS public.set_updated_at();

-- ---------------------------------------------------------------------------
-- Drop tenants table (in public schema)
-- ---------------------------------------------------------------------------
DROP TABLE IF EXISTS public.tenants CASCADE;

-- ---------------------------------------------------------------------------
-- Drop extensions (only if no other objects depend on them)
-- ---------------------------------------------------------------------------
DROP EXTENSION IF EXISTS "pg_trgm";
DROP EXTENSION IF EXISTS "pgcrypto";
DROP EXTENSION IF EXISTS "uuid-ossp";
DROP EXTENSION IF EXISTS "btree_gin";
