package main

// @title Task Management API
// @version 0.1.0
// @description Task management backend (Fiber + Postgres + sqlc).
// @BasePath /api
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Use: "Bearer <token>"

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/Gantushig77/task_management_backend/docs"
	"github.com/Gantushig77/task_management_backend/internal/config"
	"github.com/Gantushig77/task_management_backend/internal/db"
	"github.com/Gantushig77/task_management_backend/internal/httpserver"
)

var (
	version   = "dev"
	commit    = "dev"
	buildDate = "unknown"
)

func main() {
	log.Printf("starting task-management-backend version=%s commit=%s buildDate=%s", version, commit, buildDate)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config load: %v", err)
	}

	pool, err := db.NewPool(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	app, err := httpserver.New(httpserver.Dependencies{
		Config: cfg,
		DB:     pool,
	})
	if err != nil {
		log.Fatalf("http server init: %v", err)
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Listen(cfg.HTTPAddr)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-stop:
	case err := <-errCh:
		log.Printf("server stopped: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = app.ShutdownWithContext(ctx)
}
