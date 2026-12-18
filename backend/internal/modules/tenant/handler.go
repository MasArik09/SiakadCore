package tenant

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"github.com/siakadcore/backend/internal/platform/middleware"
)

type Handler struct {
	repo *Repository
}

func NewHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) GetCurrent(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	detail, err := h.repo.GetCurrent(c.UserContext(), claims.TenantID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "tenant not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load tenant"})
	}
	return c.JSON(fiber.Map{"data": detail})
}
