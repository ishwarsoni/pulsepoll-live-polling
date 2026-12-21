// PulsePoll backend: a Go + Gin API backed by MongoDB (source of truth)
// and Redis (live counts + pub/sub for real-time results).
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"pulsepoll/backend/internal/config"
	"pulsepoll/backend/internal/handlers"
	"pulsepoll/backend/internal/store"
)

func main() {
	cfg := config.Load()
	if cfg.Production {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s, err := store.Connect(ctx, cfg.MongoURI, cfg.MongoDB, cfg.RedisURL)
	cancel()
	if err != nil {
		log.Fatalf("startup: %v", err)
	}
	defer s.Close(context.Background())

	server := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: handlers.New(s, cfg).Router(),
		// No WriteTimeout: the SSE stream is a long-lived response.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("PulsePoll backend listening on :%s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	// Shut down cleanly on Ctrl+C / container stop so in-flight votes and
	// SSE connections close properly.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}
