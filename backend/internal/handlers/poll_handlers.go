package handlers

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"

	"pulsepoll/backend/internal/auth"
	"pulsepoll/backend/internal/models"
	"pulsepoll/backend/internal/store"
	"pulsepoll/backend/internal/validate"
)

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
