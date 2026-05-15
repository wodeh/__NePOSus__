package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v10"
	"github.com/joho/godotenv"
)

// AppConfig holds general application settings.
type AppConfig struct {
	Env          string        `env:"APP_ENV" envDefault:"development"`
	Port         int           `env:"APP_PORT" envDefault:"8080"`
	Host         string        `env:"APP_HOST" envDefault:"0.0.0.0"`
	Name         string        `env:"APP_NAME" envDefault:"NeXuS POS"`
	Version      string        `env:"APP_VERSION" envDefault:"1.0.0"`
	ReadTimeout  time.Duration `env:"APP_READ_TIMEOUT" envDefault:"10s"`
	WriteTimeout time.Duration `env:"APP_WRITE_TIMEOUT" envDefault:"10s"`
	IdleTimeout  time.Duration `env:"APP_IDLE_TIMEOUT" envDefault:"60s"`
}

// DBConfig holds PostgreSQL connection settings.
type DBConfig struct {
	Host            string        `env:"DB_HOST" envDefault:"localhost"`
	Port            int           `env:"DB_PORT" envDefault:"5432"`
	User            string        `env:"DB_USER" envDefault:"postgres"`
	Password        string        `env:"DB_PASSWORD" envDefault:""`
	Database        string        `env:"DB_DATABASE" envDefault:"nexus_pos"`
	Schema          string        `env:"DB_SCHEMA" envDefault:"public"`
	SSLMode         string        `env:"DB_SSL_MODE" envDefault:"disable"`
	MaxOpenConns    int           `env:"DB_MAX_OPEN_CONNS" envDefault:"25"`
	MaxIdleConns    int           `env:"DB_MAX_IDLE_CONNS" envDefault:"10"`
	ConnMaxLifetime time.Duration `env:"DB_CONN_MAX_LIFETIME" envDefault:"30m"`
	ConnMaxIdleTime time.Duration `env:"DB_CONN_MAX_IDLE_TIME" envDefault:"10m"`
	MigrationPath   string        `env:"DB_MIGRATION_PATH" envDefault:"database/migrations"`
}

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Host         string        `env:"REDIS_HOST" envDefault:"localhost"`
	Port         int           `env:"REDIS_PORT" envDefault:"6379"`
	Password     string        `env:"REDIS_PASSWORD" envDefault:""`
	DB           int           `env:"REDIS_DB" envDefault:"0"`
	PoolSize     int           `env:"REDIS_POOL_SIZE" envDefault:"10"`
	MinIdleConns int           `env:"REDIS_MIN_IDLE_CONNS" envDefault:"2"`
	DialTimeout  time.Duration `env:"REDIS_DIAL_TIMEOUT" envDefault:"5s"`
	ReadTimeout  time.Duration `env:"REDIS_READ_TIMEOUT" envDefault:"3s"`
	WriteTimeout time.Duration `env:"REDIS_WRITE_TIMEOUT" envDefault:"3s"`
}

// JWTConfig holds JWT authentication settings.
type JWTConfig struct {
	Secret           string        `env:"JWT_SECRET,required"`
	AccessTokenTTL   time.Duration `env:"JWT_ACCESS_TOKEN_TTL" envDefault:"15m"`
	RefreshTokenTTL  time.Duration `env:"JWT_REFRESH_TOKEN_TTL" envDefault:"168h"`
	Issuer           string        `env:"JWT_ISSUER" envDefault:"nexus-pos"`
	Audience         []string      `env:"JWT_AUDIENCE" envSeparator:"," envDefault:"nexus-pos"`
}

// AuthConfig holds authentication-related settings.
type AuthConfig struct {
	MaxLoginAttempts     int           `env:"AUTH_MAX_LOGIN_ATTEMPTS" envDefault:"5"`
	LockoutDuration      time.Duration `env:"AUTH_LOCKOUT_DURATION" envDefault:"15m"`
	PasswordMinLength    int           `env:"AUTH_PASSWORD_MIN_LENGTH" envDefault:"8"`
	RequireStrongPassword bool         `env:"AUTH_REQUIRE_STRONG_PASSWORD" envDefault:"true"`
	SessionTTL           time.Duration `env:"AUTH_SESSION_TTL" envDefault:"8h"`
	MFAEnabled           bool          `env:"AUTH_MFA_ENABLED" envDefault:"false"`
	OAuthEnabled         bool          `env:"AUTH_OAUTH_ENABLED" envDefault:"false"`
}

