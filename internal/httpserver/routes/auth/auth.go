package auth

import (
	"github.com/Gantushig77/task_management_backend/internal/config"
	authhandler "github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/auth"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func Register(r fiber.Router, dep Dependencies) {
	g := r.Group("/auth")

	h := authhandler.New(dep.Config, dep.DB)

	g.Post("/register", h.Register)
	g.Post("/login", h.Login)
	g.Get("/verify-email", h.VerifyEmail)
	g.Post("/reset-password/request", h.RequestPasswordReset)
	g.Get("/reset-password/confirm", h.PasswordResetPage)
	g.Post("/reset-password/confirm", h.ConfirmPasswordReset)

	// Backward-compatible alias
	g.Post("/reset-password", h.RequestPasswordReset)
}

