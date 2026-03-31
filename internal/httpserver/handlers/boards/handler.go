package boardshandler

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

func (h *Handler) canAccessWorkspace(ctx context.Context, workspaceID, userID uuid.UUID) (bool, error) {
	ws, err := h.q.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if ws.OwnerUserID == userID {
		return true, nil
	}
	return h.q.IsWorkspaceMember(ctx, sqlcdb.IsWorkspaceMemberParams{
		WorkspaceID: workspaceID,
		UserID:      userID,
	})
}

func New(cfg config.Config, db *pgxpool.Pool) *Handler {
	return &Handler{
		cfg: cfg,
		db:  db,
		q:   sqlcdb.New(db),
		v:   validation.New(),
	}
}

type createBoardRequest struct {
	WorkspaceID string `json:"workspace_id" validate:"required"`
	Name        string `json:"name" validate:"required,min=2"`
	Position    int    `json:"position"`
}

type boardResponse struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Position    int    `json:"position"`
}

type listBoardsResponse struct {
	Items  []boardResponse `json:"items"`
	Limit  int32           `json:"limit"`
	Offset int32           `json:"offset"`
	Total  int64           `json:"total"`
}

// CreateBoard creates a board.
//
// @Summary Create board
// @Tags Board
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body createBoardRequest true "Board"
// @Success 201 {object} boardResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /boards [post]
func (h *Handler) CreateBoard(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	var req createBoardRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.WorkspaceID = strings.TrimSpace(req.WorkspaceID)
	req.Name = strings.TrimSpace(req.Name)

	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}
	wsID, err := uuid.Parse(req.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid workspace_id")
	}

	ws, err := h.q.GetWorkspaceByID(context.Background(), wsID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "workspace not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create board")
	}
	if ws.OwnerUserID != userID {
		ok, err := h.q.IsWorkspaceMember(context.Background(), sqlcdb.IsWorkspaceMemberParams{WorkspaceID: wsID, UserID: userID})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to create board")
		}
		if !ok {
			return fiber.NewError(fiber.StatusNotFound, "workspace not found")
		}
	}

	b, err := h.q.CreateBoard(context.Background(), sqlcdb.CreateBoardParams{
		WorkspaceID: wsID,
		Name:        req.Name,
		Position:    int32(req.Position),
	})
	if err != nil {
		if common.IsUniqueViolation(err) {
			return fiber.NewError(fiber.StatusConflict, "a board with this name already exists in this workspace")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create board")
	}

	return c.Status(fiber.StatusCreated).JSON(boardResponse{
		ID:          b.ID.String(),
		WorkspaceID: b.WorkspaceID.String(),
		Name:        b.Name,
		Position:    int(b.Position),
	})
}

// ListBoards lists boards with pagination.
//
// @Summary List boards
// @Tags Board
// @Produce json
// @Security BearerAuth
// @Param workspace_id query string false "Workspace ID (omit for admin: list all boards)"
// @Param limit query int false "Limit" default(20)
// @Param offset query int false "Offset" default(0)
// @Success 200 {object} listBoardsResponse
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /boards [get]
func (h *Handler) ListBoards(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	role, _ := middleware.AuthRole(c)
	isAdmin := role == "admin"

	workspaceIDStr := strings.TrimSpace(c.Query("workspace_id"))

	pg, err := common.ParseLimitOffset(c.Query("limit"), c.Query("offset"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	var items []sqlcdb.Board
	var total int64

	if isAdmin && workspaceIDStr == "" {
		items, err = h.q.ListBoardsAll(context.Background(), sqlcdb.ListBoardsAllParams{
			Limit:  pg.Limit,
			Offset: pg.Offset,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
		}
		total, err = h.q.CountBoardsAll(context.Background())
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
		}
	} else {
		if workspaceIDStr == "" {
			return fiber.NewError(fiber.StatusBadRequest, "workspace_id is required")
		}
		wsID, err := uuid.Parse(workspaceIDStr)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid workspace_id")
		}

		if isAdmin {
			items, err = h.q.ListBoardsByWorkspace(context.Background(), sqlcdb.ListBoardsByWorkspaceParams{
				WorkspaceID: wsID,
				Limit:       pg.Limit,
				Offset:      pg.Offset,
			})
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
			}
			total, err = h.q.CountBoardsByWorkspace(context.Background(), wsID)
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
			}
		} else {
			ws, err := h.q.GetWorkspaceByID(context.Background(), wsID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return c.JSON(listBoardsResponse{
						Items:  []boardResponse{},
						Limit:  pg.Limit,
						Offset: pg.Offset,
						Total:  0,
					})
				}
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
			}
			if ws.OwnerUserID != userID {
				ok, err := h.q.IsWorkspaceMember(context.Background(), sqlcdb.IsWorkspaceMemberParams{WorkspaceID: wsID, UserID: userID})
				if err != nil {
					return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
				}
				if !ok {
					return c.JSON(listBoardsResponse{
						Items:  []boardResponse{},
						Limit:  pg.Limit,
						Offset: pg.Offset,
						Total:  0,
					})
				}
			}
			items, err = h.q.ListBoardsByWorkspace(context.Background(), sqlcdb.ListBoardsByWorkspaceParams{
				WorkspaceID: wsID,
				Limit:       pg.Limit,
				Offset:      pg.Offset,
			})
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
			}
			total, err = h.q.CountBoardsByWorkspace(context.Background(), wsID)
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list boards")
			}
		}
	}

	out := make([]boardResponse, 0, len(items))
	for _, b := range items {
		out = append(out, boardResponse{
			ID:          b.ID.String(),
			WorkspaceID: b.WorkspaceID.String(),
			Name:        b.Name,
			Position:    int(b.Position),
		})
	}
	return c.JSON(listBoardsResponse{
		Items:  out,
		Limit:  pg.Limit,
		Offset: pg.Offset,
		Total:  total,
	})
}

