package httpserver

import (
	"errors"
	"time"

	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/middleware"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes"
	"github.com/gofiber/swagger"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func New(dep Dependencies) (*fiber.App, error) {
	if dep.DB == nil {
		return nil, errors.New("db pool is nil")
	}

	app := fiber.New(fiber.Config{
		AppName:      dep.Config.AppName,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  30 * time.Second,
		// Swagger UI requests can include large Cookie headers in dev.
		// Fiber (fasthttp) uses this buffer for request headers as well.
		ReadBufferSize: 32 * 1024,
		ErrorHandler: middleware.ErrorHandler(),
	})

	app.Use(requestid.New())
	app.Use(recover.New())
	app.Use(middleware.RateLimit(dep.Config.RateLimitMax, dep.Config.RateLimitWindow))

	app.Get("/swagger/*", swagger.HandlerDefault)

	routes.Register(app, routes.Dependencies{
		Config: dep.Config,
		DB:     dep.DB,
	})

	return app, nil
}

