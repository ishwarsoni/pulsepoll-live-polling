// Package handlers contains the HTTP layer: routing, middleware and one
// function per endpoint. Handlers validate input, call the store, and
// return JSON. All database work lives in the store package.
package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"pulsepoll/backend/internal/auth"
	"pulsepoll/backend/internal/config"
	"pulsepoll/backend/internal/models"
	"pulsepoll/backend/internal/store"
	"pulsepoll/backend/internal/validate"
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

// ---- Middleware ----------------------------------------------------------

// cors allows only the configured frontend origins. FRONTEND_ORIGIN may
// list several origins separated by commas (e.g. local + deployed).
func (a *API) cors() gin.HandlerFunc {
	allowed := map[string]bool{}
	for _, origin := range a.cfg.AllowedOrigins() {
		allowed[origin] = true
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if allowed[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
			c.Header("Access-Control-Max-Age", "86400")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Next()
	}
}

func limitBodySize(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

const (
	ctxUserID = "userID"
	ctxEmail  = "userEmail"
	ctxName   = "userName"
)

// requireAuth rejects requests without a valid Bearer JWT.
func (a *API) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token, found := strings.CutPrefix(header, "Bearer ")
		if !found || token == "" {
			fail(c, http.StatusUnauthorized, "login required")
			return
		}
		claims, err := auth.ParseToken(a.cfg.JWTSecret, token)
		if err != nil {
			fail(c, http.StatusUnauthorized, "session expired, please log in again")
			return
		}
		c.Set(ctxUserID, claims.UserID)
		c.Set(ctxEmail, claims.Email)
		c.Set(ctxName, claims.Name)
		c.Next()
	}
}

func (a *API) currentUserID(c *gin.Context) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(c.GetString(ctxUserID))
	return id, err == nil
}

// ---- Helpers -------------------------------------------------------------

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}

// bindJSON parses the request body, returning a clean 400 on bad input.
func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

// requestCtx bounds every database operation so a slow dependency cannot
// hang a request forever.
func requestCtx(c *gin.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.Request.Context(), 10*time.Second)
}

func (a *API) issueSession(c *gin.Context, user *models.User, status int) {
	token, err := auth.IssueToken(a.cfg.JWTSecret, user.ID.Hex(), user.Email, user.Name)
	if err != nil {
		log.Printf("issue token: %v", err)
		fail(c, http.StatusInternalServerError, "could not create session")
		return
	}
	c.JSON(status, gin.H{"token": token, "user": user})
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

type signupRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) signup(c *gin.Context) {
	var req signupRequest
	if !bindJSON(c, &req) {
		return
	}
	name, err := validate.Name(req.Name)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	email, err := validate.Email(req.Email)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := validate.Password(req.Password); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create account")
		return
	}
	user := &models.User{Name: name, Email: email, PasswordHash: hash}
	ctx, cancel := requestCtx(c)
	defer cancel()
	if err := a.store.CreateUser(ctx, user); err != nil {
		if errors.Is(err, store.ErrEmailTaken) {
			fail(c, http.StatusConflict, "an account with this email already exists")
			return
		}
		log.Printf("create user: %v", err)
		fail(c, http.StatusInternalServerError, "could not create account")
		return
	}
	a.issueSession(c, user, http.StatusCreated)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) login(c *gin.Context) {
	var req loginRequest
	if !bindJSON(c, &req) {
		return
	}
	email, err := validate.Email(req.Email)
	if err != nil || req.Password == "" {
		fail(c, http.StatusBadRequest, "email and password are required")
		return
	}
	ctx, cancel := requestCtx(c)
	defer cancel()
	user, err := a.store.UserByEmail(ctx, email)
	// Same message whether the email exists or not, so the endpoint does
	// not reveal which emails are registered.
	if err != nil || !auth.CheckPassword(user.PasswordHash, req.Password) {
		fail(c, http.StatusUnauthorized, "invalid email or password")
		return
	}
	a.issueSession(c, user, http.StatusOK)
}

func (a *API) me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"user": gin.H{
		"id":    c.GetString(ctxUserID),
		"email": c.GetString(ctxEmail),
		"name":  c.GetString(ctxName),
	}})
}

type createPollRequest struct {
	Question    string   `json:"question"`
	Description string   `json:"description"`
	Options     []string `json:"options"`
}

func (a *API) createPoll(c *gin.Context) {
	var req createPollRequest
	if !bindJSON(c, &req) {
		return
	}
	input, err := validate.Poll(req.Question, req.Description, req.Options)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	ownerID, ok := a.currentUserID(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "login required")
		return
	}
	options := make([]models.Option, len(input.Options))
	for i, text := range input.Options {
		options[i] = models.Option{ID: fmt.Sprintf("o%d", i+1), Text: text}
	}

	ctx, cancel := requestCtx(c)
	defer cancel()
	// Slugs are random; on the rare collision, simply try another one.
	for attempt := 0; attempt < 5; attempt++ {
		slug, err := auth.NewSlug(8)
		if err != nil {
			fail(c, http.StatusInternalServerError, "could not create poll")
			return
		}
		poll := &models.Poll{
			Slug:        slug,
			OwnerID:     ownerID,
			Question:    input.Question,
			Description: input.Description,
			Options:     options,
		}
		err = a.store.CreatePoll(ctx, poll)
		if err == nil {
			c.JSON(http.StatusCreated, gin.H{"poll": poll})
			return
		}
		if !mongo.IsDuplicateKeyError(err) {
			log.Printf("create poll: %v", err)
			fail(c, http.StatusInternalServerError, "could not create poll")
			return
		}
	}
	fail(c, http.StatusInternalServerError, "could not create poll")
}

