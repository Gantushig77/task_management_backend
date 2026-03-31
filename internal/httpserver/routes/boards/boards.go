package boards

import (
	"github.com/Gantushig77/task_management_backend/internal/config"
	boardshandler "github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/boards"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func Register(r fiber.Router, dep Dependencies) {
	g := r.Group("/boards")

	h := boardshandler.New(dep.Config, dep.DB)
	g.Post("/", h.CreateBoard)
	g.Get("/", h.ListBoards)
	g.Get("/:id", h.GetBoard)
	g.Put("/:id", h.UpdateBoard)
	g.Delete("/:id", h.DeleteBoard)
}
