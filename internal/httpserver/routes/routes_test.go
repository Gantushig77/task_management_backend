package routes_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/httpserver/routes"
	"github.com/gofiber/fiber/v2"
)

func TestRegister_Healthz_OK(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	routes.Register(app, routes.Dependencies{
		Config: config.Config{
			AppName:       "test",
			JWTIssuer:     "test",
			JWTSecret:     "test-secret",
			JWTAccessTTL:  15 * time.Minute,
			RateLimitMax:  1000,
			RateLimitWindow: time.Minute,
		},
		DB: nil,
	})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	res, err := app.Test(req, 2_000)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, res.StatusCode)
	}
}

func TestRegister_AdminUsers_RequiresAuth(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	routes.Register(app, routes.Dependencies{
		Config: config.Config{
			AppName:      "test",
			JWTIssuer:    "test",
			JWTSecret:    "test-secret",
			JWTAccessTTL: 15 * time.Minute,
		},
		DB: nil,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	res, err := app.Test(req, 2_000)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, res.StatusCode)
	}
}

func TestRegister_AdminUsers_InvalidBearer(t *testing.T) {
	t.Parallel()

	app := fiber.New()
	routes.Register(app, routes.Dependencies{
		Config: config.Config{
			AppName:      "test",
			JWTIssuer:    "test",
			JWTSecret:    "test-secret",
			JWTAccessTTL: 15 * time.Minute,
		},
		DB: nil,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	req.Header.Set("Authorization", "Bearer not-a-valid-jwt")
	res, err := app.Test(req, 2_000)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, res.StatusCode)
	}
}
