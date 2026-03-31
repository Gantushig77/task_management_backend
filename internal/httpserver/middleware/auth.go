package middleware

import (
	"strings"

	"github.com/Gantushig77/task_management_backend/internal/auth"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const (
	ctxUserIDKey = "auth.user_id"
	ctxRoleKey   = "auth.role"
)

type Authenticator struct {
	jwt *auth.JWTManager
}

func NewAuthenticator(jwt *auth.JWTManager) *Authenticator {
	return &Authenticator{jwt: jwt}
}

func (a *Authenticator) RequireAuth() fiber.Handler {
	return func(c *fiber.Ctx) error {
		h := c.Get("Authorization")
		tokenString := strings.TrimSpace(h)
		if tokenString == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "missing authorization header")
		}

		const prefix = "Bearer "
		if !strings.HasPrefix(tokenString, prefix) {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid authorization header")
		}
		tokenString = strings.TrimSpace(strings.TrimPrefix(tokenString, prefix))
		if tokenString == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid authorization header")
		}

		claims, err := a.jwt.ParseAccessToken(tokenString)
		if err != nil {
			return fiber.NewError(fiber.StatusUnauthorized, "invalid token")
		}

		c.Locals(ctxUserIDKey, claims.UserID)
		c.Locals(ctxRoleKey, claims.Role)
		return c.Next()
	}
}

func (a *Authenticator) RequireRole(roles ...string) fiber.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}

	return func(c *fiber.Ctx) error {
		role, ok := c.Locals(ctxRoleKey).(string)
		if !ok || role == "" {
			return fiber.NewError(fiber.StatusForbidden, "forbidden")
		}
		if _, ok := allowed[role]; !ok {
			return fiber.NewError(fiber.StatusForbidden, "forbidden")
		}
		return c.Next()
	}
}

func AuthUserID(c *fiber.Ctx) (uuid.UUID, bool) {
	v := c.Locals(ctxUserIDKey)
	id, ok := v.(uuid.UUID)
	return id, ok
}

func AuthRole(c *fiber.Ctx) (string, bool) {
	v := c.Locals(ctxRoleKey)
	s, ok := v.(string)
	return s, ok
}

