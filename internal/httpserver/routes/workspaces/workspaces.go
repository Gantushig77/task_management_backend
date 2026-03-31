package workspaces

import (
	"github.com/Gantushig77/task_management_backend/internal/config"
	workspaceshandler "github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/workspaces"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Dependencies struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func Register(r fiber.Router, dep Dependencies) {
	g := r.Group("/workspaces")

	h := workspaceshandler.New(dep.Config, dep.DB)
	g.Post("/", h.CreateWorkspace)
	g.Get("/", h.ListWorkspaces)
	g.Get("/:id", h.GetWorkspace)
	g.Post("/:id/invite", h.InviteWorkspaceMember)
	g.Get("/:id/members", h.ListWorkspaceMembers)
	g.Put("/:id", h.UpdateWorkspace)
	g.Delete("/:id", h.DeleteWorkspace)
}
