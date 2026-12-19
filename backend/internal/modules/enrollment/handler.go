package enrollment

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

func (h *Handler) Submit(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var req SubmitKRSRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	items, err := h.service.SubmitKRS(c.UserContext(), claims.TenantID, claims.UserID, req)
	if err != nil {
		return writeEnrollmentError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{"count": len(items)},
	})
}

func (h *Handler) ListMy(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var termID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("term_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid term_id"})
		}
		termID = &parsed
	}
	items, err := h.service.ListMyEnrollments(c.UserContext(), claims.TenantID, claims.UserID, termID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load enrollments"})
	}
	maxCredits, lastIPS, err := h.service.GetStudentCreditAllowance(c.UserContext(), claims.TenantID, claims.UserID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load credit allowance"})
	}
	totalCredits := 0
	for _, it := range items {
		totalCredits += it.Credits
	}
	return c.JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{
			"count":         len(items),
			"total_credits": totalCredits,
			"max_credits":   maxCredits,
			"last_ips":      lastIPS,
		},
	})
}

func (h *Handler) ListCompleted(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	items, err := h.service.ListCompletedCourses(c.UserContext(), claims.TenantID, claims.UserID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load completed courses"})
	}
	return c.JSON(fiber.Map{"data": items})
}

func (h *Handler) ListAdvisees(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	items, err := h.service.ListAdviseeEnrollments(c.UserContext(), claims.TenantID, claims.UserID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load advisee enrollments"})
	}
	return c.JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{"count": len(items)},
	})
}

func (h *Handler) Approve(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	enrollmentID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid enrollment id"})
	}

	var req ApproveKRSRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
		}
	}

	item, err := h.service.ApproveOrDrop(c.UserContext(), claims.TenantID, claims.UserID, enrollmentID, req.Status)
	if err != nil {
		return writeEnrollmentError(c, err)
	}
	return c.JSON(fiber.Map{"data": item})
}

func (h *Handler) SyncQuotas(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	synced, err := h.service.SyncTenantQuotas(c.UserContext(), claims.TenantID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to sync quotas to redis"})
	}
	return c.JSON(fiber.Map{
		"data": fiber.Map{"synced_classes": synced},
	})
}

func writeEnrollmentError(c *fiber.Ctx, err error) error {
	var valErr *ValidationError
	switch {
	case errors.Is(err, ErrEmptySelection), errors.Is(err, ErrInvalidStatus), errors.Is(err, ErrMixedTerms):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrTuitionUnpaid):
		return c.Status(fiber.StatusPaymentRequired).JSON(fiber.Map{
			"error": err.Error(),
			"code":  "UKT_UNPAID",
		})
	case errors.Is(err, ErrNotAdvisor):
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrClassNotFound), errors.Is(err, ErrEnrollmentNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrQuotaExceeded), errors.Is(err, ErrAlreadyEnrolled):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	case errors.As(err, &valErr):
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
			"error":   valErr.Message,
			"details": valErr.Details,
		})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}