// GetBoard gets a board by id.
//
// @Summary Get board
// @Tags Board
// @Produce json
// @Security BearerAuth
// @Param id path string true "Board ID"
// @Success 200 {object} boardResponse
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /boards/{id} [get]
func (h *Handler) GetBoard(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	b, err := h.q.GetBoardByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "board not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to get board")
	}

	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "board not found")
	}
	if ws.OwnerUserID != userID {
		ok, err := h.q.IsWorkspaceMember(context.Background(), sqlcdb.IsWorkspaceMemberParams{WorkspaceID: ws.ID, UserID: userID})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to get board")
		}
		if !ok {
			return fiber.NewError(fiber.StatusNotFound, "board not found")
		}
	}

	return c.JSON(boardResponse{
		ID:          b.ID.String(),
		WorkspaceID: b.WorkspaceID.String(),
		Name:        b.Name,
		Position:    int(b.Position),
	})
}

type updateBoardRequest struct {
	Name     string `json:"name" validate:"required,min=2"`
	Position int    `json:"position"`
}

// UpdateBoard updates a board.
//
// @Summary Update board
// @Tags Board
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Board ID"
// @Param request body updateBoardRequest true "Board"
// @Success 200 {object} boardResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /boards/{id} [put]
func (h *Handler) UpdateBoard(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	b, err := h.q.GetBoardByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "board not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update board")
	}

	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "board not found")
	}
	if ws.OwnerUserID != userID {
		ok, err := h.q.IsWorkspaceMember(context.Background(), sqlcdb.IsWorkspaceMemberParams{WorkspaceID: ws.ID, UserID: userID})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to update board")
		}
		if !ok {
			return fiber.NewError(fiber.StatusNotFound, "board not found")
		}
	}

	var req updateBoardRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Name = strings.TrimSpace(req.Name)
	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	updated, err := h.q.UpdateBoard(context.Background(), sqlcdb.UpdateBoardParams{
		ID:       id,
		Name:     req.Name,
		Position: int32(req.Position),
	})
	if err != nil {
		if common.IsUniqueViolation(err) {
			return fiber.NewError(fiber.StatusConflict, "a board with this name already exists in this workspace")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update board")
	}

	return c.JSON(boardResponse{
		ID:          updated.ID.String(),
		WorkspaceID: updated.WorkspaceID.String(),
		Name:        updated.Name,
		Position:    int(updated.Position),
	})
}

// DeleteBoard deletes a board.
//
// @Summary Delete board
// @Tags Board
// @Produce json
// @Security BearerAuth
// @Param id path string true "Board ID"
// @Success 204
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /boards/{id} [delete]
func (h *Handler) DeleteBoard(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	b, err := h.q.GetBoardByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "board not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete board")
	}

	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "board not found")
	}
	if ws.OwnerUserID != userID {
		ok, err := h.q.IsWorkspaceMember(context.Background(), sqlcdb.IsWorkspaceMemberParams{WorkspaceID: ws.ID, UserID: userID})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to delete board")
		}
		if !ok {
			return fiber.NewError(fiber.StatusNotFound, "board not found")
		}
	}

	if err := h.q.DeleteBoard(context.Background(), id); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete board")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
