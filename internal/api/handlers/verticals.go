package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/shared"
	"github.com/nexus/pos/internal/verticals/hospitality"
	"github.com/nexus/pos/internal/verticals/restaurant"
	"github.com/nexus/pos/internal/verticals/retail"
)

// VerticalsHandler handles vertical-specific HTTP requests.
type VerticalsHandler struct {
	hospitalitySvc hospitality.Service
	restaurantSvc  restaurant.Service
	retailSvc      retail.Service
	log            *zap.Logger
}

// NewVerticalsHandler creates a new VerticalsHandler.
func NewVerticalsHandler(
	hospSvc hospitality.Service,
	restSvc restaurant.Service,
	retailSvc retail.Service,
	log *zap.Logger,
) *VerticalsHandler {
	return &VerticalsHandler{
		hospitalitySvc: hospSvc,
		restaurantSvc:  restSvc,
		retailSvc:      retailSvc,
		log:            log,
	}
}

// RegisterRoutes registers vertical routes.
func (h *VerticalsHandler) RegisterRoutes(router fiber.Router) {
	// Hospitality
	hosp := router.Group("/hospitality")
	hosp.Post("/room-service", h.CreateRoomServiceOrder)
	hosp.Get("/room-service", h.GetRoomServiceOrders)
	hosp.Post("/spa/bookings", h.CreateSpaBooking)
	hosp.Get("/spa/bookings", h.GetSpaBookings)

	// Restaurant
	rest := router.Group("/restaurant")
	rest.Get("/tables", h.GetTables)
	rest.Post("/tables", h.CreateTable)
	rest.Post("/orders", h.CreateOrder)
	rest.Get("/orders/:id", h.GetOrder)
	rest.Get("/kds/queue", h.GetKDSQueue)
	rest.Post("/kds/:id/status", h.UpdateKDSItem)
	rest.Post("/orders/:id/split", h.SplitOrder)

	// Retail
	ret := router.Group("/retail")
	ret.Post("/weight", h.CaptureWeight)
	ret.Post("/labels", h.PrintLabels)
	ret.Post("/warranties", h.RegisterWarranty)
	ret.Get("/warranties/:id", h.GetWarranty)
}

// ===== HOSPITALITY =====

// RoomServiceOrderRequest represents a room service order request.
type RoomServiceOrderRequest struct {
	RoomNumber string `json:"room_number" validate:"required"`
	GuestName  string `json:"guest_name" validate:"required"`
	Notes      string `json:"notes,omitempty"`
	Items      []struct {
		ProductID string  `json:"product_id" validate:"required"`
		Name      string  `json:"name" validate:"required"`
		Quantity  int     `json:"quantity" validate:"required,min=1"`
		Price     float64 `json:"price" validate:"required,gt=0"`
		Notes     string  `json:"notes,omitempty"`
	} `json:"items" validate:"required,min=1,dive"`
}

