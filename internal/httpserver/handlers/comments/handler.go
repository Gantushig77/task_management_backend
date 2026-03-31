package commentshandler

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

type createCommentRequest struct {
	Body string `json:"body" validate:"required,min=1"`
}

type commentUserResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type commentResponse struct {
	ID     string              `json:"id"`
	TaskID string              `json:"task_id"`
	Body   string              `json:"body"`
	Author commentUserResponse `json:"author"`
}

type listCommentsResponse struct {
	Items  []commentResponse `json:"items"`
	Limit  int32             `json:"limit"`
	Offset int32             `json:"offset"`
	Total  int64             `json:"total"`
}

// CreateComment creates a comment on a task.
//
// @Summary Create comment
// @Tags Comment
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Param request body createCommentRequest true "Comment body"
// @Success 201 {object} commentResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /tasks/{id}/comments [post]
func (h *Handler) CreateComment(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	taskID, err := uuid.Parse(strings.TrimSpace(c.Params("id")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid task id")
	}

	var req createCommentRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Body = strings.TrimSpace(req.Body)

	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	t, err := h.q.GetTaskByID(context.Background(), taskID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "task not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create comment")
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
		ok, err := h.q.IsWorkspaceMember(context.Background(), sqlcdb.IsWorkspaceMemberParams{
			WorkspaceID: ws.ID,
			UserID:      userID,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to create comment")
		}
		if !ok {
			return fiber.NewError(fiber.StatusNotFound, "task not found")
		}
	}

	created, err := h.q.CreateComment(context.Background(), sqlcdb.CreateCommentParams{
		TaskID:       taskID,
		AuthorUserID: userID,
		Body:         req.Body,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create comment")
	}

	author, err := h.q.GetUserPublicByID(context.Background(), userID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to create comment")
	}

	return c.Status(fiber.StatusCreated).JSON(commentResponse{
		ID:     created.ID.String(),
		TaskID: created.TaskID.String(),
		Body:   created.Body,
		Author: commentUserResponse{
			ID:    author.ID.String(),
			Email: author.Email,
			Name:  author.Name,
		},
	})
}

// ListComments lists comments for a task with pagination.
//
// @Summary List comments
// @Tags Comment
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Param limit query int false "Limit" default(20)
// @Param offset query int false "Offset" default(0)
// @Success 200 {object} listCommentsResponse
// @Failure 401 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /tasks/{id}/comments [get]
func (h *Handler) ListComments(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	taskID, err := uuid.Parse(strings.TrimSpace(c.Params("id")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid task id")
	}

	pg, err := common.ParseLimitOffset(c.Query("limit"), c.Query("offset"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	empty := listCommentsResponse{
		Items:  []commentResponse{},
		Limit:  pg.Limit,
		Offset: pg.Offset,
		Total:  0,
	}

	t, err := h.q.GetTaskByID(context.Background(), taskID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.JSON(empty)
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
	}
	b, err := h.q.GetBoardByID(context.Background(), t.BoardID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.JSON(empty)
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
	}
	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.JSON(empty)
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
	}
	if role, ok := middleware.AuthRole(c); !ok || role != "admin" {
		if ws.OwnerUserID != userID {
			ok, err := h.q.IsWorkspaceMember(context.Background(), sqlcdb.IsWorkspaceMemberParams{
				WorkspaceID: ws.ID,
				UserID:      userID,
			})
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
			}
			if ok {
				goto authorizedListComments
			}
			return c.JSON(empty)
		}
	}

authorizedListComments:

	items, err := h.q.ListCommentsByTaskWithAuthor(context.Background(), sqlcdb.ListCommentsByTaskWithAuthorParams{
		TaskID: taskID,
		Limit:  pg.Limit,
		Offset: pg.Offset,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
	}

	total, err := h.q.CountCommentsByTask(context.Background(), taskID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
	}

	out := make([]commentResponse, 0, len(items))
	for _, cm := range items {
		out = append(out, commentResponse{
			ID:     cm.ID.String(),
			TaskID: cm.TaskID.String(),
			Body:   cm.Body,
			Author: commentUserResponse{
				ID:    cm.AuthorID.String(),
				Email: cm.AuthorEmail,
				Name:  cm.AuthorName,
			},
		})
	}
	return c.JSON(listCommentsResponse{
		Items:  out,
		Limit:  pg.Limit,
		Offset: pg.Offset,
		Total:  total,
	})
}

// ListCommentsAll lists all comments with pagination (admin only).
//
// @Summary List all comments (admin)
// @Tags Comment
// @Produce json
// @Security BearerAuth
// @Param limit query int false "Limit" default(20)
// @Param offset query int false "Offset" default(0)
// @Success 200 {object} listCommentsResponse
// @Failure 401 {object} middleware.APIError
// @Failure 403 {object} middleware.APIError
// @Failure 500 {object} middleware.APIError
// @Router /comments [get]
func (h *Handler) ListCommentsAll(c *fiber.Ctx) error {
	if _, ok := middleware.AuthUserID(c); !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	if role, ok := middleware.AuthRole(c); !ok || role != "admin" {
		return fiber.NewError(fiber.StatusForbidden, "forbidden")
	}

	pg, err := common.ParseLimitOffset(c.Query("limit"), c.Query("offset"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	items, err := h.q.ListCommentsAll(context.Background(), sqlcdb.ListCommentsAllParams{
		Limit:  pg.Limit,
		Offset: pg.Offset,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
	}

	total, err := h.q.CountCommentsAll(context.Background())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to list comments")
	}

	out := make([]commentResponse, 0, len(items))
	for _, cm := range items {
		out = append(out, commentResponse{
			ID:     cm.ID.String(),
			TaskID: cm.TaskID.String(),
			Body:   cm.Body,
		})
	}
	return c.JSON(listCommentsResponse{
		Items:  out,
		Limit:  pg.Limit,
		Offset: pg.Offset,
		Total:  total,
	})
}

// GetComment gets a comment by id under a task.
//
// @Summary Get comment
// @Tags Comment
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Param commentId path string true "Comment ID"
// @Success 200 {object} commentResponse
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /tasks/{id}/comments/{commentId} [get]
func (h *Handler) GetComment(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	taskID, err := uuid.Parse(strings.TrimSpace(c.Params("id")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid task id")
	}

	id, err := uuid.Parse(strings.TrimSpace(c.Params("commentId")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid comment id")
	}

	cm, err := h.q.GetCommentByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "comment not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to get comment")
	}
	if cm.TaskID != taskID {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}

	t, err := h.q.GetTaskByID(context.Background(), cm.TaskID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}
	b, err := h.q.GetBoardByID(context.Background(), t.BoardID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}
	ws, err := h.q.GetWorkspaceByID(context.Background(), b.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}
	if ws.OwnerUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}

	return c.JSON(commentResponse{
		ID:     cm.ID.String(),
		TaskID: cm.TaskID.String(),
		Body:   cm.Body,
	})
}

type updateCommentRequest struct {
	Body string `json:"body" validate:"required,min=1"`
}

// UpdateComment updates a comment under a task.
//
// @Summary Update comment
// @Tags Comment
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Param commentId path string true "Comment ID"
// @Param request body updateCommentRequest true "Comment"
// @Success 200 {object} commentResponse
// @Failure 400 {object} middleware.APIError
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /tasks/{id}/comments/{commentId} [put]
func (h *Handler) UpdateComment(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	taskID, err := uuid.Parse(strings.TrimSpace(c.Params("id")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid task id")
	}

	id, err := uuid.Parse(strings.TrimSpace(c.Params("commentId")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid comment id")
	}

	cm, err := h.q.GetCommentByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "comment not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update comment")
	}
	if cm.TaskID != taskID {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}

	if cm.AuthorUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}

	var req updateCommentRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}
	req.Body = strings.TrimSpace(req.Body)
	if err := h.v.Validate(req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, validation.HumanizeError(err))
	}

	updated, err := h.q.UpdateComment(context.Background(), sqlcdb.UpdateCommentParams{
		ID:   id,
		Body: req.Body,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update comment")
	}

	return c.JSON(commentResponse{
		ID:     updated.ID.String(),
		TaskID: updated.TaskID.String(),
		Body:   updated.Body,
	})
}

// DeleteComment deletes a comment under a task.
//
// @Summary Delete comment
// @Tags Comment
// @Produce json
// @Security BearerAuth
// @Param id path string true "Task ID"
// @Param commentId path string true "Comment ID"
// @Success 204
// @Failure 401 {object} middleware.APIError
// @Failure 404 {object} middleware.APIError
// @Router /tasks/{id}/comments/{commentId} [delete]
func (h *Handler) DeleteComment(c *fiber.Ctx) error {
	userID, ok := middleware.AuthUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	taskID, err := uuid.Parse(strings.TrimSpace(c.Params("id")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid task id")
	}

	id, err := uuid.Parse(strings.TrimSpace(c.Params("commentId")))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid comment id")
	}

	cm, err := h.q.GetCommentByID(context.Background(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "comment not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete comment")
	}
	if cm.TaskID != taskID {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}

	if cm.AuthorUserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "comment not found")
	}

	if err := h.q.DeleteComment(context.Background(), id); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to delete comment")
	}
	return c.SendStatus(fiber.StatusNoContent)
}

