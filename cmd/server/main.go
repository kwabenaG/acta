package main

import (
	"context"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/pecuno/agentexec/internal/adapters/hubspot"
	"github.com/pecuno/agentexec/internal/config"
	"github.com/pecuno/agentexec/internal/db"
	"github.com/pecuno/agentexec/internal/handlers"
	"github.com/pecuno/agentexec/internal/repository"
	"github.com/pecuno/agentexec/internal/services"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	taskRepo := repository.NewTaskRepo(pool)
	integRepo := repository.NewIntegrationRepo(pool)
	hsClient := hubspot.New(cfg.HubSpotBaseURL)
	executor := services.NewExecutor(taskRepo, integRepo, hsClient)
	executeHandler := handlers.NewExecuteHandler(executor)

	r := gin.Default()
	r.POST("/v1/execute", executeHandler.Handle)
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	log.Printf("listening on %s", cfg.HTTPAddr)
	if err := r.Run(cfg.HTTPAddr); err != nil {
		log.Fatal(err)
	}
}
