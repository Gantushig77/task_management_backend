package authhandler

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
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
	Token       string `json:"token" form:"token" validate:"required"`
	NewPassword string `json:"new_password" form:"new_password" validate:"required,min=8"`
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

			base := strings.TrimRight(h.cfg.AppPublicURL, "/")
			resetURL := fmt.Sprintf("%s/api/auth/reset-password/confirm?token=%s", base, url.QueryEscape(rawToken))
			body := fmt.Sprintf(
				"Hi,\n\n"+
					"We received a request to reset your password. Open this link in your browser to choose a new password:\n\n"+
					"%s\n\n"+
					"This link expires in 30 minutes. If you did not request a reset, you can ignore this email.\n",
				resetURL,
			)
			_ = h.m.Send(u.Email, "Reset your password", body)
		}
	}

	return c.JSON(messageResponse{Message: "if the email exists, a reset link has been sent"})
}

// PasswordResetPage serves an HTML form for the reset link emailed to users (GET with ?token=).
//
// @Summary Password reset form (from email link)
// @Description Returns an HTML page with a form to set a new password, or an HTML error message if the token is missing or invalid.
// @Tags Auth
// @Produce html
// @Param token query string false "Opaque reset token from the email link"
// @Success 200 {string} html "text/html — form page or error page"
// @Router /auth/reset-password/confirm [get]
func (h *Handler) PasswordResetPage(c *fiber.Ctx) error {
	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(passwordResetInvalidHTML("This link is missing the reset token. Use the full link from your email, or request a new reset."))
	}

	tokHash := auth.HashToken(token)
	t, err := h.q.GetPasswordResetTokenByHash(context.Background(), tokHash)
	if err != nil {
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(passwordResetInvalidHTML("This reset link is invalid, already used, or has expired. Please request a new password reset."))
	}
	if t.UsedAt.Valid {
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(passwordResetInvalidHTML("This reset link has already been used. Please request a new password reset if you still need to change your password."))
	}
	if t.ExpiresAt.Valid && t.ExpiresAt.Time.Before(time.Now().UTC()) {
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(passwordResetInvalidHTML("This reset link has expired. Please request a new password reset."))
	}

	base := strings.TrimRight(h.cfg.AppPublicURL, "/")
	postURL := base + "/api/auth/reset-password/confirm"
	c.Set("Content-Type", "text/html; charset=utf-8")
	return c.SendString(passwordResetFormHTML(postURL, html.EscapeString(token)))
}

// ConfirmPasswordReset resets the password using the provided token.
//
// @Summary Confirm password reset
// @Description Accepts JSON (`application/json`) for API clients, or `application/x-www-form-urlencoded` from the HTML form in the email flow. On success, returns JSON for JSON requests and HTML for form requests. Errors may be JSON or HTML accordingly.
// @Tags Auth
// @Accept json
// @Accept x-www-form-urlencoded
// @Produce json
// @Produce html
// @Param request body resetPasswordConfirmRequest true "token + new_password"
// @Success 200 {object} messageResponse "JSON body when the client sends JSON. For `application/x-www-form-urlencoded` (browser form from the email), response is `text/html` with a success page instead."
// @Failure 400 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /auth/reset-password/confirm [post]
func (h *Handler) ConfirmPasswordReset(c *fiber.Ctx) error {
	var req resetPasswordConfirmRequest
	if err := c.BodyParser(&req); err != nil {
		return confirmPasswordResetRespondErr(c, fiber.StatusBadRequest, "invalid request body", "We could not read your request. Go back to the link in your email and try again.")
	}
	req.Token = strings.TrimSpace(req.Token)
	if err := h.v.Validate(req); err != nil {
		msg := validation.HumanizeError(err)
		return confirmPasswordResetRespondErr(c, fiber.StatusBadRequest, msg, msg)
	}

	tokHash := auth.HashToken(req.Token)
	t, err := h.q.GetPasswordResetTokenByHash(context.Background(), tokHash)
	if err != nil {
		return confirmPasswordResetRespondErr(c, fiber.StatusBadRequest, "invalid token", "This reset link is invalid or has expired. Please request a new password reset.")
	}
	if t.UsedAt.Valid {
		return confirmPasswordResetRespondErr(c, fiber.StatusBadRequest, "token already used", "This reset link has already been used. Please request a new password reset.")
	}
	if t.ExpiresAt.Valid && t.ExpiresAt.Time.Before(time.Now().UTC()) {
		return confirmPasswordResetRespondErr(c, fiber.StatusBadRequest, "token expired", "This reset link has expired. Please request a new password reset.")
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return confirmPasswordResetRespondErr(c, fiber.StatusInternalServerError, "failed to reset password", "Something went wrong while updating your password. Please try again or request a new reset link.")
	}

	_, err = h.q.UpdateUserPasswordHash(context.Background(), sqlcdb.UpdateUserPasswordHashParams{
		ID:           t.UserID,
		PasswordHash: hash,
	})
	if err != nil {
		return confirmPasswordResetRespondErr(c, fiber.StatusInternalServerError, "failed to reset password", "Something went wrong while updating your password. Please try again or request a new reset link.")
	}
	_, _ = h.q.MarkPasswordResetTokenUsed(context.Background(), t.ID)

	if wantsHTMLResponse(c) {
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(passwordResetSuccessHTML())
	}
	return c.JSON(messageResponse{Message: "password updated"})
}

