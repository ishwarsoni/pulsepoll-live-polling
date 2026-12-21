package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"pulsepoll/backend/internal/auth"
	"pulsepoll/backend/internal/models"
)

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
