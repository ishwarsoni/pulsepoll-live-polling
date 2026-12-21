// Package handlers contains the HTTP layer: routing, middleware and one
// function per endpoint. Handlers validate input, call the store, and
// return JSON. All database work lives in the store package.
package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"pulsepoll/backend/internal/config"
	"pulsepoll/backend/internal/models"
	"pulsepoll/backend/internal/store"
)

type API struct {
	store *store.Store
	cfg   config.Config
}

func New(s *store.Store, cfg config.Config) *API {
	return &API{store: s, cfg: cfg}
}

// Router builds the full route table.
func (a *API) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(a.cors())
	r.Use(securityHeaders())
	r.Use(limitBodySize(64 << 10)) // 64 KB is plenty for our JSON payloads

	r.GET("/health", a.health)

	api := r.Group("/api")
	api.POST("/auth/signup", a.signup)
	api.POST("/auth/login", a.login)
	api.GET("/auth/me", a.requireAuth(), a.me)

	// Public poll access: anyone with the link can view, vote and watch.
	api.GET("/polls/:slug", a.getPoll)
	api.POST("/polls/:slug/vote", a.vote)
	api.GET("/polls/:slug/stream", a.stream)

	// Managing polls requires an account.
	authed := api.Group("", a.requireAuth())
	authed.POST("/polls", a.createPoll)
	authed.GET("/polls/mine", a.myPolls)
	authed.POST("/polls/:slug/close", a.setStatus(models.StatusClosed))
	authed.POST("/polls/:slug/reopen", a.setStatus(models.StatusOpen))
	authed.DELETE("/polls/:slug", a.deletePoll)

	return r
}

// ---- Endpoints -----------------------------------------------------------

func (a *API) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	mongoOK, redisOK := a.store.Health(ctx)
	status := http.StatusOK
	state := "ok"
	if !mongoOK || !redisOK {
		status = http.StatusServiceUnavailable
		state = "degraded"
	}
	c.JSON(status, gin.H{
		"status":  state,
		"mongodb": map[bool]string{true: "up", false: "down"}[mongoOK],
		"redis":   map[bool]string{true: "up", false: "down"}[redisOK],
	})
}
