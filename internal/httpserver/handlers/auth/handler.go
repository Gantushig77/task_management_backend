package authhandler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sqlcdb "github.com/Gantushig77/task_management_backend/db/sqlc"
	"github.com/Gantushig77/task_management_backend/internal/auth"
	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/mailer"
	"github.com/Gantushig77/task_management_backend/internal/validation"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	cfg config.Config
	q   *sqlcdb.Queries
	jwt *auth.JWTManager
	v   *validation.Validator
	m   *mailer.Mailer
}

func New(cfg config.Config, pool *pgxpool.Pool) *Handler {
	return &Handler{
		cfg: cfg,
		q:   sqlcdb.New(pool),
		jwt: auth.NewJWTManager(cfg.JWTIssuer, cfg.JWTSecret, cfg.JWTAccessTTL),
		v:   validation.New(),
		m: mailer.New(mailer.Config{
			Host:     cfg.SMTPHost,
			Port:     cfg.SMTPPort,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			From:     cfg.SMTPFrom,
		}),
	}
}

type registerRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Name     string `json:"name" validate:"required,min=2"`
	Password string `json:"password" validate:"required,min=8"`
}

type authResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   string `json:"expires_at"`
}

type resetPasswordRequestRequest struct {
	Email string `json:"email" validate:"required,email"`
}

