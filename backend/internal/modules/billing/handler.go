package billing

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/siakadcore/backend/internal/platform/middleware"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CreateInvoice(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var req CreateInvoiceRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	item, err := h.service.CreateInvoice(c.UserContext(), claims.TenantID, req)
	if err != nil {
		return writeBillingError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": item})
}

func (h *Handler) ListMyInvoices(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	invoices, err := h.service.ListStudentInvoices(c.UserContext(), claims.TenantID, claims.UserID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list student invoices"})
	}
	ledger, err := h.service.ListStudentLedger(c.UserContext(), claims.TenantID, claims.UserID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load student ledger"})
	}
	return c.JSON(fiber.Map{
		"data":   invoices,
		"ledger": ledger,
		"meta": fiber.Map{
			"count":        len(invoices),
			"ledger_count": len(ledger),
			"provider":     h.service.ActiveProviderName(),
		},
	})
}

func (h *Handler) ListTenantInvoices(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	invoices, err := h.service.ListTenantInvoices(c.UserContext(), claims.TenantID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list tenant invoices"})
	}
	return c.JSON(fiber.Map{
		"data": invoices,
		"meta": fiber.Map{
			"count":    len(invoices),
			"provider": h.service.ActiveProviderName(),
		},
	})
}

func (h *Handler) ListInvoiceLedger(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	invoiceID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid invoice id"})
	}

	inv, err := h.service.GetInvoiceByID(c.UserContext(), claims.TenantID, invoiceID)
	if err != nil {
		return writeBillingError(c, err)
	}
	if strings.EqualFold(claims.Role, "mahasiswa") && inv.StudentID != claims.UserID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": ErrForbiddenInvoice.Error()})
	}

	entries, err := h.service.ListInvoiceLedger(c.UserContext(), claims.TenantID, invoiceID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load invoice ledger"})
	}
	return c.JSON(fiber.Map{
		"data":    entries,
		"invoice": inv,
	})
}

// HandlePaymentWebhook is public (no JWT) and relies strictly on HMAC-SHA256 verification
// over the raw request body before resolving tenant_id into WithTenantTx.
func (h *Handler) HandlePaymentWebhook(c *fiber.Ctx) error {
	sig := c.Get("X-Payment-Signature")
	if sig == "" {
		sig = c.Get("X-Signature")
	}
	res, err := h.service.ProcessPaymentWebhook(c.UserContext(), c.Body(), sig)
	if err != nil {
		return writeBillingError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"data": res})
}

// HandlePayMockWebhook is public (no JWT) and verifies PayMock Studio's X-PayMock-Signature header
// (t=<unix_seconds>,v1=<hmac_sha256_hex>) over raw body bytes before opening WithTenantTx.
func (h *Handler) HandlePayMockWebhook(c *fiber.Ctx) error {
	sig := c.Get("X-PayMock-Signature")
	event := c.Get("X-PayMock-Event")
	res, err := h.service.ProcessPayMockWebhook(c.UserContext(), c.Body(), sig, event)
	if err != nil {
		return writeBillingError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"data": res})
}

func (h *Handler) RunSimulator(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var req SimulatorActionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	res, err := h.service.RunSimulatorAction(c.UserContext(), claims.TenantID, claims.UserID, claims.Role, req)
	if err != nil {
		return writeBillingError(c, err)
	}
	return c.JSON(fiber.Map{"data": res})
}

func writeBillingError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrInvalidSignature), errors.Is(err, ErrSignatureExpired):
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrForbiddenInvoice), errors.Is(err, ErrDemoModeDisabled):
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrInvoiceNotFound), errors.Is(err, ErrActiveTermNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrInvoiceConflict), errors.Is(err, ErrInvoiceAlreadyPaid), errors.Is(err, ErrInvoiceCancelled):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrInsufficientAmount):
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrInvalidPayload), errors.Is(err, ErrUnknownAction):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}
