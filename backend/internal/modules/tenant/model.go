package tenant

import (
	"time"

	"github.com/google/uuid"
)

// PublicInfo contains non-sensitive tenant fields returned before authentication.
type PublicInfo struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	IsActive bool      `json:"is_active"`
}

// Detail contains safe tenant details scoped to the active RLS transaction.
type Detail struct {
	ID              uuid.UUID `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	PublicKeyEd25519 string   `json:"public_key_ed25519"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
}