type resetPasswordConfirmRequest struct {
	Token       string `json:"token" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

type messageResponse struct {
	Message string `json:"message"`
}

// Register registers a new user.
//
// @Summary Register
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body registerRequest true "Register request"
// @Success 201 {object} authResponse
// @Failure 400 {object} middleware.APIError
// @Failure 409 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /auth/register [post]
func (h *Handler) Register(c *fiber.Ctx) error {
	var req registerRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Email = strings.TrimSpace(req.Email)
	req.Name = strings.TrimSpace(req.Name)

	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create user")
	}

	u, err := h.q.CreateUser(context.Background(), sqlcdb.CreateUserParams{
		Email:        req.Email,
		Name:         req.Name,
		PasswordHash: hash,
		Role:         "user",
	})
	if err != nil {
		return fiber.NewError(fiber.StatusConflict, "email already registered")
	}

	// Email verification (dev: delivered to MailHog).
	rawToken, err := auth.NewOpaqueTokenHex(32)
	if err == nil {
		_, _ = h.q.CreateEmailVerificationToken(context.Background(), sqlcdb.CreateEmailVerificationTokenParams{
			UserID:    u.ID,
			TokenHash: auth.HashToken(rawToken),
			ExpiresAt: pgtype.Timestamptz{Time: time.Now().UTC().Add(24 * time.Hour), Valid: true},
		})

		verifyURL := fmt.Sprintf("%s/api/auth/verify-email?token=%s", strings.TrimRight(h.cfg.AppPublicURL, "/"), rawToken)
		_ = h.m.Send(u.Email, "Verify your email", "Click to verify:\n"+verifyURL+"\n")
	}

	tok, exp, err := h.jwt.IssueAccessToken(u.ID, u.Role)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to issue token")
	}

	return c.Status(fiber.StatusCreated).JSON(authResponse{
		AccessToken: tok,
		ExpiresAt:   exp.Format(time.RFC3339),
	})
}

type loginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// Login authenticates a user and returns a JWT access token.
//
// @Summary Login
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body loginRequest true "Login request"
// @Success 200 {object} authResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /auth/login [post]
func (h *Handler) Login(c *fiber.Ctx) error {
	var req loginRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Email = strings.TrimSpace(req.Email)

	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	u, err := h.q.GetUserByEmail(context.Background(), req.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid credentials")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to login")
	}

	if err := auth.ComparePassword(u.PasswordHash, req.Password); err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid credentials")
	}

	tok, exp, err := h.jwt.IssueAccessToken(u.ID, u.Role)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to issue token")
	}

	return c.JSON(authResponse{
		AccessToken: tok,
		ExpiresAt:   exp.Format(time.RFC3339),
	})
}

// VerifyEmail verifies a user's email using an opaque token.
//
// @Summary Verify email
// @Tags Auth
// @Produce json
// @Param token query string true "Verification token"
// @Success 200 {object} map[string]string
// @Failure 400 {object} middleware.APIError
// @Router /auth/verify-email [get]
func (h *Handler) VerifyEmail(c *fiber.Ctx) error {
	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		return fiber.NewError(fiber.StatusBadRequest, "missing token")
	}
	hash := auth.HashToken(token)

	t, err := h.q.GetEmailVerificationTokenByHash(context.Background(), hash)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid token")
	}
	if t.UsedAt.Valid {
		return fiber.NewError(fiber.StatusBadRequest, "token already used")
	}
	if t.ExpiresAt.Valid && t.ExpiresAt.Time.Before(time.Now().UTC()) {
		return fiber.NewError(fiber.StatusBadRequest, "token expired")
	}

	_, _ = h.q.VerifyUserEmail(context.Background(), t.UserID)
	_, _ = h.q.MarkEmailVerificationTokenUsed(context.Background(), t.ID)

	return c.JSON(fiber.Map{"message": "email verified"})
}

// RequestPasswordReset sends a reset-password email (dev: delivered to MailHog).
//
// @Summary Request password reset
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body resetPasswordRequestRequest true "Request password reset"
// @Success 200 {object} messageResponse
// @Failure 400 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /auth/reset-password/request [post]
func (h *Handler) RequestPasswordReset(c *fiber.Ctx) error {
	var req resetPasswordRequestRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Email = strings.TrimSpace(req.Email)
	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	// Do not leak whether email exists.
	u, err := h.q.GetUserByEmail(context.Background(), req.Email)
	if err == nil {
		rawToken, err := auth.NewOpaqueTokenHex(32)
		if err == nil {
			_, _ = h.q.CreatePasswordResetToken(context.Background(), sqlcdb.CreatePasswordResetTokenParams{
				UserID:    u.ID,
				TokenHash: auth.HashToken(rawToken),
				ExpiresAt: pgtype.Timestamptz{Time: time.Now().UTC().Add(30 * time.Minute), Valid: true},
			})

			resetURL := fmt.Sprintf("%s/api/auth/reset-password/confirm?token=%s", strings.TrimRight(h.cfg.AppPublicURL, "/"), rawToken)
			_ = h.m.Send(u.Email, "Reset your password", "Reset your password:\n"+resetURL+"\n")
		}
	}

	return c.JSON(messageResponse{Message: "if the email exists, a reset link has been sent"})
}

// ConfirmPasswordReset resets the password using the provided token.
//
// @Summary Confirm password reset
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body resetPasswordConfirmRequest true "Confirm password reset"
// @Success 200 {object} messageResponse
// @Failure 400 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /auth/reset-password/confirm [post]
func (h *Handler) ConfirmPasswordReset(c *fiber.Ctx) error {
	var req resetPasswordConfirmRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Token = strings.TrimSpace(req.Token)
	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	tokHash := auth.HashToken(req.Token)
	t, err := h.q.GetPasswordResetTokenByHash(context.Background(), tokHash)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid token")
	}
	if t.UsedAt.Valid {
		return fiber.NewError(fiber.StatusBadRequest, "token already used")
	}
	if t.ExpiresAt.Valid && t.ExpiresAt.Time.Before(time.Now().UTC()) {
		return fiber.NewError(fiber.StatusBadRequest, "token expired")
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to reset password")
	}

	_, err = h.q.UpdateUserPasswordHash(context.Background(), sqlcdb.UpdateUserPasswordHashParams{
		ID:           t.UserID,
		PasswordHash: hash,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to reset password")
	}
	_, _ = h.q.MarkPasswordResetTokenUsed(context.Background(), t.ID)

	return c.JSON(messageResponse{Message: "password updated"})
}