// CreateRoomServiceOrder creates a room service order.
func (h *VerticalsHandler) CreateRoomServiceOrder(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req RoomServiceOrderRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var items []hospitality.OrderItem
	var total float64
	for _, it := range req.Items {
		items = append(items, hospitality.OrderItem{
			ProductID: it.ProductID, Name: it.Name, Quantity: it.Quantity, Price: it.Price, Notes: it.Notes,
		})
		total += it.Price * float64(it.Quantity)
	}

	order, err := h.hospitalitySvc.CreateRoomServiceOrder(ctx, tenantID, hospitality.RoomServiceOrder{
		RoomNumber: req.RoomNumber, GuestName: req.GuestName, Items: items, Notes: req.Notes, Total: total,
	})
	if err != nil {
		h.log.Error("failed to create room service order", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create room service order", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: order, Meta: &shared.Meta{RequestID: reqID}})
}

// GetRoomServiceOrders retrieves room service orders.
func (h *VerticalsHandler) GetRoomServiceOrders(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	status := c.Query("status", "pending")

	orders, total, err := h.hospitalitySvc.GetRoomServiceOrders(ctx, tenantID, status, page, pageSize)
	if err != nil {
		h.log.Error("failed to get room service orders", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LIST_ERROR", Message: "Failed to get orders", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: orders,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// SpaBookingRequest represents a spa booking request.
type SpaBookingRequest struct {
	GuestName  string  `json:"guest_name" validate:"required"`
	RoomNumber string  `json:"room_number,omitempty"`
	Service    string  `json:"service" validate:"required"`
	Therapist  string  `json:"therapist,omitempty"`
	Date       string  `json:"date" validate:"required"`
	Time       string  `json:"time" validate:"required"`
	Duration   int     `json:"duration" validate:"required,min=15"`
	Notes      string  `json:"notes,omitempty"`
	Price      float64 `json:"price" validate:"required,gt=0"`
}

// CreateSpaBooking creates a spa booking.
func (h *VerticalsHandler) CreateSpaBooking(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req SpaBookingRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	booking, err := h.hospitalitySvc.CreateSpaBooking(ctx, tenantID, hospitality.SpaBooking{
		GuestName: req.GuestName, RoomNumber: req.RoomNumber, Service: req.Service,
		Therapist: req.Therapist, Date: req.Date, Time: req.Time, Duration: req.Duration,
		Notes: req.Notes, Price: req.Price,
	})
	if err != nil {
		h.log.Error("failed to create spa booking", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create spa booking", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: booking, Meta: &shared.Meta{RequestID: reqID}})
}

// GetSpaBookings retrieves spa bookings.
func (h *VerticalsHandler) GetSpaBookings(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	date := c.Query("date")

	bookings, total, err := h.hospitalitySvc.GetSpaBookings(ctx, tenantID, date, page, pageSize)
	if err != nil {
		h.log.Error("failed to get spa bookings", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LIST_ERROR", Message: "Failed to get spa bookings", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: bookings,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// ===== RESTAURANT =====

// CreateTableRequest represents a table creation request.
type CreateTableRequest struct {
	Number   string `json:"number" validate:"required"`
	Name     string `json:"name" validate:"required"`
	Capacity int    `json:"capacity" validate:"required,min=1"`
	Section  string `json:"section,omitempty"`
}

// GetTables retrieves restaurant tables.
func (h *VerticalsHandler) GetTables(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	section := c.Query("section")

	tables, err := h.restaurantSvc.GetTables(ctx, tenantID, section)
	if err != nil {
		h.log.Error("failed to get tables", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LIST_ERROR", Message: "Failed to get tables", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: tables, Meta: &shared.Meta{RequestID: reqID}})
}

// CreateTable creates a restaurant table.
func (h *VerticalsHandler) CreateTable(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CreateTableRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	table, err := h.restaurantSvc.CreateTable(ctx, tenantID, restaurant.CreateTableRequest{
		Number: req.Number, Name: req.Name, Capacity: req.Capacity, Section: req.Section,
	})
	if err != nil {
		h.log.Error("failed to create table", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create table", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: table, Meta: &shared.Meta{RequestID: reqID}})
}

// CreateOrderRequest represents a restaurant order request.
type CreateOrderRequest struct {
	TableID  string `json:"table_id" validate:"required"`
	Guests   int    `json:"guests" validate:"required,min=1"`
	Notes    string `json:"notes,omitempty"`
	ServerID string `json:"server_id" validate:"required"`
	Items    []struct {
		ProductID string  `json:"product_id" validate:"required"`
		Name      string  `json:"name" validate:"required"`
		Quantity  int     `json:"quantity" validate:"required,min=1"`
		Price     float64 `json:"price" validate:"required,gt=0"`
		Notes     string  `json:"notes,omitempty"`
	} `json:"items" validate:"required,min=1,dive"`
}

// CreateOrder creates a restaurant order.
func (h *VerticalsHandler) CreateOrder(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CreateOrderRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var items []restaurant.OrderItem
	var total float64
	for _, it := range req.Items {
		items = append(items, restaurant.OrderItem{
			ProductID: it.ProductID, Name: it.Name, Quantity: it.Quantity, Price: it.Price, Notes: it.Notes,
		})
		total += it.Price * float64(it.Quantity)
	}

	order, err := h.restaurantSvc.CreateOrder(ctx, tenantID, restaurant.Order{
		TableID: req.TableID, Guests: req.Guests, Notes: req.Notes, ServerID: req.ServerID, Items: items, Total: total,
	})
	if err != nil {
		h.log.Error("failed to create order", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create order", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: order, Meta: &shared.Meta{RequestID: reqID}})
}

// GetOrder retrieves a restaurant order.
func (h *VerticalsHandler) GetOrder(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	order, err := h.restaurantSvc.GetOrder(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "Order not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: order, Meta: &shared.Meta{RequestID: reqID}})
}

// GetKDSQueue retrieves KDS queue.
func (h *VerticalsHandler) GetKDSQueue(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	status := c.Query("status", "pending")

	items, err := h.restaurantSvc.GetKDSQueue(ctx, tenantID, status)
	if err != nil {
		h.log.Error("failed to get KDS queue", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "KDS_ERROR", Message: "Failed to get KDS queue", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: items, Meta: &shared.Meta{RequestID: reqID}})
}

// UpdateKDSItem updates a KDS item status.
func (h *VerticalsHandler) UpdateKDSItem(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var req struct {
		Status string `json:"status" validate:"required"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	item, err := h.restaurantSvc.UpdateKDSItemStatus(ctx, tenantID, id, req.Status)
	if err != nil {
		h.log.Error("failed to update KDS item", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "UPDATE_ERROR", Message: "Failed to update KDS item", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: item, Meta: &shared.Meta{RequestID: reqID}})
}

// SplitOrderRequest represents an order split request.
type SplitOrderRequest struct {
	Splits []struct {
		Items     []string `json:"items" validate:"required,min=1"`
		SplitName string   `json:"split_name" validate:"required"`
	} `json:"splits" validate:"required,min=2,dive"`
}

// SplitOrder splits an order.
func (h *VerticalsHandler) SplitOrder(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var req SplitOrderRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	var splits []restaurant.OrderSplit
	for _, s := range req.Splits {
		splits = append(splits, restaurant.OrderSplit{Items: s.Items, SplitName: s.SplitName})
	}

	orders, err := h.restaurantSvc.SplitOrder(ctx, tenantID, id, restaurant.SplitOrderRequest{Splits: splits})
	if err != nil {
		h.log.Error("failed to split order", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "SPLIT_ERROR", Message: "Failed to split order", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: orders, Meta: &shared.Meta{RequestID: reqID}})
}

// ===== RETAIL =====

// CaptureWeightRequest represents a weight capture request.
type CaptureWeightRequest struct {
	ProductID  string  `json:"product_id" validate:"required"`
	Weight     float64 `json:"weight" validate:"required,gt=0"`
	Unit       string  `json:"unit" validate:"required,oneof=g kg lb oz"`
	TareWeight float64 `json:"tare_weight,omitempty"`
	Price      float64 `json:"price" validate:"required,gt=0"`
	Currency   string  `json:"currency" validate:"required"`
}

// CaptureWeight captures a weight measurement.
func (h *VerticalsHandler) CaptureWeight(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CaptureWeightRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	netWeight := req.Weight - req.TareWeight
	if netWeight < 0 {
		netWeight = 0
	}

	measurement, err := h.retailSvc.CaptureWeight(ctx, tenantID, retail.WeightMeasurement{
		ProductID:  req.ProductID, Weight: req.Weight, Unit: req.Unit,
		TareWeight: req.TareWeight, NetWeight: netWeight, Price: req.Price, Currency: req.Currency,
	})
	if err != nil {
		h.log.Error("failed to capture weight", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "WEIGHT_ERROR", Message: "Failed to capture weight", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: measurement, Meta: &shared.Meta{RequestID: reqID}})
}

// PrintLabelRequest represents a label print request.
type PrintLabelRequest struct {
	ProductID string            `json:"product_id" validate:"required"`
	Quantity  int               `json:"quantity" validate:"required,min=1,max=100"`
	Size      string            `json:"size" validate:"required,oneof=small medium large"`
	Custom    map[string]string `json:"custom,omitempty"`
}

// PrintLabels prints product labels.
func (h *VerticalsHandler) PrintLabels(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req PrintLabelRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	count, err := h.retailSvc.PrintLabels(ctx, tenantID, retail.LabelRequest{
		ProductID: req.ProductID, Quantity: req.Quantity, Size: req.Size, Custom: req.Custom,
	})
	if err != nil {
		h.log.Error("failed to print labels", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LABEL_ERROR", Message: "Failed to print labels", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: map[string]interface{}{"printed": count, "product_id": req.ProductID},
		Meta:    &shared.Meta{RequestID: reqID},
	})
}

// RegisterWarrantyRequest represents a warranty registration request.
type RegisterWarrantyRequest struct {
	ProductID      string `json:"product_id" validate:"required"`
	CustomerID     string `json:"customer_id" validate:"required"`
	ReceiptID      string `json:"receipt_id" validate:"required"`
	DurationMonths int    `json:"duration_months" validate:"required,min=1,max=120"`
	Notes          string `json:"notes,omitempty"`
}

// RegisterWarranty registers a warranty.
func (h *VerticalsHandler) RegisterWarranty(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req RegisterWarrantyRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	if errs := validateStruct(req); len(errs) > 0 {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "VALIDATION_ERROR", Message: "Validation failed", Details: strings.Join(errs, "; ")},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	warranty, err := h.retailSvc.RegisterWarranty(ctx, tenantID, retail.WarrantyRequest{
		ProductID: req.ProductID, CustomerID: req.CustomerID,
		ReceiptID: req.ReceiptID, DurationMonths: req.DurationMonths, Notes: req.Notes,
	})
	if err != nil {
		h.log.Error("failed to register warranty", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "WARRANTY_ERROR", Message: "Failed to register warranty", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: warranty, Meta: &shared.Meta{RequestID: reqID}})
}

// GetWarranty retrieves a warranty.
func (h *VerticalsHandler) GetWarranty(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	warranty, err := h.retailSvc.GetWarranty(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "Warranty not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: warranty, Meta: &shared.Meta{RequestID: reqID}})
}
