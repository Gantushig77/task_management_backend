package users

import (
	"github.com/Gantushig77/task_management_backend/internal/config"
	usershandler "github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/users"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func Register(r fiber.Router, dep Dependencies) {
	h := usershandler.New(dep.Config, dep.DB)
	r.Get("/me", h.Me)
}

