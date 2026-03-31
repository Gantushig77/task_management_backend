package middleware

import (
	"github.com/Gantushig77/task_management_backend/internal/auth"
	"github.com/Gantushig77/task_management_backend/internal/config"
)

func NewAuth(dep config.Config) *Authenticator {
	j := auth.NewJWTManager(dep.JWTIssuer, dep.JWTSecret, dep.JWTAccessTTL)
	return NewAuthenticator(j)
}

