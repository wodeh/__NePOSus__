package api

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/api/handlers"
	"github.com/nexus/pos/internal/config"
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
	"github.com/nexus/pos/internal/db"
	"github.com/nexus/pos/internal/middleware"
	"github.com/nexus/pos/internal/pms"
	"github.com/nexus/pos/internal/verticals/hospitality"
	"github.com/nexus/pos/internal/verticals/restaurant"
	"github.com/nexus/pos/internal/verticals/retail"
)

// Server holds all HTTP handler dependencies and the Fiber app.
type Server struct {
	app              *fiber.App
	cfg              *config.Config
	log              *zap.Logger
	featureRegistry  feature.Registry
	authService      auth.Service
	txService        checkout.TransactionService
	paymentService   payment.Service
	inventoryService inventory.Service
	customerService  customer.Service
	employeeService  employee.Service
	auditService     audit.Service
	hwManager        hardware.Manager
	syncQueue        sync.QueueService
	pmsAdapter       pms.Adapter
	pmsFolioService  pms.FolioService
	hospitalitySvc   hospitality.Service
	restaurantSvc    restaurant.Service
	retailSvc        retail.Service
	database         *db.Database
}

// NewServer creates a new HTTP server with all dependencies wired.
func NewServer(
	cfg *config.Config,
	log *zap.Logger,
	featureRegistry feature.Registry,
	authService auth.Service,
	txService checkout.TransactionService,
	paymentService payment.Service,
	inventoryService inventory.Service,
	customerService customer.Service,
	employeeService employee.Service,
	auditService audit.Service,
	hwManager hardware.Manager,
	syncQueue sync.QueueService,
	pmsAdapter pms.Adapter,
	pmsFolioService pms.FolioService,
	hospitalitySvc hospitality.Service,
	restaurantSvc restaurant.Service,
	retailSvc retail.Service,
	database *db.Database,
) *Server {
	return &Server{
		cfg:              cfg,
		log:              log,
		featureRegistry:  featureRegistry,
		authService:      authService,
		txService:        txService,
		paymentService:   paymentService,
		inventoryService: inventoryService,
		customerService:  customerService,
		employeeService:  employeeService,
		auditService:     auditService,
		hwManager:        hwManager,
		syncQueue:        syncQueue,
		pmsAdapter:       pmsAdapter,
		pmsFolioService:  pmsFolioService,
		hospitalitySvc:   hospitalitySvc,
		restaurantSvc:    restaurantSvc,
		retailSvc:        retailSvc,
		database:         database,
	}
}

// Setup configures the Fiber app with middleware.
func (s *Server) Setup() {
	s.app = fiber.New(fiber.Config{
		ReadTimeout:  s.cfg.Server.ReadTimeout,
		WriteTimeout: s.cfg.Server.WriteTimeout,
		IdleTimeout:  s.cfg.Server.IdleTimeout,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			s.log.Error("unhandled request error", zap.Error(err), zap.Int("status", code))
			return c.Status(code).JSON(map[string]interface{}{
				"success": false,
				"error": map[string]string{
					"code":    "INTERNAL_ERROR",
					"message": err.Error(),
				},
			})
		},
	})

	// Global middleware
	s.app.Use(recover.New(recover.Config{
		EnableStackTrace: s.cfg.App.Environment == "development",
	}))

	s.app.Use(requestid.New(requestid.Config{
		Header: "X-Request-ID",
	}))

	s.app.Use(cors.New(cors.Config{
		AllowOrigins:     joinOrigins(s.cfg.Server.CORSOrigins),
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin,Content-Type,Accept,Authorization,X-Tenant-ID,X-Request-ID,X-Idempotency-Key",
		ExposeHeaders:    "X-Request-ID",
		AllowCredentials: true,
		MaxAge:           86400,
	}))

	// Request logging middleware
	middleware.Setup(s.app, s.cfg, s.log)
}

// RegisterRoutes registers all API routes.
func (s *Server) RegisterRoutes() {
	// Health checks (no auth required)
	healthHandler := handlers.NewHealthHandler(s.cfg.App.Version, func(ctx context.Context) error {
		if s.database != nil {
			return s.database.HealthCheck(ctx)
		}
		return nil
	})
	healthHandler.RegisterRoutes(s.app)

	// Auth routes (no auth required)
	authHandler := handlers.NewAuthHandler(
		s.authService, s.cfg.Auth.JWTSecret, s.cfg.Auth.JWTExpiry,
		s.cfg.Auth.RefreshExpiry, s.cfg.Auth.BCryptCost, s.log,
	)
	authHandler.RegisterRoutes(s.app)

	// API v1 group
	v1 := s.app.Group("/api/v1")

	// Apply tenant middleware to all v1 routes
	v1.Use(middleware.TenantMiddleware(s.log))

	// Apply auth middleware to protected routes
	protected := v1.Group("")
	protected.Use(middleware.AuthMiddleware(s.cfg.Auth.JWTSecret, s.log))

	// Register protected handlers
	checkoutHandler := handlers.NewCheckoutHandler(s.txService, s.log)
	checkoutHandler.RegisterRoutes(protected)

	paymentHandler := handlers.NewPaymentHandler(s.paymentService, s.log)
	paymentHandler.RegisterRoutes(protected)

	inventoryHandler := handlers.NewInventoryHandler(s.inventoryService, s.log)
	inventoryHandler.RegisterRoutes(protected)

	customerHandler := handlers.NewCustomerHandler(s.customerService, s.log)
	customerHandler.RegisterRoutes(protected)

	employeeHandler := handlers.NewEmployeeHandler(s.employeeService, s.log)
	employeeHandler.RegisterRoutes(protected)

	auditHandler := handlers.NewAuditHandler(s.auditService, s.log)
	auditHandler.RegisterRoutes(protected)

	hardwareHandler := handlers.NewHardwareHandler(s.hwManager, s.log)
	hardwareHandler.RegisterRoutes(protected)

	syncHandler := handlers.NewSyncHandler(s.syncQueue, s.log)
	syncHandler.RegisterRoutes(protected)

	pmsHandler := handlers.NewPMSHandler(s.pmsAdapter, s.pmsFolioService, s.log)
	pmsHandler.RegisterRoutes(protected)

	verticalsHandler := handlers.NewVerticalsHandler(
		s.hospitalitySvc, s.restaurantSvc, s.retailSvc, s.log,
	)
	verticalsHandler.RegisterRoutes(protected)

	s.log.Info("all routes registered")
}

// Listen starts the HTTP server on the configured address.
func (s *Server) Listen(addr string) error {
	s.log.Info("starting HTTP server", zap.String("addr", addr))
	return s.app.Listen(addr)
}

// Shutdown gracefully shuts down the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	s.log.Info("shutting down HTTP server")
	return s.app.ShutdownWithContext(ctx)
}

// GetApp returns the underlying Fiber app for testing.
func (s *Server) GetApp() *fiber.App {
	return s.app
}

func joinOrigins(origins []string) string {
	result := ""
	for i, o := range origins {
		if i > 0 {
			result += ","
		}
		result += o
	}
	if result == "" {
		return "*"
	}
	return result
}
