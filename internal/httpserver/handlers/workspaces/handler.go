package workspaceshandler

import (
	"context"
	"errors"
	"strings"

	sqlcdb "github.com/Gantushig77/task_management_backend/db/sqlc"
	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/common"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/middleware"
	"github.com/Gantushig77/task_management_backend/internal/validation"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	cfg config.Config
	db  *pgxpool.Pool
	q   *sqlcdb.Queries
	v   *validation.Validator
}

func New(cfg config.Config, db *pgxpool.Pool) *Handler {
	return &Handler{
		cfg: cfg,
		db:  db,
		q:   sqlcdb.New(db),
		v:   validation.New(),
	}
}

type createWorkspaceRequest struct {
	Name string `json:"name" validate:"required,min=2"`
}

type workspaceResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type listWorkspacesResponse struct {
	Items  []workspaceResponse `json:"items"`
	Limit  int32               `json:"limit"`
	Offset int32               `json:"offset"`
	Total  int64               `json:"total"`
}

// CreateWorkspace creates a workspace.
//
// @Summary Create workspace
// @Tags Workspace
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body createWorkspaceRequest true "Workspace"
// @Success 201 {object} workspaceResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /workspaces [post]
func (h *Handler) CreateWorkspace(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	var req createWorkspaceRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Name = strings.TrimSpace(req.Name)

	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	ws, err := h.q.CreateWorkspace(context.Background(), sqlcdb.CreateWorkspaceParams{
		OwnerUserID: userID,
		Name:        req.Name,
	})
	if err != nil {
		if common.IsUniqueViolation(err) {
			return fiber.NewError(fiber.StatusConflict, "you can't create a same workspace twice.")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create workspace")
	}

	return c.Status(fiber.StatusCreated).JSON(workspaceResponse{
		ID:   ws.ID.String(),
		Name: ws.Name,
	})
}

// ListWorkspaces lists workspaces with pagination.
//
// @Summary List workspaces
// @Tags Workspace
// @Produce json
// @Security BearerAuth
// @Param limit query int false "Limit" default(20)
// @Param offset query int false "Offset" default(0)
// @Success 200 {object} listWorkspacesResponse
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /workspaces [get]
func (h *Handler) ListWorkspaces(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	pg, err := common.ParseLimitOffset(c.Query("limit"), c.Query("offset"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	var items []sqlcdb.Workspace
	var total int64

	if role, ok := middleware.AuthRole(c); ok && role == "admin" {
		items, err = h.q.ListWorkspacesAll(context.Background(), sqlcdb.ListWorkspacesAllParams{
			Limit:  pg.Limit,
			Offset: pg.Offset,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to list workspaces")
		}
		total, err = h.q.CountWorkspacesAll(context.Background())
	} else {
		items, err = h.q.ListWorkspacesByOwner(context.Background(), sqlcdb.ListWorkspacesByOwnerParams{
			OwnerUserID: userID,
			Limit:       pg.Limit,
			Offset:      pg.Offset,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to list workspaces")
		}
		total, err = h.q.CountWorkspacesByOwner(context.Background(), userID)
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list workspaces")
	}

	out := make([]workspaceResponse, 0, len(items))
	for _, ws := range items {
		out = append(out, workspaceResponse{
			ID:   ws.ID.String(),
			Name: ws.Name,
		})
	}
	return c.JSON(listWorkspacesResponse{
		Items:  out,
		Limit:  pg.Limit,
		Offset: pg.Offset,
		Total:  total,
	})
}

// GetWorkspace gets a workspace by id.
//
// @Summary Get workspace
// @Tags Workspace
// @Produce json
// @Security BearerAuth
// @Param id path string true "Workspace ID"
// @Success 200 {object} workspaceResponse
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /workspaces/{id} [get]
func (h *Handler) GetWorkspace(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	ws, err := h.q.GetWorkspaceByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "workspace not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to get workspace")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "workspace not found")
	}

	return c.JSON(workspaceResponse{
		ID:   ws.ID.String(),
		Name: ws.Name,
	})
}

type updateWorkspaceRequest struct {
	Name string `json:"name" validate:"required,min=2"`
}

// UpdateWorkspace updates a workspace.
//
// @Summary Update workspace
// @Tags Workspace
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Workspace ID"
// @Param request body updateWorkspaceRequest true "Workspace"
// @Success 200 {object} workspaceResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /workspaces/{id} [put]
func (h *Handler) UpdateWorkspace(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	// ownership check
	ws, err := h.q.GetWorkspaceByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "workspace not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update workspace")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "workspace not found")
	}

	var req updateWorkspaceRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Name = strings.TrimSpace(req.Name)
	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	updated, err := h.q.UpdateWorkspace(context.Background(), sqlcdb.UpdateWorkspaceParams{
		ID:   id,
		Name: req.Name,
	})
	if err != nil {
		if common.IsUniqueViolation(err) {
			return fiber.NewError(fiber.StatusConflict, "you can't create a same workspace twice.")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update workspace")
	}

	return c.JSON(workspaceResponse{
		ID:   updated.ID.String(),
		Name: updated.Name,
	})
}

// DeleteWorkspace deletes a workspace.
//
// @Summary Delete workspace
// @Tags Workspace
// @Produce json
// @Security BearerAuth
// @Param id path string true "Workspace ID"
// @Success 204
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /workspaces/{id} [delete]
func (h *Handler) DeleteWorkspace(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	ws, err := h.q.GetWorkspaceByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "workspace not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete workspace")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "workspace not found")
	}

	if err := h.q.DeleteWorkspace(context.Background(), id); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete workspace")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
