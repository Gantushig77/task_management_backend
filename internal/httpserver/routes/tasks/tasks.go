package tasks

import (
	"github.com/Gantushig77/task_management_backend/internal/config"
	commentshandler "github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/comments"
	taskshandler "github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/tasks"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func Register(r fiber.Router, dep Dependencies) {
	g := r.Group("/tasks")

	h := taskshandler.New(dep.Config, dep.DB)
	ch := commentshandler.New(dep.Config, dep.DB)

	// Nested under task — register before /:id so /tasks/<uuid>/comments wins over GetTask.
	tc := g.Group("/:id/comments")
	tc.Get("/", ch.ListComments)
	tc.Post("/", ch.CreateComment)
	tc.Get("/:commentId", ch.GetComment)
	tc.Put("/:commentId", ch.UpdateComment)
	tc.Delete("/:commentId", ch.DeleteComment)

	g.Post("/", h.CreateTask)
	g.Get("/", h.ListTasks)
	g.Get("/:id", h.GetTask)
	g.Put("/:id", h.UpdateTask)
	g.Delete("/:id", h.DeleteTask)
}
