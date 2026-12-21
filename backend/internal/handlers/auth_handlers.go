package handlers

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"pulsepoll/backend/internal/auth"
	"pulsepoll/backend/internal/models"
	"pulsepoll/backend/internal/store"
	"pulsepoll/backend/internal/validate"
)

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
