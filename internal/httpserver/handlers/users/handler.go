package usershandler

import (
	"context"
	"errors"
	"time"

	sqlcdb "github.com/Gantushig77/task_management_backend/db/sqlc"
	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	cfg config.Config
	q   *sqlcdb.Queries
}

func New(cfg config.Config, db *pgxpool.Pool) *Handler {
	return &Handler{
		cfg: cfg,
		q:   sqlcdb.New(db),
	}
}

type meResponse struct {
	ID              string  `json:"id"`
	Email           string  `json:"email"`
	Name            string  `json:"name"`
	Role            string  `json:"role"`
	EmailVerifiedAt *string `json:"email_verified_at"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

// Me returns the currently authenticated user's profile.
//
// @Summary Get current user
// @Tags Users
// @Produce json
// @Security BearerAuth
// @Success 200 {object} meResponse
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /me [get]
func (h *Handler) Me(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	u, err := h.q.GetUserByID(context.Background(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Token is valid but user was deleted; treat as unauthenticated.
			return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to get user")
	}

	out := meResponse{
		ID:        u.ID.String(),
		Email:     u.Email,
		Name:      u.Name,
		Role:      u.Role,
		CreatedAt: u.CreatedAt.Time.UTC().Format(time.RFC3339),
		UpdatedAt: u.UpdatedAt.Time.UTC().Format(time.RFC3339),
	}
	if u.EmailVerifiedAt.Valid {
		s := u.EmailVerifiedAt.Time.UTC().Format(time.RFC3339)
		out.EmailVerifiedAt = &s
	}
	return c.JSON(out)
}

