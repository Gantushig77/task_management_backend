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

type userSummary struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type taskResponse struct {
	ID       string      `json:"id"`
	BoardID  string      `json:"board_id"`
	Title    string      `json:"title"`
	Assignee userSummary `json:"assignee"`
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
	AssignedToUserID string  `json:"assigned_to_user_id"`
	Assignee         userSummary `json:"assignee"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
}

func taskToDetailResponse(t sqlcdb.Task, assignee userSummary) taskDetailResponse {
	out := taskDetailResponse{
		ID:              t.ID.String(),
		BoardID:         t.BoardID.String(),
		Title:           t.Title,
		Description:     t.Description,
		Status:          t.Status,
		Priority:        int(t.Priority),
		CreatedByUserID: t.CreatedByUserID.String(),
		AssignedToUserID: t.AssignedToUserID.String(),
		Assignee:        assignee,
	}
	if t.DueAt.Valid {
		s := t.DueAt.Time.UTC().Format(time.RFC3339)
		out.DueAt = &s
	}
	if t.CreatedAt.Valid {
		out.CreatedAt = t.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if t.UpdatedAt.Valid {
		out.UpdatedAt = t.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return out
}

func taskRowToDetailResponse(r sqlcdb.GetTaskByIDWithAssigneeRow) taskDetailResponse {
	out := taskDetailResponse{
		ID:               r.ID.String(),
		BoardID:          r.BoardID.String(),
		Title:            r.Title,
		Description:      r.Description,
		Status:           r.Status,
		Priority:         int(r.Priority),
		CreatedByUserID:  r.CreatedByUserID.String(),
		AssignedToUserID: r.AssignedToUserID.String(),
		Assignee: userSummary{
			ID:    r.AssigneeID.String(),
			Email: r.AssigneeEmail,
			Name:  r.AssigneeName,
		},
	}
	if r.DueAt.Valid {
		s := r.DueAt.Time.UTC().Format(time.RFC3339)
		out.DueAt = &s
	}
	if r.CreatedAt.Valid {
		out.CreatedAt = r.CreatedAt.Time.UTC().Format(time.RFC3339)
	}
	if r.UpdatedAt.Valid {
		out.UpdatedAt = r.UpdatedAt.Time.UTC().Format(time.RFC3339)
	}
	return out
}

func taskListRowToResponse(r sqlcdb.ListTasksByBoardWithAssigneeRow) taskResponse {
	return taskResponse{
		ID:      r.ID.String(),
		BoardID: r.BoardID.String(),
		Title:   r.Title,
		Assignee: userSummary{
			ID:    r.AssigneeID.String(),
			Email: r.AssigneeEmail,
			Name:  r.AssigneeName,
		},
	}
}

func taskListAllRowToResponse(r sqlcdb.ListTasksAllWithAssigneeRow) taskResponse {
	return taskResponse{
		ID:      r.ID.String(),
		BoardID: r.BoardID.String(),
		Title:   r.Title,
		Assignee: userSummary{
			ID:    r.AssigneeID.String(),
			Email: r.AssigneeEmail,
			Name:  r.AssigneeName,
		},
	}
}

func (h *Handler) ensureAssigneeInWorkspace(ctx context.Context, ws sqlcdb.Workspace, assigneeID uuid.UUID) error {
	if assigneeID == ws.OwnerUserID {
		return nil
	}
	ok, err := h.q.IsWorkspaceMember(ctx, sqlcdb.IsWorkspaceMemberParams{
		WorkspaceID: ws.ID,
		UserID:      assigneeID,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to validate assignee")
	}
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "assignee must belong to the workspace")
	}
	return nil
}

func (h *Handler) hasWorkspaceAccess(ctx context.Context, ws sqlcdb.Workspace, userID uuid.UUID) (bool, error) {
	if ws.OwnerUserID == userID {
		return true, nil
	}
	return h.q.IsWorkspaceMember(ctx, sqlcdb.IsWorkspaceMemberParams{
		WorkspaceID: ws.ID,
		UserID:      userID,
	})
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
	accessOK, err := h.hasWorkspaceAccess(context.Background(), ws, userID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create task")
	}
	if !accessOK {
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

	assigneeID := userID
	if req.AssignedToUserID != "" {
		aid, err := uuid.Parse(req.AssignedToUserID)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid assigned_to_user_id")
		}
		assigneeID = aid
	}
	if err := h.ensureAssigneeInWorkspace(context.Background(), ws, assigneeID); err != nil {
		return err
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
		AssignedToUserID: assigneeID,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create task")
	}

	au, err := h.q.GetUserPublicByID(context.Background(), assigneeID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create task")
	}
	return c.Status(fiber.StatusCreated).JSON(taskToDetailResponse(tk, userSummary{
		ID:    au.ID.String(),
		Email: au.Email,
		Name:  au.Name,
	}))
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

	var items []taskResponse
	var total int64

	if isAdmin && boardIDStr == "" {
		rows, err := h.q.ListTasksAllWithAssignee(context.Background(), sqlcdb.ListTasksAllWithAssigneeParams{
			Limit:  pg.Limit,
			Offset: pg.Offset,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
		}
		items = make([]taskResponse, 0, len(rows))
		for _, r := range rows {
			items = append(items, taskListAllRowToResponse(r))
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
			rows, err := h.q.ListTasksByBoardWithAssignee(context.Background(), sqlcdb.ListTasksByBoardWithAssigneeParams{
				BoardID: boardID,
				Limit:   pg.Limit,
				Offset:  pg.Offset,
			})
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
			items = make([]taskResponse, 0, len(rows))
			for _, r := range rows {
				items = append(items, taskListRowToResponse(r))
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
			ok, err := h.hasWorkspaceAccess(context.Background(), ws, userID)
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
			if !ok {
				return c.JSON(listTasksResponse{
					Items:  []taskResponse{},
					Limit:  pg.Limit,
					Offset: pg.Offset,
					Total:  0,
				})
			}
			rows, err := h.q.ListTasksByBoardWithAssignee(context.Background(), sqlcdb.ListTasksByBoardWithAssigneeParams{
				BoardID: boardID,
				Limit:   pg.Limit,
				Offset:  pg.Offset,
			})
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
			items = make([]taskResponse, 0, len(rows))
			for _, r := range rows {
				items = append(items, taskListRowToResponse(r))
			}
			total, err = h.q.CountTasksByBoard(context.Background(), boardID)
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list tasks")
			}
		}
	}

	return c.JSON(listTasksResponse{
		Items:  items,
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

	r, err := h.q.GetTaskByIDWithAssignee(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "task not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to get task")
	}

	b, err := h.q.GetBoardByID(context.Background(), r.BoardID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}
	if role, ok := middleware.AuthRole(c); !ok || role != "admin" {
		ok, err := h.hasWorkspaceAccess(context.Background(), ws, userID)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to get task")
		}
		if !ok {
			return fiber.NewError(fiber.StatusNotFound, "task not found")
		}
	}

	return c.JSON(taskRowToDetailResponse(r))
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
	accessOK, err := h.hasWorkspaceAccess(context.Background(), ws, userID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update task")
	}
	if !accessOK {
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

	assigneeID := t.AssignedToUserID
	if req.AssignedToUserID != "" {
		aid, err := uuid.Parse(req.AssignedToUserID)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid assigned_to_user_id")
		}
		assigneeID = aid
	}
	if err := h.ensureAssigneeInWorkspace(context.Background(), ws, assigneeID); err != nil {
		return err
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
		AssignedToUserID: assigneeID,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update task")
	}

	au, err := h.q.GetUserPublicByID(context.Background(), assigneeID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update task")
	}
	return c.JSON(taskToDetailResponse(updated, userSummary{
		ID:    au.ID.String(),
		Email: au.Email,
		Name:  au.Name,
	}))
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
	accessOK, err := h.hasWorkspaceAccess(context.Background(), ws, userID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete task")
	}
	if !accessOK {
		return fiber.NewError(fiber.StatusNotFound, "task not found")
	}

	if err := h.q.DeleteTask(context.Background(), id); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete task")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
