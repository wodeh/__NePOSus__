package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"

	"github.com/nexus/pos/internal/core/hardware"
	"github.com/nexus/pos/internal/shared"
)

// HardwareHandler handles hardware HTTP requests.
type HardwareHandler struct {
	svc hardware.Manager
	log *zap.Logger
}

// NewHardwareHandler creates a new HardwareHandler.
func NewHardwareHandler(svc hardware.Manager, log *zap.Logger) *HardwareHandler {
	return &HardwareHandler{svc: svc, log: log}
}

// RegisterRoutes registers hardware routes.
func (h *HardwareHandler) RegisterRoutes(router fiber.Router) {
	hw := router.Group("/hardware")
	hw.Get("/devices", h.ListDevices)
	hw.Post("/devices", h.CreateDevice)
	hw.Get("/devices/:id", h.GetDevice)
	hw.Put("/devices/:id", h.UpdateDevice)
	hw.Delete("/devices/:id", h.DeleteDevice)
	hw.Post("/devices/:id/connect", h.ConnectDevice)
	hw.Post("/devices/:id/disconnect", h.DisconnectDevice)
	hw.Post("/devices/:id/print", h.PrintReceipt)
	hw.Get("/devices/:id/status", h.GetDeviceStatus)
}

// CreateDeviceRequest represents a device creation request.
type CreateDeviceRequest struct {
	Name       string             `json:"name" validate:"required,min=1,max=100"`
	Type       hardware.DeviceType `json:"type" validate:"required"`
	Config     hardware.DeviceConfig `json:"config" validate:"required"`
	LocationID string             `json:"location_id" validate:"required"`
}

// PrintReceiptRequest represents a print receipt request.
type PrintReceiptRequest struct {
	TransactionID string              `json:"transaction_id" validate:"required"`
	Items         []hardware.ReceiptItem `json:"items" validate:"required,min=1"`
	Subtotal      float64             `json:"subtotal" validate:"required,gte=0"`
	Tax           float64             `json:"tax" validate:"required,gte=0"`
	Total         float64             `json:"total" validate:"required,gt=0"`
	Payments      []hardware.ReceiptPayment `json:"payments" validate:"required,min=1"`
	StoreName     string              `json:"store_name" validate:"required"`
	CashierName   string              `json:"cashier_name" validate:"required"`
	Timestamp     string              `json:"timestamp" validate:"required"`
}

// ListDevices lists all devices.
func (h *HardwareHandler) ListDevices(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	page, pageSize := getPagination(c)
	devType := hardware.DeviceType(c.Query("type"))
	status := hardware.DeviceStatus(c.Query("status"))
	locationID := c.Query("location_id")

	devices, total, err := h.svc.ListDevices(ctx, tenantID, hardware.DeviceFilter{
		Type: devType, Status: status, LocationID: locationID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		h.log.Error("failed to list devices", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "LIST_ERROR", Message: "Failed to list devices", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: devices,
		Meta: &shared.Meta{RequestID: reqID, Page: page, PageSize: pageSize, Total: total},
	})
}

// CreateDevice creates a new device.
func (h *HardwareHandler) CreateDevice(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)

	var req CreateDeviceRequest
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

	device, err := h.svc.CreateDevice(ctx, tenantID, hardware.CreateDeviceRequest{
		Name: req.Name, Type: req.Type, Config: req.Config, LocationID: req.LocationID,
	})
	if err != nil {
		h.log.Error("failed to create device", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CREATE_ERROR", Message: "Failed to create device", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusCreated).JSON(shared.ResponseEnvelope{Success: true, Data: device, Meta: &shared.Meta{RequestID: reqID}})
}

// GetDevice retrieves a device by ID.
func (h *HardwareHandler) GetDevice(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	device, err := h.svc.GetDevice(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "Device not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: device, Meta: &shared.Meta{RequestID: reqID}})
}

// UpdateDevice updates a device.
func (h *HardwareHandler) UpdateDevice(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var device hardware.Device
	if err := c.BodyParser(&device); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "INVALID_REQUEST", Message: "Failed to parse request", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}

	updated, err := h.svc.UpdateDevice(ctx, tenantID, id, &device)
	if err != nil {
		h.log.Error("failed to update device", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "UPDATE_ERROR", Message: "Failed to update device", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: updated, Meta: &shared.Meta{RequestID: reqID}})
}

// DeleteDevice deletes a device.
func (h *HardwareHandler) DeleteDevice(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	if err := h.svc.DeleteDevice(ctx, tenantID, id); err != nil {
		h.log.Error("failed to delete device", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "DELETE_ERROR", Message: "Failed to delete device", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusNoContent).JSON(shared.ResponseEnvelope{Success: true, Meta: &shared.Meta{RequestID: reqID}})
}

// ConnectDevice connects a device.
func (h *HardwareHandler) ConnectDevice(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	device, err := h.svc.Connect(ctx, tenantID, id)
	if err != nil {
		h.log.Error("failed to connect device", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "CONNECT_ERROR", Message: "Failed to connect device", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: device, Meta: &shared.Meta{RequestID: reqID}})
}

// DisconnectDevice disconnects a device.
func (h *HardwareHandler) DisconnectDevice(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	device, err := h.svc.Disconnect(ctx, tenantID, id)
	if err != nil {
		h.log.Error("failed to disconnect device", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "DISCONNECT_ERROR", Message: "Failed to disconnect device", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: device, Meta: &shared.Meta{RequestID: reqID}})
}

// PrintReceipt prints a receipt on a device.
func (h *HardwareHandler) PrintReceipt(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	var req PrintReceiptRequest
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

	if err := h.svc.PrintReceipt(ctx, tenantID, id, hardware.ReceiptData{
		TransactionID: req.TransactionID,
		Items:         req.Items,
		Subtotal:      req.Subtotal,
		Tax:           req.Tax,
		Total:         req.Total,
		Payments:      req.Payments,
		StoreName:     req.StoreName,
		CashierName:   req.CashierName,
		Timestamp:     req.Timestamp,
	}); err != nil {
		h.log.Error("failed to print receipt", zap.Error(err))
		return c.Status(fiber.StatusInternalServerError).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "PRINT_ERROR", Message: "Failed to print receipt", Details: err.Error()},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{
		Success: true, Data: map[string]string{"status": "printed", "message": "Receipt printed successfully"},
		Meta: &shared.Meta{RequestID: reqID},
	})
}

// GetDeviceStatus retrieves device status.
func (h *HardwareHandler) GetDeviceStatus(c *fiber.Ctx) error {
	ctx := c.UserContext()
	reqID := shared.RequestIDFromContext(ctx)
	tenantID := getTenantID(c)
	id := c.Params("id")

	device, err := h.svc.GetDeviceStatus(ctx, tenantID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(shared.ResponseEnvelope{
			Success: false, Error: &shared.APIError{Code: "NOT_FOUND", Message: "Device not found"},
			Meta:    &shared.Meta{RequestID: reqID},
		})
	}
	return c.Status(fiber.StatusOK).JSON(shared.ResponseEnvelope{Success: true, Data: device, Meta: &shared.Meta{RequestID: reqID}})
}