// FeatureConfig holds feature toggle settings.
type FeatureConfig struct {
	MultiCurrency     bool `env:"FEATURE_MULTI_CURRENCY" envDefault:"false"`
	MultiTax          bool `env:"FEATURE_MULTI_TAX" envDefault:"false"`
	InventoryTracking bool `env:"FEATURE_INVENTORY_TRACKING" envDefault:"true"`
	KitchenDisplay    bool `env:"FEATURE_KITCHEN_DISPLAY" envDefault:"false"`
	TableManagement   bool `env:"FEATURE_TABLE_MANAGEMENT" envDefault:"false"`
	LoyaltyProgram    bool `env:"FEATURE_LOYALTY_PROGRAM" envDefault:"false"`
	OfflineMode       bool `env:"FEATURE_OFFLINE_MODE" envDefault:"true"`
	AdvancedReporting bool `env:"FEATURE_ADVANCED_REPORTING" envDefault:"false"`
	SplitPayments     bool `env:"FEATURE_SPLIT_PAYMENTS" envDefault:"true"`
	TipsGratuities    bool `env:"FEATURE_TIPS_GRATUITIES" envDefault:"true"`
}

// SyncConfig holds synchronization settings.
type SyncConfig struct {
	Interval     time.Duration `env:"SYNC_INTERVAL" envDefault:"30s"`
	BatchSize    int           `env:"SYNC_BATCH_SIZE" envDefault:"100"`
	ConflictMode string        `env:"SYNC_CONFLICT_MODE" envDefault:"server_wins"`
	MaxRetries   int           `env:"SYNC_MAX_RETRIES" envDefault:"3"`
	RetryBackoff time.Duration `env:"SYNC_RETRY_BACKOFF" envDefault:"5s"`
}

// PaymentConfig holds payment processing settings.
type PaymentConfig struct {
	DefaultCurrency    string        `env:"PAYMENT_DEFAULT_CURRENCY" envDefault:"USD"`
	StripeEnabled      bool          `env:"PAYMENT_STRIPE_ENABLED" envDefault:"false"`
	StripeSecretKey    string        `env:"PAYMENT_STRIPE_SECRET_KEY" envDefault:""`
	SquareEnabled      bool          `env:"PAYMENT_SQUARE_ENABLED" envDefault:"false"`
	SquareAppID        string        `env:"PAYMENT_SQUARE_APP_ID" envDefault:""`
	AdyenEnabled       bool          `env:"PAYMENT_ADYEN_ENABLED" envDefault:"false"`
	AdyenAPIKey        string        `env:"PAYMENT_ADYEN_API_KEY" envDefault:""`
	TerminalTimeout    time.Duration `env:"PAYMENT_TERMINAL_TIMEOUT" envDefault:"120s"`
	MinPaymentAmount   int64         `env:"PAYMENT_MIN_AMOUNT" envDefault:"1"`
	MaxPaymentAmount   int64         `env:"PAYMENT_MAX_AMOUNT" envDefault:"10000000"`
	RefundWindow       time.Duration `env:"PAYMENT_REFUND_WINDOW" envDefault:"86400h"`
	PartialRefundEnabled bool        `env:"PAYMENT_PARTIAL_REFUND" envDefault:"true"`
}

// PMSConfig holds Property Management System integration settings.
type PMSConfig struct {
	Enabled           bool          `env:"PMS_ENABLED" envDefault:"false"`
	Provider          string        `env:"PMS_PROVIDER" envDefault:""`
	BaseURL           string        `env:"PMS_BASE_URL" envDefault:""`
	APIKey            string        `env:"PMS_API_KEY" envDefault:""`
	SyncInterval      time.Duration `env:"PMS_SYNC_INTERVAL" envDefault:"5m"`
	AutoPostCharges   bool          `env:"PMS_AUTO_POST_CHARGES" envDefault:"true"`
	PostToFolioByDefault bool       `env:"PMS_POST_TO_FOLIO" envDefault:"false"`
}

