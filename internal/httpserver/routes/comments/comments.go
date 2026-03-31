package comments

import (
	"github.com/Gantushig77/task_management_backend/internal/config"
	commentshandler "github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/comments"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func Register(r fiber.Router, dep Dependencies) {
	h := commentshandler.New(dep.Config, dep.DB)
	r.Get("/comments", h.ListCommentsAll)
}