func confirmPasswordResetRespondErr(c *fiber.Ctx, status int, fiberMsg, htmlMsg string) error {
	if wantsHTMLResponse(c) {
		c.Set("Content-Type", "text/html; charset=utf-8")
		c.Status(status)
		return c.SendString(passwordResetInvalidHTML(htmlMsg))
	}
	return fiber.NewError(status, fiberMsg)
}

func wantsHTMLResponse(c *fiber.Ctx) bool {
	ct := c.Get("Content-Type")
	if strings.HasPrefix(ct, "application/x-www-form-urlencoded") || strings.HasPrefix(ct, "multipart/form-data") {
		return true
	}
	return false
}

// Shared dark-mode layout for password reset pages (email link flow).
const passwordResetDarkBody = `color-scheme:dark;margin:0;min-height:100vh;width:100%;box-sizing:border-box;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:1.5rem;background:#0f1419;color:#e7e9ea;font-family:sans-serif;line-height:1.55`

const passwordResetDarkInner = `width:100%;max-width:22rem;text-align:center`

const passwordResetDarkInput = `width:100%;box-sizing:border-box;margin-top:0.35rem;padding:0.65rem 0.75rem;border-radius:8px;border:1px solid #38444d;background:#1a2332;color:#e7e9ea;font-size:1rem;font-family:sans-serif`

const passwordResetDarkButton = `margin-top:0.35rem;padding:0.65rem 1.25rem;border:none;border-radius:8px;background:#3b82f6;color:#f8fafc;font-size:1rem;font-weight:600;cursor:pointer;font-family:sans-serif`

func passwordResetInvalidHTML(message string) string {
	msg := html.EscapeString(message)
	return `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="dark"><title>Password reset</title></head>
<body style="` + passwordResetDarkBody + `">
<div style="` + passwordResetDarkInner + `">
<p style="color:#cbd5e1;margin:0">` + msg + `</p>
</div>
</body></html>`
}

func passwordResetFormHTML(postURL, escapedToken string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="dark"><title>Set a new password</title></head>
<body style="` + passwordResetDarkBody + `">
<div style="` + passwordResetDarkInner + `">
<h1 style="font-size:1.25rem;font-weight:bold;margin:0 0 0.75rem;color:#f8fafc">Set a new password</h1>
<p style="color:#94a3b8;margin:0 0 1rem">Choose a new password (at least 8 characters).</p>
<form method="post" action="` + html.EscapeString(postURL) + `" style="display:flex;flex-direction:column;align-items:stretch;gap:0.85rem;text-align:center">
<input type="hidden" name="token" value="` + escapedToken + `"/>
<label style="color:#cbd5e1;display:block">New password<br/><input type="password" name="new_password" required minlength="8" autocomplete="new-password" style="` + passwordResetDarkInput + `"/></label>
<button type="submit" style="` + passwordResetDarkButton + `;align-self:center">Update password</button>
</form>
</div>
</body></html>`
}

func passwordResetSuccessHTML() string {
	return `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="dark"><title>Password updated</title></head>
<body style="` + passwordResetDarkBody + `">
<div style="` + passwordResetDarkInner + `">
<h1 style="font-size:1.25rem;font-weight:bold;margin:0 0 0.75rem;color:#f8fafc">Password updated</h1>
<p style="color:#94a3b8;margin:0">Your password has been changed. You can close this page and sign in with your new password.</p>
</div>
</body></html>`
}