func (a *API) myPolls(c *gin.Context) {
	ownerID, ok := a.currentUserID(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "login required")
		return
	}
	ctx, cancel := requestCtx(c)
	defer cancel()
	polls, err := a.store.PollsByOwner(ctx, ownerID)
	if err != nil {
		log.Printf("list polls: %v", err)
		fail(c, http.StatusInternalServerError, "could not load your polls")
		return
	}
	c.JSON(http.StatusOK, gin.H{"polls": polls})
}

func (a *API) getPoll(c *gin.Context) {
	ctx, cancel := requestCtx(c)
	defer cancel()
	poll, err := a.store.PollBySlug(ctx, c.Param("slug"))
	if errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusNotFound, "poll not found")
		return
	}
	if err != nil {
		log.Printf("get poll: %v", err)
		fail(c, http.StatusInternalServerError, "could not load poll")
		return
	}
	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

type voteRequest struct {
	OptionID string `json:"optionId"`
	VoterID  string `json:"voterId"`
}

func (a *API) vote(c *gin.Context) {
	var req voteRequest
	if !bindJSON(c, &req) {
		return
	}
	if err := validate.VoterID(req.VoterID); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.OptionID == "" {
		fail(c, http.StatusBadRequest, "choose an option to vote")
		return
	}
	ctx, cancel := requestCtx(c)
	defer cancel()
	poll, err := a.store.CastVote(ctx, c.Param("slug"), req.OptionID, req.VoterID)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"poll": poll})
	case errors.Is(err, store.ErrNotFound):
		fail(c, http.StatusNotFound, "poll not found")
	case errors.Is(err, store.ErrPollClosed):
		fail(c, http.StatusConflict, "this poll is closed")
	case errors.Is(err, store.ErrAlreadyVoted):
		fail(c, http.StatusConflict, "you have already voted in this poll")
	case errors.Is(err, store.ErrOptionNotFound):
		fail(c, http.StatusBadRequest, "that option does not belong to this poll")
	default:
		log.Printf("cast vote: %v", err)
		fail(c, http.StatusInternalServerError, "could not record your vote")
	}
}

func (a *API) setStatus(status string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ownerID, ok := a.currentUserID(c)
		if !ok {
			fail(c, http.StatusUnauthorized, "login required")
			return
		}
		ctx, cancel := requestCtx(c)
		defer cancel()
		poll, err := a.store.SetPollStatus(ctx, c.Param("slug"), ownerID, status)
		if errors.Is(err, store.ErrNotFound) {
			fail(c, http.StatusNotFound, "poll not found")
			return
		}
		if err != nil {
			log.Printf("set poll status: %v", err)
			fail(c, http.StatusInternalServerError, "could not update poll")
			return
		}
		c.JSON(http.StatusOK, gin.H{"poll": poll})
	}
}

func (a *API) deletePoll(c *gin.Context) {
	ownerID, ok := a.currentUserID(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "login required")
		return
	}
	ctx, cancel := requestCtx(c)
	defer cancel()
	err := a.store.DeletePoll(ctx, c.Param("slug"), ownerID)
	if errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusNotFound, "poll not found")
		return
	}
	if err != nil {
		log.Printf("delete poll: %v", err)
		fail(c, http.StatusInternalServerError, "could not delete poll")
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// stream pushes live results to the browser using Server-Sent Events.
// The browser opens one long-lived HTTP connection; every vote publishes
// to Redis, and we forward that message down the connection immediately.
// SSE is a good fit here because updates only flow server -> client.
func (a *API) stream(c *gin.Context) {
	slug := c.Param("slug")

	ctx, cancel := requestCtx(c)
	poll, err := a.store.PollBySlug(ctx, slug)
	cancel()
	if errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusNotFound, "poll not found")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load poll")
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // stop proxies buffering the stream

	sub := a.store.Subscribe(c.Request.Context(), slug)
	defer sub.Close()
	messages := sub.Channel()

	// Send the current results straight away so the page is never blank.
	c.SSEvent("results", poll)
	c.Writer.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return // browser closed the tab or navigated away
		case msg, ok := <-messages:
			if !ok {
				return
			}
			// msg.Payload is already JSON (the updated poll, or a
			// {"deleted":true} notice). Forward it as-is.
			fmt.Fprintf(c.Writer, "event: results\ndata: %s\n\n", msg.Payload)
			c.Writer.Flush()
		case <-heartbeat.C:
			// Comment lines keep proxies from closing an idle stream.
			fmt.Fprint(c.Writer, ": heartbeat\n\n")
			c.Writer.Flush()
		}
	}
}
