package routes

import (
	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/middleware"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes/auth"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes/boards"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes/comments"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes/tasks"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes/users"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes/workspaces"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func Register(app *fiber.App, dep Dependencies) {
	app.Get("/healthz", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	api := app.Group("/api")
	authn := middleware.NewAuth(dep.Config)

	auth.Register(api, auth.Dependencies{Config: dep.Config, DB: dep.DB})

	protected := api.Group("", authn.RequireAuth())
	workspaces.Register(protected, workspaces.Dependencies{Config: dep.Config, DB: dep.DB})
	boards.Register(protected, boards.Dependencies{Config: dep.Config, DB: dep.DB})
	tasks.Register(protected, tasks.Dependencies{Config: dep.Config, DB: dep.DB})
	comments.Register(protected, comments.Dependencies{Config: dep.Config, DB: dep.DB})
	users.Register(protected, users.Dependencies{Config: dep.Config, DB: dep.DB})

	admin := api.Group("/admin", authn.RequireAuth(), authn.RequireRole("admin"))
	admin.Get("/users", func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusNotImplemented).JSON(fiber.Map{"message": "admin list users: TODO"})
	})
}