// HardwareConfig holds hardware device settings.
type HardwareConfig struct {
	PrinterEnabled     bool   `env:"HW_PRINTER_ENABLED" envDefault:"false"`
	PrinterType        string `env:"HW_PRINTER_TYPE" envDefault:"epson"`
	PrinterAddress     string `env:"HW_PRINTER_ADDRESS" envDefault:""`
	ScannerEnabled     bool   `env:"HW_SCANNER_ENABLED" envDefault:"false"`
	ScaleEnabled       bool   `env:"HW_SCALE_ENABLED" envDefault:"false"`
	TerminalEnabled    bool   `env:"HW_TERMINAL_ENABLED" envDefault:"false"`
	TerminalType       string `env:"HW_TERMINAL_TYPE" envDefault:""`
	CashDrawerEnabled  bool   `env:"HW_CASH_DRAWER_ENABLED" envDefault:"false"`
	KDSEnabled         bool   `env:"HW_KDS_ENABLED" envDefault:"false"`
}

// WebhookConfig holds webhook settings.
type WebhookConfig struct {
	MaxRetries     int           `env:"WEBHOOK_MAX_RETRIES" envDefault:"5"`
	RetryBackoff   time.Duration `env:"WEBHOOK_RETRY_BACKOFF" envDefault:"60s"`
	Timeout        time.Duration `env:"WEBHOOK_TIMEOUT" envDefault:"10s"`
	SignatureHeader string       `env:"WEBHOOK_SIGNATURE_HEADER" envDefault:"X-Webhook-Signature"`
	MaxPayloadSize int64         `env:"WEBHOOK_MAX_PAYLOAD_SIZE" envDefault:"1048576"`
}

// SecurityConfig holds security-related settings.
type SecurityConfig struct {
	CORSAllowedOrigins []string      `env:"SECURITY_CORS_ORIGINS" envSeparator:"," envDefault:"*"`
	CORSAllowedMethods []string      `env:"SECURITY_CORS_METHODS" envSeparator:"," envDefault:"GET,POST,PUT,DELETE,PATCH,OPTIONS"`
	CORSAllowedHeaders []string      `env:"SECURITY_CORS_HEADERS" envSeparator:"," envDefault:"Authorization,Content-Type,X-Tenant-ID,X-Request-ID"`
	CORSTrustedOrigins []string      `env:"SECURITY_CORS_TRUSTED_ORIGINS" envSeparator:"," envDefault:""`
	CORSCredentials    bool          `env:"SECURITY_CORS_CREDENTIALS" envDefault:"true"`
	RateLimitRequests  int           `env:"SECURITY_RATE_LIMIT_REQUESTS" envDefault:"100"`
	RateLimitWindow    time.Duration `env:"SECURITY_RATE_LIMIT_WINDOW" envDefault:"1m"`
	HSEnabled          bool          `env:"SECURITY_HSTS_ENABLED" envDefault:"false"`
	CSPPolicy          string        `env:"SECURITY_CSP_POLICY" envDefault:"default-src 'self'"`
	Argon2Time         uint32        `env:"SECURITY_ARGON2_TIME" envDefault:"1"`
	Argon2Memory       uint32        `env:"SECURITY_ARGON2_MEMORY" envDefault:"65536"`
	Argon2Threads      uint8         `env:"SECURITY_ARGON2_THREADS" envDefault:"4"`
	Argon2KeyLen       uint32        `env:"SECURITY_ARGON2_KEYLEN" envDefault:"32"`
}

// GDPRConfig holds GDPR/compliance settings.
type GDPRConfig struct {
	Enabled                bool          `env:"GDPR_ENABLED" envDefault:"true"`
	DataRetentionPeriod    time.Duration `env:"GDPR_RETENTION_PERIOD" envDefault:"2190h"`
	AnonymizationEnabled   bool          `env:"GDPR_ANONYMIZATION" envDefault:"true"`
	RightToBeForgotten     bool          `env:"GDPR_RIGHT_TO_BE_FORGOTTEN" envDefault:"true"`
	ConsentRequired        bool          `env:"GDPR_CONSENT_REQUIRED" envDefault:"true"`
}

// MetricsConfig holds metrics and observability settings.
type MetricsConfig struct {
	Enabled            bool   `env:"METRICS_ENABLED" envDefault:"true"`
	Port               int    `env:"METRICS_PORT" envDefault:"9090"`
	Path               string `env:"METRICS_PATH" envDefault:"/metrics"`
	EnableProfiling    bool   `env:"METRICS_PROFILING" envDefault:"false"`
	JaegerEnabled      bool   `env:"JAEGER_ENABLED" envDefault:"false"`
	JaegerEndpoint     string `env:"JAEGER_ENDPOINT" envDefault:"http://localhost:14268/api/traces"`
	JaegerServiceName  string `env:"JAEGER_SERVICE_NAME" envDefault:"nexus-pos"`
	LogLevel           string `env:"METRICS_LOG_LEVEL" envDefault:"info"`
}

