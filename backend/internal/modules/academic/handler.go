package academic

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/siakadcore/backend/internal/platform/auth"
	"github.com/siakadcore/backend/internal/platform/middleware"
)

// QuotaSyncer keeps Redis quota counters synchronized when a class section is created.
type QuotaSyncer interface {
	SetClassQuota(ctx context.Context, tenantID, classSectionID uuid.UUID, remaining int) error
}

type Handler struct {
	repo        *Repository
	quotaSyncer QuotaSyncer
}

func NewHandler(repo *Repository, quotaSyncer QuotaSyncer) *Handler {
	return &Handler{repo: repo, quotaSyncer: quotaSyncer}
}

func (h *Handler) ListTerms(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	items, err := h.repo.ListTerms(c.UserContext(), claims.TenantID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list academic terms"})
	}
	return c.JSON(fiber.Map{"data": items})
}

func (h *Handler) ListCurriculums(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	items, err := h.repo.ListCurriculums(c.UserContext(), claims.TenantID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list curriculums"})
	}
	return c.JSON(fiber.Map{"data": items})
}

func (h *Handler) CreateCurriculum(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var req CreateCurriculumRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.ProgramStudyID == uuid.Nil || req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "program_study_id and name are required"})
	}
	allowedProdiID, err := scopedProdiID(claims)
	if err != nil {
		return writeDomainError(c, err)
	}
	item, err := h.repo.CreateCurriculum(c.UserContext(), claims.TenantID, allowedProdiID, req)
	if err != nil {
		return writeDomainError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": item})
}

func (h *Handler) ListCourses(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var curriculumID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("curriculum_version_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid curriculum_version_id"})
		}
		curriculumID = &parsed
	}
	items, err := h.repo.ListCourses(c.UserContext(), claims.TenantID, curriculumID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list courses"})
	}
	return c.JSON(fiber.Map{"data": items})
}

func (h *Handler) CreateCourse(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var req CreateCourseRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	req.Code = strings.TrimSpace(strings.ToUpper(req.Code))
	req.Name = strings.TrimSpace(req.Name)
	if req.CurriculumVersionID == uuid.Nil || req.Code == "" || req.Name == "" || req.Credits <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "curriculum_version_id, code, name, and credits > 0 are required"})
	}
	allowedProdiID, err := scopedProdiID(claims)
	if err != nil {
		return writeDomainError(c, err)
	}
	item, err := h.repo.CreateCourse(c.UserContext(), claims.TenantID, allowedProdiID, req)
	if err != nil {
		return writeDomainError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": item})
}

func (h *Handler) ListPrerequisites(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	curriculumID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid curriculum id"})
	}
	items, err := h.repo.ListPrerequisites(c.UserContext(), claims.TenantID, curriculumID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list prerequisites"})
	}
	return c.JSON(fiber.Map{"data": items})
}

func (h *Handler) AddPrerequisite(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	curriculumID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid curriculum id"})
	}
	var req AddPrerequisiteRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if req.CourseID == uuid.Nil || req.PrerequisiteCourseID == uuid.Nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "course_id and prerequisite_course_id are required"})
	}
	if req.MinGradePoint != nil && (*req.MinGradePoint < 0 || *req.MinGradePoint > 4) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "min_grade_point must be between 0.00 and 4.00"})
	}

	allowedProdiID, err := scopedProdiID(claims)
	if err != nil {
		return writeDomainError(c, err)
	}
	item, err := h.repo.AddPrerequisite(c.UserContext(), claims.TenantID, curriculumID, allowedProdiID, req)
	if err != nil {
		return writeDomainError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": item})
}

func (h *Handler) DeletePrerequisite(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	curriculumID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid curriculum id"})
	}
	courseID, err1 := uuid.Parse(c.Query("course_id"))
	prereqID, err2 := uuid.Parse(c.Query("prerequisite_course_id"))
	if err1 != nil || err2 != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "valid course_id and prerequisite_course_id query params are required"})
	}
	allowedProdiID, err := scopedProdiID(claims)
	if err != nil {
		return writeDomainError(c, err)
	}
	if err := h.repo.DeletePrerequisite(c.UserContext(), claims.TenantID, curriculumID, courseID, prereqID, allowedProdiID); err != nil {
		return writeDomainError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) ListClasses(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var termID *uuid.UUID
	if raw := strings.TrimSpace(c.Query("term_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid term_id"})
		}
		termID = &parsed
	}
	items, err := h.repo.ListClasses(c.UserContext(), claims.TenantID, termID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list classes"})
	}
	return c.JSON(fiber.Map{
		"data": items,
		"meta": fiber.Map{"count": len(items)},
	})
}

func (h *Handler) CreateClass(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	var req CreateClassSectionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	req.SectionCode = strings.TrimSpace(strings.ToUpper(req.SectionCode))
	if req.TermID == uuid.Nil || req.CourseID == uuid.Nil || req.LecturerID == uuid.Nil || req.SectionCode == "" || req.Quota <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "term_id, course_id, lecturer_id, section_code, and quota > 0 are required"})
	}
	if req.DayOfWeek < 1 || req.DayOfWeek > 7 || req.StartTime == "" || req.EndTime == "" || req.StartTime >= req.EndTime {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "valid day_of_week (1-7) and start_time < end_time are required"})
	}

	allowedProdiID, err := scopedProdiID(claims)
	if err != nil {
		return writeDomainError(c, err)
	}
	item, err := h.repo.CreateClass(c.UserContext(), claims.TenantID, allowedProdiID, req)
	if err != nil {
		return writeDomainError(c, err)
	}
	if h.quotaSyncer != nil {
		if syncErr := h.quotaSyncer.SetClassQuota(c.UserContext(), claims.TenantID, item.ID, item.RemainingQuota); syncErr != nil {
			log.Printf("warn: failed to sync redis quota for class %s: %v", item.ID, syncErr)
		}
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": item})
}

func scopedProdiID(claims *auth.Claims) (*uuid.UUID, error) {
	if !strings.EqualFold(claims.Role, "admin_prodi") {
		return nil, nil
	}
	if claims.ProgramStudyID == nil || *claims.ProgramStudyID == uuid.Nil {
		return nil, ErrForbiddenProdi
	}
	return claims.ProgramStudyID, nil
}

func writeDomainError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrForbiddenProdi):
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrCyclicPrerequisite), errors.Is(err, ErrSelfPrerequisite):
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrConflict):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}
