package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/cenkalti/backoff/v4"
	"github.com/nexus/pos/internal/config"
	"github.com/nexus/pos/internal/shared"
	"go.uber.org/zap"
)

// ---------------------------------------------------------------------------
// Manager — central database manager with connection pooling, tenant
// schema resolution, and transaction support.
// ---------------------------------------------------------------------------

// Manager handles database connections, tenant schema resolution,
// and transactional workloads.
type Manager struct {
	db     *sql.DB
	drv    *entsql.Driver
	config *config.DBConfig
	logger *zap.Logger
}

// DBManager is the package-level manager instance set during Init.
var DBManager *Manager

// Init initialises the database manager from the application configuration.
// It opens the pool, verifies connectivity, and stores the package-level
// singleton.  This function is safe to call once during application startup.
func Init(cfg *config.Config, logger *zap.Logger) error {
	logger.Info("initialising database manager",
		zap.String("host", cfg.DB.Host),
		zap.Int("port", cfg.DB.Port),
		zap.String("database", cfg.DB.Database),
	)

	connStr := cfg.GetDatabaseURL()

	db, err := sql.Open("pgx", connStr)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	db.SetMaxOpenConns(cfg.DB.MaxOpenConns)
	db.SetMaxIdleConns(cfg.DB.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.DB.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.DB.ConnMaxIdleTime)

	// Verify connectivity with retry using exponential backoff.
	check := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return db.PingContext(ctx)
	}
	notify := func(err error, dur time.Duration) {
		logger.Warn("database ping failed, retrying",
			zap.Error(err),
			zap.Duration("retry_in", dur),
		)
	}
	expBackoff := backoff.NewExponentialBackOff()
	expBackoff.MaxElapsedTime = 30 * time.Second
	if err := backoff.RetryNotify(check, expBackoff, notify); err != nil {
		_ = db.Close()
		return fmt.Errorf("database unreachable after retries: %w", err)
	}

	drv := entsql.OpenDB(dialect.Postgres, db)

	DBManager = &Manager{
		db:     db,
		drv:    drv,
		config: &cfg.DB,
		logger: logger,
	}

	logger.Info("database manager initialised",
		zap.Int("max_open_conns", cfg.DB.MaxOpenConns),
		zap.Int("max_idle_conns", cfg.DB.MaxIdleConns),
	)
	return nil
}

// Close gracefully shuts down the database connection pool.
func (m *Manager) Close() error {
	if m.db == nil {
		return nil
	}
	shared.LogInfo(context.Background(), "closing database connection pool")
	return m.db.Close()
}

// DB returns the underlying *sql.DB pool.
func (m *Manager) DB() *sql.DB {
	return m.db
}

// Driver returns the ent dialect driver backed by the connection pool.
func (m *Manager) Driver() *entsql.Driver {
	return m.drv
}

// Ping verifies the database is reachable within the given context.
func (m *Manager) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return m.db.PingContext(ctx)
}

// Stats returns the current sql.DBStats of the connection pool.
func (m *Manager) Stats() sql.DBStats {
	return m.db.Stats()
}

// ---------------------------------------------------------------------------
// Tenant schema resolution
// ---------------------------------------------------------------------------

// SetTenantSchema sets the PostgreSQL search_path for the given tenant
// on the provided *sql.Conn or *sql.Tx so that all subsequent queries
// resolve tables within the tenant's isolated schema.
func SetTenantSchema(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
}, tenantSchema string) error {
	if tenantSchema == "" {
		return shared.NewValidationError("tenant schema cannot be empty")
	}
	// Sanitise: schema names come from a trusted registry — but we
	// still validate against simple identifiers to prevent accidental
	// injection via misconfiguration.
	if !isValidIdentifier(tenantSchema) {
		return shared.NewValidationError(
			fmt.Sprintf("invalid tenant schema name: %s", tenantSchema),
		)
	}

	qry := fmt.Sprintf("SET search_path TO %s, public", tenantSchema)
	_, err := exec.ExecContext(ctx, qry)
	if err != nil {
		return fmt.Errorf("failed to set search_path to %q: %w", tenantSchema, err)
	}
	return nil
}

// ResolveSchema returns the PostgreSQL schema name for a given tenant.
// It follows the convention "tenant_<tenantID>".
func ResolveSchema(tenantID string) string {
	return "tenant_" + tenantID
}

// isValidIdentifier performs a simple validation that s looks like a
// valid PostgreSQL identifier (letters, digits, underscores, max 63 chars).
func isValidIdentifier(s string) bool {
	if s == "" || len(s) > 63 {
		return false
	}
	for i, r := range s {
		if i == 0 && !(r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
		if !(r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Transaction wrapper
// ---------------------------------------------------------------------------

// TxFunc is the callback signature for WithTx.  The callback receives a
// context that carries the transaction object.
type TxFunc func(ctx context.Context) error

// WithTx executes fn inside a database transaction.  If fn returns an
// error the transaction is rolled back; otherwise it is committed.
func (m *Manager) WithTx(ctx context.Context, fn TxFunc) error {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
		ReadOnly:  false,
	})
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	// Store the transaction in context so that downstream code can
	// retrieve it via TxFromContext.
	txCtx := WithTxContext(ctx, tx)

	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback()
			panic(r)
		}
	}()

	if err := fn(txCtx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			shared.LogError(ctx, "transaction rollback failed", rbErr)
			return fmt.Errorf("tx rollback failed after error %v: %w", err, rbErr)
		}
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("transaction commit failed: %w", err)
	}
	return nil
}

// WithTxReadOnly executes fn inside a read-only transaction.
func (m *Manager) WithTxReadOnly(ctx context.Context, fn TxFunc) error {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
		ReadOnly:  true,
	})
	if err != nil {
		return fmt.Errorf("failed to begin read-only transaction: %w", err)
	}

	txCtx := WithTxContext(ctx, tx)

	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback()
			panic(r)
		}
	}()

	if err := fn(txCtx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("tx rollback failed after error %v: %w", err, rbErr)
		}
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("read-only transaction commit failed: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Transaction context propagation
// ---------------------------------------------------------------------------

type txContextKey struct{}

// WithTxContext stores a *sql.Tx inside a context.
func WithTxContext(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, txContextKey{}, tx)
}

// TxFromContext retrieves a *sql.Tx from the context, or nil if none.
func TxFromContext(ctx context.Context) *sql.Tx {
	v, _ := ctx.Value(txContextKey{}).(*sql.Tx)
	return v
}

// WithTenantSchemaInTx sets the tenant search_path inside a running
// transaction.  This is the preferred way to scope queries to a tenant
// when using raw SQL inside a transaction.
func WithTenantSchemaInTx(ctx context.Context, tenantSchema string) error {
	tx := TxFromContext(ctx)
	if tx == nil {
		return shared.NewAppError(shared.CodeInternal, "no active transaction in context", 500)
	}
	return SetTenantSchema(ctx, tx, tenantSchema)
}
