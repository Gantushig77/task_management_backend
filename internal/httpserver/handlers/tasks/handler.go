package taskshandler

import (
	"context"
	"errors"
	"strings"
	"time"

	sqlcdb "github.com/Gantushig77/task_management_backend/db/sqlc"
	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/handlers/common"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/middleware"
	"github.com/Gantushig77/task_management_backend/internal/validation"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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

type createTaskRequest struct {
	BoardID          string `json:"board_id" validate:"required"`
	Title            string `json:"title" validate:"required,min=2"`
	Description      string `json:"description"`
	Status           string `json:"status"`
	Priority         int    `json:"priority"`
	DueAt            string `json:"due_at"`
	AssignedToUserID string `json:"assigned_to_user_id"`
}

type taskResponse struct {
	ID      string `json:"id"`
	BoardID string `json:"board_id"`
	Title   string `json:"title"`
}

// taskDetailResponse is the full task row for get/create/update responses.
type taskDetailResponse struct {
	ID               string  `json:"id"`
	BoardID          string  `json:"board_id"`
	Title            string  `json:"title"`
	Description      string  `json:"description"`
	Status           string  `json:"status"`
	Priority         int     `json:"priority"`
	DueAt            *string `json:"due_at"`
	CreatedByUserID  string  `json:"created_by_user_id"`
	AssignedToUserID *string `json:"assigned_to_user_id"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
}

func taskToDetailResponse(t sqlcdb.Task) taskDetailResponse {
	out := taskDetailResponse{
		ID:              t.ID.String(),
		BoardID:         t.BoardID.String(),
		Title:           t.Title,
		Description:     t.Description,
		Status:          t.Status,
		Priority:        int(t.Priority),
		CreatedByUserID: t.CreatedByUserID.String(),
	}
	if t.DueAt.Valid {
		s := t.DueAt.Time.UTC().Format(time.RFC3339)
		out.DueAt = &s
	}
	if t.AssignedToUserID.Valid {
		s := uuid.UUID(t.AssignedToUserID.Bytes).String()
		out.AssignedToUserID = &s
	}
	if t.CreatedAt.Valid {
		out.CreatedAt = t.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if t.UpdatedAt.Valid {
		out.UpdatedAt = t.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return out
}

type listTasksResponse struct {
	Items  []taskResponse `json:"items"`
	Limit  int32          `json:"limit"`
	Offset int32          `json:"offset"`
	Total  int64          `json:"total"`
}

// CreateTask creates a task.
//
// @Summary Create task
// @Tags Task
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body createTaskRequest true "Task"
// @Success 201 {object} taskDetailResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /tasks [post]
func (h *Handler) CreateTask(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	var req createTaskRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.BoardID = strings.TrimSpace(req.BoardID)
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Status = strings.TrimSpace(req.Status)
	req.AssignedToUserID = strings.TrimSpace(req.AssignedToUserID)
	req.DueAt = strings.TrimSpace(req.DueAt)

	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	boardID, err := uuid.Parse(req.BoardID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid board_id")
	}

	b, err := h.q.GetBoardByID(context.Background(), boardID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "board not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create task")
	}

	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "board not found")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "board not found")
	}

	var due pgtype.Timestamptz
	if req.DueAt != "" {
		t, err := time.Parse(time.RFC3339, req.DueAt)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid due_at (RFC3339)")
		}
		due = pgtype.Timestamptz{Time: t.UTC(), Valid: true}
	}

	var assigned pgtype.UUID
	if req.AssignedToUserID != "" {
		aid, err := uuid.Parse(req.AssignedToUserID)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid assigned_to_user_id")
		}
		assigned = pgtype.UUID{Bytes: aid, Valid: true}
	}

	status := req.Status
	if status == "" {
		status = "todo"
	}

	tk, err := h.q.CreateTask(context.Background(), sqlcdb.CreateTaskParams{
		BoardID:          boardID,
		Title:            req.Title,
		Description:      req.Description,
		Status:           status,
		Priority:         int32(req.Priority),
		DueAt:            due,
		CreatedByUserID:  userID,
		AssignedToUserID: assigned,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create task")
	}

	return c.Status(fiber.StatusCreated).JSON(taskToDetailResponse(tk))
}

// ListTasks lists tasks with pagination.
//
// @Summary List tasks
// @Tags Task
// @Produce json
// @Security BearerAuth
// @Param board_id query string false "Board ID (omit for admin: list all tasks)"
// @Param limit query int false "Limit" default(20)
// @Param offset query int false "Offset" default(0)
// @Success 200 {object} listTasksResponse
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /tasks [get]
func (h *Handler) ListTasks(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	role, _ := middleware.AuthRole(c)
	isAdmin := role == "admin"

	boardIDStr := strings.TrimSpace(c.Query("board_id"))

	pg, err := common.ParseLimitOffset(c.Query("limit"), c.Query("offset"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	var items []sqlcdb.Task
	var total int64

	if isAdmin && boardIDStr == "" {
		items, err = h.q.ListTasksAll(context.Background(), sqlcdb.ListTasksAllParams{
			Limit:  pg.Limit,
			Offset: pg.Offset,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
		}
		total, err = h.q.CountTasksAll(context.Background())
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
		}
	} else {
		if boardIDStr == "" {
			return fiber.NewError(fiber.StatusBadRequest, "board_id is required")
		}
		boardID, err := uuid.Parse(boardIDStr)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid board_id")
		}

		if isAdmin {
			items, err = h.q.ListTasksByBoard(context.Background(), sqlcdb.ListTasksByBoardParams{
				BoardID: boardID,
				Limit:   pg.Limit,
				Offset:  pg.Offset,
			})
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
			total, err = h.q.CountTasksByBoard(context.Background(), boardID)
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
		} else {
			b, err := h.q.GetBoardByID(context.Background(), boardID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return c.JSON(listTasksResponse{
						Items:  []taskResponse{},
						Limit:  pg.Limit,
						Offset: pg.Offset,
						Total:  0,
					})
				}
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
			ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return c.JSON(listTasksResponse{
						Items:  []taskResponse{},
						Limit:  pg.Limit,
						Offset: pg.Offset,
						Total:  0,
					})
				}
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
			if ws.OwnerUserID != userID {
				return c.JSON(listTasksResponse{
					Items:  []taskResponse{},
					Limit:  pg.Limit,
					Offset: pg.Offset,
					Total:  0,
				})
			}
			items, err = h.q.ListTasksByBoard(context.Background(), sqlcdb.ListTasksByBoardParams{
				BoardID: boardID,
				Limit:   pg.Limit,
				Offset:  pg.Offset,
			})
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
			total, err = h.q.CountTasksByBoard(context.Background(), boardID)
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
		}
	}

	out := make([]taskResponse, 0, len(items))
	for _, t := range items {
		out = append(out, taskResponse{
			ID:      t.ID.String(),
			BoardID: t.BoardID.String(),
			Title:   t.Title,
		})
	}
	return c.JSON(listTasksResponse{
		Items:  out,
		Limit:  pg.Limit,
		Offset: pg.Offset,
		Total:  total,
	})
}

// GetTask gets a task by id.
//
// @Summary Get task
// @Tags Task
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Success 200 {object} taskDetailResponse
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /tasks/{id} [get]
func (h *Handler) GetTask(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	t, err := h.q.GetTaskByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "task not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to get task")
	}

	b, err := h.q.GetBoardByID(context.Background(), t.BoardID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}

	return c.JSON(taskToDetailResponse(t))
}

type updateTaskRequest struct {
	Title            string `json:"title" validate:"required,min=2"`
	Description      string `json:"description"`
	Status           string `json:"status"`
	Priority         int    `json:"priority"`
	DueAt            string `json:"due_at"`
	AssignedToUserID string `json:"assigned_to_user_id"`
}

// UpdateTask updates a task.
//
// @Summary Update task
// @Tags Task
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Param request body updateTaskRequest true "Task"
// @Success 200 {object} taskDetailResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /tasks/{id} [put]
func (h *Handler) UpdateTask(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	t, err := h.q.GetTaskByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "task not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update task")
	}

	b, err := h.q.GetBoardByID(context.Background(), t.BoardID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}

	var req updateTaskRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Status = strings.TrimSpace(req.Status)
	req.AssignedToUserID = strings.TrimSpace(req.AssignedToUserID)
	req.DueAt = strings.TrimSpace(req.DueAt)

	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	var due pgtype.Timestamptz
	if req.DueAt != "" {
		dt, err := time.Parse(time.RFC3339, req.DueAt)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid due_at (RFC3339)")
		}
		due = pgtype.Timestamptz{Time: dt.UTC(), Valid: true}
	}

	var assigned pgtype.UUID
	if req.AssignedToUserID != "" {
		aid, err := uuid.Parse(req.AssignedToUserID)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid assigned_to_user_id")
		}
		assigned = pgtype.UUID{Bytes: aid, Valid: true}
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = t.Status
	}

	updated, err := h.q.UpdateTask(context.Background(), sqlcdb.UpdateTaskParams{
		ID:               id,
		Title:            req.Title,
		Description:      req.Description,
		Status:           status,
		Priority:         int32(req.Priority),
		DueAt:            due,
		AssignedToUserID: assigned,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update task")
	}

	return c.JSON(taskToDetailResponse(updated))
}

// DeleteTask deletes a task.
//
// @Summary Delete task
// @Tags Task
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Success 204
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /tasks/{id} [delete]
func (h *Handler) DeleteTask(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	t, err := h.q.GetTaskByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "task not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete task")
	}

	b, err := h.q.GetBoardByID(context.Background(), t.BoardID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}

	if err := h.q.DeleteTask(context.Background(), id); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete task")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
