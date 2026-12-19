package grading

import (
	"errors"
	"strconv"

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

func (h *Handler) ListGrades(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	items, err := h.service.ListGrades(c.UserContext(), claims.TenantID, claims.UserID, claims.Role, claims.ProgramStudyID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list grades"})
	}
	return c.JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{
			"count": len(items),
		},
	})
}

func (h *Handler) TransitionGrade(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	gradeID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid grade id"})
	}

	var req TransitionGradeRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	clientIP := c.IP()
	updated, err := h.service.TransitionGrade(
		c.UserContext(),
		claims.TenantID,
		gradeID,
		claims.UserID,
		claims.Role,
		claims.ProgramStudyID,
		clientIP,
		req,
	)
	if err != nil {
		return writeGradingError(c, err)
	}
	return c.JSON(fiber.Map{"data": updated})
}

func (h *Handler) ListAuditLogs(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	entityType := c.Query("entity_type")
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	items, err := h.service.ListAuditLogs(c.UserContext(), claims.TenantID, entityType, limit)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list audit logs"})
	}
	return c.JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{
			"count": len(items),
		},
	})
}

func (h *Handler) GenerateTranscript(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	job, err := h.service.RequestTranscriptGeneration(c.UserContext(), claims.TenantID, claims.UserID)
	if err != nil {
		return writeGradingError(c, err)
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"data":    job,
		"message": "Permintaan cetak transkrip masuk antrean Asynq worker.",
	})
}

func (h *Handler) ListTranscripts(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	items, err := h.service.ListTranscripts(c.UserContext(), claims.TenantID, claims.UserID, claims.Role)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list transcripts"})
	}
	return c.JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{
			"count": len(items),
		},
	})
}

func (h *Handler) DownloadTranscript(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	jobID, err := uuid.Parse(c.Params("job_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid transcript job id"})
	}

	fullPath, downloadName, err := h.service.GetTranscriptFileForDownload(
		c.UserContext(),
		claims.TenantID,
		jobID,
		claims.UserID,
		claims.Role,
	)
	if err != nil {
		return writeGradingError(c, err)
	}

	c.Set("Content-Type", "application/pdf")
	c.Set("Content-Disposition", `attachment; filename="`+downloadName+`"`)
	return c.SendFile(fullPath)
}

// VerifyPublic is completely unauthenticated (public endpoint for employers/universities scanning QR codes).
func (h *Handler) VerifyPublic(c *fiber.Ctx) error {
	jobID, err := uuid.Parse(c.Params("job_id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid transcript job id"})
	}
	querySig := c.Query("sig")
	res, err := h.service.VerifyPublicTranscript(c.UserContext(), jobID, querySig)
	if err != nil {
		return writeGradingError(c, err)
	}
	return c.JSON(fiber.Map{"data": res})
}

func writeGradingError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrGradeNotFound), errors.Is(err, ErrTranscriptNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrForbiddenRole), errors.Is(err, ErrForbiddenLecturer), errors.Is(err, ErrForbiddenProdi), errors.Is(err, ErrForbiddenTranscript):
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrInvalidTransition), errors.Is(err, ErrScoreRequired), errors.Is(err, ErrInvalidScore),
		errors.Is(err, ErrRevisionReasonRequired), errors.Is(err, ErrEnrollmentNotApproved), errors.Is(err, ErrNoLockedGrades):
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrTranscriptNotReady):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}