// Config is the top-level configuration aggregating all sub-configs.
type Config struct {
	App      AppConfig
	DB       DBConfig
	Redis    RedisConfig
	JWT      JWTConfig
	Auth     AuthConfig
	Feature  FeatureConfig
	Sync     SyncConfig
	Payment  PaymentConfig
	PMS      PMSConfig
	Hardware HardwareConfig
	Webhook  WebhookConfig
	Security SecurityConfig
	GDPR     GDPRConfig
	Metrics  MetricsConfig
}

// Load reads configuration from environment variables, optionally
// loading a .env file first, validates the result, and returns
// a fully-populated Config pointer.
func Load() (*Config, error) {
	_ = godotenv.Load()

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse environment variables: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return &cfg, nil
}

// validate performs cross-field and business-rule validation on the
// loaded configuration.
func (c *Config) validate() error {
	if c.App.Env == "" {
		return fmt.Errorf("APP_ENV is required")
	}
	if c.App.Port <= 0 || c.App.Port > 65535 {
		return fmt.Errorf("APP_PORT must be between 1 and 65535, got %d", c.App.Port)
	}

	if c.DB.Host == "" {
		return fmt.Errorf("DB_HOST is required")
	}
	if c.DB.Port <= 0 || c.DB.Port > 65535 {
		return fmt.Errorf("DB_PORT must be between 1 and 65535, got %d", c.DB.Port)
	}
	if c.DB.Database == "" {
		return fmt.Errorf("DB_DATABASE is required")
	}

	if c.JWT.Secret == "" && c.App.Env == "production" {
		return fmt.Errorf("JWT_SECRET is required in production")
	}
	if len(c.JWT.Secret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}

	if c.Payment.StripeEnabled && c.Payment.StripeSecretKey == "" {
		return fmt.Errorf("PAYMENT_STRIPE_SECRET_KEY is required when Stripe is enabled")
	}

	if c.PMS.Enabled && c.PMS.Provider == "" {
		return fmt.Errorf("PMS_PROVIDER is required when PMS is enabled")
	}

	if c.Redis.PoolSize < 1 {
		return fmt.Errorf("REDIS_POOL_SIZE must be at least 1")
	}

	envLower := strings.ToLower(c.App.Env)
	validEnvs := []string{"development", "staging", "production", "test"}
	found := false
	for _, e := range validEnvs {
		if envLower == e {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("APP_ENV must be one of %v, got %s", validEnvs, c.App.Env)
	}

	return nil
}

// GetDatabaseURL returns a PostgreSQL connection string from the config.
func (c *Config) GetDatabaseURL() string {
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s search_path=%s",
		c.DB.Host, c.DB.Port, c.DB.User, c.DB.Password, c.DB.Database, c.DB.SSLMode, c.DB.Schema,
	)
}

// GetRedisAddr returns the Redis server address in "host:port" format.
func (c *Config) GetRedisAddr() string {
	return fmt.Sprintf("%s:%d", c.Redis.Host, c.Redis.Port)
}

// IsDevelopment returns true when running in development mode.
func (c *Config) IsDevelopment() bool {
	return strings.ToLower(c.App.Env) == "development"
}

// IsProduction returns true when running in production mode.
func (c *Config) IsProduction() bool {
	return strings.ToLower(c.App.Env) == "production"
}

// GetCORSAllowOriginsFunc returns a function suitable for Fiber CORS that
// returns true when the origin is allowed.
func (c *Config) GetCORSAllowOriginsFunc() func(origin string) bool {
	if len(c.Security.CORSAllowedOrigins) == 1 && c.Security.CORSAllowedOrigins[0] == "*" {
		return func(_ string) bool { return true }
	}

	return func(origin string) bool {
		for _, o := range c.Security.CORSAllowedOrigins {
			if strings.EqualFold(o, origin) {
				return true
			}
		}
		for _, o := range c.Security.CORSTrustedOrigins {
			if strings.EqualFold(o, origin) {
				return true
			}
		}
		return false
	}
}

// ---- Helper functions to support env parsing ----

func init() {
	// Register a custom parser for []string if needed by env.
	_ = strconv.Atoi("0")
}
